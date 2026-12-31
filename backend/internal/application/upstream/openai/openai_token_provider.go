package openai

import (
	"context"
	"errors"
	"log/slog"
	rand "math/rand/v2"
	"strings"
	"sync/atomic"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	tokenrefresh "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/refresh"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/maputil"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

const (
	openAITokenRefreshSkew    = 5 * time.Minute
	openAITokenCacheSkew      = 5 * time.Minute
	openAILockInitialWait     = 20 * time.Millisecond
	openAILockMaxWait         = 120 * time.Millisecond
	openAILockMaxAttempts     = 5
	openAILockJitterRatio     = 0.2
	openAILockWarnThresholdMs = 250
)

type openAITokenRuntimeMetricsStore struct {
	refreshRequests    atomic.Int64
	refreshSuccess     atomic.Int64
	refreshFailure     atomic.Int64
	lockAcquireFailure atomic.Int64
	lockContention     atomic.Int64
	lockWaitSamples    atomic.Int64
	lockWaitTotalMs    atomic.Int64
	lockWaitHit        atomic.Int64
	lockWaitMiss       atomic.Int64
	lastObservedUnixMs atomic.Int64
}

func (m *openAITokenRuntimeMetricsStore) snapshot() domain.OpenAITokenRuntimeMetrics {
	if m == nil {
		return domain.OpenAITokenRuntimeMetrics{}
	}
	return domain.OpenAITokenRuntimeMetrics{
		RefreshRequests:    m.refreshRequests.Load(),
		RefreshSuccess:     m.refreshSuccess.Load(),
		RefreshFailure:     m.refreshFailure.Load(),
		LockAcquireFailure: m.lockAcquireFailure.Load(),
		LockContention:     m.lockContention.Load(),
		LockWaitSamples:    m.lockWaitSamples.Load(),
		LockWaitTotalMs:    m.lockWaitTotalMs.Load(),
		LockWaitHit:        m.lockWaitHit.Load(),
		LockWaitMiss:       m.lockWaitMiss.Load(),
		LastObservedUnixMs: m.lastObservedUnixMs.Load(),
	}
}

func (m *openAITokenRuntimeMetricsStore) touchNow() {
	if m == nil {
		return
	}
	m.lastObservedUnixMs.Store(time.Now().UnixMilli())
}

// OpenAITokenProvider manages access_token for OpenAI OAuth accounts.
type OpenAITokenProvider struct {
	accountRepo        ports.AccountRepository
	tokenCache         ports.OpenAITokenCache
	openAIOAuthService *OpenAIOAuthService
	runtimeBlocker     scheduler.AccountRuntimeBlocker
	metrics            *openAITokenRuntimeMetricsStore
	refreshAPI         OpenAIRefreshCoordinator
	executor           ports.OAuthRefreshExecutor
	refreshPolicy      domain.ProviderRefreshPolicy
}

func NewOpenAITokenProvider(
	accountRepo ports.AccountRepository,
	tokenCache ports.OpenAITokenCache,
	openAIOAuthService *OpenAIOAuthService,
) *OpenAITokenProvider {
	return &OpenAITokenProvider{
		accountRepo:        accountRepo,
		tokenCache:         tokenCache,
		openAIOAuthService: openAIOAuthService,
		metrics:            &openAITokenRuntimeMetricsStore{},
		refreshPolicy:      tokenrefresh.OpenAIProviderRefreshPolicy(),
	}
}

// SetRefreshAPI injects unified OAuth refresh API and executor.
func (p *OpenAITokenProvider) SetRefreshAPI(api OpenAIRefreshCoordinator, executor ports.OAuthRefreshExecutor) {
	p.refreshAPI = nilcontract.Normalize(api)
	p.executor = executor
}

// SetRefreshPolicy injects caller-side refresh policy.
func (p *OpenAITokenProvider) SetRefreshPolicy(policy domain.ProviderRefreshPolicy) {
	p.refreshPolicy = policy
}

func (p *OpenAITokenProvider) SetAccountRuntimeBlocker(blocker scheduler.AccountRuntimeBlocker) {
	p.runtimeBlocker = blocker
}

// RefreshAfterUnauthorized forces one distributed-lock-protected refresh after
// the upstream proves that the current access token is expired. The stored
// expires_at may still be in the future when OpenAI revokes a token early, so
// the ordinary RefreshIfNeeded expiry gate cannot be used for this path.
func (p *OpenAITokenProvider) RefreshAfterUnauthorized(ctx context.Context, account *domain.Account) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p == nil || account == nil {
		return errors.New("openai token provider is not configured")
	}
	if account.Platform != domain.PlatformOpenAI || account.Type != domain.AccountTypeOAuth {
		return errors.New("not an openai oauth account")
	}
	if account.IsOpenAIPersonalAccessToken() {
		return errors.New("personal access token cannot be refreshed")
	}
	if strings.TrimSpace(account.GetOpenAIRefreshToken()) == "" {
		return errors.New("openai refresh_token is missing")
	}
	if p.refreshAPI == nil || p.executor == nil {
		return errors.New("openai token refresh is not configured")
	}

	p.ensureMetrics()
	p.metrics.refreshRequests.Add(1)
	p.metrics.touchNow()
	expectedAccount := domain.SnapshotOAuthRefreshAccount(account)
	cacheKey := domain.OpenAITokenCacheKey(account)
	if p.tokenCache != nil {
		if err := p.tokenCache.DeleteAccessToken(ctx, cacheKey); err != nil {
			slog.Log(ctx, openAITokenCacheErrorLevel(err), "openai_token_force_refresh_cache_delete_failed", "account_id", account.ID, "error", err)
		}
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	result, err := p.refreshAPI.RefreshNow(ctx, account, openAIRequestRefreshExecutor{p.executor, expectedAccount})
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if err != nil {
		p.metrics.refreshFailure.Add(1)
		p.metrics.touchNow()
		return err
	}
	if result == nil {
		return errors.New("openai token force refresh returned no result")
	}
	if result.LockHeld {
		p.metrics.lockContention.Add(1)
		p.metrics.touchNow()
		if p.tokenCache == nil {
			return errors.New("openai token refresh lock is held and token cache is unavailable")
		}
		token, waitErr := p.waitForTokenAfterLockRace(ctx, cacheKey)
		if waitErr != nil {
			return waitErr
		}
		if strings.TrimSpace(token) == "" {
			return errors.New("openai token refresh lock released without a cached token")
		}
		return p.validateWaitedToken(ctx, expectedAccount, token)
	}

	refreshedAccount := result.Account
	if refreshedAccount == nil {
		return errors.New("openai token force refresh returned no account")
	}
	if err := ValidateOpenAIOAuthRefreshPrincipal(expectedAccount, refreshedAccount); err != nil {
		return err
	}
	if err := validateOpenAIOAuthAccessToken(refreshedAccount, refreshedAccount.GetOpenAIAccessToken()); err != nil {
		return err
	}
	if refreshedAccount.ID == account.ID && refreshedAccount.Credentials != nil {
		account.Credentials = maputil.ShallowCopyMap(refreshedAccount.Credentials)
	}
	if strings.TrimSpace(account.GetOpenAIAccessToken()) == "" {
		return errors.New("openai token force refresh returned no access_token")
	}
	if p.tokenCache != nil {
		ttl := 30 * time.Minute
		if expiresAt := gatewayprotocol.OpenAIOAuthAccessTokenExpiresAt(account, account.GetOpenAIAccessToken()); expiresAt != nil {
			if until := time.Until(*expiresAt); until > 0 && until < ttl {
				ttl = until
			}
		}
		if err := p.tokenCache.SetAccessToken(ctx, cacheKey, account.GetOpenAIAccessToken(), ttl); err != nil {
			slog.Warn("openai_token_force_refresh_cache_set_failed", "account_id", account.ID, "error", err)
		}
	}
	p.metrics.refreshSuccess.Add(1)
	p.metrics.touchNow()
	return nil
}

func (p *OpenAITokenProvider) SnapshotRuntimeMetrics() domain.OpenAITokenRuntimeMetrics {
	if p == nil {
		return domain.OpenAITokenRuntimeMetrics{}
	}
	p.ensureMetrics()
	return p.metrics.snapshot()
}

func (p *OpenAITokenProvider) ensureMetrics() {
	if p != nil && p.metrics == nil {
		p.metrics = &openAITokenRuntimeMetricsStore{}
	}
}

// GetAccessToken returns a valid access_token.
func (p *OpenAITokenProvider) GetAccessToken(ctx context.Context, account *domain.Account) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	p.ensureMetrics()
	if account == nil {
		return "", errors.New("account is nil")
	}
	if account.Platform != domain.PlatformOpenAI || account.Type != domain.AccountTypeOAuth {
		return "", errors.New("not an openai oauth account")
	}

	cacheKey := domain.OpenAITokenCacheKey(account)

	// 1) Try cache first.
	if p.tokenCache != nil {
		token, err := p.tokenCache.GetAccessToken(ctx, cacheKey)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		if err == nil && strings.TrimSpace(token) != "" {
			owner, err := p.cachedTokenOwner(ctx, account, token)
			if err != nil {
				return "", err
			}
			// A cache entry from an older process can outlive the JWT's exp.
			// Re-enter the locked refresh path inside the desktop's 5m window.
			expiresAt := gatewayprotocol.OpenAIOAuthAccessTokenExpiresAt(owner, token)
			if expiresAt == nil || time.Until(*expiresAt) > openAITokenRefreshSkew || account.IsOpenAIPersonalAccessToken() {
				slog.Debug("openai_token_cache_hit", "account_id", account.ID)
				return token, nil
			}
			account = owner
		} else if err != nil {
			slog.Log(ctx, openAITokenCacheErrorLevel(err), "openai_token_cache_get_failed", "account_id", account.ID, "error", err)
		}
	}

	slog.Debug("openai_token_cache_miss", "account_id", account.ID)
	expectedAccount := domain.SnapshotOAuthRefreshAccount(account)

	// 2) Refresh if needed (pre-expiry skew).
	expiresAt := gatewayprotocol.OpenAIOAuthAccessTokenExpiresAt(account, account.GetOpenAIAccessToken())
	needsRefresh := !account.IsOpenAIPersonalAccessToken() && (expiresAt == nil || time.Until(*expiresAt) <= openAITokenRefreshSkew)
	if needsRefresh && strings.TrimSpace(account.GetOpenAIRefreshToken()) == "" {
		if expiresAt != nil && !time.Now().Before(*expiresAt) {
			const reason = "openai access_token expired and refresh_token is missing"
			// 永久故障：缺失 refresh_token 时账号无法自愈，必须立即从调度池剔除，
			// 否则会被反复选中、每次都在 token 阶段直接返回错误，对用户呈现持续 502。
			p.disableAccountMissingRefreshToken(account, reason)
			return "", errors.New(reason)
		}
		needsRefresh = false
	}
	refreshFailed := false

	if needsRefresh && p.refreshAPI != nil && p.executor != nil {
		p.metrics.refreshRequests.Add(1)
		p.metrics.touchNow()

		executor := openAIRequestRefreshExecutor{p.executor, expectedAccount}
		result, err := p.refreshAPI.RefreshIfNeeded(ctx, account, executor, openAITokenRefreshSkew)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		if err != nil {
			var failure *domain.UpstreamFailoverError
			if errors.As(err, &failure) || p.refreshPolicy.OnRefreshError == domain.ProviderRefreshErrorReturn ||
				gatewayprotocol.IsOpenAIRefreshWorkspaceIPDenied(err) ||
				(gatewayprotocol.IsOpenAIRefreshTemporary(err) && expiresAt != nil && !time.Now().Before(*expiresAt)) {
				return "", err
			}
			slog.Warn("openai_token_refresh_failed", "account_id", account.ID, "error", err)
			p.metrics.refreshFailure.Add(1)
			refreshFailed = true
		} else if result == nil {
			return "", errors.New("openai token refresh returned no result")
		} else if result.LockHeld {
			if p.refreshPolicy.OnLockHeld == domain.ProviderLockHeldWaitForCache {
				p.metrics.lockContention.Add(1)
				p.metrics.touchNow()
				token, waitErr := p.waitForTokenAfterLockRace(ctx, cacheKey)
				if waitErr != nil {
					return "", waitErr
				}
				if strings.TrimSpace(token) != "" {
					slog.Debug("openai_token_cache_hit_after_wait", "account_id", account.ID)
					if err := p.validateWaitedToken(ctx, expectedAccount, token); err != nil {
						return "", err
					}
					return token, nil
				}
			}
		} else {
			if err := ValidateOpenAIOAuthRefreshPrincipal(expectedAccount, result.Account); err != nil {
				return "", err
			}
			if result.Refreshed {
				p.metrics.refreshSuccess.Add(1)
			}
			account = result.Account
			expiresAt = gatewayprotocol.OpenAIOAuthAccessTokenExpiresAt(account, account.GetOpenAIAccessToken())
		}
	} else if needsRefresh && p.tokenCache != nil {
		// Backward-compatible test path when refreshAPI is not injected.
		p.metrics.refreshRequests.Add(1)
		p.metrics.touchNow()
		locked, lockErr := p.tokenCache.AcquireRefreshLock(ctx, cacheKey, 30*time.Second)
		if lockErr == nil && locked {
			defer func() { _ = p.tokenCache.ReleaseRefreshLock(ctx, cacheKey) }()
		} else if lockErr != nil {
			p.metrics.lockAcquireFailure.Add(1)
			p.metrics.touchNow()
			slog.Log(ctx, openAITokenCacheErrorLevel(lockErr), "openai_token_lock_failed", "account_id", account.ID, "error", lockErr)
		} else {
			p.metrics.lockContention.Add(1)
			p.metrics.touchNow()
			token, waitErr := p.waitForTokenAfterLockRace(ctx, cacheKey)
			if waitErr != nil {
				return "", waitErr
			}
			if strings.TrimSpace(token) != "" {
				slog.Debug("openai_token_cache_hit_after_wait", "account_id", account.ID)
				if err := p.validateWaitedToken(ctx, expectedAccount, token); err != nil {
					return "", err
				}
				return token, nil
			}
		}
	}

	accessToken := account.GetCredential("access_token")
	if strings.TrimSpace(accessToken) == "" {
		return "", errors.New("access_token not found in credentials")
	}
	if err := ValidateOpenAIOAuthRequestPrincipal(expectedAccount, accessToken); err != nil {
		return "", err
	}
	if err := validateOpenAIOAuthAccessToken(account, accessToken); err != nil {
		return "", err
	}

	// 3) Populate cache with TTL.
	if p.tokenCache != nil {
		latestAccount, isStale := tokenrefresh.CheckTokenVersion(ctx, account, p.accountRepo)
		if err := ctx.Err(); err != nil {
			return "", err
		}
		// A manual reauthorization need not advance _token_version.
		if latestAccount != nil {
			if err := ValidateOpenAIOAuthRefreshPrincipal(expectedAccount, latestAccount); err != nil {
				return "", err
			}
		}
		if isStale && latestAccount != nil {
			if err := validateOpenAIOAuthAccessToken(latestAccount, latestAccount.GetOpenAIAccessToken()); err != nil {
				return "", err
			}
			slog.Debug("openai_token_version_stale_use_latest", "account_id", account.ID)
			accessToken = latestAccount.GetOpenAIAccessToken()
			if strings.TrimSpace(accessToken) == "" {
				return "", errors.New("access_token not found after version check")
			}
		} else {
			ttl := 30 * time.Minute
			if refreshFailed {
				if p.refreshPolicy.FailureTTL > 0 {
					ttl = p.refreshPolicy.FailureTTL
				} else {
					ttl = time.Minute
				}
				slog.Debug("openai_token_cache_short_ttl", "account_id", account.ID, "reason", "refresh_failed")
			} else if expiresAt != nil {
				until := time.Until(*expiresAt)
				switch {
				case until > openAITokenCacheSkew:
					ttl = until - openAITokenCacheSkew
				case until > 0:
					ttl = until
				default:
					ttl = time.Minute
				}
			}
			if err := p.tokenCache.SetAccessToken(ctx, cacheKey, accessToken, ttl); err != nil {
				slog.Log(ctx, openAITokenCacheErrorLevel(err), "openai_token_cache_set_failed", "account_id", account.ID, "error", err)
			}
		}
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}
	return accessToken, nil
}

// disableAccountMissingRefreshToken 在请求路径上发现 OpenAI OAuth 账号
// 凭证已过期且 refresh_token 缺失时，将账号标记为 error 状态。
// 这是一种永久性故障：仅靠后续请求或 TokenRefreshService 不会自愈
// （NeedsRefresh 也会因 refresh_token 为空直接跳过），
// 必须主动剔除以避免账号被持续选中导致用户端反复 502。
// 使用 background context 是因为请求 context 可能很快结束。
func (p *OpenAITokenProvider) disableAccountMissingRefreshToken(account *domain.Account, reason string) {
	if p == nil || p.accountRepo == nil || account == nil {
		return
	}
	p.blockAccountScheduling(account, "missing_refresh_token")
	bgCtx := context.Background()
	if err := p.accountRepo.SetError(bgCtx, account.ID, reason); err != nil {
		slog.Warn("openai_token_provider.set_error_failed",
			"account_id", account.ID,
			"error", err,
		)
		return
	}
	p.evictAccessToken(bgCtx, account)
	slog.Warn("openai_token_provider.account_disabled_missing_refresh_token",
		"account_id", account.ID,
		"reason", reason,
	)
}

func (p *OpenAITokenProvider) blockAccountScheduling(account *domain.Account, reason string) {
	if p != nil && p.runtimeBlocker != nil {
		p.runtimeBlocker.BlockAccountScheduling(account, time.Time{}, reason)
	}
}

func (p *OpenAITokenProvider) evictAccessToken(ctx context.Context, account *domain.Account) {
	if p != nil && p.tokenCache != nil {
		if err := p.tokenCache.DeleteAccessToken(ctx, domain.OpenAITokenCacheKey(account)); err != nil {
			slog.Log(ctx, openAITokenCacheErrorLevel(err), "openai_token_provider.cache_delete_failed", "account_id", account.ID, "error", err)
		}
	}
}

func (p *OpenAITokenProvider) waitForTokenAfterLockRace(ctx context.Context, cacheKey string) (string, error) {
	wait := openAILockInitialWait
	totalWaitMs := int64(0)
	for i := 0; i < openAILockMaxAttempts; i++ {
		actualWait := jitterLockWait(wait)
		timer := time.NewTimer(actualWait)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return "", ctx.Err()
		case <-timer.C:
		}

		waitMs := actualWait.Milliseconds()
		if waitMs < 0 {
			waitMs = 0
		}
		totalWaitMs += waitMs
		p.metrics.lockWaitSamples.Add(1)
		p.metrics.lockWaitTotalMs.Add(waitMs)
		p.metrics.touchNow()

		token, err := p.tokenCache.GetAccessToken(ctx, cacheKey)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		if err == nil && strings.TrimSpace(token) != "" {
			p.metrics.lockWaitHit.Add(1)
			if totalWaitMs >= openAILockWarnThresholdMs {
				slog.Warn("openai_token_lock_wait_high", "wait_ms", totalWaitMs, "attempts", i+1)
			}
			return token, nil
		}

		if wait < openAILockMaxWait {
			wait *= 2
			if wait > openAILockMaxWait {
				wait = openAILockMaxWait
			}
		}
	}

	p.metrics.lockWaitMiss.Add(1)
	if totalWaitMs >= openAILockWarnThresholdMs {
		slog.Warn("openai_token_lock_wait_high", "wait_ms", totalWaitMs, "attempts", openAILockMaxAttempts)
	}
	return "", nil
}

func jitterLockWait(base time.Duration) time.Duration {
	if base <= 0 {
		return 0
	}
	minFactor := 1 - openAILockJitterRatio
	maxFactor := 1 + openAILockJitterRatio
	factor := minFactor + rand.Float64()*(maxFactor-minFactor)
	return time.Duration(float64(base) * factor)
}

type OpenAIRefreshCoordinator interface {
	RefreshIfNeeded(ctx context.Context, account *domain.Account, executor ports.OAuthRefreshExecutor, refreshWindow time.Duration) (*domain.OAuthRefreshResult, error)
	RefreshNow(ctx context.Context, account *domain.Account, executor ports.OAuthRefreshExecutor) (*domain.OAuthRefreshResult, error)
}

// CodexPersonalAccessTokenCredentials validates and builds the existing metadata
// update without publishing it; the gateway retains persistence ownership.
func (p *OpenAITokenProvider) CodexPersonalAccessTokenCredentials(ctx context.Context, account *domain.Account, token, proxyURL string) (map[string]any, error) {
	if p == nil || p.openAIOAuthService == nil {
		return nil, nil
	}
	tokenInfo, err := p.openAIOAuthService.ValidateCodexPersonalAccessToken(ctx, token, proxyURL)
	if err != nil {
		return nil, err
	}
	credentials := maputil.ShallowCopyMap(account.Credentials)
	for key, value := range p.openAIOAuthService.BuildAccountCredentials(tokenInfo) {
		credentials[key] = value
	}
	return NormalizeOpenAIPersonalAccessTokenCredentials(account, tokenInfo, credentials), nil
}

func openAITokenCacheErrorLevel(err error) slog.Level {
	if errors.Is(err, context.Canceled) {
		return slog.LevelDebug
	}
	return slog.LevelWarn
}
