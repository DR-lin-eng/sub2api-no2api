package billing

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDefaultCatalogGeminiFlashCardsUseStandardRates(t *testing.T) {
	data, err := os.ReadFile("../../../resources/model-pricing/model_prices_and_context_window.json")
	require.NoError(t, err)

	pricingSvc := &PricingService{}
	cards, err := pricingSvc.ParsePricingData(data)
	require.NoError(t, err)
	pricingSvc.pricingData = cards

	for _, model := range []string{"gemini-3.7-flash", "gemini-3.8-flash"} {
		pricing := pricingSvc.GetIdentifiedModelPricing(model)
		require.NotNil(t, pricing)
		require.InDelta(t, 1.5e-6, pricing.InputCostPerToken, 1e-15)
		require.InDelta(t, 7.5e-6, pricing.OutputCostPerToken, 1e-15)
		require.InDelta(t, 0.15e-6, pricing.CacheReadInputTokenCost, 1e-15)
	}
}
