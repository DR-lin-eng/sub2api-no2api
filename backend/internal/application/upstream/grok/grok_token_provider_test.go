//go:build unit

package grok

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/maputil"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestGrokTokenProviderRejectsStaleDBTokenWithoutExpiry(t *testing.T) {
	expiresAt := time.Now().Add(2 * GrokTokenRefreshSkew).UTC().Format(time.RFC3339)
	account := &domain.Account{
		ID:          59,
		Platform:    domain.PlatformGrok,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Credentials: map[string]any{
			"access_token":  "old-access-token",
			"refresh_token": "refresh-token",
			"expires_at":    expiresAt,
		},
	}
	latest := *account
	latest.Credentials = maputil.ShallowCopyMap(account.Credentials)
	latest.Credentials["access_token"] = "new-access-token-without-expiry"
	latest.Credentials["_token_version"] = time.Now().UnixMilli()
	delete(latest.Credentials, "expires_at")
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: &latest}
	cache := &testutil.GrokTokenCacheForProviderTest{}
	provider := NewGrokTokenProvider(repo, cache)

	token, err := provider.GetAccessToken(context.Background(), account)

	require.ErrorIs(t, err, errGrokOAuthAccessTokenExpired)
	require.Empty(t, token)
}

// TestGrokTokenProviderManualTestBypassesSchedulingGate reproduces #4598:
// admins must be able to run "test connection" against accounts that the
// scheduler currently excludes (manual switch off, rate limited, overloaded,
// temporarily cooled down). The production request path keeps rejecting them.
func TestGrokTokenProviderManualTestBypassesSchedulingGate(t *testing.T) {
	future := time.Now().Add(time.Hour)
	tests := []struct {
		name   string
		mutate func(*domain.Account)
	}{
		{name: "not schedulable", mutate: func(account *domain.Account) { account.Schedulable = false }},
		{name: "temporarily unschedulable", mutate: func(account *domain.Account) { account.TempUnschedulableUntil = &future }},
		{name: "rate limited", mutate: func(account *domain.Account) { account.RateLimitResetAt = &future }},
		{name: "overloaded", mutate: func(account *domain.Account) { account.OverloadUntil = &future }},
		{name: "disabled by error", mutate: func(account *domain.Account) { account.Status = domain.StatusError }},
	}

	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := testutil.ExpiredGrokOAuthAccountForCredentialTest(int64(120 + index))
			account.Credentials["access_token"] = "still-valid-token"
			account.Credentials["expires_at"] = time.Now().Add(2 * GrokTokenRefreshSkew).UTC().Format(time.RFC3339)
			tt.mutate(account)
			provider := NewGrokTokenProvider(&testutil.TokenRefreshAccountRepo{}, &testutil.GrokTokenCacheForProviderTest{})

			// Production request path keeps excluding this account.
			_, requestErr := provider.GetAccessToken(context.Background(), account)
			require.ErrorIs(t, requestErr, domain.ErrOAuthRefreshAccountStateChanged)

			// Manual test path returns the valid credential for probing.
			token, err := provider.GetAccessTokenForManualTest(context.Background(), account)
			require.NoError(t, err)
			require.Equal(t, "still-valid-token", token)
		})
	}
}

func TestGrokTokenProviderManualTestRequiresRefreshToken(t *testing.T) {
	account := testutil.ExpiredGrokOAuthAccountForCredentialTest(134)
	delete(account.Credentials, "refresh_token")
	provider := NewGrokTokenProvider(&testutil.TokenRefreshAccountRepo{}, &testutil.GrokTokenCacheForProviderTest{})

	token, err := provider.GetAccessTokenForManualTest(context.Background(), account)
	require.ErrorIs(t, err, ErrGrokOAuthRefreshTokenMissing)
	require.Empty(t, token)
}

func TestGrokTokenProviderRejectsIneligibleSelectedAccountBeforeWarmCache(t *testing.T) {
	future := time.Now().Add(time.Hour)
	tests := []struct {
		name   string
		mutate func(*domain.Account)
	}{
		{name: "disabled", mutate: func(account *domain.Account) { account.Status = domain.StatusDisabled }},
		{name: "not schedulable", mutate: func(account *domain.Account) { account.Schedulable = false }},
		{name: "temporarily unschedulable", mutate: func(account *domain.Account) { account.TempUnschedulableUntil = &future }},
		{name: "rate limited", mutate: func(account *domain.Account) { account.RateLimitResetAt = &future }},
		{name: "overloaded", mutate: func(account *domain.Account) { account.OverloadUntil = &future }},
	}

	for index, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := testutil.ExpiredGrokOAuthAccountForCredentialTest(int64(90 + index))
			account.Credentials["access_token"] = "warm-cache-token"
			account.Credentials["expires_at"] = time.Now().Add(2 * GrokTokenRefreshSkew).UTC().Format(time.RFC3339)
			tt.mutate(account)
			cache := &testutil.GrokTokenCacheForProviderTest{Token: "warm-cache-token"}
			provider := NewGrokTokenProvider(&testutil.TokenRefreshAccountRepo{}, cache)

			token, err := provider.GetAccessToken(context.Background(), account)

			require.ErrorIs(t, err, domain.ErrOAuthRefreshAccountStateChanged)
			require.Empty(t, token)
			require.Zero(t, cache.GetCalls, "an ineligible selected account must be rejected before cache lookup")
		})
	}
}
