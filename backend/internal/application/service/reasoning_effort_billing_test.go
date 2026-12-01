//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReasoningEffortBillingMultiplier(t *testing.T) {
	m := map[string]float64{"high": 1.5, "xhigh": 2, "none": 0.5, "low": 0}
	require.Equal(t, 1.0, reasoningEffortBillingMultiplier("none", m))
	require.Equal(t, 1.5, reasoningEffortBillingMultiplier("High", m))
	require.Equal(t, 2.0, reasoningEffortBillingMultiplier("extra-high", m))
	require.Equal(t, 1.0, reasoningEffortBillingMultiplier("low", m))
	require.Equal(t, 1.0, reasoningEffortBillingMultiplier("medium", m))
	require.Equal(t, 1.0, reasoningEffortBillingMultiplier("", m))
	require.Equal(t, 1.0, reasoningEffortBillingMultiplier("high", nil))
}

func TestValidateReasoningEffortMultipliers(t *testing.T) {
	require.NoError(t, validateReasoningEffortMultipliers(nil))
	require.NoError(t, validateReasoningEffortMultipliers(map[string]float64{"minimal": 0.5, "max": 3}))
	require.Error(t, validateReasoningEffortMultipliers(map[string]float64{"none": 0.5}))
	require.Error(t, validateReasoningEffortMultipliers(map[string]float64{"turbo": 2}))
	require.Error(t, validateReasoningEffortMultipliers(map[string]float64{"High": 2}))
	require.Error(t, validateReasoningEffortMultipliers(map[string]float64{"high": 0}))
	require.Error(t, validateReasoningEffortMultipliers(map[string]float64{"high": 1001}))
	require.Error(t, validatePricingEntries([]ChannelModelPricing{{
		Models: []string{"gpt-x"}, BillingMode: BillingModeToken, InputPrice: testPtrFloat64(1e-6),
		ReasoningEffortMultipliers: map[string]float64{"high": -1},
	}}))
}

func TestChannelModelPricingCloneCopiesReasoningMultipliers(t *testing.T) {
	src := ChannelModelPricing{ReasoningEffortMultipliers: map[string]float64{"high": 2}}
	cp := src.Clone()
	cp.ReasoningEffortMultipliers["high"] = 3
	require.Equal(t, 2.0, src.ReasoningEffortMultipliers["high"])
}

func TestIntervalPricingKeepsReasoningMultipliers(t *testing.T) {
	in := 1e-6
	pricing := intervalToModelPricing(&PricingInterval{InputPrice: &in}, false, &ChannelModelPricing{ReasoningEffortMultipliers: map[string]float64{"max": 3}}, nil)
	require.Equal(t, 3.0, pricing.ReasoningEffortMultipliers["max"])
}

func TestCalculateCostUnified_ChannelPricingAppliesReasoningEffortMultiplier(t *testing.T) {
	groupID := int64(1)
	cs := newTestChannelServiceWithCache(t, &channelCache{
		pricingByGroupModel: map[channelModelKey]*ChannelModelPricing{
			{groupID: groupID, platform: "openai", model: "gpt-reasoning-test"}: {
				Platform:                   "openai",
				BillingMode:                BillingModeToken,
				InputPrice:                 testPtrFloat64(2e-6),
				OutputPrice:                testPtrFloat64(10e-6),
				ReasoningEffortMultipliers: map[string]float64{"xhigh": 2},
			},
		},
		channelByGroupID:        map[int64]*Channel{groupID: {ID: 1, Status: StatusActive}},
		groupPlatform:           map[int64]string{groupID: "openai"},
		wildcardByGroupPlatform: map[channelGroupPlatformKey][]*wildcardPricingEntry{},
		mappingByGroupModel:     map[channelModelKey]string{},
		wildcardMappingByGP:     map[channelGroupPlatformKey][]*wildcardMappingEntry{},
		byID:                    map[int64]*Channel{},
	})
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(cs, bs)
	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500}
	calc := func(effort string) *CostBreakdown {
		cost, err := bs.CalculateCostUnified(CostInput{
			Ctx: context.Background(), Model: "gpt-reasoning-test", GroupID: &groupID,
			Tokens: tokens, RateMultiplier: 1.5, ReasoningEffort: effort, Resolver: resolver,
		})
		require.NoError(t, err)
		return cost
	}
	base := calc("")
	expected := 1000*2e-6 + 500*10e-6
	require.InDelta(t, expected, base.TotalCost, 1e-12)
	require.InDelta(t, expected*1.5, base.ActualCost, 1e-12)
	require.InDelta(t, base.TotalCost, calc("medium").TotalCost, 1e-12)
	scaled := calc("xhigh")
	require.InDelta(t, expected*2, scaled.TotalCost, 1e-12)
	require.InDelta(t, expected*2*1.5, scaled.ActualCost, 1e-12)
}
