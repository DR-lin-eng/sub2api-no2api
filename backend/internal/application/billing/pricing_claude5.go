package billing

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

var (
	claudeSonnet5FallbackPricing = &LiteLLMModelPricing{
		InputCostPerToken:                   2e-6,
		OutputCostPerToken:                  10e-6,
		CacheCreationInputTokenCost:         2.5e-6,
		CacheCreationInputTokenCostAbove1hr: 4e-6,
		CacheReadInputTokenCost:             0.2e-6,
		LiteLLMProvider:                     "anthropic",
		Mode:                                "chat",
		SupportsPromptCaching:               true,
	}
	claudeFable51FallbackPricing = &LiteLLMModelPricing{
		InputCostPerToken:                   10e-6,
		OutputCostPerToken:                  50e-6,
		CacheCreationInputTokenCost:         12.5e-6,
		CacheCreationInputTokenCostAbove1hr: 20e-6,
		CacheReadInputTokenCost:             0.25e-6,
		LiteLLMProvider:                     "anthropic",
		Mode:                                "chat",
		SupportsPromptCaching:               true,
	}
	claudeFable50FallbackPricing = &LiteLLMModelPricing{
		InputCostPerToken:                   10e-6,
		OutputCostPerToken:                  50e-6,
		CacheCreationInputTokenCost:         12.5e-6,
		CacheCreationInputTokenCostAbove1hr: 20e-6,
		CacheReadInputTokenCost:             1e-6,
		LiteLLMProvider:                     "anthropic",
		Mode:                                "chat",
		SupportsPromptCaching:               true,
	}
)

// normalizeClaude5ModelID strips common provider prefixes and reasoning/date/version
// suffixes so minor versions (e.g. claude-fable-5-20) never match claude-fable-5.
func normalizeClaude5ModelID(model string) string {
	id := strings.ToLower(strings.TrimSpace(model))
	id = strings.TrimPrefix(id, "models/")
	if slash := strings.IndexByte(id, '/'); slash >= 0 {
		id = strings.TrimPrefix(strings.TrimSpace(id[slash+1:]), "models/")
	}
	for _, prefix := range []string{"us.", "eu.", "apac.", "jp.", "au.", "us-gov.", "global."} {
		id = strings.TrimPrefix(id, prefix)
	}
	id = strings.TrimPrefix(id, "anthropic.")
	if at := strings.IndexByte(id, '@'); at >= 0 {
		id = id[:at]
	}
	for {
		previous := id
		for _, suffix := range []string{"-thinking", "-high", "-medium", "-low", "-v1:0", "-v1"} {
			id = strings.TrimSuffix(id, suffix)
		}
		if len(id) >= 9 && id[len(id)-9] == '-' {
			digits := true
			for _, c := range id[len(id)-8:] {
				if c < '0' || c > '9' {
					digits = false
					break
				}
			}
			if digits {
				id = id[:len(id)-9]
			}
		}
		if id == previous {
			break
		}
	}
	return id
}

// claude5PricingID returns the canonical pricing key for Claude 5.0 / 5.1 models
// (evaluated after claude55PricingID and claude52PricingID so 5.5 and 5.2 take precedence).
func claude5PricingID(model string) string {
	switch normalizeClaude5ModelID(model) {
	case "claude-fable-5-1", "claude-fable-5.1":
		return "claude-fable-5-1"
	case "claude-mythos-5-1", "claude-mythos-5.1":
		return "claude-mythos-5-1"
	case "claude-fable-5", "claude-fable-5-0", "claude-fable-5.0":
		return "claude-fable-5"
	case "claude-mythos-5", "claude-mythos-5-0", "claude-mythos-5.0":
		return "claude-mythos-5"
	case "claude-sonnet-5", "claude-sonnet-5-0", "claude-sonnet-5.0":
		return "claude-sonnet-5"
	default:
		return ""
	}
}

func claude5FallbackCard(id string) *LiteLLMModelPricing {
	switch id {
	case "claude-sonnet-5":
		return claudeSonnet5FallbackPricing
	case "claude-fable-5-1", "claude-mythos-5-1":
		return claudeFable51FallbackPricing
	case "claude-fable-5", "claude-mythos-5":
		return claudeFable50FallbackPricing
	default:
		return nil
	}
}

func (s *BillingService) initClaude5FallbackPricing() {
	for _, id := range []string{
		"claude-sonnet-5",
		"claude-fable-5-1", "claude-mythos-5-1",
		"claude-fable-5", "claude-mythos-5",
	} {
		card := claude5FallbackCard(id)
		s.fallbackPrices[id] = &domain.ModelPricing{
			InputPricePerToken:         card.InputCostPerToken,
			OutputPricePerToken:        card.OutputCostPerToken,
			CacheCreationPricePerToken: card.CacheCreationInputTokenCost,
			CacheCreation5mPrice:       card.CacheCreationInputTokenCost,
			CacheCreation1hPrice:       card.CacheCreationInputTokenCostAbove1hr,
			CacheReadPricePerToken:     card.CacheReadInputTokenCost,
			SupportsCacheBreakdown:     true,
		}
	}
}
