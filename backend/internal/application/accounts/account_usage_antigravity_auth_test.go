//go:build unit

package accounts

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

func TestAntigravityUsage_AuthenticationStatus(t *testing.T) {
	t.Setenv(antigravityupstream.AntigravityForwardBaseURLEnv, "")
	now := time.Now()
	expired := now.Add(-antigravityupstream.AntigravityOAuthExpirySkew - time.Minute).Unix()
	withinRefreshMargin := now.Add(-time.Minute).Unix()
	fresh := now.Add(time.Hour).Format(time.RFC3339)

	tests := []struct {
		name          string
		expiresAt     any
		refreshToken  string
		accountError  string
		upstreamCode  int
		upstreamBody  string
		wantCode      string
		wantReauth    bool
		wantForbidden string
		wantFetch     bool
		force         bool
		renew         bool
	}{
		{name: "expired with refresh token", expiresAt: expired, refreshToken: "fake-refresh", wantCode: "access_token_expired", upstreamCode: 200, renew: true},
		{name: "forced query skips known expired access token", expiresAt: expired, refreshToken: "fake-refresh", wantCode: "access_token_expired", force: true},
		{name: "expired without refresh token", expiresAt: expired, wantCode: "access_token_expired", wantReauth: true},
		{name: "past refresh margin but still accepted", expiresAt: withinRefreshMargin, refreshToken: "fake-refresh", upstreamCode: 200, wantFetch: true, force: true},
		{name: "known refresh rejection and expired access", expiresAt: expired, refreshToken: "fake-refresh", accountError: "Token refresh failed (non-retryable): invalid_grant", wantCode: "access_token_expired", wantReauth: true},
		{name: "known refresh and access rejection", expiresAt: fresh, refreshToken: "fake-refresh", accountError: "Token refresh failed (non-retryable): invalid_grant", upstreamCode: 401, wantCode: "unauthenticated", wantReauth: true, wantFetch: true},
		{name: "saved refresh error does not hide successful quota", expiresAt: fresh, refreshToken: "fake-refresh", accountError: "Token refresh failed (non-retryable): invalid_grant", upstreamCode: 200, wantFetch: true},
		{name: "access rejected without refresh", expiresAt: fresh, upstreamCode: 401, wantCode: "unauthenticated", wantReauth: true, wantFetch: true},
		{name: "known verification restriction", expiresAt: expired, refreshToken: "fake-refresh", accountError: "403 VALIDATION_REQUIRED", wantCode: "forbidden", wantForbidden: "validation"},
		{name: "401 cannot establish refresh rejection", expiresAt: fresh, refreshToken: "fake-refresh", accountError: "Token refresh failed (non-retryable): invalid_client", upstreamCode: 401, upstreamBody: "UNAUTHENTICATED", wantCode: "unauthenticated", wantFetch: true},
		{name: "401 with unknown expiration", expiresAt: "legacy", refreshToken: "fake-refresh", upstreamCode: 401, upstreamBody: "invalid_grant", wantCode: "unauthenticated", wantFetch: true, renew: true},
		{name: "verified ban", expiresAt: fresh, refreshToken: "fake-refresh", upstreamCode: 403, upstreamBody: "TOS_VIOLATION", wantCode: "forbidden", wantForbidden: "violation", wantFetch: true},
		{name: "rate limit", expiresAt: fresh, refreshToken: "fake-refresh", upstreamCode: 429, upstreamBody: "RESOURCE_EXHAUSTED", wantCode: "rate_limited", wantFetch: true},
		{name: "valid access token", expiresAt: fresh, refreshToken: "fake-refresh", upstreamCode: 200, wantFetch: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				calls.Add(1)
				if tc.upstreamCode == 200 || req.Header.Get("Authorization") == "Bearer renewed-fake-access" {
					body := `{}`
					if req.URL.Path == "/v1internal:fetchAvailableModels" {
						body = `{"models":{"gemini-3-flash":{"quotaInfo":{"remainingFraction":0.75}}}}`
					}
					_, _ = w.Write([]byte(body))
					return
				}
				if tc.upstreamCode == 0 {
					http.Error(w, "unexpected quota request", http.StatusUnauthorized)
					return
				}
				http.Error(w, tc.upstreamBody, tc.upstreamCode)
			}))
			t.Cleanup(server.Close)
			oldURLs, oldAvailability := antigravity.BaseURLs, antigravity.DefaultURLAvailability
			t.Cleanup(func() {
				antigravity.BaseURLs, antigravity.DefaultURLAvailability = oldURLs, oldAvailability
			})
			antigravity.BaseURLs = []string{server.URL, server.URL}
			antigravity.DefaultURLAvailability = antigravity.NewURLAvailability(time.Minute)

			account := &domain.Account{
				ID:           7,
				Platform:     domain.PlatformAntigravity,
				Type:         domain.AccountTypeOAuth,
				Status:       domain.StatusActive,
				ErrorMessage: tc.accountError,
				Credentials: map[string]any{
					"access_token":  "fake-access",
					"refresh_token": tc.refreshToken,
					"expires_at":    tc.expiresAt,
				},
			}
			if tc.accountError != "" {
				account.Status = domain.StatusError
			}

			svc := &AccountUsageService{
				cache:                   NewUsageCache(),
				antigravityQuotaFetcher: nilcontract.Normalize[AccountAntigravityQuotaFetcher](antigravityupstream.NewAntigravityQuotaFetcher(nil, &config.Config{})),
			}
			usage, err := svc.getAntigravityUsage(context.Background(), account, tc.force)
			require.NoError(t, err)
			require.Equal(t, tc.wantCode, usage.ErrorCode)
			require.Equal(t, tc.wantReauth, usage.NeedsReauth)
			require.Equal(t, tc.wantForbidden, usage.ForbiddenType)
			require.Equal(t, tc.wantFetch, calls.Load() > 0)
			firstCalls := calls.Load()

			if tc.renew {
				cached, err := svc.getAntigravityUsage(context.Background(), account)
				require.NoError(t, err)
				require.Equal(t, tc.wantCode, cached.ErrorCode)
				require.Equal(t, firstCalls, calls.Load())

				// Another path saved renewed credentials; the next read must not
				// reuse the cache entry bound to the previous access token.
				account.Credentials["expires_at"] = fresh
				account.Credentials["access_token"] = "renewed-fake-access"
				usage, err := svc.getAntigravityUsage(context.Background(), account)
				require.NoError(t, err)
				require.Empty(t, usage.ErrorCode)
				require.False(t, usage.NeedsReauth)
				require.Contains(t, usage.AntigravityQuota, "gemini-3-flash")
				require.Greater(t, calls.Load(), firstCalls)
			}
		})
	}
}
