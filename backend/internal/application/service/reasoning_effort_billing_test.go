//go:build unit

package service

import (
	"context"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestReasoningEffortBillingMultiplier(t *testing.T) {
	m := map[string]float64{"high": 1.5, "xhigh": 2, "none": 0.5, "low": 0}
	require.Equal(t, 1.0, domain.ReasoningEffortBillingMultiplier("none", m))
	require.Equal(t, 1.5, domain.ReasoningEffortBillingMultiplier("High", m))
	require.Equal(t, 2.0, domain.ReasoningEffortBillingMultiplier("extra-high", m))
	require.Equal(t, 1.0, domain.ReasoningEffortBillingMultiplier("low", m))
	require.Equal(t, 1.0, domain.ReasoningEffortBillingMultiplier("medium", m))
	require.Equal(t, 1.0, domain.ReasoningEffortBillingMultiplier("", m))
	require.Equal(t, 1.0, domain.ReasoningEffortBillingMultiplier("high", nil))
}

func TestValidateReasoningEffortMultipliers(t *testing.T) {
	require.NoError(t, approuting.ValidateReasoningEffortMultipliers(nil))
	require.NoError(t, approuting.ValidateReasoningEffortMultipliers(map[string]float64{"minimal": 0.5, "max": 3}))
	require.Error(t, approuting.ValidateReasoningEffortMultipliers(map[string]float64{"none": 0.5}))
	require.Error(t, approuting.ValidateReasoningEffortMultipliers(map[string]float64{"turbo": 2}))
	require.Error(t, approuting.ValidateReasoningEffortMultipliers(map[string]float64{"High": 2}))
	require.Error(t, approuting.ValidateReasoningEffortMultipliers(map[string]float64{"high": 0}))
	require.Error(t, approuting.ValidateReasoningEffortMultipliers(map[string]float64{"high": 1001}))
	require.Error(t, approuting.ValidatePricingEntries([]ChannelModelPricing{{
		Models: []string{"gpt-x"}, BillingMode: BillingModeToken, InputPrice: testutil.TestPtrFloat64(1e-6),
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
	pricing := appbilling.IntervalToModelPricing(&PricingInterval{InputPrice: &in}, false, &ChannelModelPricing{ReasoningEffortMultipliers: map[string]float64{"max": 3}}, nil)
	require.Equal(t, 3.0, pricing.ReasoningEffortMultipliers["max"])
}

func TestCalculateCostUnified_ChannelPricingAppliesReasoningEffortMultiplier(t *testing.T) {
	groupID := int64(1)
	cs := newTestChannelServiceWithCache(t, &testutil.ChannelFixture{
		PricingByGroupModel: map[testutil.ChannelModelKey]*ChannelModelPricing{
			{GroupID: groupID, Platform: "openai", Model: "gpt-reasoning-test"}: {
				Platform:                   "openai",
				BillingMode:                BillingModeToken,
				InputPrice:                 testutil.TestPtrFloat64(2e-6),
				OutputPrice:                testutil.TestPtrFloat64(10e-6),
				ReasoningEffortMultipliers: map[string]float64{"xhigh": 2},
			},
		},
		ChannelByGroupID:        map[int64]*Channel{groupID: {ID: 1, Status: StatusActive}},
		GroupPlatform:           map[int64]string{groupID: "openai"},
		WildcardByGroupPlatform: map[testutil.ChannelGroupPlatformKey][]*testutil.WildcardPricingEntry{},
		MappingByGroupModel:     map[testutil.ChannelModelKey]string{},
		WildcardMappingByGP:     map[testutil.ChannelGroupPlatformKey][]*testutil.WildcardMappingEntry{},
		ByID:                    map[int64]*Channel{},
	})
	bs := newTestBillingService()
	resolver := appbilling.NewModelPricingResolver(cs, bs)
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
