package refresh

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/maputil"
)

func WithOAuthRefreshRequestPath(ctx context.Context) context.Context {
	return context.WithValue(ctx, OauthRefreshRequestPathKey{}, true)
}

const (
	DefaultRefreshLockTTL                   = 60 * time.Second
	defaultRefreshLockReleaseTimeout        = 2 * time.Second
	defaultRefreshPostPersistCleanupTimeout = 2 * time.Second
	defaultOpenAIRefreshPersistTimeout      = 10 * time.Second
	// Repository snapshot propagation uses its own detached timeout after CAS.
	defaultRefreshRepositorySyncTimeout = 2 * time.Second
)

type oauthRefreshForceKey struct{}

func isOAuthRefreshRequestPath(ctx context.Context) bool {
	requestPath, _ := ctx.Value(OauthRefreshRequestPathKey{}).(bool)
	return requestPath
}

func withOAuthRefreshForce(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauthRefreshForceKey{}, true)
}

func isOAuthRefreshForced(ctx context.Context) bool {
	forced, _ := ctx.Value(oauthRefreshForceKey{}).(bool)
	return forced
}

type contextMutex struct {
	token chan struct{}
}

type OauthRefreshLocalLock struct {
	mutex *contextMutex
	refs  int
}

func NewOAuthRefreshLocalLock() *OauthRefreshLocalLock {
	return &OauthRefreshLocalLock{mutex: newContextMutex()}
}

type OauthRefreshStateUnavailableError struct {
	err error
}

func (e *OauthRefreshStateUnavailableError) Error() string {
	return "OAuth refresh account state is unavailable"
}

func (e *OauthRefreshStateUnavailableError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

func newContextMutex() *contextMutex {
	return &contextMutex{token: make(chan struct{}, 1)}
}

func (m *contextMutex) Lock(ctx context.Context) error {
	select {
	case m.token <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *contextMutex) Unlock() {
	<-m.token
}

func (l *OauthRefreshLocalLock) Lock(ctx context.Context) error {
	return l.mutex.Lock(ctx)
}

func (l *OauthRefreshLocalLock) Unlock() {
	l.mutex.Unlock()
}

// OAuthRefreshAPI 统一的 OAuth Token 刷新入口
// 封装分布式锁、进程内互斥锁、DB 重读、已刷新检查、竞争恢复等通用逻辑
type OAuthRefreshAPI struct {
	accountRepo  ports.AccountRepository
	tokenCache   ports.GeminiTokenCache // 可选，nil = 无分布式锁
	lockTTL      time.Duration
	localLocksMu sync.Mutex
	localLocks   map[string]*OauthRefreshLocalLock
}

// NewOAuthRefreshAPI 创建统一刷新 API
// 可选传入 lockTTL 覆盖默认的 60s 分布式锁 TTL
func NewOAuthRefreshAPI(accountRepo ports.AccountRepository, tokenCache ports.GeminiTokenCache, lockTTL ...time.Duration) *OAuthRefreshAPI {
	ttl := DefaultRefreshLockTTL
	if len(lockTTL) > 0 && lockTTL[0] > 0 {
		ttl = lockTTL[0]
	}
	return &OAuthRefreshAPI{
		accountRepo: accountRepo,
		tokenCache:  tokenCache,
		lockTTL:     ttl,
		localLocks:  make(map[string]*OauthRefreshLocalLock),
	}
}

func (api *OAuthRefreshAPI) acquireLocalLockContext(ctx context.Context, cacheKey string) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	api.localLocksMu.Lock()
	entry := api.localLocks[cacheKey]
	if entry == nil {
		entry = NewOAuthRefreshLocalLock()
		api.localLocks[cacheKey] = entry
	}
	entry.refs++
	api.localLocksMu.Unlock()

	if err := entry.Lock(ctx); err != nil {
		api.releaseLocalLockRef(cacheKey, entry)
		return nil, err
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			entry.Unlock()
			api.releaseLocalLockRef(cacheKey, entry)
		})
	}, nil
}

func (api *OAuthRefreshAPI) releaseLocalLockRef(cacheKey string, entry *OauthRefreshLocalLock) {
	api.localLocksMu.Lock()
	defer api.localLocksMu.Unlock()
	entry.refs--
	if entry.refs == 0 && api.localLocks[cacheKey] == entry {
		delete(api.localLocks, cacheKey)
	}
}

// RefreshIfNeeded 在分布式锁保护下按需刷新 OAuth token
//
// 流程:
//  1. 获取分布式锁
//  2. 从 DB 重读最新 account（防止使用过时的 refresh_token）
//  3. 二次检查是否仍需刷新
//  4. 调用 executor.Refresh() 执行平台特定刷新逻辑
//  5. 设置 _token_version + 更新 DB
//  6. 释放锁
func (api *OAuthRefreshAPI) RefreshIfNeeded(
	ctx context.Context,
	account *domain.Account,
	executor ports.OAuthRefreshExecutor,
	refreshWindow time.Duration,
) (*domain.OAuthRefreshResult, error) {
	if api == nil || api.accountRepo == nil {
		return nil, errors.New("oauth refresh account repository is not configured")
	}
	if account == nil {
		return nil, errors.New("oauth refresh account is nil")
	}
	if executor == nil {
		return nil, errors.New("oauth refresh executor is nil")
	}
	requestPath := isOAuthRefreshRequestPath(ctx)
	cacheKey := executor.CacheKey(account)

	// 0. 获取进程内互斥锁（防止同一进程内的并发刷新竞争）
	releaseLocalLock, err := api.acquireLocalLockContext(ctx, cacheKey)
	if err != nil {
		return nil, fmt.Errorf("oauth refresh local lock: %w", err)
	}
	defer releaseLocalLock()

	// 1. 获取分布式锁
	if api.tokenCache != nil {
		acquired, lockErr := api.tokenCache.AcquireRefreshLock(ctx, cacheKey, api.lockTTL)
		if lockErr != nil {
			// Redis 错误，降级为无锁刷新（进程内互斥锁仍生效）
			slog.Warn("oauth_refresh_lock_failed_degraded",
				"account_id", account.ID,
				"cache_key", cacheKey,
				"error", lockErr,
			)
		} else if !acquired {
			// 锁被其他 worker 持有
			return &domain.OAuthRefreshResult{LockHeld: true}, nil
		} else {
			defer api.releaseRefreshLock(ctx, cacheKey)
			if account.Platform == domain.PlatformOpenAI && account.Type == domain.AccountTypeOAuth {
				// Reserve lease time for the irreversible rotation's detached save,
				// cache invalidation and lock release, including request-path calls.
				budget := api.lockTTL - defaultOpenAIRefreshPersistTimeout - defaultRefreshRepositorySyncTimeout - defaultRefreshPostPersistCleanupTimeout - defaultRefreshLockReleaseTimeout - gatewayprotocol.MaxTokenRefreshLockSafetyMargin
				if budget <= 0 {
					return nil, &ProviderConfigurationRefreshError{Err: errors.New("OpenAI OAuth refresh lock lease is too short for credential persistence")}
				}
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, budget)
				defer cancel()
			}
		}
	}

	// 2. 从 DB 重读最新 account（锁保护下，确保使用最新的 refresh_token）
	freshAccount, err := api.accountRepo.GetByID(ctx, account.ID)
	if err != nil {
		if requestPath {
			return nil, fmt.Errorf("%w: %v", domain.ErrOAuthRefreshAccountRereadFailed, err)
		}
		return nil, &OauthRefreshStateUnavailableError{err: err}
	}
	if freshAccount == nil {
		if requestPath {
			return nil, fmt.Errorf("%w: account not found", domain.ErrOAuthRefreshAccountStateChanged)
		}
		return nil, &OauthRefreshStateUnavailableError{err: fmt.Errorf("account not found")}
	}
	if freshAccount.ID != account.ID {
		return nil, fmt.Errorf("%w: account identity mismatch", domain.ErrOAuthRefreshAccountRereadFailed)
	}
	if !freshAccount.IsActive() {
		if requestPath {
			return nil, fmt.Errorf("%w: account is not active", domain.ErrOAuthRefreshAccountStateChanged)
		}
		return &domain.OAuthRefreshResult{Account: freshAccount}, nil
	}
	if requestPath && freshAccount.Platform == domain.PlatformGrok {
		if eligibilityErr := domain.GrokOAuthRequestAccountEligibilityError(freshAccount); eligibilityErr != nil {
			return nil, domain.WithGrokCredentialFailureSnapshot(eligibilityErr, freshAccount)
		}
	}
	if !executor.CanRefresh(freshAccount) {
		if requestPath && freshAccount.IsGrokOAuth() && strings.TrimSpace(freshAccount.GetGrokRefreshToken()) == "" {
			return nil, domain.WithGrokCredentialFailureSnapshot(domain.ErrGrokOAuthRefreshTokenMissing, freshAccount)
		}
		if requestPath {
			return nil, fmt.Errorf("%w: account is no longer refreshable", domain.ErrOAuthRefreshAccountStateChanged)
		}
		return &domain.OAuthRefreshResult{Account: freshAccount}, nil
	}

	// 3. 二次检查是否仍需刷新（另一条路径可能已刷新）
	if !isOAuthRefreshForced(ctx) && !executor.NeedsRefresh(freshAccount, refreshWindow) {
		return &domain.OAuthRefreshResult{
			Account: freshAccount,
		}, nil
	}

	// 4. 执行平台特定刷新逻辑
	attemptedAccount := domain.SnapshotOAuthRefreshAccount(freshAccount)
	newCredentials, refreshErr := executor.Refresh(ctx, freshAccount)
	if refreshErr == nil && HasOpenAIRefreshCredentials(attemptedAccount, newCredentials) {
		// The upstream rotation is irreversible. Cancellation of optional
		// enrichment must not discard its result or cause an old-token retry.
		durableAccount, applied, persistErr := PersistOpenAIRefreshCredentials(ctx, api.accountRepo, attemptedAccount, newCredentials)
		if applied && api.tokenCache != nil {
			cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultRefreshPostPersistCleanupTimeout)
			defer cancel()
			if err := api.tokenCache.DeleteAccessToken(cleanupCtx, cacheKey); err != nil {
				slog.Warn("oauth_refresh_post_persist_cache_delete_failed", "account_id", account.ID, "error", err)
			}
		}
		if persistErr != nil {
			return nil, persistErr
		}
		result := &domain.OAuthRefreshResult{Refreshed: applied, Account: durableAccount}
		if applied {
			result.NewCredentials = newCredentials
		}
		return result, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		// A provider implementation may ignore cancellation and return late
		// credentials. Never persist them after the attempt/cycle boundary.
		return nil, ctxErr
	}
	if refreshErr != nil {
		// 竞争恢复：invalid_grant 可能是另一个 worker 已消费了旧 refresh_token
		// 重新读取 DB，如果 refresh_token 已更新则说明是竞争，返回成功
		if isInvalidGrantError(refreshErr) {
			if recoveredAccount, recovered := api.tryRecoverFromRefreshRace(ctx, freshAccount); recovered {
				if requestPath && recoveredAccount.Platform == domain.PlatformGrok {
					if eligibilityErr := domain.GrokOAuthRequestAccountEligibilityError(recoveredAccount); eligibilityErr != nil {
						return nil, domain.WithGrokCredentialFailureSnapshot(eligibilityErr, recoveredAccount)
					}
				}
				slog.Info("oauth_refresh_race_recovered",
					"account_id", freshAccount.ID,
					"platform", freshAccount.Platform,
				)
				return &domain.OAuthRefreshResult{
					Account: recoveredAccount,
				}, nil
			}
		}
		// Preserve the exact account snapshot used by the failed upstream call.
		// Callers can then conditionally mutate only that credential version and
		// avoid quarantining a concurrently reauthorized account.
		result := &domain.OAuthRefreshResult{Account: attemptedAccount}
		if requestPath && attemptedAccount.Platform == domain.PlatformGrok {
			return result, domain.WithGrokCredentialFailureSnapshot(refreshErr, attemptedAccount)
		}
		return result, refreshErr
	}

	// 5. 设置版本号 + 更新 DB
	if newCredentials != nil {
		newCredentials["_token_version"] = time.Now().UnixMilli()
		if freshAccount.IsGrokOAuth() {
			conditionalRepo, ok := api.accountRepo.(ports.GrokOAuthRefreshSuccessRepository)
			if !ok {
				return nil, &ProviderConfigurationRefreshError{
					Err: fmt.Errorf("grok OAuth refresh success CAS repository is not configured"),
				}
			}
			applied, updateErr := conditionalRepo.UpdateGrokOAuthCredentialsIfUnchanged(
				ctx,
				freshAccount.ID,
				attemptedAccount.Credentials,
				attemptedAccount.ProxyID,
				newCredentials,
			)
			if updateErr != nil {
				slog.Error("oauth_refresh_update_failed",
					"account_id", freshAccount.ID,
					"platform", freshAccount.Platform,
					"error", updateErr,
				)
				// The provider may have rotated and consumed the refresh token.
				// Retrying after an ambiguous local persistence result can turn a
				// healthy account into invalid_grant, so contain this provider cycle.
				return nil, &ProviderCycleContainmentRefreshError{
					Err: fmt.Errorf("OAuth refresh succeeded but credential persistence failed: %w", updateErr),
				}
			}
			if !applied {
				currentAccount, readErr := api.accountRepo.GetByID(ctx, freshAccount.ID)
				if readErr != nil || currentAccount == nil {
					if readErr == nil {
						readErr = fmt.Errorf("account not found after Grok OAuth success CAS miss")
					}
					return nil, &ProviderCycleContainmentRefreshError{
						Err: fmt.Errorf("grok OAuth success CAS lost and current state is unavailable: %w", readErr),
					}
				}
				slog.Info("oauth_refresh_success_cas_skipped_stale_credentials",
					"account_id", freshAccount.ID,
					"platform", freshAccount.Platform,
				)
				return &domain.OAuthRefreshResult{Account: currentAccount}, nil
			}
			durableAccount, readErr := api.loadGrokDurableAccountAfterPersist(ctx, cacheKey, freshAccount.ID)
			if readErr != nil || durableAccount == nil {
				if readErr == nil {
					readErr = fmt.Errorf("account not found after Grok OAuth success CAS")
				}
				return nil, &ProviderCycleContainmentRefreshError{
					Err: fmt.Errorf("grok OAuth success persisted but durable account state is unavailable: %w", readErr),
				}
			}
			// The CAS changes credentials only. A concurrent admin or scheduler
			// mutation may have changed status, schedulability, or cooldown fields
			// while the provider call was in flight. Return the durable row so
			// post-refresh cache publication cannot restore that stale snapshot.
			freshAccount = durableAccount
		} else if updateErr := PersistAccountCredentials(ctx, api.accountRepo, freshAccount, newCredentials); updateErr != nil {
			slog.Error("oauth_refresh_update_failed",
				"account_id", freshAccount.ID,
				"error", updateErr,
			)
			return nil, fmt.Errorf("%w: %v", domain.ErrOAuthRefreshCredentialPersist, updateErr)
		}
	}

	if requestPath && freshAccount.Platform == domain.PlatformGrok {
		if eligibilityErr := domain.GrokOAuthRequestAccountEligibilityError(freshAccount); eligibilityErr != nil {
			return nil, domain.WithGrokCredentialFailureSnapshot(eligibilityErr, freshAccount)
		}
	}

	return &domain.OAuthRefreshResult{
		Refreshed:      true,
		NewCredentials: newCredentials,
		Account:        freshAccount,
	}, nil
}

// RefreshNow refreshes an OAuth credential even when its stored expiry is still
// in the future. Upstreams can revoke an access token before expires_at; the
// request path uses this after a definitive 401 token_expired response.
func (api *OAuthRefreshAPI) RefreshNow(
	ctx context.Context,
	account *domain.Account,
	executor ports.OAuthRefreshExecutor,
) (*domain.OAuthRefreshResult, error) {
	return api.RefreshIfNeeded(
		withOAuthRefreshForce(WithOAuthRefreshRequestPath(ctx)),
		account,
		executor,
		0,
	)
}

func HasOpenAIRefreshCredentials(account *domain.Account, credentials map[string]any) bool {
	if account == nil || account.Platform != domain.PlatformOpenAI || account.Type != domain.AccountTypeOAuth ||
		account.IsCredentialShadow() || account.IsOpenAIPersonalAccessToken() {
		return false
	}
	accessToken, _ := credentials["access_token"].(string)
	refreshToken, _ := credentials["refresh_token"].(string)
	return strings.TrimSpace(accessToken) != "" && strings.TrimSpace(refreshToken) != ""
}

func PersistOpenAIRefreshCredentials(parent context.Context, repo ports.AccountRepository, attempted *domain.Account, credentials map[string]any) (*domain.Account, bool, error) {
	conditionalRepo, ok := repo.(ports.OpenAIOAuthRefreshSuccessRepository)
	if !ok {
		return nil, false, &ProviderConfigurationRefreshError{Err: errors.New("OpenAI OAuth refresh success CAS repository is not configured")}
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), defaultOpenAIRefreshPersistTimeout)
	defer cancel()
	credentials["_token_version"] = time.Now().UnixMilli()
	expected := attempted
	replacement := credentials
	for saveAttempt := 0; saveAttempt < 3; saveAttempt++ {
		applied, err := conditionalRepo.UpdateOpenAIOAuthCredentialsIfUnchanged(ctx, attempted.ID, expected.Credentials, expected.ProxyID, replacement)
		if err != nil {
			return nil, false, &ProviderCycleContainmentRefreshError{Err: fmt.Errorf("%w: %v", domain.ErrOAuthRefreshCredentialPersist, err)}
		}
		// Read the durable row rather than publishing the pre-refresh scheduling
		// snapshot; an administrator may have changed the account while we waited.
		current, err := repo.GetByID(ctx, attempted.ID)
		if err != nil || current == nil || current.ID != attempted.ID {
			return nil, applied, &ProviderCycleContainmentRefreshError{Err: fmt.Errorf("%w: durable account unavailable after OpenAI refresh", domain.ErrOAuthRefreshCredentialPersist)}
		}
		if applied {
			return current, true, nil
		}
		if current.Platform != domain.PlatformOpenAI || current.Type != domain.AccountTypeOAuth ||
			current.IsCredentialShadow() || current.IsOpenAIPersonalAccessToken() ||
			current.GetCredential("refresh_token") != attempted.GetCredential("refresh_token") ||
			current.GetCredential("access_token") != attempted.GetCredential("access_token") ||
			current.GetCredentialAsInt64("_token_version") != attempted.GetCredentialAsInt64("_token_version") {
			return current, false, nil
		}
		// A proxy or non-token setting edit must not discard a completed rotation.
		// Reapply only this refresh's credential changes to the newest snapshot.
		expected = domain.SnapshotOAuthRefreshAccount(current)
		replacement = maputil.ShallowCopyMap(current.Credentials)
		for key, value := range credentials {
			previous, exists := attempted.Credentials[key]
			if !exists || !reflect.DeepEqual(previous, value) {
				replacement[key] = value
			}
		}
		for key := range attempted.Credentials {
			if _, exists := credentials[key]; !exists {
				delete(replacement, key)
			}
		}
	}
	return nil, false, &ProviderCycleContainmentRefreshError{Err: fmt.Errorf("%w: OpenAI credentials changed repeatedly during persistence", domain.ErrOAuthRefreshCredentialPersist)}
}

func (api *OAuthRefreshAPI) releaseRefreshLock(parent context.Context, cacheKey string) {
	cleanupParent := context.Background()
	if parent != nil {
		cleanupParent = context.WithoutCancel(parent)
	}
	ctx, cancel := context.WithTimeout(cleanupParent, defaultRefreshLockReleaseTimeout)
	defer cancel()
	if err := api.tokenCache.ReleaseRefreshLock(ctx, cacheKey); err != nil {
		slog.Warn("oauth_refresh_lock_release_failed", "cache_key", cacheKey, "error", err)
	}
}

func (api *OAuthRefreshAPI) loadGrokDurableAccountAfterPersist(parent context.Context, cacheKey string, accountID int64) (*domain.Account, error) {
	cleanupParent := context.Background()
	if parent != nil {
		cleanupParent = context.WithoutCancel(parent)
	}
	ctx, cancel := context.WithTimeout(cleanupParent, defaultRefreshPostPersistCleanupTimeout)
	defer cancel()

	// A successful rotation can revoke the access token still cached from the
	// pre-rotation credential document. Trigger deletion at the commit boundary,
	// even if the attempt/parent context was canceled immediately after CAS.
	if api.tokenCache != nil {
		if err := api.tokenCache.DeleteAccessToken(ctx, cacheKey); err != nil {
			slog.Warn("oauth_refresh_post_persist_cache_delete_failed",
				"account_id", accountID,
				"cache_key", cacheKey,
				"error", err,
			)
		}
	}

	return api.accountRepo.GetByID(ctx, accountID)
}

// isInvalidGrantError 检查错误是否为 invalid_grant
func isInvalidGrantError(err error) bool {
	return err != nil && !gatewayprotocol.IsOpenAIRefreshTemporary(err) &&
		strings.Contains(strings.ToLower(err.Error()), "invalid_grant")
}

// tryRecoverFromRefreshRace 在 invalid_grant 错误后尝试竞争恢复
// 重新读取 DB，如果 refresh_token 已改变（说明另一个 worker 成功刷新），则返回更新后的 account
func (api *OAuthRefreshAPI) tryRecoverFromRefreshRace(ctx context.Context, usedAccount *domain.Account) (*domain.Account, bool) {
	if api.accountRepo == nil {
		return nil, false
	}
	reReadAccount, err := api.accountRepo.GetByID(ctx, usedAccount.ID)
	if err != nil || reReadAccount == nil {
		return nil, false
	}
	usedRT := usedAccount.GetCredential("refresh_token")
	currentRT := reReadAccount.GetCredential("refresh_token")
	if usedRT == "" || currentRT == "" {
		return nil, false
	}
	// refresh_token 不同 → 另一个 worker 已成功刷新
	if usedRT != currentRT {
		return reReadAccount, true
	}
	return nil, false
}

// BuildClaudeAccountCredentials 为 Claude 平台构建 OAuth credentials map
// 消除 Claude 平台没有 BuildAccountCredentials 方法的问题
func BuildClaudeAccountCredentials(tokenInfo *gatewayprotocol.TokenInfo) map[string]any {
	creds := map[string]any{
		"access_token": tokenInfo.AccessToken,
		"token_type":   tokenInfo.TokenType,
		"expires_in":   strconv.FormatInt(tokenInfo.ExpiresIn, 10),
		"expires_at":   strconv.FormatInt(tokenInfo.ExpiresAt, 10),
	}
	if tokenInfo.RefreshToken != "" {
		creds["refresh_token"] = tokenInfo.RefreshToken
	}
	if tokenInfo.Scope != "" {
		creds["scope"] = tokenInfo.Scope
	}
	return creds
}

// DistributedLockLease reports the existing Redis lock budget.
func (api *OAuthRefreshAPI) DistributedLockLease() (time.Duration, bool) {
	return api.lockTTL, api.tokenCache != nil
}
