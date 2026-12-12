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

func TestGPT63OfficialPricesAcrossSourcesAndContextBoundary(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "resources", "model-pricing", "model_prices_and_context_window.json"))
	require.NoError(t, err)
	catalog, err := (&PricingService{}).ParsePricingData(data)
	require.NoError(t, err)
	for _, model := range []string{"gpt-6.3-astra", "gpt-6.3-astra-healthcare"} {
		for _, source := range []string{"static", "dynamic-fallback", "bundled"} {
			t.Run(model+"/"+source, func(t *testing.T) {
				var ps *PricingService
				if source != "static" {
					ps = &PricingService{pricingData: map[string]*LiteLLMModelPricing{}}
					if source == "bundled" {
						ps.pricingData = catalog
					}
				}
				svc := NewBillingService(&config.Config{}, ps)
				for _, alias := range []string{model, "openai/" + model + "-max", model + "-2026-12-11"} {
					price, err := svc.GetModelPricing(alias)
					require.NoError(t, err)
					require.InDelta(t, 8e-6, price.InputPricePerToken, 1e-15)
					require.InDelta(t, 40e-6, price.OutputPricePerToken, 1e-15)
					require.InDelta(t, .4e-6, price.CacheReadPricePerToken, 1e-15)
					require.InDelta(t, 10e-6, price.CacheCreationPricePerToken, 1e-15)
					for _, size := range []int{272000, 272001} {
						for _, tier := range []struct {
							name   string
							factor float64
						}{{"default", 1}, {"fast", 2}, {"priority", 2}} {
							tokens := domain.UsageTokens{InputTokens: size - 300, CacheReadTokens: 100, CacheCreationTokens: 200, CacheCreation30mTokens: 80, CacheCreation12hTokens: 120, OutputTokens: 10}
							cost, err := svc.CalculateCostWithServiceTier(alias, tokens, .25, tier.name)
							require.NoError(t, err)
							in, out := 1.0, 1.0
							if size > 272000 {
								in, out = 2, 1.5
							}
							want := (float64(tokens.InputTokens)*8e-6*in + 100*.4e-6*in + 80*10e-6*in + 120*20e-6*in + 10*40e-6*out) * tier.factor
							require.InDelta(t, want, cost.TotalCost, 1e-10)
							require.InDelta(t, want*.25, cost.ActualCost, 1e-10)
							require.Equal(t, size > 272000, cost.LongContextBillingApplied)
						}
					}
				}
			})
		}
	}
}
func TestGPT63ExplicitCatalogAndUnknownModels(t *testing.T) {
	exact := &LiteLLMModelPricing{InputCostPerToken: 3e-6, OutputCostPerToken: 9e-6, CacheCreationInputTokenCost: 4e-6, CacheReadInputTokenCost: .3e-6, Mode: "chat", LiteLLMProvider: "openai"}
	ps := &PricingService{pricingData: map[string]*LiteLLMModelPricing{"gpt-6.3-astra": exact}}
	svc := NewBillingService(&config.Config{}, ps)
	p, err := svc.GetModelPricing("gpt-6.3-astra")
	require.NoError(t, err)
	require.Equal(t, 3e-6, p.InputPricePerToken)
	require.Equal(t, 3e-6, exact.InputCostPerToken, "policy must not mutate configured catalog")
	for _, model := range []string{"gpt-6.3-sol", "gpt-6.3-astra-unknown", "gpt-6.3-astra-healthcare-unknown"} {
		_, err := svc.GetModelPricing(model)
		require.Error(t, err, model)
	}
}
