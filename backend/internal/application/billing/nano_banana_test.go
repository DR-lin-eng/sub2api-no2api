package billing

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/stretchr/testify/require"
)

func TestNanoBananaStandardPricing(t *testing.T) {
	svc := NewBillingService(nil, nil)
	for size, price := range map[string]float64{"1K": 0.0336, "2K": 0.0504, "4K": 0.113, "8K": 0.3402, "7680x4320": 0.3402} {
		cost := svc.CalculateImageCost("models/gemini-nano-banana-3", size, 2, nil, 0.5)
		require.InDelta(t, price, cost.ActualCost, 1e-10)
	}
	free := 0.0
	require.Zero(t, svc.CalculateImageCost("gemini-nano-banana-3", "8K", 1, &ImagePriceConfig{Price8K: &free}, 1).ActualCost)
	cost, err := svc.CalculateCost("gemini-nano-banana-3", domain.UsageTokens{InputTokens: 100, OutputTokens: 30, ImageOutputTokens: 20}, 1)
	require.NoError(t, err)
	require.InDelta(t, 100*1.5e-6+10*7.5e-6+20*30e-6, cost.ActualCost, 1e-12)
}
