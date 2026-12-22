package billing

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

var claude52FallbackPricing = &LiteLLMModelPricing{
	InputCostPerToken:                   8e-6,
	OutputCostPerToken:                  40e-6,
	CacheCreationInputTokenCost:         10e-6,
	CacheCreationInputTokenCostAbove1hr: 16e-6,
	CacheReadInputTokenCost:             0.2e-6,
	LiteLLMProvider:                     "anthropic",
	Mode:                                "chat",
	SupportsPromptCaching:               true,
}

func (s *BillingService) initClaude52FallbackPricing() {
	for _, model := range []string{"claude-fable-5-2", "claude-mythos-5-2"} {
		s.fallbackPrices[model] = &domain.ModelPricing{
			InputPricePerToken:         claude52FallbackPricing.InputCostPerToken,
			OutputPricePerToken:        claude52FallbackPricing.OutputCostPerToken,
			CacheCreationPricePerToken: claude52FallbackPricing.CacheCreationInputTokenCost,
			CacheCreation5mPrice:       claude52FallbackPricing.CacheCreationInputTokenCost,
			CacheCreation1hPrice:       claude52FallbackPricing.CacheCreationInputTokenCostAbove1hr,
			CacheReadPricePerToken:     claude52FallbackPricing.CacheReadInputTokenCost,
			SupportsCacheBreakdown:     true,
		}
	}
}
