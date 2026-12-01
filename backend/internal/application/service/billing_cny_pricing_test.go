//go:build unit

package service

import (
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestCNYOfficialPricingToggle(t *testing.T) {
	enabled := true
	svc := NewBillingService(&config.Config{}, nil)
	svc.SetCNYPricingSource(func() bool { return enabled })

	cases := []struct {
		model             string
		input, cacheRead  float64
		output            float64
		usdInput, usdOuts float64
	}{
		{"deepseek-flash", 1, 0.02, 4, 0.15, 0.60},
		{"deepseek-v4-pro", 4.5, 0.15, 13.5, 0.66, 1.98},
		{"glm-5.3-flashx", 2, 0.57, 7, 0.37, 1.25},
		{"glm-5.4", 8, 2, 28, 1.4, 4.4},
		{"kimi-k3.1-pro", 13, 1.3, 68, 2, 10},
		{"kimi-k2.6", 6.5, 1.1, 27, 0.95, 4},
		{"MiniMax-M3", 2.1, 0.42, 8.4, 0.30, 1.20},
		{"MiniMax-M3.1-Flash", 1, 0.1, 4, 0.15, 0.60},
	}
	for _, tc := range cases {
		enabled = true
		pricing, err := svc.GetModelPricing(tc.model)
		require.NoError(t, err, tc.model)
		require.InDelta(t, tc.input*1e-6, pricing.InputPricePerToken, 1e-12, tc.model)
		require.InDelta(t, tc.output*1e-6, pricing.OutputPricePerToken, 1e-12, tc.model)
		require.InDelta(t, tc.cacheRead*1e-6, pricing.CacheReadPricePerToken, 1e-12, tc.model)

		enabled = false
		pricing, err = svc.GetModelPricing(tc.model)
		require.NoError(t, err, tc.model)
		require.InDelta(t, tc.usdInput*1e-6, pricing.InputPricePerToken, 1e-12, tc.model)
		require.InDelta(t, tc.usdOuts*1e-6, pricing.OutputPricePerToken, 1e-12, tc.model)
	}

	enabled = true
	kimi, err := svc.GetModelPricing("kimi-k3.1-pro")
	require.NoError(t, err)
	require.True(t, kimi.SupportsCacheBreakdown)
	require.InDelta(t, 26e-6, kimi.CacheCreation1hPrice, 1e-12)

	minimax, err := svc.GetModelPricing("MiniMax-M3")
	require.NoError(t, err)
	require.InDelta(t, 3.15e-6, minimax.InputPricePerTokenPriority, 1e-12)
	require.Equal(t, minimaxM3LongContextInputThreshold, minimax.LongContextInputThreshold)

	glm5, err := svc.GetModelPricing("glm-5")
	require.NoError(t, err)
	require.InDelta(t, 1e-6, glm5.InputPricePerToken, 1e-12, "models without an RMB list price keep USD")
}

func TestCNYOfficialPricingDefaultsOffWithoutSource(t *testing.T) {
	svc := NewBillingService(&config.Config{}, nil)
	pricing, err := svc.GetModelPricing("deepseek-flash")
	require.NoError(t, err)
	require.InDelta(t, 0.15e-6, pricing.InputPricePerToken, 1e-12)
}

func TestCNYOfficialPricingSurvivesDeepSeekDefaultRatePolicy(t *testing.T) {
	enabled := true
	svc := NewBillingService(&config.Config{}, nil)
	svc.SetCNYPricingSource(func() bool { return enabled })
	saturday := time.Date(2026, 12, 5, 4, 0, 0, 0, time.UTC)

	pricing, err := svc.GetModelPricing("deepseek-v4-pro")
	require.NoError(t, err)
	forced := svc.applyModelSpecificPricingPolicyEx("deepseek-v4-pro", pricing, true, saturday)
	require.InDelta(t, 4.5e-6, forced.InputPricePerToken, 1e-12)
	require.InDelta(t, 13.5e-6, forced.OutputPricePerToken, 1e-12)
	require.InDelta(t, 0.15e-6, forced.CacheReadPricePerToken, 1e-12)

	enabled = false
	forced = svc.applyModelSpecificPricingPolicyEx("deepseek-v4-pro", pricing, true, saturday)
	require.InDelta(t, 0.66e-6, forced.InputPricePerToken, 1e-12)
}

func TestCNYPricingRefreshCannotOverwriteSavedValue(t *testing.T) {
	svc := &SettingService{}
	gen := svc.cnyPricingGen.Load()
	svc.publishCNYPricing(false)
	require.False(t, svc.storeCNYPricingIfCurrent(gen, true))
	require.False(t, svc.cnyPricingCache.Load().value)
}

func TestCNYOverrideRecomputesPriorityPrices(t *testing.T) {
	ps := &PricingService{pricingData: map[string]*LiteLLMModelPricing{
		"minimax-m3": {InputCostPerToken: 3e-6, priceOverrides: tokenPriceOverrides{input: true}},
	}}
	svc := NewBillingService(&config.Config{}, ps)
	svc.SetCNYPricingSource(func() bool { return true })

	p := svc.CNYOfficialPricing("MiniMax-M3")
	require.NotNil(t, p)
	require.InDelta(t, 3e-6, p.InputPricePerToken, 1e-12)
	require.InDelta(t, 4.5e-6, p.InputPricePerTokenPriority, 1e-12)
	require.InDelta(t, 8.4e-6*1.5, p.OutputPricePerTokenPriority, 1e-12)
}
