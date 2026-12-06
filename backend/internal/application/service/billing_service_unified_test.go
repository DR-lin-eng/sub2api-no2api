//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestCalculateCostUnified_ChannelPricingAppliesServiceTierMultipliers(t *testing.T) {
	groupID := int64(1)
	cs := newTestChannelServiceWithCache(t, &testutil.ChannelFixture{
		PricingByGroupModel: map[testutil.ChannelModelKey]*ChannelModelPricing{
			{GroupID: groupID, Platform: "openai", Model: "gpt-5.6-sol"}: {
				Platform:        "openai",
				BillingMode:     BillingModeToken,
				InputPrice:      testutil.TestPtrFloat64(6.25e-6),
				OutputPrice:     testutil.TestPtrFloat64(30e-6),
				CacheWritePrice: testutil.TestPtrFloat64(6.25e-6),
				CacheReadPrice:  testutil.TestPtrFloat64(0.8e-6),
			},
		},
		ChannelByGroupID: map[int64]*Channel{
			groupID: {ID: 1, Status: StatusActive},
		},
		GroupPlatform:           map[int64]string{groupID: "openai"},
		WildcardByGroupPlatform: map[testutil.ChannelGroupPlatformKey][]*testutil.WildcardPricingEntry{},
		MappingByGroupModel:     map[testutil.ChannelModelKey]string{},
		WildcardMappingByGP:     map[testutil.ChannelGroupPlatformKey][]*testutil.WildcardMappingEntry{},
		ByID:                    map[int64]*Channel{},
	})

	bs := newTestBillingService()
	resolver := appbilling.NewModelPricingResolver(cs, bs)
	tokens := UsageTokens{
		InputTokens:         1000,
		OutputTokens:        500,
		CacheCreationTokens: 200,
		CacheReadTokens:     300,
	}

	calculate := func(serviceTier string) *CostBreakdown {
		cost, err := bs.CalculateCostUnified(CostInput{
			Ctx:            context.Background(),
			Model:          "gpt-5.6-sol",
			GroupID:        &groupID,
			Tokens:         tokens,
			RateMultiplier: 1,
			ServiceTier:    serviceTier,
			Resolver:       resolver,
		})
		require.NoError(t, err)
		return cost
	}

	standard := calculate("")
	priority := calculate("priority")
	flex := calculate("flex")

	require.InDelta(t, 1000*6.25e-6, standard.InputCost, 1e-12)
	require.InDelta(t, 500*30e-6, standard.OutputCost, 1e-12)
	require.InDelta(t, 200*6.25e-6, standard.CacheCreationCost, 1e-12)
	require.InDelta(t, 300*0.8e-6, standard.CacheReadCost, 1e-12)
	require.InDelta(t, standard.TotalCost*2, priority.TotalCost, 1e-12)
	require.InDelta(t, standard.TotalCost*0.5, flex.TotalCost, 1e-12)
}

func TestCalculateCostUnified_PerRequestMode(t *testing.T) {
	// Set up a ChannelService with a per-request pricing channel
	cs := newTestChannelServiceWithCache(t, &testutil.ChannelFixture{
		PricingByGroupModel: map[testutil.ChannelModelKey]*ChannelModelPricing{
			{GroupID: 1, Model: "claude-sonnet-4"}: {
				BillingMode:     BillingModePerRequest,
				PerRequestPrice: testutil.TestPtrFloat64(0.05),
			},
		},
		ChannelByGroupID: map[int64]*Channel{
			1: {ID: 1, Status: StatusActive},
		},
		GroupPlatform:           map[int64]string{1: ""},
		WildcardByGroupPlatform: map[testutil.ChannelGroupPlatformKey][]*testutil.WildcardPricingEntry{},
		MappingByGroupModel:     map[testutil.ChannelModelKey]string{},
		WildcardMappingByGP:     map[testutil.ChannelGroupPlatformKey][]*testutil.WildcardMappingEntry{},
		ByID:                    map[int64]*Channel{},
	})

	bs := newTestBillingService()
	resolver := appbilling.NewModelPricingResolver(cs, bs)
	groupID := int64(1)

	input := CostInput{
		Ctx:            context.Background(),
		Model:          "claude-sonnet-4",
		GroupID:        &groupID,
		Tokens:         UsageTokens{InputTokens: 100, OutputTokens: 50},
		RequestCount:   3,
		RateMultiplier: 2.0,
		Resolver:       resolver,
	}
	cost, err := bs.CalculateCostUnified(input)
	require.NoError(t, err)
	require.NotNil(t, cost)

	// 3 requests * $0.05 = $0.15
	require.InDelta(t, 0.15, cost.TotalCost, 1e-10)
	// ActualCost = 0.15 * 2.0 = 0.30
	require.InDelta(t, 0.30, cost.ActualCost, 1e-10)
	require.Equal(t, string(BillingModePerRequest), cost.BillingMode)
}

func TestCalculateCostUnified_ImageMode(t *testing.T) {
	cs := newTestChannelServiceWithCache(t, &testutil.ChannelFixture{
		PricingByGroupModel: map[testutil.ChannelModelKey]*ChannelModelPricing{
			{GroupID: 2, Model: "gemini-image"}: {
				BillingMode:     BillingModeImage,
				PerRequestPrice: testutil.TestPtrFloat64(0.10),
			},
		},
		ChannelByGroupID: map[int64]*Channel{
			2: {ID: 2, Status: StatusActive},
		},
		GroupPlatform:           map[int64]string{2: ""},
		WildcardByGroupPlatform: map[testutil.ChannelGroupPlatformKey][]*testutil.WildcardPricingEntry{},
		MappingByGroupModel:     map[testutil.ChannelModelKey]string{},
		WildcardMappingByGP:     map[testutil.ChannelGroupPlatformKey][]*testutil.WildcardMappingEntry{},
		ByID:                    map[int64]*Channel{},
	})

	bs := appbilling.NewBillingServiceWithFallbackPrices(&config.Config{}, map[string]*ModelPricing{})
	resolver := appbilling.NewModelPricingResolver(cs, bs)
	groupID := int64(2)

	input := CostInput{
		Ctx:            context.Background(),
		Model:          "gemini-image",
		GroupID:        &groupID,
		Tokens:         UsageTokens{},
		RequestCount:   2,
		RateMultiplier: 1.0,
		Resolver:       resolver,
	}
	cost, err := bs.CalculateCostUnified(input)
	require.NoError(t, err)
	require.NotNil(t, cost)

	// 2 * $0.10 = $0.20
	require.InDelta(t, 0.20, cost.TotalCost, 1e-10)
	require.InDelta(t, 0.20, cost.ActualCost, 1e-10)
	require.Equal(t, string(BillingModeImage), cost.BillingMode)
}

// newTestChannelServiceWithCache creates a ChannelService with a pre-populated
// cache snapshot, bypassing the repository layer entirely.
func newTestChannelServiceWithCache(t *testing.T, cache *testutil.ChannelFixture) *ChannelService {
	t.Helper()
	var cs *ChannelService
	cache.LoadedAt = time.Now()
	cs = newTestChannelServiceFromFixture(cache)
	return cs
}
