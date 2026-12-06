//go:build unit

package grok

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestGrokQuotaQueryRemainsAvailableWhileSchedulingIsPaused(t *testing.T) {
	future := time.Now().Add(time.Hour)
	cases := []struct {
		name  string
		pause func(*domain.Account)
	}{
		{"payment cooldown", func(a *domain.Account) {
			a.TempUnschedulableUntil = &future
			a.TempUnschedulableReason = "grok payment required"
		}},
		{"rate limited", func(a *domain.Account) { a.RateLimitResetAt = &future }},
		{"overloaded", func(a *domain.Account) { a.OverloadUntil = &future }},
		{"manually paused", func(a *domain.Account) { a.Schedulable = false }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			account := healthyGrokQuotaOAuthAccount(100)
			tc.pause(account)
			repo := &testutil.GrokQuotaAccountRepo{MockAccountRepoForPlatform: &testutil.MockAccountRepoForPlatform{AccountsByID: map[int64]*domain.Account{account.ID: account}}}
			provider := NewGrokTokenProvider(repo, nil)
			used := 100.0
			upstream := &testutil.GrokHybridUpstream{WeeklyUsagePercent: &used}
			svc := NewGrokQuotaService(repo, nil, provider, upstream, nil)

			result, err := svc.QueryQuota(context.Background(), account.ID)
			require.NoError(t, err)
			require.NotNil(t, result.Billing)
			require.Equal(t, used, *result.Billing.UsagePercent)
			requests, _ := upstream.Snapshot()
			require.Len(t, requests, 2)
			for _, req := range requests {
				require.Equal(t, http.MethodGet, req.Method)
				require.Equal(t, "/v1/billing", req.URL.Path)
			}
			// Observing quota must not resume model traffic or alter cooldowns.
			require.False(t, account.IsSchedulable())
			_, err = provider.GetAccessToken(context.Background(), account)
			require.ErrorIs(t, err, domain.ErrOAuthRefreshAccountStateChanged)
			require.Zero(t, repo.TempUnschedCalls)
			require.Zero(t, repo.RateLimitedCalls)
			require.Zero(t, repo.RecoveryClearCalls)
		})
	}
}

func TestGrokQuotaBillingStillRejectsUnavailableCredentialsDuringCooldown(t *testing.T) {
	cases := []struct {
		name       string
		invalidate func(*domain.Account)
	}{
		{"missing refresh token", func(a *domain.Account) { delete(a.Credentials, "refresh_token") }},
		{"expired access token without refresh service", func(a *domain.Account) { a.Credentials["expires_at"] = time.Now().Add(-time.Hour).Format(time.RFC3339) }},
		{"missing configured proxy", func(a *domain.Account) { id := int64(42); a.ProxyID = &id }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			account := healthyGrokQuotaOAuthAccount(101)
			future := time.Now().Add(time.Hour)
			account.TempUnschedulableUntil = &future
			tc.invalidate(account)
			repo := &testutil.GrokQuotaAccountRepo{MockAccountRepoForPlatform: &testutil.MockAccountRepoForPlatform{AccountsByID: map[int64]*domain.Account{account.ID: account}}}
			upstream := &testutil.GrokHybridUpstream{}
			svc := NewGrokQuotaService(repo, nil, NewGrokTokenProvider(repo, nil), upstream, nil)
			_, err := svc.ProbeBilling(context.Background(), account.ID)
			require.ErrorContains(t, err, "GROK_QUOTA_TOKEN_UNAVAILABLE")
			requests, _ := upstream.Snapshot()
			require.Empty(t, requests)
		})
	}
}
