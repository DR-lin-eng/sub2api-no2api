package gemini

import (
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestGeminiNeonFallbackBillingByServiceTier(t *testing.T) {
	svc := appbilling.NewBillingService(&config.Config{}, nil)
	tokens := domain.UsageTokens{InputTokens: 1_000_000, OutputTokens: 1_000_000, CacheReadTokens: 1_000_000}

	tests := []struct {
		name        string
		serviceTier string
		input       float64
		output      float64
		cacheRead   float64
	}{
		{name: "standard", input: 3, output: 15, cacheRead: 0.15},
		{name: "priority", serviceTier: "priority", input: 5.4, output: 27, cacheRead: 0.27},
		{name: "flex", serviceTier: "flex", input: 1.5, output: 7.5, cacheRead: 0.075},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cost, err := svc.CalculateCostWithServiceTier("gemini-4-neon", tokens, 1, tt.serviceTier)
			require.NoError(t, err)
			require.InDelta(t, tt.input, cost.InputCost, 1e-12)
			require.InDelta(t, tt.output, cost.OutputCost, 1e-12)
			require.InDelta(t, tt.cacheRead, cost.CacheReadCost, 1e-12)
			require.InDelta(t, tt.input+tt.output+tt.cacheRead, cost.TotalCost, 1e-12)
		})
	}
}
