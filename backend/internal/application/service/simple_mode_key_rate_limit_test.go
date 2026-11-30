package service

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

type simpleModeRateLimitLoaderStub struct{ data *APIKeyRateLimitData }

func (s simpleModeRateLimitLoaderStub) GetRateLimitData(context.Context, int64) (*APIKeyRateLimitData, error) {
	return s.data, nil
}

func simpleModeKeyWindowConfig(enabled bool) *config.Config {
	cfg := &config.Config{RunMode: config.RunModeSimple}
	cfg.SimpleMode.KeyRateLimitEnabled = enabled
	return cfg
}

func TestSimpleModeKeyRateLimitEligibility(t *testing.T) {
	now := time.Now()
	loader := simpleModeRateLimitLoaderStub{data: &APIKeyRateLimitData{Usage5h: 10, Window5hStart: &now, Window1dStart: &now, Window7dStart: &now}}
	limited := &APIKey{ID: 1, RateLimit5h: 5}

	enabled := &BillingCacheService{cfg: simpleModeKeyWindowConfig(true), apiKeyRateLimitLoader: loader}
	require.ErrorIs(t, enabled.CheckBillingEligibility(context.Background(), &User{ID: 1}, limited, nil, nil, ""), ErrAPIKeyRateLimit5hExceeded)
	require.NoError(t, enabled.CheckBillingEligibility(context.Background(), &User{ID: 1}, &APIKey{ID: 2}, nil, nil, ""), "keys without windows skip the check")

	disabled := &BillingCacheService{cfg: simpleModeKeyWindowConfig(false), apiKeyRateLimitLoader: loader}
	require.NoError(t, disabled.CheckBillingEligibility(context.Background(), &User{ID: 1}, limited, nil, nil, ""), "default simple mode skips all billing checks")
}

func TestSimpleModeKeyRateLimitOnlyCommandSkipsOtherBalances(t *testing.T) {
	sub := &UserSubscription{ID: 4}
	cmd := buildUsageBillingCommand("req-simple", nil, &postUsageBillingParams{
		Cost:                       &CostBreakdown{TotalCost: 2, ActualCost: 3},
		User:                       &User{ID: 7},
		APIKey:                     &APIKey{ID: 13, Quota: 100, RateLimit1d: 10},
		Account:                    &Account{ID: 9, Platform: PlatformGemini, Type: AccountTypeServiceAccount, Extra: map[string]any{"quota_limit": 100.0}},
		Subscription:               sub,
		AccountRateMultiplier:      1,
		SimpleModeKeyRateLimitOnly: true,
	})
	require.NotNil(t, cmd)
	require.InDelta(t, 3.0, cmd.APIKeyRateLimitCost, 1e-9)
	require.Zero(t, cmd.BalanceCost)
	require.Zero(t, cmd.SubscriptionCost)
	require.Nil(t, cmd.SubscriptionID)
	require.Zero(t, cmd.APIKeyQuotaCost)
	require.Zero(t, cmd.AccountQuotaCost)
}

func TestSimpleModeKeyRateLimitOnlyNeverUsesLegacyFallback(t *testing.T) {
	billed, err := applyUsageBilling(context.Background(), "req-simple", nil, &postUsageBillingParams{
		Cost:                       &CostBreakdown{ActualCost: 1},
		User:                       &User{ID: 1},
		APIKey:                     &APIKey{ID: 2, RateLimit5h: 5},
		Account:                    &Account{ID: 3},
		SimpleModeKeyRateLimitOnly: true,
	}, &billingDeps{}, nil)
	require.False(t, billed)
	require.ErrorIs(t, err, ErrSimpleModeKeyRateLimitBillingUnavailable)
}

func TestSimpleModeKeyRateLimitOnlyRequiresOptInAndWindows(t *testing.T) {
	require.True(t, simpleModeKeyRateLimitOnly(simpleModeKeyWindowConfig(true), &APIKey{RateLimit7d: 1}))
	require.False(t, simpleModeKeyRateLimitOnly(simpleModeKeyWindowConfig(true), &APIKey{}))
	require.False(t, simpleModeKeyRateLimitOnly(simpleModeKeyWindowConfig(false), &APIKey{RateLimit7d: 1}))
	standard := &config.Config{RunMode: config.RunModeStandard}
	standard.SimpleMode.KeyRateLimitEnabled = true
	require.False(t, simpleModeKeyRateLimitOnly(standard, &APIKey{RateLimit7d: 1}))
}
