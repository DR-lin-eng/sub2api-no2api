//go:build unit

package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"

	tokenrefresh "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/refresh"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/maputil"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type grokCredentialPersistingRepo struct {
	*testutil.TokenRefreshAccountRepo
}

func (r *grokCredentialPersistingRepo) SetError(ctx context.Context, id int64, message string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := r.TokenRefreshAccountRepo.SetError(ctx, id, message); err != nil {
		return err
	}
	if account := r.AccountsByID[id]; account != nil {
		account.Status = domain.StatusError
		account.Schedulable = false
		account.ErrorMessage = message
	}
	return nil
}

type grokCredentialProxyRepoStub struct {
	ports.ProxyRepository
	proxy *domain.Proxy
	err   error
}

func (r *grokCredentialProxyRepoStub) GetByID(context.Context, int64) (*domain.Proxy, error) {
	return r.proxy, r.err
}

type grokCredentialBlockingRepo struct {
	*testutil.TokenRefreshAccountRepo
	setErrorStarted chan struct{}
	setTempStarted  chan struct{}
	onceError       sync.Once
	onceTemp        sync.Once
}

type grokCredentialCommitThenCancelRepo struct {
	*testutil.TokenRefreshAccountRepo
	returnErr error
}

type grokCredentialUncommittedDeadlineRepo struct {
	*testutil.TokenRefreshAccountRepo
}

func (r *grokCredentialUncommittedDeadlineRepo) SetGrokCredentialErrorIfMatch(
	context.Context,
	int64,
	domain.GrokCredentialMutationSnapshot,
	string,
) (bool, error) {
	return false, context.DeadlineExceeded
}

func (r *grokCredentialUncommittedDeadlineRepo) SetGrokCredentialTempUnschedulableIfMatch(
	context.Context,
	int64,
	domain.GrokCredentialMutationSnapshot,
	time.Time,
	string,
) (bool, error) {
	return false, context.DeadlineExceeded
}

func (r *grokCredentialCommitThenCancelRepo) SetGrokCredentialErrorIfMatch(
	ctx context.Context,
	id int64,
	_ domain.GrokCredentialMutationSnapshot,
	reason string,
) (bool, error) {
	account := r.AccountsByID[id]
	account.Status = domain.StatusError
	account.Schedulable = false
	account.ErrorMessage = reason
	if r.returnErr != nil {
		return false, r.returnErr
	}
	<-ctx.Done()
	return false, ctx.Err()
}

func (r *grokCredentialCommitThenCancelRepo) SetGrokCredentialTempUnschedulableIfMatch(
	ctx context.Context,
	id int64,
	_ domain.GrokCredentialMutationSnapshot,
	until time.Time,
	reason string,
) (bool, error) {
	account := r.AccountsByID[id]
	account.TempUnschedulableUntil = &until
	account.TempUnschedulableReason = reason
	if r.returnErr != nil {
		return false, r.returnErr
	}
	<-ctx.Done()
	return false, ctx.Err()
}

func (r *grokCredentialBlockingRepo) SetError(ctx context.Context, _ int64, _ string) error {
	r.onceError.Do(func() { close(r.setErrorStarted) })
	<-ctx.Done()
	return ctx.Err()
}

func (r *grokCredentialBlockingRepo) SetTempUnschedulable(ctx context.Context, _ int64, _ time.Time, _ string) error {
	r.onceTemp.Do(func() { close(r.setTempStarted) })
	<-ctx.Done()
	return ctx.Err()
}

func (r *grokCredentialBlockingRepo) SetGrokCredentialErrorIfMatch(
	ctx context.Context,
	_ int64,
	_ domain.GrokCredentialMutationSnapshot,
	_ string,
) (bool, error) {
	r.onceError.Do(func() { close(r.setErrorStarted) })
	<-ctx.Done()
	return false, ctx.Err()
}

func (r *grokCredentialBlockingRepo) SetGrokCredentialTempUnschedulableIfMatch(
	ctx context.Context,
	_ int64,
	_ domain.GrokCredentialMutationSnapshot,
	_ time.Time,
	_ string,
) (bool, error) {
	r.onceTemp.Do(func() { close(r.setTempStarted) })
	<-ctx.Done()
	return false, ctx.Err()
}

type grokCredentialBlockingCache struct {
	ports.GeminiTokenCache
	deleteStarted chan struct{}
	releaseDelete chan struct{}
	once          sync.Once
	mu            sync.Mutex
	deleted       bool
}

type grokCredentialSequencedRepo struct {
	*testutil.TokenRefreshAccountRepo
	mu      sync.Mutex
	latest  *domain.Account
	getCall int
}

type grokCredentialRereadFailureRepo struct {
	*testutil.TokenRefreshAccountRepo
	account *domain.Account
	err     error
}

type grokCredentialCountingRefresher struct {
	refreshCalls int
}

func (r *grokCredentialCountingRefresher) CacheKey(account *domain.Account) string {
	return grokupstream.GrokTokenCacheKey(account)
}

func (r *grokCredentialCountingRefresher) CanRefresh(*domain.Account) bool { return true }

func (r *grokCredentialCountingRefresher) NeedsRefresh(*domain.Account, time.Duration) bool {
	return true
}

func (r *grokCredentialCountingRefresher) Refresh(context.Context, *domain.Account) (map[string]any, error) {
	r.refreshCalls++
	return map[string]any{"access_token": "must-not-be-used"}, nil
}

func (r *grokCredentialRereadFailureRepo) GetByID(context.Context, int64) (*domain.Account, error) {
	return r.account, r.err
}

func (r *grokCredentialSequencedRepo) GetByID(ctx context.Context, id int64) (*domain.Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.getCall++
	if r.getCall > 1 && r.latest != nil {
		return r.latest, nil
	}
	return r.TokenRefreshAccountRepo.GetByID(ctx, id)
}

func (c *grokCredentialBlockingCache) DeleteAccessToken(ctx context.Context, _ string) error {
	c.once.Do(func() { close(c.deleteStarted) })
	select {
	case <-c.releaseDelete:
		c.mu.Lock()
		c.deleted = true
		c.mu.Unlock()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *grokCredentialBlockingCache) wasDeleted() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.deleted
}

func TestGetRequestCredentialMapsPermanentGrokOAuthFailureAndRedactsSecrets(t *testing.T) {

	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(701)
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{
		err: infraerrors.New(http.StatusBadGateway, "GROK_OAUTH_TOKEN_REFRESH_FAILED", "invalid_grant access_token=leaked-access refresh_token=leaked-refresh"),
	})
	svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	token, kind, err := svc.InternalGetRequestCredential(context.Background(), c, account)
	require.Error(t, err)
	require.Empty(t, token)
	require.Empty(t, kind)

	var failoverErr *domain.UpstreamFailoverError
	require.ErrorAs(t, err, &failoverErr)
	require.Equal(t, domain.GatewayFailureStageAccountAuth, failoverErr.Stage)
	require.Equal(t, domain.GatewayFailureScopeAccount, failoverErr.Scope)
	require.Equal(t, domain.GrokCredentialReasonRevoked, failoverErr.Reason)
	require.True(t, failoverErr.ShouldRetryNextAccount())
	require.Equal(t, 0, failoverErr.StatusCode)
	require.Equal(t, http.StatusServiceUnavailable, failoverErr.ClientStatusCode)
	require.NotContains(t, err.Error(), "leaked-access")
	require.NotContains(t, err.Error(), "leaked-refresh")

	require.Equal(t, 1, repo.SetErrorCalls)
	require.Zero(t, repo.SetTempUnschedCalls)
	require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	require.Equal(t, []string{grokupstream.GrokTokenCacheKey(account)}, cache.DeletedKeys)
	require.NotContains(t, repo.LastErrorMessage, "leaked-access")
	require.NotContains(t, repo.LastErrorMessage, "leaked-refresh")

	rawEvents, ok := c.Get(domain.OpsUpstreamErrorsKey)
	require.True(t, ok)
	events, ok := rawEvents.([]*domain.OpsUpstreamErrorEvent)
	require.True(t, ok)
	require.Len(t, events, 1)
	require.Equal(t, string(domain.GatewayFailureStageAccountAuth), events[0].Stage)
	require.Equal(t, string(domain.GatewayFailureScopeAccount), events[0].Scope)
	require.Equal(t, string(domain.GrokCredentialReasonRevoked), events[0].Reason)
	require.Zero(t, events[0].UpstreamStatusCode)
	require.NotContains(t, events[0].Message, "leaked-access")
	require.NotContains(t, events[0].Message, "leaked-refresh")
}

func TestGetRequestCredentialPermanentMappingsPersistAndInvalidate(t *testing.T) {

	tests := []struct {
		name        string
		prepare     func(*domain.Account)
		refreshErr  error
		wantReason  domain.GatewayFailureReason
		cachedToken string
	}{
		{
			name: "missing refresh credential",
			prepare: func(account *domain.Account) {
				delete(account.Credentials, "refresh_token")
			},
			wantReason: domain.GrokCredentialReasonMissing,
		},
		{
			name: "missing access credential",
			prepare: func(account *domain.Account) {
				delete(account.Credentials, "access_token")
				account.Credentials["expires_at"] = time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
			},
			wantReason:  domain.GrokCredentialReasonMissing,
			cachedToken: "stale-cached-access",
		},
		{
			name:       "explicit entitlement action required",
			prepare:    func(*domain.Account) {},
			refreshErr: infraerrors.New(http.StatusForbidden, "GROK_OAUTH_ENTITLEMENT_DENIED", "access_denied"),
			wantReason: domain.GrokCredentialReasonEntitlement,
		},
	}

	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := testutil.ExpiredGrokOAuthAccountForCredentialTest(int64(720 + index))
			account.Status = domain.StatusActive
			account.Schedulable = true
			tt.prepare(account)
			baseRepo := &testutil.TokenRefreshAccountRepo{}
			baseRepo.AccountsByID = map[int64]*domain.Account{account.ID: account}
			repo := &grokCredentialPersistingRepo{TokenRefreshAccountRepo: baseRepo}
			cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true, Token: tt.cachedToken}
			provider := grokupstream.NewGrokTokenProvider(repo, cache)
			provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{err: tt.refreshErr})
			svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())

			_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)
			var failoverErr *domain.UpstreamFailoverError
			require.ErrorAs(t, err, &failoverErr)
			require.Equal(t, tt.wantReason, failoverErr.Reason)
			require.Equal(t, domain.GatewayFailureScopeAccount, failoverErr.Scope)
			require.Equal(t, 1, baseRepo.SetErrorCalls)
			require.Equal(t, domain.StatusError, account.Status)
			require.False(t, account.Schedulable)
			require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))
			require.Equal(t, []string{grokupstream.GrokTokenCacheKey(account)}, cache.DeletedKeys)
		})
	}
}

func TestGetRequestCredentialMissingAccessNeverRefreshesAndPermanentlyFailsOver(t *testing.T) {

	tests := []struct {
		name      string
		expiresAt *time.Time
	}{
		{name: "expiry missing"},
		{name: "expired", expiresAt: func() *time.Time { value := time.Now().Add(-time.Minute); return &value }()},
		{name: "near expiry", expiresAt: func() *time.Time { value := time.Now().Add(30 * time.Minute); return &value }()},
	}

	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := testutil.ExpiredGrokOAuthAccountForCredentialTest(int64(760 + index))
			account.Schedulable = true
			delete(account.Credentials, "access_token")
			if tt.expiresAt == nil {
				delete(account.Credentials, "expires_at")
			} else {
				account.Credentials["expires_at"] = tt.expiresAt.UTC().Format(time.RFC3339)
			}
			baseRepo := &testutil.TokenRefreshAccountRepo{}
			baseRepo.AccountsByID = map[int64]*domain.Account{account.ID: account}
			repo := &grokCredentialPersistingRepo{TokenRefreshAccountRepo: baseRepo}
			cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true, Token: "stale-cache-must-not-win"}
			refresher := &grokCredentialCountingRefresher{}
			provider := grokupstream.NewGrokTokenProvider(repo, cache)
			provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), refresher)
			svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())

			token, kind, err := svc.InternalGetRequestCredential(context.Background(), c, account)
			var failoverErr *domain.UpstreamFailoverError
			require.ErrorAs(t, err, &failoverErr)
			require.Empty(t, token)
			require.Empty(t, kind)
			require.Equal(t, domain.GrokCredentialReasonMissing, failoverErr.Reason)
			require.Equal(t, domain.NextAccountRetry, failoverErr.NextAccountAction)
			require.Zero(t, refresher.refreshCalls, "structurally missing access credentials must not reach the token endpoint")
			require.Equal(t, 1, baseRepo.SetErrorCalls)
			require.Equal(t, domain.StatusError, account.Status)
			require.False(t, account.Schedulable)
			require.Equal(t, []string{grokupstream.GrokTokenCacheKey(account)}, cache.DeletedKeys)
			require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))
		})
	}
}

func TestGetRequestCredentialWarmCachedAccessWithMissingRefreshPermanentlyFailsOver(t *testing.T) {
	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(764)
	account.Credentials["access_token"] = "valid-access"
	account.Credentials["expires_at"] = time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	delete(account.Credentials, "refresh_token")
	baseRepo := &testutil.TokenRefreshAccountRepo{}
	baseRepo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	repo := &grokCredentialPersistingRepo{TokenRefreshAccountRepo: baseRepo}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true, Token: "valid-access"}
	refresher := &grokCredentialCountingRefresher{}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), refresher)
	svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)

	var failoverErr *domain.UpstreamFailoverError
	require.ErrorAs(t, err, &failoverErr)
	require.Equal(t, domain.GrokCredentialReasonMissing, failoverErr.Reason)
	require.Equal(t, domain.NextAccountRetry, failoverErr.NextAccountAction)
	require.Zero(t, refresher.refreshCalls)
	require.Equal(t, 1, baseRepo.SetErrorCalls)
	require.Equal(t, []string{grokupstream.GrokTokenCacheKey(account)}, cache.DeletedKeys)
	require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}

func TestGetRequestCredentialMapsTransientAndProviderFailuresSeparately(t *testing.T) {

	t.Run("account transient temporarily unschedules", func(t *testing.T) {
		account := testutil.ExpiredGrokOAuthAccountForCredentialTest(702)
		repo := &testutil.TokenRefreshAccountRepo{}
		repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
		cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
		provider := grokupstream.NewGrokTokenProvider(repo, cache)
		provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{err: errors.New("temporary refresh transport failure")})
		svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())

		_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)
		var failoverErr *domain.UpstreamFailoverError
		require.ErrorAs(t, err, &failoverErr)
		require.Equal(t, domain.GatewayFailureScopeAccount, failoverErr.Scope)
		require.Equal(t, domain.GrokCredentialReasonRefreshTransient, failoverErr.Reason)
		require.True(t, failoverErr.ShouldRetryNextAccount())
		require.Zero(t, repo.SetErrorCalls)
		require.Equal(t, 1, repo.SetTempUnschedCalls)
		require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	})

	t.Run("shared provider configuration stops without mutation", func(t *testing.T) {
		account := testutil.ExpiredGrokOAuthAccountForCredentialTest(703)
		repo := &testutil.TokenRefreshAccountRepo{}
		repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
		provider := grokupstream.NewGrokTokenProvider(repo, nil)
		svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())

		_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)
		var failoverErr *domain.UpstreamFailoverError
		require.ErrorAs(t, err, &failoverErr)
		require.Equal(t, domain.GatewayFailureScopeProvider, failoverErr.Scope)
		require.Equal(t, domain.NextAccountStop, failoverErr.NextAccountAction)
		require.Zero(t, repo.SetErrorCalls)
		require.Zero(t, repo.SetTempUnschedCalls)
		require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	})

	t.Run("account reread failures preserve shared versus missing-row scope", func(t *testing.T) {
		for _, tt := range []struct {
			name    string
			account *domain.Account
			err     error
		}{
			{name: "repository error", err: errors.New("database temporarily unavailable")},
			{name: "missing row"},
		} {
			t.Run(tt.name, func(t *testing.T) {
				account := testutil.ExpiredGrokOAuthAccountForCredentialTest(712)
				baseRepo := &testutil.TokenRefreshAccountRepo{}
				baseRepo.AccountsByID = map[int64]*domain.Account{account.ID: account}
				repo := &grokCredentialRereadFailureRepo{TokenRefreshAccountRepo: baseRepo, account: tt.account, err: tt.err}
				cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
				provider := grokupstream.NewGrokTokenProvider(repo, cache)
				provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), grokupstream.NewGrokTokenRefresher(nil))
				svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())

				_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)
				var failoverErr *domain.UpstreamFailoverError
				require.ErrorAs(t, err, &failoverErr)
				if tt.err != nil {
					require.Equal(t, domain.GatewayFailureScopeProvider, failoverErr.Scope)
					require.Equal(t, domain.GrokCredentialReasonProviderDown, failoverErr.Reason)
					require.Equal(t, domain.NextAccountStop, failoverErr.NextAccountAction)
				} else {
					require.Equal(t, domain.GatewayFailureScopeAccount, failoverErr.Scope)
					require.Equal(t, domain.GrokCredentialReasonAccountChanged, failoverErr.Reason)
					require.Equal(t, domain.NextAccountRetry, failoverErr.NextAccountAction)
				}
				require.Zero(t, baseRepo.SetErrorCalls)
				require.Zero(t, baseRepo.SetTempUnschedCalls)
				require.Empty(t, cache.DeletedKeys)
				require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
			})
		}
	})

	t.Run("fresh account eligibility changes retry without mutating stale state", func(t *testing.T) {
		for _, tt := range []struct {
			name   string
			mutate func(*domain.Account)
		}{
			{
				name: "account disabled",
				mutate: func(account *domain.Account) {
					account.Status = domain.StatusDisabled
				},
			},
			{
				name: "account converted",
				mutate: func(account *domain.Account) {
					account.Type = domain.AccountTypeUpstream
				},
			},
			{
				name: "account manually unschedulable",
				mutate: func(account *domain.Account) {
					account.Schedulable = false
				},
			},
			{
				name: "account temporarily unschedulable",
				mutate: func(account *domain.Account) {
					until := time.Now().Add(time.Minute)
					account.TempUnschedulableUntil = &until
				},
			},
		} {
			t.Run(tt.name, func(t *testing.T) {
				staleAccount := testutil.ExpiredGrokOAuthAccountForCredentialTest(713)
				freshAccount := *staleAccount
				freshAccount.Credentials = maputil.ShallowCopyMap(staleAccount.Credentials)
				tt.mutate(&freshAccount)
				repo := &testutil.TokenRefreshAccountRepo{}
				repo.AccountsByID = map[int64]*domain.Account{staleAccount.ID: &freshAccount}
				cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
				provider := grokupstream.NewGrokTokenProvider(repo, cache)
				provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), grokupstream.NewGrokTokenRefresher(nil))
				svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())

				_, _, err := svc.InternalGetRequestCredential(context.Background(), c, staleAccount)
				var failoverErr *domain.UpstreamFailoverError
				require.ErrorAs(t, err, &failoverErr)
				require.Equal(t, domain.GatewayFailureScopeAccount, failoverErr.Scope)
				require.Equal(t, domain.GrokCredentialReasonAccountChanged, failoverErr.Reason)
				require.Equal(t, domain.NextAccountRetry, failoverErr.NextAccountAction)
				require.Zero(t, repo.SetErrorCalls)
				require.Zero(t, repo.SetTempUnschedCalls)
				require.Empty(t, cache.DeletedKeys)
				require.False(t, svc.IsOpenAIAccountRuntimeBlocked(staleAccount))
			})
		}
	})

	t.Run("fresh missing refresh credential permanently blocks the account", func(t *testing.T) {
		staleAccount := testutil.ExpiredGrokOAuthAccountForCredentialTest(714)
		staleAccount.Schedulable = true
		freshAccount := *staleAccount
		freshAccount.Credentials = maputil.ShallowCopyMap(staleAccount.Credentials)
		delete(freshAccount.Credentials, "refresh_token")
		baseRepo := &testutil.TokenRefreshAccountRepo{}
		baseRepo.AccountsByID = map[int64]*domain.Account{staleAccount.ID: &freshAccount}
		repo := &grokCredentialPersistingRepo{TokenRefreshAccountRepo: baseRepo}
		cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
		provider := grokupstream.NewGrokTokenProvider(repo, cache)
		provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), grokupstream.NewGrokTokenRefresher(nil))
		svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())

		_, _, err := svc.InternalGetRequestCredential(context.Background(), c, staleAccount)
		var failoverErr *domain.UpstreamFailoverError
		require.ErrorAs(t, err, &failoverErr)
		require.Equal(t, domain.GatewayFailureScopeAccount, failoverErr.Scope)
		require.Equal(t, domain.GrokCredentialReasonMissing, failoverErr.Reason)
		require.Equal(t, domain.NextAccountRetry, failoverErr.NextAccountAction)
		require.Equal(t, 1, baseRepo.SetErrorCalls)
		require.Zero(t, baseRepo.SetTempUnschedCalls)
		require.Equal(t, domain.StatusError, freshAccount.Status)
		require.False(t, freshAccount.Schedulable)
		require.Equal(t, []string{grokupstream.GrokTokenCacheKey(staleAccount)}, cache.DeletedKeys)
		require.True(t, svc.IsOpenAIAccountRuntimeBlocked(staleAccount))
	})

	t.Run("refresh added after locked structural failure wins conditional mutation", func(t *testing.T) {
		staleAccount := testutil.ExpiredGrokOAuthAccountForCredentialTest(717)
		freshAccount := *staleAccount
		freshAccount.Credentials = maputil.ShallowCopyMap(staleAccount.Credentials)
		delete(freshAccount.Credentials, "refresh_token")
		repo := &testutil.TokenRefreshAccountRepo{}
		repo.AccountsByID = map[int64]*domain.Account{staleAccount.ID: &freshAccount}
		repo.BeforeConditionalState = func() {
			repaired := freshAccount
			repaired.Credentials = maputil.ShallowCopyMap(freshAccount.Credentials)
			repaired.Credentials["refresh_token"] = "repaired-refresh-token"
			repaired.Credentials["expires_at"] = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
			repo.AccountsByID[staleAccount.ID] = &repaired
		}
		cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
		provider := grokupstream.NewGrokTokenProvider(repo, cache)
		provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), grokupstream.NewGrokTokenRefresher(nil))
		svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())

		token, kind, err := svc.InternalGetRequestCredential(context.Background(), c, staleAccount)

		require.NoError(t, err)
		require.Equal(t, "expired-access-token", token)
		require.Equal(t, "oauth", kind)
		require.Zero(t, repo.SetErrorCalls)
		require.Zero(t, repo.SetTempUnschedCalls)
		require.Empty(t, cache.DeletedKeys)
		require.False(t, svc.IsOpenAIAccountRuntimeBlocked(staleAccount))
	})

	t.Run("expiry-only repair wins full credential fingerprint CAS", func(t *testing.T) {
		account := testutil.ExpiredGrokOAuthAccountForCredentialTest(718)
		repo := &testutil.TokenRefreshAccountRepo{}
		repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
		repo.BeforeConditionalState = func() {
			repaired := *account
			repaired.Credentials = maputil.ShallowCopyMap(account.Credentials)
			repaired.Credentials["expires_at"] = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
			repo.AccountsByID[account.ID] = &repaired
		}
		cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
		provider := grokupstream.NewGrokTokenProvider(repo, cache)
		provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{
			err: infraerrors.New(http.StatusBadGateway, "GROK_OAUTH_TOKEN_REFRESH_FAILED", "invalid_grant"),
		})
		svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())

		token, kind, err := svc.InternalGetRequestCredential(context.Background(), c, account)

		require.NoError(t, err)
		require.Equal(t, "expired-access-token", token)
		require.Equal(t, "oauth", kind)
		require.Zero(t, repo.SetErrorCalls)
		require.Empty(t, cache.DeletedKeys)
		require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	})

	t.Run("generic token endpoint 403 stops as shared provider failure", func(t *testing.T) {
		account := testutil.ExpiredGrokOAuthAccountForCredentialTest(708)
		repo := &testutil.TokenRefreshAccountRepo{}
		repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
		cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
		provider := grokupstream.NewGrokTokenProvider(repo, cache)
		provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{
			err: infraerrors.New(http.StatusBadGateway, "GROK_OAUTH_TOKEN_REFRESH_FAILED", "token refresh failed: status 403, body: forbidden"),
		})
		svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())

		_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)
		var failoverErr *domain.UpstreamFailoverError
		require.ErrorAs(t, err, &failoverErr)
		require.Equal(t, domain.GatewayFailureScopeProvider, failoverErr.Scope)
		require.Equal(t, domain.GrokCredentialReasonProviderDown, failoverErr.Reason)
		require.Equal(t, domain.NextAccountStop, failoverErr.NextAccountAction)
		require.Zero(t, repo.SetErrorCalls)
		require.Zero(t, repo.SetTempUnschedCalls)
		require.Empty(t, cache.DeletedKeys)
		require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	})

	t.Run("account proxy generic 403 remains bounded account transient", func(t *testing.T) {
		account := testutil.ExpiredGrokOAuthAccountForCredentialTest(711)
		proxyID := int64(43)
		account.ProxyID = &proxyID
		account.Proxy = &domain.Proxy{}
		repo := &testutil.TokenRefreshAccountRepo{}
		repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
		cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
		provider := grokupstream.NewGrokTokenProvider(repo, cache)
		provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{
			err: infraerrors.New(http.StatusBadGateway, "GROK_OAUTH_TOKEN_REFRESH_FAILED", "token refresh failed: status 403, body: forbidden"),
		})
		svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())

		_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)
		var failoverErr *domain.UpstreamFailoverError
		require.ErrorAs(t, err, &failoverErr)
		require.Equal(t, domain.GatewayFailureScopeAccount, failoverErr.Scope)
		require.Equal(t, domain.GrokCredentialReasonRefreshTransient, failoverErr.Reason)
		require.Equal(t, domain.NextAccountRetry, failoverErr.NextAccountAction)
		require.Zero(t, repo.SetErrorCalls)
		require.Equal(t, 1, repo.SetTempUnschedCalls)
		require.Empty(t, cache.DeletedKeys)
		require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	})

	t.Run("proxy repository read failure stops without account mutation", func(t *testing.T) {
		account := testutil.ExpiredGrokOAuthAccountForCredentialTest(709)
		proxyID := int64(41)
		account.ProxyID = &proxyID
		account.Proxy = &domain.Proxy{}
		repo := &testutil.TokenRefreshAccountRepo{}
		repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
		cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
		oauthSvc := grokupstream.NewGrokOAuthService(&grokCredentialProxyRepoStub{err: errors.New("database temporarily unavailable")}, &testutil.GrokOAuthClientStub{})
		defer oauthSvc.Stop()
		provider := grokupstream.NewGrokTokenProvider(repo, cache)
		provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), grokupstream.NewGrokTokenRefresher(oauthSvc))
		svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())

		_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)
		var failoverErr *domain.UpstreamFailoverError
		require.ErrorAs(t, err, &failoverErr)
		require.Equal(t, domain.GatewayFailureScopeProvider, failoverErr.Scope)
		require.Equal(t, domain.GrokCredentialReasonProviderDown, failoverErr.Reason)
		require.Equal(t, domain.NextAccountStop, failoverErr.NextAccountAction)
		require.Zero(t, repo.SetErrorCalls)
		require.Zero(t, repo.SetTempUnschedCalls)
		require.Empty(t, cache.DeletedKeys)
		require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	})

	t.Run("structurally missing configured proxy permanently blocks only that account", func(t *testing.T) {
		account := testutil.ExpiredGrokOAuthAccountForCredentialTest(710)
		account.Status = domain.StatusActive
		account.Schedulable = true
		proxyID := int64(42)
		account.ProxyID = &proxyID
		baseRepo := &testutil.TokenRefreshAccountRepo{}
		baseRepo.AccountsByID = map[int64]*domain.Account{account.ID: account}
		repo := &grokCredentialPersistingRepo{TokenRefreshAccountRepo: baseRepo}
		cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
		oauthSvc := grokupstream.NewGrokOAuthService(&grokCredentialProxyRepoStub{err: domain.ErrProxyNotFound}, &testutil.GrokOAuthClientStub{})
		defer oauthSvc.Stop()
		provider := grokupstream.NewGrokTokenProvider(repo, cache)
		provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), grokupstream.NewGrokTokenRefresher(oauthSvc))
		svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())

		_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)
		var failoverErr *domain.UpstreamFailoverError
		require.ErrorAs(t, err, &failoverErr)
		require.Equal(t, domain.GatewayFailureScopeAccount, failoverErr.Scope)
		require.Equal(t, domain.GrokCredentialReasonProxyInvalid, failoverErr.Reason)
		require.Equal(t, domain.NextAccountRetry, failoverErr.NextAccountAction)
		require.Equal(t, 1, baseRepo.SetErrorCalls)
		require.Equal(t, domain.StatusError, account.Status)
		require.False(t, account.Schedulable)
		require.Equal(t, []string{grokupstream.GrokTokenCacheKey(account)}, cache.DeletedKeys)
		require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	})
}

func TestGetRequestCredentialRuntimeBlockWinsBeforeWarmTokenCache(t *testing.T) {
	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(716)
	account.Credentials["access_token"] = "valid-access"
	account.Credentials["expires_at"] = time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	cache := &testutil.GrokTokenCacheForProviderTest{Token: "valid-access"}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
	svc.BlockAccountScheduling(account, time.Now().Add(time.Minute), "independent")
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)

	var failoverErr *domain.UpstreamFailoverError
	require.ErrorAs(t, err, &failoverErr)
	require.Equal(t, domain.GrokCredentialReasonAccountChanged, failoverErr.Reason)
	require.Equal(t, domain.NextAccountRetry, failoverErr.NextAccountAction)
	require.Zero(t, cache.GetCalls)
	require.Zero(t, repo.SetErrorCalls)
	require.Zero(t, repo.SetTempUnschedCalls)
}

func TestGetRequestCredentialWarmCachedAccessWithMissingConfiguredProxyPermanentlyFailsOver(t *testing.T) {
	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(715)
	account.Credentials["access_token"] = "valid-access"
	account.Credentials["expires_at"] = time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	proxyID := int64(44)
	account.ProxyID = &proxyID
	account.Proxy = nil
	baseRepo := &testutil.TokenRefreshAccountRepo{}
	baseRepo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	repo := &grokCredentialPersistingRepo{TokenRefreshAccountRepo: baseRepo}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true, Token: "valid-access"}
	refresher := &grokCredentialCountingRefresher{}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), refresher)
	svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)

	var failoverErr *domain.UpstreamFailoverError
	require.ErrorAs(t, err, &failoverErr)
	require.Equal(t, domain.GrokCredentialReasonProxyInvalid, failoverErr.Reason)
	require.Equal(t, domain.NextAccountRetry, failoverErr.NextAccountAction)
	require.Zero(t, refresher.refreshCalls)
	require.Equal(t, 1, baseRepo.SetErrorCalls)
	require.Equal(t, []string{grokupstream.GrokTokenCacheKey(account)}, cache.DeletedKeys)
	require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}

func TestGetRequestCredentialCancellationAndBudgetDoNotMutateAccount(t *testing.T) {

	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(704)
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	provider := grokupstream.NewGrokTokenProvider(repo, nil)
	svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}

	t.Run("parent cancellation is returned directly", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		c, _ := gin.CreateTestContext(httptest.NewRecorder())

		_, _, err := svc.InternalGetRequestCredential(ctx, c, account)
		require.ErrorIs(t, err, context.Canceled)
		var failoverErr *domain.UpstreamFailoverError
		require.False(t, errors.As(err, &failoverErr))
	})

	t.Run("request credential budget stops safely", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set(domain.GrokCredentialFailoverDeadlineKey, time.Now().Add(-time.Second))

		_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)
		var failoverErr *domain.UpstreamFailoverError
		require.ErrorAs(t, err, &failoverErr)
		require.Equal(t, domain.GatewayFailureScopeRequest, failoverErr.Scope)
		require.Equal(t, domain.GrokCredentialReasonFailoverTimeout, failoverErr.Reason)
		require.False(t, failoverErr.ShouldRetryNextAccount())
	})

	require.Zero(t, repo.SetErrorCalls)
	require.Zero(t, repo.SetTempUnschedCalls)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}

func TestGetRequestCredentialStateMutationFailureStopsAndKeepsRuntimeBlock(t *testing.T) {

	tests := []struct {
		name            string
		refreshErr      error
		configure       func(*testutil.TokenRefreshAccountRepo, *testutil.GrokTokenCacheForProviderTest)
		wantSetError    int
		wantSetTemp     int
		wantCacheDelete int
	}{
		{
			name:       "permanent state persistence",
			refreshErr: infraerrors.New(http.StatusBadGateway, "GROK_OAUTH_TOKEN_REFRESH_FAILED", "invalid_grant"),
			configure: func(repo *testutil.TokenRefreshAccountRepo, _ *testutil.GrokTokenCacheForProviderTest) {
				repo.SetErrorErr = errors.New("database write failed")
			},
			wantSetError: 1,
		},
		{
			name:       "transient state persistence",
			refreshErr: errors.New("temporary refresh transport failure"),
			configure: func(repo *testutil.TokenRefreshAccountRepo, _ *testutil.GrokTokenCacheForProviderTest) {
				repo.SetTempUnschedErr = errors.New("database write failed")
			},
			wantSetTemp: 1,
		},
		{
			name:       "permanent token cache invalidation",
			refreshErr: infraerrors.New(http.StatusBadGateway, "GROK_OAUTH_TOKEN_REFRESH_FAILED", "invalid_grant"),
			configure: func(_ *testutil.TokenRefreshAccountRepo, cache *testutil.GrokTokenCacheForProviderTest) {
				cache.DeleteErr = errors.New("cache delete failed")
			},
			wantSetError:    1,
			wantCacheDelete: 1,
		},
	}

	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := testutil.ExpiredGrokOAuthAccountForCredentialTest(int64(740 + index))
			repo := &testutil.TokenRefreshAccountRepo{}
			repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
			cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
			tt.configure(repo, cache)
			provider := grokupstream.NewGrokTokenProvider(repo, cache)
			provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{err: tt.refreshErr})
			svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())

			_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)
			var failoverErr *domain.UpstreamFailoverError
			require.ErrorAs(t, err, &failoverErr)
			require.Equal(t, domain.GatewayFailureScopeProvider, failoverErr.Scope)
			require.Equal(t, domain.GrokCredentialReasonStateUpdate, failoverErr.Reason)
			require.Equal(t, domain.NextAccountStop, failoverErr.NextAccountAction)
			require.Equal(t, tt.wantSetError, repo.SetErrorCalls)
			require.Equal(t, tt.wantSetTemp, repo.SetTempUnschedCalls)
			require.Len(t, cache.DeletedKeys, tt.wantCacheDelete)
			require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account), "failed mutation must retain the immediate local block")
		})
	}
}

func TestGrokCredentialMutationBoundariesHonorParentCancellation(t *testing.T) {
	t.Run("blocked SetError cancellation prevents cache and runtime mutation", func(t *testing.T) {
		account := testutil.ExpiredGrokOAuthAccountForCredentialTest(730)
		baseRepo := &testutil.TokenRefreshAccountRepo{}
		baseRepo.AccountsByID = map[int64]*domain.Account{account.ID: account}
		repo := &grokCredentialBlockingRepo{
			TokenRefreshAccountRepo: baseRepo,
			setErrorStarted:         make(chan struct{}),
			setTempStarted:          make(chan struct{}),
		}
		cache := &testutil.GrokTokenCacheForProviderTest{}
		svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](grokupstream.NewGrokTokenProvider(repo, cache))}
		ctx, cancel := context.WithCancel(context.Background())
		result := make(chan error, 1)
		go func() {
			_, err := svc.applyGrokCredentialAccountFailure(ctx, account, grokupstream.GrokCredentialFailureClass{
				Reason: domain.GrokCredentialReasonRevoked, Permanent: true,
			})
			result <- err
		}()
		<-repo.setErrorStarted
		require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account), "runtime block must precede persistent SetError")
		cancel()

		require.ErrorIs(t, <-result, context.Canceled)
		require.Zero(t, baseRepo.SetErrorCalls)
		require.Empty(t, cache.DeletedKeys)
		require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	})

	t.Run("blocked temporary unschedule cancellation prevents runtime mutation", func(t *testing.T) {
		account := testutil.ExpiredGrokOAuthAccountForCredentialTest(731)
		baseRepo := &testutil.TokenRefreshAccountRepo{}
		baseRepo.AccountsByID = map[int64]*domain.Account{account.ID: account}
		repo := &grokCredentialBlockingRepo{
			TokenRefreshAccountRepo: baseRepo,
			setErrorStarted:         make(chan struct{}),
			setTempStarted:          make(chan struct{}),
		}
		svc := &OpenAIGatewayService{accountRepo: repo}
		ctx, cancel := context.WithCancel(context.Background())
		result := make(chan error, 1)
		go func() {
			_, err := svc.applyGrokCredentialAccountFailure(ctx, account, grokupstream.GrokCredentialFailureClass{
				Reason: domain.GrokCredentialReasonRefreshTransient, Transient: true,
			})
			result <- err
		}()
		<-repo.setTempStarted
		require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account), "runtime block must precede temporary unscheduling")
		cancel()

		require.ErrorIs(t, <-result, context.Canceled)
		require.Zero(t, baseRepo.SetTempUnschedCalls)
		require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	})

	t.Run("post-commit cancellation finishes cache cleanup and retains quarantine", func(t *testing.T) {
		account := testutil.ExpiredGrokOAuthAccountForCredentialTest(732)
		repo := &testutil.TokenRefreshAccountRepo{}
		repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
		cache := &grokCredentialBlockingCache{deleteStarted: make(chan struct{}), releaseDelete: make(chan struct{})}
		svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](grokupstream.NewGrokTokenProvider(repo, cache))}
		ctx, cancel := context.WithCancel(context.Background())
		result := make(chan error, 1)
		go func() {
			_, err := svc.applyGrokCredentialAccountFailure(ctx, account, grokupstream.GrokCredentialFailureClass{
				Reason: domain.GrokCredentialReasonRevoked, Permanent: true,
			})
			result <- err
		}()
		<-cache.deleteStarted
		require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account), "runtime block must precede cache invalidation")
		cancel()
		close(cache.releaseDelete)

		require.ErrorIs(t, <-result, context.Canceled)
		require.Equal(t, 1, repo.SetErrorCalls)
		require.True(t, cache.wasDeleted())
		require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	})
}

func TestGrokCredentialMutationLockWaitHonorsCredentialBudget(t *testing.T) {
	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(735)
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](grokupstream.NewGrokTokenProvider(repo, &testutil.GrokTokenCacheForProviderTest{}))}
	mutationLock := svc.GrokCredentialMutationLock(account.ID)
	require.NoError(t, mutationLock.Lock(context.Background()))
	defer mutationLock.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	startedAt := time.Now()
	token, err := svc.applyGrokCredentialAccountFailure(ctx, account, grokupstream.GrokCredentialFailureClass{
		Reason: domain.GrokCredentialReasonRevoked, Permanent: true,
	})

	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Empty(t, token)
	require.Less(t, time.Since(startedAt), 500*time.Millisecond)
	require.Zero(t, repo.SetErrorCalls)
	require.Zero(t, repo.SetTempUnschedCalls)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}

func TestGetRequestCredentialBudgetBoundsBlockedConditionalMutation(t *testing.T) {

	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(736)
	baseRepo := &testutil.TokenRefreshAccountRepo{}
	baseRepo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	repo := &grokCredentialBlockingRepo{
		TokenRefreshAccountRepo: baseRepo,
		setErrorStarted:         make(chan struct{}),
		setTempStarted:          make(chan struct{}),
	}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{
		err: infraerrors.New(http.StatusBadGateway, "GROK_OAUTH_TOKEN_REFRESH_FAILED", "invalid_grant"),
	})
	svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set(domain.GrokCredentialFailoverDeadlineKey, time.Now().Add(40*time.Millisecond))

	startedAt := time.Now()
	token, kind, err := svc.InternalGetRequestCredential(context.Background(), c, account)

	var failoverErr *domain.UpstreamFailoverError
	require.ErrorAs(t, err, &failoverErr)
	require.Equal(t, domain.GatewayFailureScopeRequest, failoverErr.Scope)
	require.Equal(t, domain.GrokCredentialReasonFailoverTimeout, failoverErr.Reason)
	require.Equal(t, domain.NextAccountStop, failoverErr.NextAccountAction)
	require.Empty(t, token)
	require.Empty(t, kind)
	require.Less(t, time.Since(startedAt), 500*time.Millisecond)
	require.Zero(t, baseRepo.SetErrorCalls)
	require.Zero(t, baseRepo.SetTempUnschedCalls)
	require.Empty(t, cache.DeletedKeys)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}

func TestGetRequestCredentialLockHeldTimeoutDoesNotQuarantineAccount(t *testing.T) {

	tests := []struct {
		name       string
		buildRepo  func(*domain.Account) ports.AccountRepository
		wantScope  domain.GatewayFailureScope
		wantReason domain.GatewayFailureReason
		wantAction domain.NextAccountAction
	}{
		{
			name: "authoritative row unchanged",
			buildRepo: func(account *domain.Account) ports.AccountRepository {
				repo := &testutil.TokenRefreshAccountRepo{}
				repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
				return repo
			},
			wantScope:  domain.GatewayFailureScopeAccount,
			wantReason: domain.GrokCredentialReasonAccountChanged,
			wantAction: domain.NextAccountRetry,
		},
		{
			name: "selected account was deleted",
			buildRepo: func(account *domain.Account) ports.AccountRepository {
				base := &testutil.TokenRefreshAccountRepo{}
				base.AccountsByID = map[int64]*domain.Account{account.ID: account}
				return &grokCredentialRereadFailureRepo{TokenRefreshAccountRepo: base}
			},
			wantScope:  domain.GatewayFailureScopeAccount,
			wantReason: domain.GrokCredentialReasonAccountChanged,
			wantAction: domain.NextAccountRetry,
		},
		{
			name: "shared account store unavailable",
			buildRepo: func(account *domain.Account) ports.AccountRepository {
				base := &testutil.TokenRefreshAccountRepo{}
				base.AccountsByID = map[int64]*domain.Account{account.ID: account}
				return &grokCredentialRereadFailureRepo{TokenRefreshAccountRepo: base, err: errors.New("database unavailable")}
			},
			wantScope:  domain.GatewayFailureScopeProvider,
			wantReason: domain.GrokCredentialReasonProviderDown,
			wantAction: domain.NextAccountStop,
		},
	}

	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := testutil.ExpiredGrokOAuthAccountForCredentialTest(int64(7400 + index))
			repo := tt.buildRepo(account)
			cache := &testutil.GrokTokenCacheForProviderTest{LockResult: false}
			provider := grokupstream.NewGrokTokenProvider(repo, cache)
			provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{})
			svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())

			startedAt := time.Now()
			_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)

			var failoverErr *domain.UpstreamFailoverError
			require.ErrorAs(t, err, &failoverErr)
			require.Equal(t, tt.wantScope, failoverErr.Scope)
			require.Equal(t, tt.wantReason, failoverErr.Reason)
			require.Equal(t, tt.wantAction, failoverErr.NextAccountAction)
			require.Less(t, time.Since(startedAt), 3*time.Second)
			switch countingRepo := repo.(type) {
			case *testutil.TokenRefreshAccountRepo:
				require.Zero(t, countingRepo.SetErrorCalls)
				require.Zero(t, countingRepo.SetTempUnschedCalls)
			case *grokCredentialRereadFailureRepo:
				require.Zero(t, countingRepo.TokenRefreshAccountRepo.SetErrorCalls)
				require.Zero(t, countingRepo.TokenRefreshAccountRepo.SetTempUnschedCalls)
			}
			require.Empty(t, cache.DeletedKeys)
			require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
		})
	}
}

func TestGrokCredentialMutationCancellationAmbiguityConfirmsDurableCommit(t *testing.T) {
	tests := []struct {
		name      string
		class     grokupstream.GrokCredentialFailureClass
		committed func(*domain.Account) bool
	}{
		{
			name:  "permanent quarantine",
			class: grokupstream.GrokCredentialFailureClass{Reason: domain.GrokCredentialReasonRevoked, Permanent: true},
			committed: func(account *domain.Account) bool {
				return account.Status == domain.StatusError && !account.Schedulable && account.ErrorMessage == string(domain.GrokCredentialReasonRevoked)
			},
		},
		{
			name:  "temporary quarantine",
			class: grokupstream.GrokCredentialFailureClass{Reason: domain.GrokCredentialReasonRefreshTransient, Transient: true},
			committed: func(account *domain.Account) bool {
				return account.TempUnschedulableUntil != nil && account.TempUnschedulableReason == string(domain.GrokCredentialReasonRefreshTransient)
			},
		},
	}

	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := testutil.ExpiredGrokOAuthAccountForCredentialTest(int64(737 + index))
			baseRepo := &testutil.TokenRefreshAccountRepo{}
			baseRepo.AccountsByID = map[int64]*domain.Account{account.ID: account}
			repo := &grokCredentialCommitThenCancelRepo{TokenRefreshAccountRepo: baseRepo}
			cache := &testutil.GrokTokenCacheForProviderTest{}
			svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](grokupstream.NewGrokTokenProvider(repo, cache))}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
			defer cancel()

			token, err := svc.applyGrokCredentialAccountFailure(ctx, account, tt.class)

			require.ErrorIs(t, err, context.DeadlineExceeded)
			require.Empty(t, token)
			require.True(t, tt.committed(account), "the detached confirmation must recognize the durable mutation")
			require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account), "a confirmed durable quarantine must retain its runtime block")
			if tt.class.Permanent {
				require.Equal(t, []string{grokupstream.GrokTokenCacheKey(account)}, cache.DeletedKeys)
			} else {
				require.Empty(t, cache.DeletedKeys)
			}
		})
	}
}

func TestGrokCredentialInnerStateDeadlineAmbiguityConfirmsDurableCommit(t *testing.T) {
	tests := []struct {
		name  string
		class grokupstream.GrokCredentialFailureClass
	}{
		{name: "permanent quarantine", class: grokupstream.GrokCredentialFailureClass{Reason: domain.GrokCredentialReasonRevoked, Permanent: true}},
		{name: "temporary quarantine", class: grokupstream.GrokCredentialFailureClass{Reason: domain.GrokCredentialReasonRefreshTransient, Transient: true}},
	}

	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := testutil.ExpiredGrokOAuthAccountForCredentialTest(int64(7500 + index))
			baseRepo := &testutil.TokenRefreshAccountRepo{}
			baseRepo.AccountsByID = map[int64]*domain.Account{account.ID: account}
			repo := &grokCredentialCommitThenCancelRepo{
				TokenRefreshAccountRepo: baseRepo,
				returnErr:               context.DeadlineExceeded,
			}
			cache := &testutil.GrokTokenCacheForProviderTest{}
			svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](grokupstream.NewGrokTokenProvider(repo, cache))}

			token, err := svc.applyGrokCredentialAccountFailure(context.Background(), account, tt.class)

			require.NoError(t, err, "the detached readback must resolve the inner timeout's commit ambiguity")
			require.Empty(t, token)
			require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))
			if tt.class.Permanent {
				require.Equal(t, domain.StatusError, account.Status)
				require.False(t, account.Schedulable)
				require.Equal(t, []string{grokupstream.GrokTokenCacheKey(account)}, cache.DeletedKeys)
			} else {
				require.NotNil(t, account.TempUnschedulableUntil)
				require.Equal(t, string(domain.GrokCredentialReasonRefreshTransient), account.TempUnschedulableReason)
				require.Empty(t, cache.DeletedKeys)
			}
		})
	}
}

func TestGrokCredentialUnconfirmedInnerStateDeadlineStopsAndRetainsSafetyBlock(t *testing.T) {
	tests := []struct {
		name  string
		class grokupstream.GrokCredentialFailureClass
	}{
		{name: "permanent quarantine", class: grokupstream.GrokCredentialFailureClass{Reason: domain.GrokCredentialReasonRevoked, Permanent: true}},
		{name: "temporary quarantine", class: grokupstream.GrokCredentialFailureClass{Reason: domain.GrokCredentialReasonRefreshTransient, Transient: true}},
	}

	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := testutil.ExpiredGrokOAuthAccountForCredentialTest(int64(7600 + index))
			baseRepo := &testutil.TokenRefreshAccountRepo{}
			baseRepo.AccountsByID = map[int64]*domain.Account{account.ID: account}
			repo := &grokCredentialUncommittedDeadlineRepo{TokenRefreshAccountRepo: baseRepo}
			cache := &testutil.GrokTokenCacheForProviderTest{}
			svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](grokupstream.NewGrokTokenProvider(repo, cache))}

			token, err := svc.applyGrokCredentialAccountFailure(context.Background(), account, tt.class)

			require.ErrorIs(t, err, grokupstream.ErrGrokCredentialStateUpdateFailed)
			require.Empty(t, token)
			require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account), "an unknown commit outcome must retain the local safety block")
			require.Equal(t, domain.StatusActive, account.Status)
			require.True(t, account.Schedulable)
			require.Nil(t, account.TempUnschedulableUntil)
			require.Empty(t, cache.DeletedKeys)
		})
	}
}

func TestPermanentCredentialFailureDoesNotDisableConcurrentlyRefreshedAccount(t *testing.T) {
	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(707)
	latest := *account
	latest.Credentials = maputil.ShallowCopyMap(account.Credentials)
	latest.Credentials["access_token"] = "fresh-access-token"
	latest.Credentials["refresh_token"] = "rotated-refresh-token"
	latest.Credentials["expires_at"] = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	latest.Credentials["_token_version"] = time.Now().UnixMilli()
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: &latest}
	cache := &testutil.GrokTokenCacheForProviderTest{}
	svc := &OpenAIGatewayService{
		accountRepo:       repo,
		grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](grokupstream.NewGrokTokenProvider(repo, cache)),
	}

	_, mutationErr := svc.applyGrokCredentialAccountFailure(context.Background(), account, grokupstream.GrokCredentialFailureClass{
		Scope:     domain.GatewayFailureScopeAccount,
		Reason:    domain.GrokCredentialReasonRevoked,
		Action:    domain.NextAccountRetry,
		Permanent: true,
	})

	require.NoError(t, mutationErr)
	require.Zero(t, repo.SetErrorCalls)
	require.Empty(t, cache.DeletedKeys)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}

func TestCredentialFailureConditionalMutationLosesToConcurrentRefresh(t *testing.T) {
	for index, tt := range []struct {
		name       string
		refreshErr error
	}{
		{name: "permanent", refreshErr: infraerrors.New(http.StatusBadGateway, "GROK_OAUTH_TOKEN_REFRESH_FAILED", "invalid_grant")},
		{name: "transient", refreshErr: errors.New("temporary refresh transport failure")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			account := testutil.ExpiredGrokOAuthAccountForCredentialTest(int64(770 + index))
			repo := &testutil.TokenRefreshAccountRepo{}
			repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
			repo.BeforeConditionalState = func() {
				fresh := *account
				fresh.Credentials = maputil.ShallowCopyMap(account.Credentials)
				fresh.Credentials["access_token"] = "refresh-won-token"
				fresh.Credentials["refresh_token"] = "refresh-won-refresh"
				fresh.Credentials["expires_at"] = time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
				fresh.Credentials["_token_version"] = time.Now().UnixMilli()
				repo.AccountsByID[account.ID] = &fresh
			}
			cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
			provider := grokupstream.NewGrokTokenProvider(repo, cache)
			provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{err: tt.refreshErr})
			svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())

			token, kind, err := svc.InternalGetRequestCredential(context.Background(), c, account)

			require.NoError(t, err)
			require.Equal(t, "refresh-won-token", token)
			require.Equal(t, "oauth", kind)
			require.Zero(t, repo.SetErrorCalls)
			require.Zero(t, repo.SetTempUnschedCalls)
			require.Empty(t, cache.DeletedKeys)
			require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
		})
	}
}

func TestCredentialFailureConditionalMutationLosesToConcurrentProxyRepair(t *testing.T) {
	for index, tt := range []struct {
		name       string
		refreshErr error
	}{
		{name: "permanent", refreshErr: infraerrors.New(http.StatusBadGateway, "GROK_OAUTH_TOKEN_REFRESH_FAILED", "invalid_grant")},
		{name: "transient", refreshErr: errors.New("temporary refresh transport failure")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			account := testutil.ExpiredGrokOAuthAccountForCredentialTest(int64(780 + index))
			oldProxyID := int64(10)
			account.ProxyID = &oldProxyID
			account.Proxy = &domain.Proxy{}
			repo := &testutil.TokenRefreshAccountRepo{}
			repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
			repo.BeforeConditionalState = func() {
				fresh := *account
				fresh.Credentials = maputil.ShallowCopyMap(account.Credentials)
				repairedProxyID := int64(11)
				fresh.ProxyID = &repairedProxyID
				repo.AccountsByID[account.ID] = &fresh
			}
			cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
			provider := grokupstream.NewGrokTokenProvider(repo, cache)
			provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{err: tt.refreshErr})
			svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())

			_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)

			var failoverErr *domain.UpstreamFailoverError
			require.ErrorAs(t, err, &failoverErr)
			require.Equal(t, domain.GrokCredentialReasonAccountChanged, failoverErr.Reason)
			require.Equal(t, domain.NextAccountRetry, failoverErr.NextAccountAction)
			require.Zero(t, repo.SetErrorCalls)
			require.Zero(t, repo.SetTempUnschedCalls)
			require.Empty(t, cache.DeletedKeys)
			require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
		})
	}
}

func TestCredentialFailureConditionalMutationLosesToSameIDProxyRestoration(t *testing.T) {
	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(790)
	proxyID := int64(10)
	account.ProxyID = &proxyID
	account.Proxy = nil
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	repo.BeforeConditionalState = func() {
		account.Proxy = &domain.Proxy{ID: proxyID}
	}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)

	var failoverErr *domain.UpstreamFailoverError
	require.ErrorAs(t, err, &failoverErr)
	require.Equal(t, domain.GrokCredentialReasonAccountChanged, failoverErr.Reason)
	require.Equal(t, domain.NextAccountRetry, failoverErr.NextAccountAction)
	require.Zero(t, repo.SetErrorCalls)
	require.Zero(t, repo.SetTempUnschedCalls)
	require.Empty(t, cache.DeletedKeys)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}

func TestCredentialFailureConditionalMutationLosesToConcurrentUnschedulableState(t *testing.T) {
	future := time.Now().Add(time.Hour)
	states := []struct {
		name   string
		mutate func(*domain.Account)
	}{
		{name: "admin schedulable false", mutate: func(account *domain.Account) { account.Schedulable = false }},
		{name: "temporary cooldown", mutate: func(account *domain.Account) { account.TempUnschedulableUntil = &future }},
		{name: "rate limit cooldown", mutate: func(account *domain.Account) { account.RateLimitResetAt = &future }},
		{name: "overload cooldown", mutate: func(account *domain.Account) { account.OverloadUntil = &future }},
	}
	classes := []struct {
		name  string
		class grokupstream.GrokCredentialFailureClass
	}{
		{name: "permanent", class: grokupstream.GrokCredentialFailureClass{Reason: domain.GrokCredentialReasonRevoked, Permanent: true}},
		{name: "transient", class: grokupstream.GrokCredentialFailureClass{Reason: domain.GrokCredentialReasonRefreshTransient, Transient: true}},
	}

	for classIndex, classCase := range classes {
		for stateIndex, stateCase := range states {
			t.Run(classCase.name+"/"+stateCase.name, func(t *testing.T) {
				account := testutil.ExpiredGrokOAuthAccountForCredentialTest(int64(791 + classIndex*10 + stateIndex))
				repo := &testutil.TokenRefreshAccountRepo{}
				repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
				repo.BeforeConditionalState = func() { stateCase.mutate(account) }
				svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](grokupstream.NewGrokTokenProvider(repo, &testutil.GrokTokenCacheForProviderTest{}))}

				token, err := svc.applyGrokCredentialAccountFailure(context.Background(), account, classCase.class)

				require.ErrorIs(t, err, domain.ErrOAuthRefreshAccountStateChanged)
				require.Empty(t, token)
				require.Zero(t, repo.SetErrorCalls)
				require.Zero(t, repo.SetTempUnschedCalls)
				require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
			})
		}
	}
}

func TestCredentialFailureCASMissDoesNotRecoverIneligibleLatestCredential(t *testing.T) {
	future := time.Now().Add(time.Hour)
	states := []struct {
		name               string
		mutate             func(*OpenAIGatewayService, *domain.Account)
		wantRuntimeBlocked bool
	}{
		{name: "disabled", mutate: func(_ *OpenAIGatewayService, account *domain.Account) { account.Status = domain.StatusDisabled }},
		{name: "not schedulable", mutate: func(_ *OpenAIGatewayService, account *domain.Account) { account.Schedulable = false }},
		{name: "temporarily unschedulable", mutate: func(_ *OpenAIGatewayService, account *domain.Account) { account.TempUnschedulableUntil = &future }},
		{name: "rate limited", mutate: func(_ *OpenAIGatewayService, account *domain.Account) { account.RateLimitResetAt = &future }},
		{name: "overloaded", mutate: func(_ *OpenAIGatewayService, account *domain.Account) { account.OverloadUntil = &future }},
		{
			name: "independently runtime blocked",
			mutate: func(svc *OpenAIGatewayService, account *domain.Account) {
				svc.BlockAccountScheduling(account, time.Now().Add(24*time.Hour), "independent")
			},
			wantRuntimeBlocked: true,
		},
	}
	classes := []struct {
		name  string
		class grokupstream.GrokCredentialFailureClass
	}{
		{name: "permanent", class: grokupstream.GrokCredentialFailureClass{Reason: domain.GrokCredentialReasonRevoked, Permanent: true}},
		{name: "transient", class: grokupstream.GrokCredentialFailureClass{Reason: domain.GrokCredentialReasonRefreshTransient, Transient: true}},
	}

	for classIndex, classCase := range classes {
		for stateIndex, stateCase := range states {
			t.Run(classCase.name+"/"+stateCase.name, func(t *testing.T) {
				account := testutil.ExpiredGrokOAuthAccountForCredentialTest(int64(800 + classIndex*20 + stateIndex))
				repo := &testutil.TokenRefreshAccountRepo{}
				repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
				svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](grokupstream.NewGrokTokenProvider(repo, &testutil.GrokTokenCacheForProviderTest{}))}
				repo.BeforeConditionalState = func() {
					latest := *account
					latest.Credentials = maputil.ShallowCopyMap(account.Credentials)
					latest.Credentials["access_token"] = "fresh-but-ineligible-token"
					latest.Credentials["refresh_token"] = "fresh-but-ineligible-refresh"
					latest.Credentials["expires_at"] = time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
					latest.Credentials["_token_version"] = time.Now().UnixMilli()
					stateCase.mutate(svc, &latest)
					repo.AccountsByID[account.ID] = &latest
				}

				token, err := svc.applyGrokCredentialAccountFailure(context.Background(), account, classCase.class)

				require.ErrorIs(t, err, domain.ErrOAuthRefreshAccountStateChanged)
				require.Empty(t, token)
				require.Zero(t, repo.SetErrorCalls)
				require.Zero(t, repo.SetTempUnschedCalls)
				require.Equal(t, stateCase.wantRuntimeBlocked, svc.IsOpenAIAccountRuntimeBlocked(account))
			})
		}
	}
}

func TestGetRequestCredentialSharedCredentialPersistenceFailureStopsWithoutAccountMutation(t *testing.T) {
	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(782)
	repo := &testutil.TokenRefreshAccountRepo{ConditionalSuccessErr: errors.New("database unavailable")}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{credentials: map[string]any{
		"access_token":  "new-access-token",
		"refresh_token": "new-refresh-token",
		"expires_at":    time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
	}})
	svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	_, _, err := svc.InternalGetRequestCredential(context.Background(), c, account)

	var failoverErr *domain.UpstreamFailoverError
	require.ErrorAs(t, err, &failoverErr)
	require.Equal(t, domain.GatewayFailureScopeProvider, failoverErr.Scope)
	require.Equal(t, domain.GrokCredentialReasonProviderDown, failoverErr.Reason)
	require.Equal(t, domain.NextAccountStop, failoverErr.NextAccountAction)
	require.Equal(t, 1, repo.ConditionalSuccessCalls)
	require.Zero(t, repo.UpdateCredentialsCalls)
	require.Zero(t, repo.SetErrorCalls)
	require.Zero(t, repo.SetTempUnschedCalls)
	require.Empty(t, cache.DeletedKeys)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}

func TestGetRequestCredentialRecoversConcurrentRefreshWithoutFailover(t *testing.T) {

	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(733)
	latest := *account
	latest.Credentials = maputil.ShallowCopyMap(account.Credentials)
	latest.Credentials["access_token"] = "fresh-concurrent-access"
	latest.Credentials["refresh_token"] = "fresh-concurrent-refresh"
	latest.Credentials["expires_at"] = time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	latest.Credentials["_token_version"] = time.Now().UnixMilli()
	baseRepo := &testutil.TokenRefreshAccountRepo{}
	baseRepo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	repo := &grokCredentialSequencedRepo{TokenRefreshAccountRepo: baseRepo, latest: &latest}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{
		err: infraerrors.New(http.StatusForbidden, "GROK_OAUTH_ENTITLEMENT_DENIED", "access_denied"),
	})
	svc := &OpenAIGatewayService{accountRepo: repo, grokTokenProvider: nilcontract.Normalize[GatewayGrokTokenProvider](provider)}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	token, kind, err := svc.InternalGetRequestCredential(context.Background(), c, account)

	require.NoError(t, err)
	require.Equal(t, "fresh-concurrent-access", token)
	require.Equal(t, "oauth", kind)
	require.Zero(t, baseRepo.SetErrorCalls)
	require.Zero(t, baseRepo.SetTempUnschedCalls)
	require.Empty(t, cache.DeletedKeys)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	_, hasEvents := c.Get(domain.OpsUpstreamErrorsKey)
	require.False(t, hasEvents)
}
