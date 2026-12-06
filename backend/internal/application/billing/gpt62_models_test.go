//go:build unit

package billing

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestGPT62OfficialPricingSourcesAndContextBoundary(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "resources", "model-pricing", "model_prices_and_context_window.json"))
	require.NoError(t, err)
	catalog, err := (&PricingService{}).ParsePricingData(data)
	require.NoError(t, err)
	for _, model := range []string{"gpt-6.2-astra", "gpt-6.2-sol"} {
		require.InDelta(t, 2.0, catalog[model].LongContextInputCostMultiplier, 1e-15)
		require.InDelta(t, 1.5, catalog[model].LongContextOutputCostMultiplier, 1e-15)
	}
	for _, tc := range []struct {
		model                           string
		input, output, cacheRead, write float64
	}{
		{"gpt-6.2-astra", 8e-6, 40e-6, 0.4e-6, 10e-6},
		{"gpt-6.2-sol", 2e-6, 10e-6, 0.1e-6, 2.5e-6},
	} {
		for _, source := range []string{"static", "dynamic-fallback", "bundled"} {
			t.Run(tc.model+"/"+source, func(t *testing.T) {
				var ps *PricingService
				if source != "static" {
					ps = &PricingService{pricingData: map[string]*LiteLLMModelPricing{}}
					if source == "bundled" {
						ps.pricingData = catalog
					}
				}
				svc := NewBillingService(&config.Config{}, ps)
				price, err := svc.GetModelPricing("openai/" + tc.model + "-max")
				require.NoError(t, err)
				require.InDelta(t, tc.input, price.InputPricePerToken, 1e-15)
				require.InDelta(t, tc.output, price.OutputPricePerToken, 1e-15)
				require.InDelta(t, tc.cacheRead, price.CacheReadPricePerToken, 1e-15)
				require.InDelta(t, tc.write, price.CacheCreationPricePerToken, 1e-15)
				for _, contextSize := range []int{272000, 272001} {
					for _, tier := range []struct {
						name   string
						factor float64
					}{{"default", 1}, {"fast", 2}, {"priority", 2}} {
						tokens := domain.UsageTokens{InputTokens: contextSize - 300, CacheReadTokens: 100, CacheCreationTokens: 200, OutputTokens: 10}
						cost, err := svc.CalculateCostWithServiceTier(tc.model, tokens, 0.25, tier.name)
						require.NoError(t, err)
						inputFactor, outputFactor := 1.0, 1.0
						if contextSize > 272000 {
							inputFactor, outputFactor = 2, 1.5
						}
						want := ((float64(tokens.InputTokens)*tc.input+100*tc.cacheRead+200*tc.write)*inputFactor + 10*tc.output*outputFactor) * tier.factor
						require.InDelta(t, want, cost.TotalCost, 1e-12)
						require.InDelta(t, want*0.25, cost.ActualCost, 1e-12)
						require.Equal(t, contextSize > 272000, cost.LongContextBillingApplied)
					}
				}
			})
		}
	}
}
