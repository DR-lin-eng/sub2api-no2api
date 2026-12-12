package billing

import "github.com/DR-lin-eng/sub2api-no2api/internal/domain"

// Reviewed 2026-12-12 against OpenAI's Standard/Fast and long-context tables.
// 6.3 has no Ultrafast card; keep it separate from the 6.2 promotion policy.
func (s *BillingService) initGPT63FallbackPricing() {
	s.fallbackPrices["gpt-6.3-astra"] = &domain.ModelPricing{
		InputPricePerToken:                 8e-6,
		InputPricePerTokenPriority:         16e-6,
		OutputPricePerToken:                40e-6,
		OutputPricePerTokenPriority:        80e-6,
		CacheCreationPricePerToken:         10e-6,
		CacheCreationPricePerTokenPriority: 20e-6,
		CacheReadPricePerToken:             0.4e-6,
		CacheReadPricePerTokenPriority:     0.8e-6,
		LongContextInputThreshold:          openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:         openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:        openAIGPT54LongContextOutputMultiplier,
	}
	healthcare63 := *s.fallbackPrices["gpt-6.3-astra"]
	s.fallbackPrices["gpt-6.3-astra-healthcare"] = &healthcare63
}
