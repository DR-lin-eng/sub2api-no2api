//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/stretchr/testify/require"
)

func TestDeepseekPricingSyncProRetainsProRates(t *testing.T) {
	bs := newTestBillingService()
	cutoff := time.Date(2026, 9, 14, 4, 0, 0, 0, time.UTC)
	for _, model := range []string{"deepseek-v4-pro", "deepseek-v4-pro-0813"} {
		for _, at := range []time.Time{cutoff.Add(-time.Second), cutoff, cutoff.Add(40 * 24 * time.Hour)} {
			pricing, err := bs.GetModelPricingAt(model, at)
			require.NoError(t, err)
			require.InDelta(t, appbilling.DeepseekProOffPeakInputPrice, pricing.InputPricePerToken, 1e-15)
			require.InDelta(t, appbilling.DeepseekProOffPeakOutputPrice, pricing.OutputPricePerToken, 1e-15)
			require.InDelta(t, appbilling.DeepseekProOffPeakCacheRead, pricing.CacheReadPricePerToken, 1e-15)
		}
	}
}

func TestDeepseekPricingSyncPeakMultiplierAndCustomPriceBoundary(t *testing.T) {
	bs := newTestBillingService()
	resolver := appbilling.NewModelPricingResolver(nil, bs)
	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	offPeak := time.Date(2026, 9, 14, 12, 0, 0, 0, time.UTC)
	peak := time.Date(2026, 9, 14, 6, 0, 0, 0, time.UTC)

	offPeakCost, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-flash", Tokens: tokens,
		RateMultiplier: 1, Resolver: resolver, PricingAt: offPeak,
	})
	require.NoError(t, err)
	peakCost, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-flash", Tokens: tokens,
		RateMultiplier: 1, Resolver: resolver, PricingAt: peak,
	})
	require.NoError(t, err)
	require.InDelta(t, offPeakCost.TotalCost*2, peakCost.TotalCost, 1e-12)

	custom := &ResolvedPricing{
		Mode:   BillingModeToken,
		Source: PricingSourceGroup,
		BasePricing: &ModelPricing{
			InputPricePerToken: 1e-6, OutputPricePerToken: 2e-6, CacheReadPricePerToken: 4e-7,
		},
	}
	customCost, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-flash", Tokens: tokens,
		RateMultiplier: 1, Resolver: resolver, Resolved: custom, PricingAt: peak,
	})
	require.NoError(t, err)
	require.InDelta(t, 1000*1e-6+500*2e-6+1000*4e-7, customCost.TotalCost, 1e-12)
}

func TestDeepseekPricingSyncResourceCatalog(t *testing.T) {
	for _, model := range []string{
		"deepseek-flash",
		"deepseek-v4-flash",
		"deepseek-v4-flash-vision-exp",
		"deepseek-v4-pro",
	} {
		pricing, err := newTestBillingService().GetModelPricing(model)
		require.NoError(t, err)
		require.NotNil(t, pricing)
	}
}

func TestDeepseekGroupCanDisableOfficialPeakPricing(t *testing.T) {
	bs := newTestBillingService()
	resolver := appbilling.NewModelPricingResolver(nil, bs)
	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	offPeak := time.Date(2026, 9, 14, 12, 0, 0, 0, time.UTC)
	peak := time.Date(2026, 9, 14, 6, 0, 0, 0, time.UTC)
	cost := func(group *Group, at time.Time) float64 {
		out, err := bs.CalculateCostUnified(CostInput{
			Ctx: context.Background(), Model: "deepseek-flash", Tokens: tokens,
			RateMultiplier: 1, Resolver: resolver, Group: group, PricingAt: at,
		})
		require.NoError(t, err)
		return out.TotalCost
	}
	base := cost(&Group{DeepSeekPeakPricingEnabled: true}, offPeak)
	require.InDelta(t, base*2, cost(&Group{DeepSeekPeakPricingEnabled: true}, peak), 1e-12)
	require.InDelta(t, base, cost(&Group{DeepSeekPeakPricingEnabled: false}, peak), 1e-12)
}
