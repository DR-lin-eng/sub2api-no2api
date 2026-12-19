package billing

import (
	"net/url"
	"path"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
)

// correctDefaultCatalogPricing applies narrow official standard-price corrections
// to the default feed only. Custom feeds and pinned revisions keep their explicit prices.
func (s *PricingService) correctDefaultCatalogPricing(data map[string]*LiteLLMModelPricing) {
	if s == nil || s.cfg == nil {
		return
	}
	u, err := url.Parse(strings.TrimSpace(s.cfg.Pricing.RemoteURL))
	if err != nil || u.Scheme != "https" || u.Host != "raw.githubusercontent.com" || u.RawQuery != "" {
		return
	}
	switch path.Clean(u.Path) {
	case "/Wei-Shaw/model-price-repo/main/model_prices_and_context_window.json",
		"/Wei-Shaw/model-price-repo/refs/heads/main/model_prices_and_context_window.json":
	default:
		return
	}

	correctGeminiNonPromotionalPricing(data)
	correctExpiredGPT56SolPromoPricing(data)
	correctDefaultCatalogMismatches(data)
}

// correctExpiredGPT56SolPromoPricing upgrades stale 4/20 promotional gpt-5.6-sol
// cards from the default feed back to official standard rates (5/30/0.50/6.25).
func correctExpiredGPT56SolPromoPricing(data map[string]*LiteLLMModelPricing) {
	p := data["gpt-5.6-sol"]
	if p == nil || p.LiteLLMProvider != "openai" ||
		p.InputCostPerToken != 4e-6 || p.OutputCostPerToken != 20e-6 ||
		p.CacheReadInputTokenCost != 0.4e-6 || p.CacheCreationInputTokenCost != 5e-6 ||
		p.InputCostPerTokenPriority != 8e-6 || p.OutputCostPerTokenPriority != 40e-6 ||
		p.CacheReadInputTokenCostPriority != 0.8e-6 || p.CacheCreationInputTokenCostPriority != 10e-6 {
		return
	}
	current := openAIGPT56SolFallbackPricing
	p.InputCostPerToken = current.InputCostPerToken
	p.OutputCostPerToken = current.OutputCostPerToken
	p.CacheReadInputTokenCost = current.CacheReadInputTokenCost
	p.CacheCreationInputTokenCost = current.CacheCreationInputTokenCost
	p.InputCostPerTokenPriority = current.InputCostPerTokenPriority
	p.OutputCostPerTokenPriority = current.OutputCostPerTokenPriority
	p.CacheReadInputTokenCostPriority = current.CacheReadInputTokenCostPriority
	p.CacheCreationInputTokenCostPriority = current.CacheCreationInputTokenCostPriority
	logger.LegacyPrintf("service.pricing", "%s", "[Pricing] Corrected default catalog GPT-5.6 Sol expired promotional rates to official standard rates")
}

func correctGeminiNonPromotionalPricing(data map[string]*LiteLLMModelPricing) {
	corrected := false
	for _, name := range []string{"gemini-3.6-flash", "gemini-3.7-flash", "gemini-3.8-flash"} {
		p := data[name]
		if p == nil || (p.LiteLLMProvider != "gemini" && p.LiteLLMProvider != "vertex_ai-language-models") ||
			p.InputCostPerToken != 0.75e-6 || p.OutputCostPerToken != 3.75e-6 ||
			p.CacheReadInputTokenCost != 0.075e-6 {
			continue
		}
		p.InputCostPerToken = 1.5e-6
		p.OutputCostPerToken = 7.5e-6
		p.CacheReadInputTokenCost = 0.15e-6
		if p.InputCostPerTokenPriority == 1.35e-6 && p.OutputCostPerTokenPriority == 6.75e-6 && p.CacheReadInputTokenCostPriority == 0.135e-6 {
			p.InputCostPerTokenPriority, p.OutputCostPerTokenPriority, p.CacheReadInputTokenCostPriority = 2.7e-6, 13.5e-6, 0.27e-6
		}
		corrected = true
	}

	for _, tts := range []struct {
		name             string
		output, priority float64
	}{{"gemini-3.8-flash-tts", 9e-6, 16.2e-6}, {"gemini-3.8-flash-lite-tts", 6e-6, 10.8e-6}} {
		p := data[tts.name]
		if p == nil || p.LiteLLMProvider != "gemini" || p.InputCostPerToken != 0.5e-6 || p.OutputCostPerToken != tts.output {
			continue
		}
		p.InputCostPerToken, p.OutputCostPerToken = 1e-6, 2*tts.output
		if p.InputCostPerTokenPriority == 0.9e-6 && p.OutputCostPerTokenPriority == tts.priority {
			p.InputCostPerTokenPriority, p.OutputCostPerTokenPriority = 1.8e-6, 2*tts.priority
		}
		corrected = true
	}

	for _, name := range []string{"gemini-4-argon", "gemini-4-carbon"} {
		p := data[name]
		if p == nil || p.LiteLLMProvider != "gemini" ||
			p.InputCostPerToken != 2e-6 || p.OutputCostPerToken != 10e-6 ||
			p.CacheReadInputTokenCost != 0.1e-6 {
			continue
		}
		p.InputCostPerToken = 4e-6
		p.OutputCostPerToken = 20e-6
		p.CacheReadInputTokenCost = 0.2e-6
		if p.InputCostPerTokenPriority == 3.6e-6 && p.OutputCostPerTokenPriority == 18e-6 &&
			p.CacheReadInputTokenCostPriority == 0.18e-6 {
			p.InputCostPerTokenPriority = 7.2e-6
			p.OutputCostPerTokenPriority = 36e-6
			p.CacheReadInputTokenCostPriority = 0.36e-6
		}
		corrected = true
	}
	if corrected {
		logger.LegacyPrintf("service.pricing", "%s", "[Pricing] Corrected default Gemini promo cards to standard rates")
	}
}

// correctDefaultCatalogMismatches patches audited stale upstream cards on the
// default feed so remote refreshes do not reintroduce known pricing drift.
func correctDefaultCatalogMismatches(data map[string]*LiteLLMModelPricing) {
	corrected := false

	if p := data["gpt-realtime-2"]; p != nil && p.LiteLLMProvider == "openai" &&
		p.InputCostPerToken == 4e-6 && p.OutputCostPerToken == 16e-6 {
		p.OutputCostPerToken = 24e-6
		corrected = true
	}

	if p := data["gemini-2.5-flash-preview-tts"]; p != nil &&
		p.InputCostPerToken == 0.3e-6 && p.OutputCostPerToken == 2.5e-6 {
		p.InputCostPerToken = 0.5e-6
		p.OutputCostPerToken = 10e-6
		corrected = true
	}

	if p := data["gemini-2.5-pro-preview-tts"]; p != nil &&
		p.InputCostPerToken == 1.25e-6 && p.OutputCostPerToken == 10e-6 {
		p.InputCostPerToken = 1e-6
		p.OutputCostPerToken = 20e-6
		corrected = true
	}

	for _, name := range []string{
		"gemini-2.5-flash-native-audio",
		"gemini-2.5-flash-native-audio-latest",
		"gemini-2.5-flash-native-audio-preview-09-2025",
		"gemini-2.5-flash-native-audio-preview-12-2025",
		"gemini-live-2.5-flash-preview-native-audio-09-2025",
	} {
		p := data[name]
		if p == nil || p.InputCostPerToken != 0.3e-6 ||
			(p.OutputCostPerToken != 2.5e-6 && p.OutputCostPerToken != 2e-6) {
			continue
		}
		p.InputCostPerToken = 0.5e-6
		p.OutputCostPerToken = 2e-6
		corrected = true
	}

	if p := data["gemini-3.1-flash-lite-image"]; p != nil &&
		p.InputCostPerToken == 0.3e-6 && p.OutputCostPerToken == 2.5e-6 {
		p.InputCostPerToken = 0.25e-6
		p.OutputCostPerToken = 1.5e-6
		corrected = true
	}

	if corrected {
		logger.LegacyPrintf("service.pricing", "%s", "[Pricing] Corrected default catalog stale OpenAI/Gemini model rates")
	}
}
