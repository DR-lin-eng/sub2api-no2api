//go:build unit

package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	tokenrefresh "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/refresh"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/maputil"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type grokCredentialRaceRepo struct {
	*testutil.TokenRefreshAccountRepo
	mu sync.RWMutex
}

func (r *grokCredentialRaceRepo) GetByID(ctx context.Context, id int64) (*Account, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.TokenRefreshAccountRepo.GetByID(ctx, id)
}

func (r *grokCredentialRaceRepo) setAccount(account *Account) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.AccountsByID[account.ID] = account
}

func TestGrokTokenProviderRefreshesExpiredTokenOnRequestPath(t *testing.T) {
	t.Setenv(xai.EnvBaseURL, xai.DefaultCLIBaseURL)

	expiredAt := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	account := &Account{
		ID:          54,
		Platform:    PlatformGrok,
		Type:        AccountTypeOAuth,
		Status:      StatusActive,
		Schedulable: true,
		Credentials: map[string]any{
			"access_token":  "expired-access-token",
			"refresh_token": "refresh-token",
			"expires_at":    expiredAt,
			"base_url":      xai.DefaultCLIBaseURL,
			"client_id":     "client-id",
		},
	}
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*Account{54: account}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
	oauthSvc := grokupstream.NewGrokOAuthService(nil, &testutil.GrokOAuthClientStub{
		RefreshResponse: &xai.TokenResponse{
			AccessToken: "new-access-token",
			TokenType:   "Bearer",
			ExpiresIn:   3600,
		},
	})
	defer oauthSvc.Stop()

	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), grokupstream.NewGrokTokenRefresher(oauthSvc))

	token, err := provider.GetAccessToken(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "new-access-token", token)
	require.Equal(t, 1, repo.UpdateCredentialsCalls)
	require.Equal(t, "new-access-token", repo.AccountsByID[54].GetGrokAccessToken())
	require.Equal(t, "refresh-token", repo.AccountsByID[54].GetGrokRefreshToken())
	require.Equal(t, xai.DefaultCLIBaseURL, repo.AccountsByID[54].GetGrokBaseURL())
	require.Equal(t, "grok:account:54", cache.SetKey)
	require.Equal(t, "new-access-token", cache.SetToken)
	require.Greater(t, cache.SetTTL, time.Duration(0))
	require.Equal(t, 1, cache.ReleaseCalls)
}

func TestGrokTokenProviderRefreshFailureUnschedulesWithRedactedReason(t *testing.T) {
	expiredAt := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	account := &Account{
		ID:          55,
		Platform:    PlatformGrok,
		Type:        AccountTypeOAuth,
		Status:      StatusActive,
		Schedulable: true,
		Credentials: map[string]any{
			"access_token":  "expired-access-token",
			"refresh_token": "refresh-token",
			"expires_at":    expiredAt,
			"base_url":      xai.DefaultCLIBaseURL,
		},
	}
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*Account{55: account}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{
		err: errors.New("temporary refresh failure access_token=leaked-access refresh_token=leaked-refresh"),
	})

	token, err := provider.GetAccessToken(context.Background(), account)
	require.Error(t, err)
	require.Empty(t, token)
	require.Equal(t, 0, repo.SetTempUnschedCalls)
	require.Equal(t, 0, repo.SetErrorCalls)
}

func TestGrokTokenProviderLockHeldWaitsForRefreshedCacheAndNeverUsesExpiredToken(t *testing.T) {
	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(56)
	baseRepo := &testutil.TokenRefreshAccountRepo{}
	baseRepo.AccountsByID = map[int64]*Account{account.ID: account}
	repo := &grokCredentialRaceRepo{TokenRefreshAccountRepo: baseRepo}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: false, Token: "expired-access-token"}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{})

	go func() {
		time.Sleep(40 * time.Millisecond)
		refreshed := *account
		refreshed.Credentials = maputil.ShallowCopyMap(account.Credentials)
		refreshed.Credentials["access_token"] = "refreshed-after-lock"
		refreshed.Credentials["expires_at"] = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
		refreshed.Credentials["_token_version"] = time.Now().UnixMilli()
		repo.setAccount(&refreshed)
		cache.Mu.Lock()
		cache.Token = "refreshed-after-lock"
		cache.Mu.Unlock()
	}()

	startedAt := time.Now()
	token, err := provider.GetAccessToken(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "refreshed-after-lock", token)
	require.NotEqual(t, "expired-access-token", token)
	require.GreaterOrEqual(t, time.Since(startedAt), 25*time.Millisecond,
		"expired account metadata must prevent returning the old cached token")
}

func TestGrokTokenProviderLockHeldTimeoutDoesNotReturnExpiredToken(t *testing.T) {
	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(57)
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*Account{account.ID: account}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: false}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{})
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()

	token, err := provider.GetAccessToken(ctx, account)
	require.Error(t, err)
	require.Empty(t, token)
}

func TestGrokTokenProviderLockHeldRejectsChangedTokenWithoutExpiry(t *testing.T) {
	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(58)
	baseRepo := &testutil.TokenRefreshAccountRepo{}
	baseRepo.AccountsByID = map[int64]*Account{account.ID: account}
	repo := &grokCredentialRaceRepo{TokenRefreshAccountRepo: baseRepo}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: false, Token: "expired-access-token"}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{})

	go func() {
		time.Sleep(30 * time.Millisecond)
		refreshed := *account
		refreshed.Credentials = maputil.ShallowCopyMap(account.Credentials)
		refreshed.Credentials["access_token"] = "changed-without-expiry"
		delete(refreshed.Credentials, "expires_at")
		refreshed.Credentials["_token_version"] = time.Now().UnixMilli()
		repo.setAccount(&refreshed)
		cache.Mu.Lock()
		cache.Token = "changed-without-expiry"
		cache.Mu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	token, err := provider.GetAccessToken(ctx, account)

	require.Error(t, err)
	require.Empty(t, token, "an unbounded credential must not win the lock-held race")
}

func TestGrokTokenProviderLockHeldUsesVersionedDBTokenAndRepairsStaleCache(t *testing.T) {
	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(60)
	baseRepo := &testutil.TokenRefreshAccountRepo{}
	baseRepo.AccountsByID = map[int64]*Account{account.ID: account}
	repo := &grokCredentialRaceRepo{TokenRefreshAccountRepo: baseRepo}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: false, Token: "expired-access-token"}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{})

	go func() {
		time.Sleep(30 * time.Millisecond)
		refreshed := *account
		refreshed.Credentials = maputil.ShallowCopyMap(account.Credentials)
		refreshed.Credentials["access_token"] = "db-authoritative-token"
		refreshed.Credentials["expires_at"] = time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
		refreshed.Credentials["_token_version"] = time.Now().UnixMilli()
		repo.setAccount(&refreshed)
	}()

	token, err := provider.GetAccessToken(context.Background(), account)

	require.NoError(t, err)
	require.Equal(t, "db-authoritative-token", token)
	require.Equal(t, "db-authoritative-token", cache.SetToken)
	require.Greater(t, cache.SetTTL, time.Duration(0))
}

func TestGrokTokenProviderManualTestRefreshesExpiredTokenWhileUnschedulable(t *testing.T) {
	t.Setenv(xai.EnvBaseURL, xai.DefaultCLIBaseURL)

	expiredAt := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	account := &Account{
		ID:          130,
		Platform:    PlatformGrok,
		Type:        AccountTypeOAuth,
		Status:      StatusActive,
		Schedulable: false,
		Credentials: map[string]any{
			"access_token":  "expired-access-token",
			"refresh_token": "refresh-token",
			"expires_at":    expiredAt,
			"base_url":      xai.DefaultCLIBaseURL,
			"client_id":     "client-id",
		},
	}
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*Account{130: account}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
	oauthSvc := grokupstream.NewGrokOAuthService(nil, &testutil.GrokOAuthClientStub{
		RefreshResponse: &xai.TokenResponse{
			AccessToken: "manual-test-refreshed-token",
			TokenType:   "Bearer",
			ExpiresIn:   3600,
		},
	})
	defer oauthSvc.Stop()

	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), grokupstream.NewGrokTokenRefresher(oauthSvc))

	token, err := provider.GetAccessTokenForManualTest(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "manual-test-refreshed-token", token)
	require.Equal(t, 1, repo.UpdateCredentialsCalls)
}

func TestGrokTokenProviderManualTestFallsBackToValidTokenOnRefreshFailure(t *testing.T) {
	account := &Account{
		ID:          131,
		Platform:    PlatformGrok,
		Type:        AccountTypeOAuth,
		Status:      StatusActive,
		Schedulable: false,
		Credentials: map[string]any{
			"access_token":  "near-expiry-token",
			"refresh_token": "refresh-token",
			// Inside the refresh window but not expired yet.
			"expires_at": time.Now().Add(10 * time.Minute).UTC().Format(time.RFC3339),
		},
	}
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*Account{131: account}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{
		err: errors.New("upstream refresh unavailable"),
	})

	token, err := provider.GetAccessTokenForManualTest(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "near-expiry-token", token)
}

func TestGrokTokenProviderManualTestReportsRefreshFailureWhenTokenExpired(t *testing.T) {
	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(132)
	account.Schedulable = false
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*Account{account.ID: account}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: true}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{
		err: errors.New("invalid_client: client credentials rejected"),
	})

	token, err := provider.GetAccessTokenForManualTest(context.Background(), account)
	require.Error(t, err)
	require.Empty(t, token)
	require.Contains(t, err.Error(), "invalid_client")
}

func TestGrokTokenProviderManualTestLockHeldWithExpiredTokenReturnsSpecificError(t *testing.T) {
	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(133)
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*Account{account.ID: account}
	cache := &testutil.GrokTokenCacheForProviderTest{LockResult: false}
	provider := grokupstream.NewGrokTokenProvider(repo, cache)
	provider.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache), &tokenRefresherStub{})

	token, err := provider.GetAccessTokenForManualTest(context.Background(), account)
	require.Error(t, err)
	require.Empty(t, token)
	require.Contains(t, err.Error(), "refresh is already in progress")
}
