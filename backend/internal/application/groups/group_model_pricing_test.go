//go:build unit

package groups

import (
	"context"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestGroupModelPricingIndexExactAndWildcard(t *testing.T) {
	exact := testutil.TestGroupPricing(7e-6, 21e-6, "claude-sonnet-4.5")
	wildcard := testutil.TestGroupPricing(5e-6, 15e-6, "claude-*")
	group := &domain.Group{ModelPricing: []domain.ChannelModelPricing{wildcard, exact}}
	group.CompileModelPricingIndex()

	require.Same(t, &group.ModelPricing[1], group.ModelPricingFor("CLAUDE-SONNET-4-5"))
	require.Same(t, &group.ModelPricing[0], group.ModelPricingFor("claude-haiku-4"))
	require.Nil(t, group.ModelPricingFor("gpt-5.4"))
}

func TestResolveGroupPricingOverridesChannelBaseAndKeepsHigherTier(t *testing.T) {
	r := newResolverWithChannel(t, []domain.ChannelModelPricing{{
		Platform:    domain.PlatformAnthropic,
		Models:      []string{"claude-sonnet-4"},
		BillingMode: domain.BillingModeToken,
		Intervals: []domain.PricingInterval{
			{MinTokens: 0, MaxTokens: testutil.TestPtrInt(100000), InputPrice: testutil.TestPtrFloat64(2e-6), OutputPrice: testutil.TestPtrFloat64(8e-6)},
			{MinTokens: 100000, InputPrice: testutil.TestPtrFloat64(4e-6), OutputPrice: testutil.TestPtrFloat64(16e-6)},
		},
	}})
	group := &domain.Group{ID: 100, LongContextPricingEnabled: true, ModelPricing: []domain.ChannelModelPricing{
		testutil.TestGroupPricing(9e-6, 27e-6, "claude-sonnet-4"),
	}}
	group.CompileModelPricingIndex()

	resolved := r.Resolve(context.Background(), domain.PricingInput{Model: "claude-sonnet-4", GroupID: groupIDPtr(), Group: group})
	require.Equal(t, appbilling.PricingSourceGroup, resolved.Source)
	require.InDelta(t, 9e-6, resolved.BasePricing.InputPricePerToken, 1e-12)
	require.InDelta(t, 27e-6, resolved.BasePricing.OutputPricePerToken, 1e-12)
	require.Len(t, resolved.Intervals, 1)
	require.Equal(t, 100000, resolved.Intervals[0].MinTokens)

	higher := r.GetIntervalPricing(resolved, 100001)
	require.InDelta(t, 4e-6, higher.InputPricePerToken, 1e-12)
	require.InDelta(t, 16e-6, higher.OutputPricePerToken, 1e-12)
}

func TestResolveGroupPricingDisabledLongContextFlattensChannelTiers(t *testing.T) {
	r := newResolverWithChannel(t, []domain.ChannelModelPricing{{
		Platform:    domain.PlatformAnthropic,
		Models:      []string{"claude-sonnet-4"},
		BillingMode: domain.BillingModeToken,
		Intervals: []domain.PricingInterval{
			{MinTokens: 0, MaxTokens: testutil.TestPtrInt(100000), InputPrice: testutil.TestPtrFloat64(2e-6)},
			{MinTokens: 100000, InputPrice: testutil.TestPtrFloat64(4e-6)},
		},
	}})
	group := &domain.Group{ID: 100, LongContextPricingEnabled: false, ModelPricing: []domain.ChannelModelPricing{
		testutil.TestGroupPricing(9e-6, 27e-6, "claude-sonnet-4"),
	}}
	group.CompileModelPricingIndex()

	resolved := r.Resolve(context.Background(), domain.PricingInput{Model: "claude-sonnet-4", GroupID: groupIDPtr(), Group: group})
	require.Empty(t, resolved.Intervals)
	require.True(t, resolved.LongContextPricingDisabled)
	require.InDelta(t, 9e-6, resolved.BasePricing.InputPricePerToken, 1e-12)
}

func TestCompileGroupModelPricingIndexDropsLegacyTokenIntervals(t *testing.T) {
	group := &domain.Group{ModelPricing: []domain.ChannelModelPricing{{
		Models:      []string{"claude-*"},
		BillingMode: domain.BillingModeToken,
		InputPrice:  testutil.TestPtrFloat64(1e-6),
		Intervals:   []domain.PricingInterval{{MinTokens: 100000, InputPrice: testutil.TestPtrFloat64(2e-6)}},
	}}}
	group.CompileModelPricingIndex()

	require.Empty(t, group.ModelPricing[0].Intervals)
	require.Same(t, &group.ModelPricing[0], group.ModelPricingFor("claude-sonnet-4"))
}

func TestCalculateCostUnifiedVideoUsesContinuousUnits(t *testing.T) {
	price := 0.07
	group := &domain.Group{ID: 100, LongContextPricingEnabled: true, ModelPricing: []domain.ChannelModelPricing{{
		Models:          []string{"grok-imagine-video"},
		BillingMode:     domain.BillingModeVideo,
		PerRequestPrice: &price,
	}}}
	group.CompileModelPricingIndex()
	bs := newTestBillingServiceForResolver()
	resolver := appbilling.NewModelPricingResolver(nil, bs)

	cost, err := bs.CalculateCostUnified(appbilling.CostInput{
		Ctx: context.Background(), Model: "grok-imagine-video", Group: group,
		UsageUnits: 15, RateMultiplier: 2, Resolver: resolver,
	})
	require.NoError(t, err)
	require.InDelta(t, 1.05, cost.TotalCost, 1e-12)
	require.InDelta(t, 2.10, cost.ActualCost, 1e-12)
	require.Equal(t, string(domain.BillingModeVideo), cost.BillingMode)
}

func TestInclusiveLongContextThreshold(t *testing.T) {
	bs := appbilling.NewBillingServiceWithFallbackPrices(nil, nil)
	pricing := &domain.ModelPricing{
		InputPricePerToken: 1e-6, LongContextInputThreshold: 200000,
		LongContextThresholdInclusive: true, LongContextInputMultiplier: 2, LongContextOutputMultiplier: 2,
	}
	require.True(t, bs.ShouldApplySessionLongContextPricing(domain.UsageTokens{InputTokens: 200000}, pricing))
	pricing.LongContextThresholdInclusive = false
	require.False(t, bs.ShouldApplySessionLongContextPricing(domain.UsageTokens{InputTokens: 200000}, pricing))
}
