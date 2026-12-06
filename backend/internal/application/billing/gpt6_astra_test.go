package billing

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestGPT6AstraPricingServiceStaticFallback(t *testing.T) {
	svc := &PricingService{pricingData: map[string]*LiteLLMModelPricing{
		"gpt-5.1-codex": {InputCostPerToken: 1.25e-6},
	}}
	pricing := svc.GetModelPricing("openai/gpt6_astra")
	require.NotNil(t, pricing)
	require.InDelta(t, 10e-6, pricing.InputCostPerToken, 1e-12)
	require.InDelta(t, 50e-6, pricing.OutputCostPerToken, 1e-12)
	require.InDelta(t, 12.5e-6, pricing.CacheCreationInputTokenCost, 1e-12)
	require.InDelta(t, 1e-6, pricing.CacheReadInputTokenCost, 1e-12)
	require.Nil(t, svc.GetModelPricing("gpt-6"))
	require.Nil(t, svc.GetModelPricing("gpt-6-orion"))
	require.Nil(t, svc.GetModelPricing("gpt6_orion"))
}

func TestGPT6AstraBundledPricingCatalog(t *testing.T) {
	path := filepath.Join("..", "..", "..", "resources", "model-pricing", "model_prices_and_context_window.json")
	data, err := os.ReadFile(path)
	require.NoError(t, err)

	pricingSvc := &PricingService{}
	catalog, err := pricingSvc.ParsePricingData(data)
	require.NoError(t, err)
	pricing := catalog["gpt-6-astra"]
	require.NotNil(t, pricing)
	require.InDelta(t, 10e-6, pricing.InputCostPerToken, 1e-12)
	require.InDelta(t, 20e-6, pricing.InputCostPerTokenPriority, 1e-12)
	require.InDelta(t, 50e-6, pricing.OutputCostPerToken, 1e-12)
	require.InDelta(t, 100e-6, pricing.OutputCostPerTokenPriority, 1e-12)
	require.InDelta(t, 12.5e-6, pricing.CacheCreationInputTokenCost, 1e-12)
	require.InDelta(t, 25e-6, pricing.CacheCreationInputTokenCostPriority, 1e-12)
	require.InDelta(t, 1e-6, pricing.CacheReadInputTokenCost, 1e-12)
	require.InDelta(t, 2e-6, pricing.CacheReadInputTokenCostPriority, 1e-12)
	require.Equal(t, 272000, pricing.LongContextInputTokenThreshold)

	pricingSvc.pricingData = catalog
	billingSvc := NewBillingService(&config.Config{}, pricingSvc)
	require.True(t, billingSvc.HasIdentifiedTokenPricing("gpt-6-astra"))

	var raw map[string]struct {
		MaxInputTokens             int      `json:"max_input_tokens"`
		MaxOutputTokens            int      `json:"max_output_tokens"`
		Endpoints                  []string `json:"supported_endpoints"`
		Modalities                 []string `json:"supported_modalities"`
		SupportsMaxReasoningEffort bool     `json:"supports_max_reasoning_effort"`
		SupportsPDFInput           bool     `json:"supports_pdf_input"`
	}
	require.NoError(t, json.Unmarshal(data, &raw))
	entry, ok := raw["gpt-6-astra"]
	require.True(t, ok)
	require.Equal(t, 922000, entry.MaxInputTokens)
	require.Equal(t, 128000, entry.MaxOutputTokens)
	require.ElementsMatch(t, []string{"/v1/responses", "/v1/chat/completions", "/v1/batch"}, entry.Endpoints)
	require.ElementsMatch(t, []string{"text", "image"}, entry.Modalities)
	require.True(t, entry.SupportsMaxReasoningEffort)
	require.False(t, entry.SupportsPDFInput)
}
