package billing

import (
	"os"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestGeminiHeliumBilling(t *testing.T) {
	cfg := &config.Config{}
	cfg.Pricing.FallbackFile = "../../../resources/model-pricing/model_prices_and_context_window.json"
	svc := NewPricingService(cfg, nil)
	cards, _, err := svc.buildPricingData([]byte(`{"old":{"input_cost_per_token":1}}`), true)
	require.NoError(t, err)
	svc.pricingData = cards
	for _, source := range []*PricingService{nil, svc} {
		billing := NewBillingService(cfg, source)
		for _, model := range []string{"gemini-helium", "models/gemini-helium", "projects/p/locations/global/publishers/google/models/gemini-helium", "gemini-4-helium"} {
			for tier, scale := range map[string]float64{"": 1, "priority": 1.8, "flex": 0.5} {
				cost, err := billing.CalculateCostWithServiceTier(model, domain.UsageTokens{InputTokens: 100000, OutputTokens: 10000, CacheReadTokens: 200000}, 1, tier)
				require.NoError(t, err)
				require.InDelta(t, 0.24*scale, cost.TotalCost, 1e-12, model+" "+tier)
			}
		}
	}
	require.Nil(t, NewBillingService(cfg, nil).GetFallbackPricing("gemini-helium-unknown"))
	require.Same(t, cards["gemini-helium"], svc.GetIdentifiedModelPricing("models/gemini-4-helium"))
	override := &LiteLLMModelPricing{InputCostPerToken: 9e-6}
	cards["gemini-4-helium"] = override
	require.Same(t, override, svc.GetModelPricing("gemini-4-helium"))
	require.Same(t, override, svc.GetIdentifiedModelPricing("gemini-4-helium"))
	for id, prices := range map[string][2]float64{
		"gemini-live-1": {0.75, 4.5}, "gemini-live-duplex-1": {1.5, 7.5},
		"gemini-transcribe-1": {1.25, 7.5}, "gemini-transcribe-live-1": {2.5, 15},
		"gemini-4-live-translate": {3.5, 21}, "gemini-decision-2": {0.1, 0},
		"gemini-nano-banana-3": {1.5, 7.5}, "gemini-omni-1.2-flash": {1.5, 9},
		"gemini-3.8-flash-lite-tts": {1, 6}, "gemini-3.8-flash-tts": {1, 9},
	} {
		p := cards[id]
		require.NotNil(t, p, id)
		require.InDelta(t, prices[0], p.InputCostPerToken*1e6, 1e-10, id)
		require.InDelta(t, prices[1], p.OutputCostPerToken*1e6, 1e-10, id)
	}
	require.Equal(t, 30e-6, cards["gemini-nano-banana-3"].OutputCostPerImageToken)
}

func TestGeminiDefaultFeedPriorityAndSpeechPreserveOverrides(t *testing.T) {
	const base = "https://raw.githubusercontent.com/Wei-Shaw/model-price-repo/"
	body := []byte(`{
	"gemini-3.8-flash":{"litellm_provider":"gemini","input_cost_per_token":7.5e-7,"output_cost_per_token":3.75e-6,"cache_read_input_token_cost":7.5e-8,"input_cost_per_token_priority":1.35e-6,"output_cost_per_token_priority":6.75e-6,"cache_read_input_token_cost_priority":1.35e-7},
	"gemini-3.8-flash-lite-tts":{"litellm_provider":"gemini","input_cost_per_token":5e-7,"output_cost_per_token":6e-6,"input_cost_per_token_priority":9e-7,"output_cost_per_token_priority":1.08e-5},
	"gemini-helium":{"litellm_provider":"gemini","input_cost_per_token":1.1e-6,"output_cost_per_token":8e-6}}`)
	for url, scale := range map[string]float64{base + "main/model_prices_and_context_window.json": 2, base + "abc123/model_prices_and_context_window.json": 1, "https://example.com/custom": 1} {
		cfg := &config.Config{}
		cfg.Pricing.RemoteURL = url
		cfg.Pricing.OverrideFile = t.TempDir() + "/override.json"
		require.NoError(t, os.WriteFile(cfg.Pricing.OverrideFile, []byte(`{"gemini-3.8-flash-lite-tts":{"output_cost_per_token":0.000007}}`), 0600))
		cards, _, err := NewPricingService(cfg, nil).buildPricingData(body, true)
		require.NoError(t, err)
		require.Equal(t, 1.1e-6, cards["gemini-helium"].InputCostPerToken)
		require.Equal(t, 1.35e-6*scale, cards["gemini-3.8-flash"].InputCostPerTokenPriority)
		require.Equal(t, 1.35e-7*scale, cards["gemini-3.8-flash"].CacheReadInputTokenCostPriority)
		p := cards["gemini-3.8-flash-lite-tts"]
		require.Equal(t, 5e-7*scale, p.InputCostPerToken)
		require.Equal(t, 1.08e-5*scale, p.OutputCostPerTokenPriority)
		require.Equal(t, 7e-6, p.OutputCostPerToken)
	}
}
