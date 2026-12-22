package billing

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
)

// Keep a missing minor version out of the broad family matcher. A stale
// remote snapshot may contain only a custom rate for an older version.
func signedClaudeFallback(id string) *LiteLLMModelPricing {
	switch id {
	case "claude-fable-5-2", "claude-mythos-5-2":
		return claude52FallbackPricing
	case claude.Opus56:
		return claudeOpus56Fallback
	case claude.Sonnet56:
		return claudeSonnet56Fallback
	}
	return nil // 5.5 uses the existing BillingService fallback.
}

// https://platform.claude.com/docs/en/about-claude/pricing
var claudeOpus56Fallback = &LiteLLMModelPricing{
	InputCostPerToken: 4e-6, OutputCostPerToken: 20e-6,
	CacheCreationInputTokenCost: 5e-6, CacheCreationInputTokenCostAbove1hr: 8e-6, CacheReadInputTokenCost: .2e-6,
	InputCostPerTokenPriority: 8e-6, OutputCostPerTokenPriority: 40e-6,
	CacheCreationInputTokenCostPriority: 10e-6, CacheReadInputTokenCostPriority: .4e-6,
	LiteLLMProvider: "anthropic", Mode: "chat", SupportsPromptCaching: true,
}

var claudeSonnet56Fallback = &LiteLLMModelPricing{
	InputCostPerToken: 2e-6, OutputCostPerToken: 10e-6,
	CacheCreationInputTokenCost: 2.5e-6, CacheCreationInputTokenCostAbove1hr: 4e-6, CacheReadInputTokenCost: .1e-6,
	LiteLLMProvider: "anthropic", Mode: "chat", SupportsPromptCaching: true,
}

func (s *BillingService) initClaude55FallbackPricing() {
	s.fallbackPrices[claude.Opus56] = tokenPricingFromCatalog(claude.Opus56, claudeOpus56Fallback)
	s.fallbackPrices[claude.Sonnet56] = tokenPricingFromCatalog(claude.Sonnet56, claudeSonnet56Fallback)
	s.fallbackPrices["claude-opus-5-5"] = &domain.ModelPricing{
		InputPricePerToken: 4e-6, OutputPricePerToken: 20e-6,
		CacheCreationPricePerToken: 5e-6, CacheReadPricePerToken: .2e-6,
		InputPricePerTokenPriority: 8e-6, OutputPricePerTokenPriority: 40e-6,
		CacheCreationPricePerTokenPriority: 10e-6, CacheReadPricePerTokenPriority: .4e-6,
		CacheCreation5mPrice: 5e-6, CacheCreation1hPrice: 8e-6, SupportsCacheBreakdown: true,
	}
	s.fallbackPrices["claude-sonnet-5-5"] = &domain.ModelPricing{
		InputPricePerToken: 2e-6, OutputPricePerToken: 10e-6,
		CacheCreationPricePerToken: 2.5e-6, CacheReadPricePerToken: .1e-6,
		CacheCreation5mPrice: 2.5e-6, CacheCreation1hPrice: 4e-6, SupportsCacheBreakdown: true,
	}
	s.fallbackPrices["claude-haiku-5-5"] = &domain.ModelPricing{
		InputPricePerToken: .1e-6, OutputPricePerToken: .5e-6,
		CacheCreationPricePerToken: .125e-6, CacheReadPricePerToken: .01e-6,
		CacheCreation5mPrice: .125e-6, CacheCreation1hPrice: .2e-6, SupportsCacheBreakdown: true,
		LongContextInputThreshold: 100000, LongContextInputMultiplier: 5, LongContextOutputMultiplier: 5,
	}
}

// Only default provider rates gain the missing policy. Channel/interval prices
// retain their configured precedence and can disable model context pricing.
func applyHaiku55DefaultPolicy(model string, pricing *domain.ModelPricing, defaultRates bool) *domain.ModelPricing {
	if !defaultRates || !claude.IsHaiku55(model) {
		return pricing
	}
	cloned := *pricing
	if cloned.LongContextInputThreshold <= 0 {
		cloned.LongContextInputThreshold = 100000
	}
	if cloned.LongContextInputMultiplier <= 0 {
		cloned.LongContextInputMultiplier = 5
	}
	if cloned.LongContextOutputMultiplier <= 0 {
		cloned.LongContextOutputMultiplier = 5
	}
	return &cloned
}
