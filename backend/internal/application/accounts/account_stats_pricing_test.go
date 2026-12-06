//go:build unit

package accounts

import (
	"context"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

// newTestBillingServiceWithPrices creates a BillingService with pre-populated
// fallback prices for testing. No config or pricing service is needed.
// The key must match what getFallbackPricing resolves to for a given model name.
// E.g., model "claude-sonnet-4" resolves to key "claude-sonnet-4".
func newTestBillingServiceWithPrices(prices map[string]*domain.ModelPricing) *appbilling.BillingService {
	return appbilling.NewBillingServiceWithFallbackPrices(nil, prices)
}

func TestResolveAccountStatsCost_NilChannelService(t *testing.T) {
	result := resolveAccountStatsCost(
		context.Background(),
		nil, // channelService is nil
		newTestBillingServiceWithPrices(map[string]*domain.ModelPricing{}),
		1, 1, "claude-sonnet-4",
		domain.UsageTokens{InputTokens: 100}, 1, 0.5, "", time.Time{},
	)
	require.Nil(t, result)
}

func TestResolveAccountStatsCost_EmptyUpstreamModel(t *testing.T) {
	cs := newTestChannelServiceForStats(t, &domain.Channel{
		ID:     1,
		Status: domain.StatusActive,
	}, 1, "")

	result := resolveAccountStatsCost(
		context.Background(),
		cs,
		newTestBillingServiceWithPrices(map[string]*domain.ModelPricing{}),
		1, 1, "", // empty upstream model
		domain.UsageTokens{InputTokens: 100}, 1, 0.5, "", time.Time{},
	)
	require.Nil(t, result)
}

func TestResolveAccountStatsCost_GetChannelForGroupReturnsNil(t *testing.T) {
	// Group 99 is NOT in the cache, so GetChannelForGroup returns nil
	cs := newTestChannelServiceForStats(t, &domain.Channel{
		ID:     1,
		Status: domain.StatusActive,
	}, 1, "")

	result := resolveAccountStatsCost(
		context.Background(),
		cs,
		newTestBillingServiceWithPrices(map[string]*domain.ModelPricing{}),
		1, 99, "claude-sonnet-4", // groupID 99 has no channel
		domain.UsageTokens{InputTokens: 100}, 1, 0.5, "", time.Time{},
	)
	require.Nil(t, result)
}

func TestResolveAccountStatsCost_HitsCustomRule(t *testing.T) {
	channel := &domain.Channel{
		ID:     1,
		Status: domain.StatusActive,
		AccountStatsPricingRules: []domain.AccountStatsPricingRule{
			{
				GroupIDs: []int64{10},
				Pricing: []domain.ChannelModelPricing{
					{
						ID:          100,
						Models:      []string{"claude-sonnet-4"},
						InputPrice:  testutil.TestPtrFloat64(0.01),
						OutputPrice: testutil.TestPtrFloat64(0.02),
					},
				},
			},
		},
	}
	cs := newTestChannelServiceForStats(t, channel, 10, "anthropic")

	tokens := domain.UsageTokens{InputTokens: 100, OutputTokens: 50}

	result := resolveAccountStatsCost(
		context.Background(),
		cs, nil, // billingService not needed when custom rule hits
		1, 10, "claude-sonnet-4",
		tokens, 1, 999.0, "priority", time.Time{}, // custom pricing is already authoritative
	)
	require.NotNil(t, result)
	// 100*0.01 + 50*0.02 = 1.0 + 1.0 = 2.0
	require.InDelta(t, 2.0, *result, 1e-12)
}

func TestResolveAccountStatsCost_ApplyPricingToAccountStats_UsesTotalCost(t *testing.T) {
	channel := &domain.Channel{
		ID:                         1,
		Status:                     domain.StatusActive,
		ApplyPricingToAccountStats: true,
		// No custom rules
	}
	cs := newTestChannelServiceForStats(t, channel, 10, "anthropic")

	tokens := domain.UsageTokens{InputTokens: 100, OutputTokens: 50}

	result := resolveAccountStatsCost(
		context.Background(),
		cs, nil,
		1, 10, "claude-sonnet-4",
		tokens, 1, 0.75, "priority", time.Time{}, // totalCost already includes the user tier
	)
	require.NotNil(t, result)
	require.InDelta(t, 0.75, *result, 1e-12)
}

func TestResolveAccountStatsCost_ApplyPricingToAccountStats_ZeroTotalCost_ReturnsNil(t *testing.T) {
	channel := &domain.Channel{
		ID:                         1,
		Status:                     domain.StatusActive,
		ApplyPricingToAccountStats: true,
	}
	cs := newTestChannelServiceForStats(t, channel, 10, "anthropic")

	result := resolveAccountStatsCost(
		context.Background(),
		cs, nil,
		1, 10, "claude-sonnet-4",
		domain.UsageTokens{}, 1, 0.0, "", time.Time{}, // totalCost = 0
	)
	require.Nil(t, result)
}

func TestResolveAccountStatsCost_FallsBackToLiteLLM(t *testing.T) {
	channel := &domain.Channel{
		ID:                         1,
		Status:                     domain.StatusActive,
		ApplyPricingToAccountStats: false, // not enabled
		// No custom rules
	}
	cs := newTestChannelServiceForStats(t, channel, 10, "anthropic")

	bs := newTestBillingServiceWithPrices(map[string]*domain.ModelPricing{
		"claude-sonnet-4": {
			InputPricePerToken:  0.001,
			OutputPricePerToken: 0.002,
		},
	})

	tokens := domain.UsageTokens{InputTokens: 100, OutputTokens: 50}

	result := resolveAccountStatsCost(
		context.Background(),
		cs, bs,
		1, 10, "claude-sonnet-4",
		tokens, 1, 999.0, "", time.Time{}, // totalCost ignored
	)
	require.NotNil(t, result)
	// 100*0.001 + 50*0.002 = 0.1 + 0.1 = 0.2
	require.InDelta(t, 0.2, *result, 1e-12)
}

func TestResolveAccountStatsCost_Gemini36FlashTierUsesFallbackPricing(t *testing.T) {
	channel := &domain.Channel{
		ID:                         1,
		Status:                     domain.StatusActive,
		ApplyPricingToAccountStats: false,
	}
	cs := newTestChannelServiceForStats(t, channel, 10, "antigravity")
	bs := appbilling.NewBillingService(&config.Config{}, nil)

	result := resolveAccountStatsCost(
		context.Background(),
		cs, bs,
		1, 10, "gemini-3.6-flash-low",
		domain.UsageTokens{InputTokens: 1_000_000, OutputTokens: 1_000_000, CacheReadTokens: 1_000_000}, 1, 0, "", time.Time{},
	)
	require.NotNil(t, result)
	require.InDelta(t, 9.15, *result, 1e-12)
}

func TestResolveAccountStatsCost_AllMiss_ReturnsNil(t *testing.T) {
	channel := &domain.Channel{
		ID:                         1,
		Status:                     domain.StatusActive,
		ApplyPricingToAccountStats: false,
		// No custom rules
	}
	cs := newTestChannelServiceForStats(t, channel, 10, "anthropic")

	// BillingService with no pricing for the model
	bs := newTestBillingServiceWithPrices(map[string]*domain.ModelPricing{})

	tokens := domain.UsageTokens{InputTokens: 100, OutputTokens: 50}

	result := resolveAccountStatsCost(
		context.Background(),
		cs, bs,
		1, 10, "totally-unknown-model",
		tokens, 1, 0.0, "", time.Time{},
	)
	require.Nil(t, result)
}

func TestResolveAccountStatsCost_NilBillingService_SkipsLiteLLM(t *testing.T) {
	channel := &domain.Channel{
		ID:                         1,
		Status:                     domain.StatusActive,
		ApplyPricingToAccountStats: false,
	}
	cs := newTestChannelServiceForStats(t, channel, 10, "anthropic")

	result := resolveAccountStatsCost(
		context.Background(),
		cs, nil, // billingService is nil
		1, 10, "claude-sonnet-4",
		domain.UsageTokens{InputTokens: 100}, 1, 0.0, "", time.Time{},
	)
	require.Nil(t, result)
}

func TestResolveAccountStatsCost_CustomRulePriorityOverApplyPricing(t *testing.T) {
	// Both custom rule and ApplyPricingToAccountStats are configured;
	// custom rule should take precedence.
	channel := &domain.Channel{
		ID:                         1,
		Status:                     domain.StatusActive,
		ApplyPricingToAccountStats: true,
		AccountStatsPricingRules: []domain.AccountStatsPricingRule{
			{
				GroupIDs: []int64{10},
				Pricing: []domain.ChannelModelPricing{
					{
						ID:         100,
						Models:     []string{"claude-sonnet-4"},
						InputPrice: testutil.TestPtrFloat64(0.05),
					},
				},
			},
		},
	}
	cs := newTestChannelServiceForStats(t, channel, 10, "anthropic")

	tokens := domain.UsageTokens{InputTokens: 100}

	result := resolveAccountStatsCost(
		context.Background(),
		cs, nil,
		1, 10, "claude-sonnet-4",
		tokens, 1, 99.0, "priority", time.Time{}, // custom pricing remains first
	)
	require.NotNil(t, result)
	// Custom rule: 100*0.05 = 5.0 (NOT 99.0 from totalCost)
	require.InDelta(t, 5.0, *result, 1e-12)
}

func TestApplyAccountStatsCost_UsesUsageLogServiceTier(t *testing.T) {
	channel := &domain.Channel{ID: 1, Status: domain.StatusActive}
	cs := newTestChannelServiceForStats(t, channel, 10, "openai")
	bs := newTestBillingServiceWithPrices(map[string]*domain.ModelPricing{
		"gpt-5.6-sol": {
			InputPricePerToken:          0.001,
			InputPricePerTokenPriority:  0.002,
			OutputPricePerToken:         0.002,
			OutputPricePerTokenPriority: 0.004,
		},
	})
	serviceTier := "priority"
	usageLog := &domain.UsageLog{ServiceTier: &serviceTier}

	appbilling.ApplyAccountStatsCost(
		context.Background(), usageLog, cs, bs,
		1, 10, "gpt-5.6-sol", "gpt-5.6-sol",
		domain.UsageTokens{InputTokens: 100, OutputTokens: 50}, 999, time.Time{},
	)

	require.NotNil(t, usageLog.AccountStatsCost)
	require.InDelta(t, 0.4, *usageLog.AccountStatsCost, 1e-12)
}

// newTestChannelServiceForStats creates a ChannelService with a single channel
// mapped to the given groupID, suitable for resolveAccountStatsCost tests.
func newTestChannelServiceForStats(t *testing.T, channel *domain.Channel, groupID int64, platform string) *routing.ChannelService {
	t.Helper()
	cache := testutil.NewChannelFixture()
	cache.ChannelByGroupID[groupID] = channel
	cache.GroupPlatform[groupID] = platform
	var cs *routing.ChannelService
	cache.LoadedAt = time.Now()
	cs = newTestChannelServiceFromFixture(cache)
	return cs
}
