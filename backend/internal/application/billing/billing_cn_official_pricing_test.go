//go:build unit

package billing

import (
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestCNOfficialFallbackPricing(t *testing.T) {
	svc := NewBillingService(&config.Config{}, nil)
	cases := []struct {
		model         string
		input, output float64
		cacheRead     float64
	}{
		{"glm-4.5v", 0.60e-6, 1.80e-6, 0.11e-6},
		{"glm-4.6v", 0.30e-6, 0.90e-6, 0.05e-6},
		{"glm-4.6v-flash", 0, 0, 0},
		{"zhipu/GLM-4.6V-FlashX", 0.04e-6, 0.40e-6, 0.004e-6},
		{"glm-5.3-flashx-legal", 0.37e-6, 1.25e-6, 0.075e-6},
		{"kimi-for-coding-highspeed", 1.90e-6, 8e-6, 0.38e-6},
		{"MiniMax-M4", 0.80e-6, 3.10e-6, 0.05e-6},
		{"minimax/MiniMax-M4-Highspeed", 1.60e-6, 6.20e-6, 0.10e-6},
		{"glm-5.4", 1.4e-6, 4.4e-6, 0.26e-6},
		{"glm-5.3-flashx", 0.37e-6, 1.25e-6, 0.075e-6},
		{"glm-5.3-flash", 0.15e-6, 0.5e-6, 0.03e-6},
		{"glm-5.3", 1.4e-6, 4.4e-6, 0.26e-6},
		{"kimi-k3.1-pro", 2e-6, 10e-6, 0.20e-6},
		{"k3.1-pro", 2e-6, 10e-6, 0.20e-6},
		{"kimi-k3.1-pro-highspeed", 4e-6, 20e-6, 0.20e-6},
		{"kimi-k3", 3e-6, 15e-6, 0.30e-6},
		{"kimi-k2.7-code", 0.95e-6, 4e-6, 0.19e-6},
		{"kimi-k2.7-code-highspeed", 1.90e-6, 8e-6, 0.38e-6},
		{"kimi-k2.6", 0.95e-6, 4e-6, 0.16e-6},
		{"MiniMax-M3.1-Flash", 0.15e-6, 0.60e-6, 0.015e-6},
		{"MiniMax-M3", 0.30e-6, 1.20e-6, 0.06e-6},
	}
	for _, tc := range cases {
		t.Run(tc.model, func(t *testing.T) {
			p := svc.GetFallbackPricing(tc.model)
			require.NotNil(t, p)
			require.InDelta(t, tc.input, p.InputPricePerToken, 1e-15)
			require.InDelta(t, tc.output, p.OutputPricePerToken, 1e-15)
			require.InDelta(t, tc.cacheRead, p.CacheReadPricePerToken, 1e-15)
		})
	}
}

func TestMiniMaxM3OfficialTiers(t *testing.T) {
	svc := NewBillingService(&config.Config{}, nil)
	p := svc.GetFallbackPricing("minimax-m3")
	require.NotNil(t, p)
	require.InDelta(t, 0.45e-6, p.InputPricePerTokenPriority, 1e-15)
	require.InDelta(t, 1.80e-6, p.OutputPricePerTokenPriority, 1e-15)
	require.InDelta(t, 0.09e-6, p.CacheReadPricePerTokenPriority, 1e-15)
	require.False(t, svc.ShouldApplySessionLongContextPricing(domain.UsageTokens{InputTokens: 512_000}, p))
	require.True(t, svc.ShouldApplySessionLongContextPricing(domain.UsageTokens{InputTokens: 500_000, CacheReadTokens: 12_001}, p))
}

func TestDeepSeekPeakSkipsConfiguredHolidays(t *testing.T) {
	// 2026-10-01 is a Thursday; 02:00 UTC is inside the official peak window.
	at := time.Date(2026, 10, 1, 2, 0, 0, 0, time.UTC)
	require.Equal(t, 2.0, NewBillingService(&config.Config{}, nil).deepseekPeakMultiplier(at))

	cfg := &config.Config{}
	cfg.Pricing.DeepSeekOffPeakDates = []string{"2026-10-01"}
	svc := NewBillingService(cfg, nil)
	require.Equal(t, 1.0, svc.deepseekPeakMultiplier(at))
	require.Equal(t, 2.0, svc.deepseekPeakMultiplier(at.AddDate(0, 0, 1)))
}

func TestKimiK3OneHourCacheWriteRate(t *testing.T) {
	svc := NewBillingService(&config.Config{}, nil)
	for model, want := range map[string]float64{"kimi-k3.1-pro": 4, "kimi-k3.1-pro-highspeed": 8, "kimi-k3": 6} {
		cost, err := svc.CalculateCost(model, domain.UsageTokens{CacheCreationTokens: 1_000_000, CacheCreation1hTokens: 1_000_000}, 1)
		require.NoError(t, err)
		require.InDelta(t, want, cost.CacheCreationCost, 1e-9, model)
	}
}

func TestLegacyMarginalLongContextDoesNotStackCatalogLadder(t *testing.T) {
	svc := NewBillingService(&config.Config{}, nil)
	cost, err := svc.CalculateCostWithLongContext("grok-4.5", domain.UsageTokens{InputTokens: 500_000}, 1, 200_000, 2)
	require.NoError(t, err)
	require.InDelta(t, 200_000*2e-6+300_000*2e-6*2, cost.ActualCost, 1e-9)
}

func TestKimiK31PreviewHasNoImplicitFallback(t *testing.T) {
	svc := NewBillingService(&config.Config{}, nil)
	_, err := svc.GetModelPricing("kimi-k3.1-pro-preview")
	require.ErrorIs(t, err, ErrModelPricingUnavailable)
	require.Empty(t, cnyOfficialPricingKey("kimi-k3.1-pro-preview"))
	require.True(t, domain.IsKimiK31Model("kimi/kimi-k3.1-pro-highspeed"))
	require.False(t, domain.IsKimiK31Model("kimi-k3.1-pro-preview"))
}
