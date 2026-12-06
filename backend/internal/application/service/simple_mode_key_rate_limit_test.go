package service

import (
	"context"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestSimpleModeKeyRateLimitOnlyCommandSkipsOtherBalances(t *testing.T) {
	sub := &UserSubscription{ID: 4}
	cmd := gatewaycore.BuildUsageBillingCommand("req-simple", nil, &appbilling.PostUsageBillingParams{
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
	billed, err := gatewaycore.ApplyUsageBilling(context.Background(), "req-simple", nil, &appbilling.PostUsageBillingParams{
		Cost:                       &CostBreakdown{ActualCost: 1},
		User:                       &User{ID: 1},
		APIKey:                     &APIKey{ID: 2, RateLimit5h: 5},
		Account:                    &Account{ID: 3},
		SimpleModeKeyRateLimitOnly: true,
	}, &appbilling.BillingDeps{}, nil)
	require.False(t, billed)
	require.ErrorIs(t, err, gatewaycore.ErrSimpleModeKeyRateLimitBillingUnavailable)
}

func TestSimpleModeKeyRateLimitOnlyRequiresOptInAndWindows(t *testing.T) {
	require.True(t, appbilling.SimpleModeKeyRateLimitOnly(testutil.SimpleModeKeyWindowConfig(true), &APIKey{RateLimit7d: 1}))
	require.False(t, appbilling.SimpleModeKeyRateLimitOnly(testutil.SimpleModeKeyWindowConfig(true), &APIKey{}))
	require.False(t, appbilling.SimpleModeKeyRateLimitOnly(testutil.SimpleModeKeyWindowConfig(false), &APIKey{RateLimit7d: 1}))
	standard := &config.Config{RunMode: config.RunModeStandard}
	standard.SimpleMode.KeyRateLimitEnabled = true
	require.False(t, appbilling.SimpleModeKeyRateLimitOnly(standard, &APIKey{RateLimit7d: 1}))
}
