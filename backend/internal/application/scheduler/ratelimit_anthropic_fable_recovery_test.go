//go:build unit

package scheduler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type fableRecoveryRepo struct {
	testutil.SessionWindowMockRepo
	calls   []domain.ModelRateLimitSnapshot
	applied bool
	err     error
}

func (r *fableRecoveryRepo) ClearModelRateLimitIfUnchanged(_ context.Context, _ int64, expected domain.ModelRateLimitSnapshot) (bool, error) {
	r.calls = append(r.calls, expected)
	return r.applied, r.err
}

func newFableRecoveryAccount(reason string, extra map[string]any) *domain.Account {
	limits := map[string]any{
		domain.AnthropicFableRateLimitKey: map[string]any{
			"rate_limited_at":     "2026-11-30T00:00:00Z",
			"rate_limit_reset_at": time.Now().Add(72 * time.Hour).UTC().Format(time.RFC3339),
			"reason":              reason,
		},
	}
	for k, v := range extra {
		limits[k] = v
	}
	return &domain.Account{ID: 42, Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth, Extra: map[string]any{domain.ModelRateLimitsKey: limits}}
}

func fableHeaders(utilization string, rejected bool) http.Header {
	h := http.Header{}
	if rejected {
		h.Set("anthropic-ratelimit-unified-7d_oi-status", "rejected")
	}
	if utilization != "" {
		h.Set("anthropic-ratelimit-unified-7d_oi-utilization", utilization)
	}
	h.Set("anthropic-ratelimit-unified-7d_oi-reset", strconv.FormatInt(time.Now().Add(7*24*time.Hour).Unix(), 10))
	return h
}

func fableRecoverySvc(repo ports.AccountRepository, enabled bool) *RateLimitService {
	cfg := &config.Config{}
	cfg.Gateway.AnthropicFableWindowEarlyRecovery = enabled
	return &RateLimitService{accountRepo: repo, cfg: cfg}
}

func TestFableRecovery_ClearsWithObservedSnapshot(t *testing.T) {
	ctx := context.Background()
	repo := &fableRecoveryRepo{applied: true}
	account := newFableRecoveryAccount(domain.AnthropicFableWindowReason, nil)
	require.True(t, account.IsModelRateLimitedWithContext(ctx, "claude-fable-5"))

	fableRecoverySvc(repo, true).samplePassiveUsageFromHeaders(ctx, account, fableHeaders("0", false))

	require.Len(t, repo.calls, 1)
	require.Equal(t, domain.AnthropicFableRateLimitKey, repo.calls[0].Scope)
	require.Equal(t, domain.AnthropicFableWindowReason, repo.calls[0].Reason)
	require.Equal(t, "2026-11-30T00:00:00Z", repo.calls[0].RateLimitedAt)
	require.False(t, account.IsModelRateLimitedWithContext(ctx, "claude-fable-5"))
}

func TestFableRecovery_DisabledByDefault(t *testing.T) {
	repo := &fableRecoveryRepo{applied: true}
	account := newFableRecoveryAccount(domain.AnthropicFableWindowReason, nil)
	fableRecoverySvc(repo, false).samplePassiveUsageFromHeaders(context.Background(), account, fableHeaders("0", false))
	(&RateLimitService{accountRepo: repo}).samplePassiveUsageFromHeaders(context.Background(), account, fableHeaders("0", false))
	require.Empty(t, repo.calls)
}

func TestFableRecovery_GuardsKeepLimit(t *testing.T) {
	cases := map[string]struct {
		reason   string
		util     string
		rejected bool
	}{
		"missing utilization": {domain.AnthropicFableWindowReason, "", false},
		"still rejected":      {domain.AnthropicFableWindowReason, "0.5", true},
		"near threshold":      {domain.AnthropicFableWindowReason, "0.98", false},
		"credits required":    {domain.AnthropicFableCreditsRequiredReason, "0", false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			repo := &fableRecoveryRepo{applied: true}
			account := newFableRecoveryAccount(tc.reason, nil)
			fableRecoverySvc(repo, true).samplePassiveUsageFromHeaders(context.Background(), account, fableHeaders(tc.util, tc.rejected))
			require.Empty(t, repo.calls)
			require.True(t, account.IsModelRateLimitedWithContext(context.Background(), "claude-fable-5"))
		})
	}
}

func TestFableRecovery_CASMissOrErrorKeepsLocalSnapshot(t *testing.T) {
	for _, repo := range []*fableRecoveryRepo{{applied: false}, {err: errors.New("db down")}} {
		account := newFableRecoveryAccount(domain.AnthropicFableWindowReason, nil)
		require.False(t, RecoverAnthropicFableWindowLimit(context.Background(), repo, account, 0.1))
		require.Len(t, repo.calls, 1)
		require.True(t, account.IsModelRateLimitedWithContext(context.Background(), "claude-fable-5"))
	}
}

func TestFableRecovery_KeepsOtherScopesAndCopiesOnWrite(t *testing.T) {
	other := map[string]any{"rate_limited_at": "2026-11-30T00:00:00Z", "rate_limit_reset_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339), "reason": "x"}
	account := newFableRecoveryAccount(domain.AnthropicFableWindowReason, map[string]any{"claude-opus-4-1": other})
	shared := account.Extra[domain.ModelRateLimitsKey].(map[string]any)
	repo := &fableRecoveryRepo{applied: true}
	require.True(t, RecoverAnthropicFableWindowLimit(context.Background(), repo, account, 0.1))
	require.Contains(t, shared, domain.AnthropicFableRateLimitKey, "shared snapshot map must not be mutated")
	limits := account.Extra[domain.ModelRateLimitsKey].(map[string]any)
	require.NotContains(t, limits, domain.AnthropicFableRateLimitKey)
	require.Contains(t, limits, "claude-opus-4-1")
}
