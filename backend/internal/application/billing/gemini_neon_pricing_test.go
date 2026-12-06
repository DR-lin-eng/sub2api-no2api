package billing

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDefaultPricingIncludesGeminiNeonOfficialRates(t *testing.T) {
	data, err := os.ReadFile("../../../resources/model-pricing/model_prices_and_context_window.json")
	require.NoError(t, err)

	pricingSvc := &PricingService{}
	cards, err := pricingSvc.ParsePricingData(data)
	require.NoError(t, err)
	pricingSvc.pricingData = cards

	pricing := pricingSvc.GetModelPricing("gemini-4-neon")
	require.NotNil(t, pricing)
	require.Equal(t, "gemini", pricing.LiteLLMProvider)
	require.InDelta(t, 3e-6, pricing.InputCostPerToken, 1e-15)
	require.InDelta(t, 15e-6, pricing.OutputCostPerToken, 1e-15)
	require.InDelta(t, 0.15e-6, pricing.CacheReadInputTokenCost, 1e-15)
	require.InDelta(t, 5.4e-6, pricing.InputCostPerTokenPriority, 1e-15)
	require.InDelta(t, 27e-6, pricing.OutputCostPerTokenPriority, 1e-15)
	require.InDelta(t, 0.27e-6, pricing.CacheReadInputTokenCostPriority, 1e-15)

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &raw))
	var card map[string]any
	require.NoError(t, json.Unmarshal(raw["gemini-4-neon"], &card))
	require.Equal(t, float64(1_048_576), card["max_input_tokens"])
	require.Equal(t, float64(65_536), card["max_output_tokens"])
	require.Equal(t, float64(65_536), card["max_tokens"])
}
