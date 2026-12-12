package billing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/httpbody"
	"github.com/stretchr/testify/require"
)

// Stale promotional gpt-5.6-sol card (4/20) that expired and must be corrected
// back to official standard 5/30/0.50/6.25 rates on the default feed.
const solExpiredPromoCatalog = `{
	"gpt-5.6-sol": {
		"input_cost_per_token": 0.000004,
		"output_cost_per_token": 0.000020,
		"cache_read_input_token_cost": 0.0000004,
		"cache_creation_input_token_cost": 0.000005,
		"input_cost_per_token_priority": 0.000008,
		"output_cost_per_token_priority": 0.000040,
		"cache_read_input_token_cost_priority": 0.0000008,
		"cache_creation_input_token_cost_priority": 0.000010,
		"litellm_provider": "openai",
		"mode": "chat",
		"supports_prompt_caching": true
	},
	"gpt-5.5": {"input_cost_per_token": 0.000005, "output_cost_per_token": 0.000030}
}`

const geminiPromotionalCatalog = `{
  "gemini-3.7-flash": {
    "input_cost_per_token": 0.00000075,
    "output_cost_per_token": 0.00000375,
    "cache_read_input_token_cost": 0.000000075,
    "litellm_provider": "gemini"
  },
  "gemini-3.8-flash": {
    "input_cost_per_token": 0.00000075,
    "output_cost_per_token": 0.00000375,
    "cache_read_input_token_cost": 0.000000075,
    "litellm_provider": "gemini"
  },
  "gemini-4-argon": {
    "input_cost_per_token": 0.000002,
    "input_cost_per_token_priority": 0.0000036,
    "output_cost_per_token": 0.00001,
    "output_cost_per_token_priority": 0.000018,
    "cache_read_input_token_cost": 0.0000001,
    "cache_read_input_token_cost_priority": 0.00000018,
    "litellm_provider": "gemini"
  },
  "gemini-4-carbon": {
    "input_cost_per_token": 0.000002,
    "input_cost_per_token_priority": 0.0000036,
    "output_cost_per_token": 0.00001,
    "output_cost_per_token_priority": 0.000018,
    "cache_read_input_token_cost": 0.0000001,
    "cache_read_input_token_cost_priority": 0.00000018,
    "litellm_provider": "gemini"
  }
}`

type solCatalogRemote struct {
	body []byte
}

func (r *solCatalogRemote) FetchPricingJSON(context.Context, string) ([]byte, error) {
	return r.body, nil
}

func (r *solCatalogRemote) FetchHashText(context.Context, string) (string, error) {
	hash := sha256.Sum256(r.body)
	return hex.EncodeToString(hash[:]), nil
}

func TestPricingService_SolStandardRatesSurviveCatalogRefreshAndRestart(t *testing.T) {
	for _, remoteURL := range []string{
		"https://raw.githubusercontent.com/Wei-Shaw/model-price-repo/main/model_prices_and_context_window.json",
		"https://raw.githubusercontent.com/Wei-Shaw/model-price-repo/refs/heads/main//model_prices_and_context_window.json",
	} {
		t.Run(remoteURL, func(t *testing.T) {
			cfg := &config.Config{Pricing: config.PricingConfig{
				RemoteURL: remoteURL,
				DataDir:   t.TempDir(),
			}}
			remote := &solCatalogRemote{body: []byte(solExpiredPromoCatalog)}
			svc := NewPricingService(cfg, remote)
			for _, phase := range []string{"download", "refresh", "restart"} {
				t.Run(phase, func(t *testing.T) {
					if phase == "restart" {
						svc = NewPricingService(cfg, remote)
						require.NoError(t, svc.LoadPricingData(svc.GetPricingFilePath()))
					} else {
						require.NoError(t, svc.downloadPricingData())
					}
					cached, err := os.ReadFile(svc.GetPricingFilePath())
					require.NoError(t, err)
					require.Equal(t, remote.body, cached, "raw cache and synchronization hash stay paired")
					hash := sha256.Sum256(cached)
					require.Equal(t, hex.EncodeToString(hash[:]), svc.localHash)
					pricing := svc.GetIdentifiedModelPricing("gpt-5.6-sol")
					require.NotNil(t, pricing)
					require.InDelta(t, 5e-6, pricing.InputCostPerToken, 1e-12)
					require.InDelta(t, 30e-6, pricing.OutputCostPerToken, 1e-12)
					require.InDelta(t, 5e-6, svc.GetModelPricing("gpt-5.5").InputCostPerToken, 1e-12)
					billing := NewBillingService(cfg, svc)
					for _, model := range []string{"gpt-5.6-sol", "gpt-5.6", "openai/gpt-5.6-sol"} {
						p, err := billing.GetModelPricing(model)
						require.NoError(t, err)
						assertGPT56FallbackPricing(t, p, 5e-6, 0.5e-6, 6.25e-6, 30e-6)
						for _, tier := range []struct {
							name  string
							scale float64
						}{{"", 1}, {"fast", 2}, {"priority", 2}, {"flex", 0.5}} {
							cost, err := billing.CalculateCostWithServiceTier(model, domain.UsageTokens{
								InputTokens: 700, CacheCreationTokens: 200, CacheReadTokens: 100, OutputTokens: 50,
							}, 1, tier.name)
							require.NoError(t, err)
							// 700*5e-6 + 200*6.25e-6 + 100*0.5e-6 + 50*30e-6 = 0.0035 + 0.00125 + 0.00005 + 0.0015 = 0.0063
							require.InDelta(t, 0.0063*tier.scale, cost.TotalCost, 1e-12, "model=%s tier=%s", model, tier.name)
						}
					}
				})
			}
		})
	}
}

func TestPricingService_SolStandardPreservesCustomAndUpdatedCatalogs(t *testing.T) {
	for _, tc := range []struct {
		name, remoteURL string
		input           float64
	}{
		{"custom source", "https://pricing.example.test/models.json", 4e-6},
		{"local-only source", "", 4e-6},
		{"pinned source", "https://raw.githubusercontent.com/Wei-Shaw/model-price-repo/1234567/model_prices_and_context_window.json", 4e-6},
		{"changed upstream rate", "https://raw.githubusercontent.com/Wei-Shaw/model-price-repo/main/model_prices_and_context_window.json", 3e-6},
		{"already-standard upstream rate", "https://raw.githubusercontent.com/Wei-Shaw/model-price-repo/main/model_prices_and_context_window.json", 5e-6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var catalog map[string]map[string]any
			require.NoError(t, json.Unmarshal([]byte(solExpiredPromoCatalog), &catalog))
			catalog["gpt-5.6-sol"]["input_cost_per_token"] = tc.input
			body, err := json.Marshal(catalog)
			require.NoError(t, err)
			svc := NewPricingService(&config.Config{Pricing: config.PricingConfig{
				RemoteURL: tc.remoteURL, DataDir: t.TempDir(),
			}}, nil)
			require.NoError(t, os.WriteFile(svc.GetPricingFilePath(), body, 0600))
			require.NoError(t, svc.LoadPricingData(svc.GetPricingFilePath()))
			p := svc.GetModelPricing("gpt-5.6-sol")
			require.NotNil(t, p)
			require.InDelta(t, tc.input, p.InputCostPerToken, 1e-12)
			require.InDelta(t, 20e-6, p.OutputCostPerToken, 1e-12)
			require.InDelta(t, 10e-6, p.CacheCreationInputTokenCostPriority, 1e-12)
		})
	}
}

func TestPricingService_CorrectsDefaultGeminiPromoCardsToStandardRates(t *testing.T) {
	for _, remoteURL := range []string{
		"https://raw.githubusercontent.com/Wei-Shaw/model-price-repo/main/model_prices_and_context_window.json",
		"https://raw.githubusercontent.com/Wei-Shaw/model-price-repo/refs/heads/main//model_prices_and_context_window.json",
	} {
		t.Run(remoteURL, func(t *testing.T) {
			cfg := &config.Config{Pricing: config.PricingConfig{RemoteURL: remoteURL, DataDir: t.TempDir()}}
			svc := NewPricingService(cfg, nil)
			pricingFile := svc.GetPricingFilePath()
			require.NoError(t, os.WriteFile(pricingFile, []byte(geminiPromotionalCatalog), 0o600))
			require.NoError(t, svc.LoadPricingData(pricingFile))

			for _, model := range []string{"gemini-3.7-flash", "gemini-3.8-flash"} {
				pricing := svc.GetModelPricing(model)
				require.NotNil(t, pricing)
				require.InDelta(t, 1.5e-6, pricing.InputCostPerToken, 1e-15)
				require.InDelta(t, 7.5e-6, pricing.OutputCostPerToken, 1e-15)
				require.InDelta(t, 0.15e-6, pricing.CacheReadInputTokenCost, 1e-15)
			}

			for _, model := range []string{"gemini-4-argon", "gemini-4-carbon"} {
				pricing := svc.GetModelPricing(model)
				require.NotNil(t, pricing)
				require.InDelta(t, 4e-6, pricing.InputCostPerToken, 1e-15)
				require.InDelta(t, 20e-6, pricing.OutputCostPerToken, 1e-15)
				require.InDelta(t, 0.2e-6, pricing.CacheReadInputTokenCost, 1e-15)
				require.InDelta(t, 7.2e-6, pricing.InputCostPerTokenPriority, 1e-15)
				require.InDelta(t, 36e-6, pricing.OutputCostPerTokenPriority, 1e-15)
				require.InDelta(t, 0.36e-6, pricing.CacheReadInputTokenCostPriority, 1e-15)
			}
		})
	}
}

func TestPricingService_DoesNotChangeGeminiCardsOutsideDefaultFeed(t *testing.T) {
	for _, tc := range []struct {
		name      string
		remoteURL string
	}{
		{name: "custom feed", remoteURL: "https://pricing.example.test/models.json"},
		{name: "pinned feed", remoteURL: "https://raw.githubusercontent.com/Wei-Shaw/model-price-repo/1234567/model_prices_and_context_window.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{Pricing: config.PricingConfig{RemoteURL: tc.remoteURL, DataDir: t.TempDir()}}
			svc := NewPricingService(cfg, nil)
			pricingFile := svc.GetPricingFilePath()
			require.NoError(t, os.WriteFile(pricingFile, []byte(geminiPromotionalCatalog), 0o600))
			require.NoError(t, svc.LoadPricingData(pricingFile))

			pricing := svc.GetModelPricing("gemini-4-carbon")
			require.NotNil(t, pricing)
			require.InDelta(t, 2e-6, pricing.InputCostPerToken, 1e-15)
			require.InDelta(t, 10e-6, pricing.OutputCostPerToken, 1e-15)
			require.InDelta(t, 0.1e-6, pricing.CacheReadInputTokenCost, 1e-15)
		})
	}
}

func TestPricingService_CorrectsGeminiBaseCardWithoutPriorityFields(t *testing.T) {
	svc := NewPricingService(&config.Config{Pricing: config.PricingConfig{
		RemoteURL: "https://raw.githubusercontent.com/Wei-Shaw/model-price-repo/main/model_prices_and_context_window.json",
	}}, nil)
	data, err := svc.ParsePricingData([]byte(`{
		"gemini-4-argon": {
			"input_cost_per_token": 0.000002,
			"output_cost_per_token": 0.00001,
			"cache_read_input_token_cost": 0.0000001,
			"litellm_provider": "gemini"
		}
	}`))
	require.NoError(t, err)

	svc.correctDefaultCatalogPricing(data)

	pricing := data["gemini-4-argon"]
	require.NotNil(t, pricing)
	require.InDelta(t, 4e-6, pricing.InputCostPerToken, 1e-15)
	require.InDelta(t, 20e-6, pricing.OutputCostPerToken, 1e-15)
	require.InDelta(t, 0.2e-6, pricing.CacheReadInputTokenCost, 1e-15)
	require.Zero(t, pricing.InputCostPerTokenPriority)
}

func TestPricingService_CorrectsDefaultCatalogMismatchesAndShipsNewModels(t *testing.T) {
	svc := NewPricingService(&config.Config{Pricing: config.PricingConfig{
		RemoteURL: "https://raw.githubusercontent.com/Wei-Shaw/model-price-repo/main/model_prices_and_context_window.json",
	}}, nil)
	data, err := svc.ParsePricingData([]byte(`{
		"gpt-realtime-2": {"input_cost_per_token": 4e-6, "output_cost_per_token": 16e-6, "litellm_provider": "openai"},
		"gemini-2.5-flash-preview-tts": {"input_cost_per_token": 0.3e-6, "output_cost_per_token": 2.5e-6, "litellm_provider": "gemini"},
		"gemini-2.5-pro-preview-tts": {"input_cost_per_token": 1.25e-6, "output_cost_per_token": 10e-6, "litellm_provider": "vertex_ai-language-models"},
		"gemini-2.5-flash-native-audio-latest": {"input_cost_per_token": 0.3e-6, "output_cost_per_token": 2.5e-6, "litellm_provider": "gemini"},
		"gemini-3.1-flash-lite-image": {"input_cost_per_token": 0.3e-6, "output_cost_per_token": 2.5e-6, "litellm_provider": "vertex_ai-language-models"},
		"gemini-3.8-flash-tts": {"input_cost_per_token": 0.5e-6, "output_cost_per_token": 9e-6, "litellm_provider": "gemini"}
	}`))
	require.NoError(t, err)
	svc.correctDefaultCatalogPricing(data)

	require.InDelta(t, 24e-6, data["gpt-realtime-2"].OutputCostPerToken, 1e-15)
	require.InDelta(t, 0.5e-6, data["gemini-2.5-flash-preview-tts"].InputCostPerToken, 1e-15)
	require.InDelta(t, 10e-6, data["gemini-2.5-flash-preview-tts"].OutputCostPerToken, 1e-15)
	require.InDelta(t, 1e-6, data["gemini-2.5-pro-preview-tts"].InputCostPerToken, 1e-15)
	require.InDelta(t, 20e-6, data["gemini-2.5-pro-preview-tts"].OutputCostPerToken, 1e-15)
	require.InDelta(t, 0.5e-6, data["gemini-2.5-flash-native-audio-latest"].InputCostPerToken, 1e-15)
	require.InDelta(t, 2e-6, data["gemini-2.5-flash-native-audio-latest"].OutputCostPerToken, 1e-15)
	require.InDelta(t, 0.25e-6, data["gemini-3.1-flash-lite-image"].InputCostPerToken, 1e-15)
	require.InDelta(t, 1.5e-6, data["gemini-3.1-flash-lite-image"].OutputCostPerToken, 1e-15)
	require.InDelta(t, 1e-6, data["gemini-3.8-flash-tts"].InputCostPerToken, 1e-15)

	// Verify shipped local price catalog has all newly added models and retains retiring models for billing
	raw, err := os.ReadFile("../../../resources/model-pricing/model_prices_and_context_window.json")
	require.NoError(t, err)
	shipped, err := svc.ParsePricingData(raw)
	require.NoError(t, err)
	svc.pricingData = shipped
	billing := NewBillingService(&config.Config{}, svc)

	expected := []struct {
		model              string
		in, out, cacheRead float64
	}{
		{"gpt-5.6-sol", 5e-6, 30e-6, 0.5e-6},
		{"gpt-realtime-2", 4e-6, 24e-6, 0.4e-6},
		{"gpt-realtime-2.1", 4e-6, 24e-6, 0.4e-6},
		{"gpt-realtime-2.1-mini", 0.6e-6, 2.4e-6, 0.06e-6},
		{"chat-latest", 5e-6, 30e-6, 0.5e-6},
		{"gpt-6-cyber", 20e-6, 100e-6, 2e-6},
		{"gpt-6-rosalind", 10e-6, 50e-6, 1e-6},
		{"claude-sonnet-5", 2e-6, 10e-6, 0.2e-6},
		{"claude-fable-5-1", 10e-6, 50e-6, 0.25e-6},
		{"claude-mythos-5-1", 10e-6, 50e-6, 0.25e-6},
		{"claude-fable-5", 10e-6, 50e-6, 1e-6},
		{"claude-mythos-5", 10e-6, 50e-6, 1e-6},
		{"gemini-2.5-flash-preview-tts", 0.5e-6, 10e-6, 0},
		{"gemini-2.5-pro-preview-tts", 1e-6, 20e-6, 0.125e-6},
		{"gemini-2.5-flash-native-audio", 0.5e-6, 2e-6, 0},
		{"gemini-3.1-flash-lite-image", 0.25e-6, 1.5e-6, 0},
		{"gemini-3.5-flash-lite", 0.3e-6, 2.5e-6, 0.03e-6},
		{"gemini-3.8-flash", 1.5e-6, 7.5e-6, 0.15e-6},
		{"gemini-3.6-flash", 1.5e-6, 7.5e-6, 0.15e-6},
		{"gemini-3.8-flash-tts", 1e-6, 9e-6, 0},
		{"gemini-4-live", 0.75e-6, 4.5e-6, 0},
		{"nano-banana-2.1", 0.25e-6, 1.5e-6, 0},
	}
	for _, tc := range expected {
		p, err := billing.GetModelPricing(tc.model)
		require.NoError(t, err, "model=%s", tc.model)
		require.InDelta(t, tc.in, p.InputPricePerToken, 1e-15, "model=%s input", tc.model)
		require.InDelta(t, tc.out, p.OutputPricePerToken, 1e-15, "model=%s output", tc.model)
		if tc.cacheRead > 0 {
			require.InDelta(t, tc.cacheRead, p.CacheReadPricePerToken, 1e-15, "model=%s cacheRead", tc.model)
		}
	}
	// Retiring models remain billable
	for _, legacy := range []string{"gpt-4o", "gpt-5", "o3", "claude-sonnet-4-5-20250929", "claude-opus-4-5-20251101", "gemini-4-argon", "gemini-2.5-pro", "gemini-2.5-flash"} {
		_, err := billing.GetModelPricing(legacy)
		require.NoError(t, err, "retiring model %s must stay in billing catalog", legacy)
	}
}

type oversizedCatalog struct{ *solCatalogRemote }

func (oversizedCatalog) FetchPricingJSON(context.Context, string) ([]byte, error) {
	return nil, httpbody.ErrTooLarge
}

func TestPricingRefreshLimitPreservesWorkingCatalog(t *testing.T) {
	cfg := &config.Config{Pricing: config.PricingConfig{RemoteURL: "https://raw.githubusercontent.com/Wei-Shaw/model-price-repo/main/model_prices_and_context_window.json", DataDir: t.TempDir()}}
	remote := &solCatalogRemote{body: []byte(solExpiredPromoCatalog)}
	svc := NewPricingService(cfg, remote)
	require.NoError(t, svc.downloadPricingData())
	savedHash := svc.localHash
	before := svc.GetModelPricing("gpt-5.6-sol")
	require.NotNil(t, before)
	svc.remoteClient = oversizedCatalog{remote}
	require.ErrorIs(t, svc.downloadPricingData(), httpbody.ErrTooLarge)
	require.Equal(t, before, svc.GetModelPricing("gpt-5.6-sol"))
	require.Equal(t, savedHash, svc.localHash)
	raw, err := os.ReadFile(svc.GetPricingFilePath())
	require.NoError(t, err)
	require.Equal(t, remote.body, raw)
}
