package billing

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// cnyOfficialPrices holds the Chinese providers' RMB list prices (yuan per
// token). When the gateway setting cn_model_cny_pricing_enabled is on, these
// numbers are billed as-is with no currency conversion. DeepSeek peak hours
// still apply on top (2x).
var cnyOfficialPrices = map[string]*domain.ModelPricing{
	// DeepSeek (off-peak prices)
	"deepseek-flash":  cnyTokenPricing(1, 4, 0.02),
	"deepseek-v4-pro": cnyTokenPricing(4.5, 13.5, 0.15),
	// Zhipu (bigmodel.cn). GLM-5.4 has no pay-as-you-go price; billed as GLM-5.3.
	"glm-5.3":        cnyTokenPricing(8, 28, 2),
	"glm-5.3-flash":  cnyTokenPricing(0.8, 2.8, 0.23),
	"glm-5.3-flashx": cnyTokenPricing(2, 7, 0.57),
	"glm-5.2":        cnyTokenPricing(8, 28, 2),
	"glm-5.1": withCNYLongContext(cnyTokenPricing(6, 24, 1.3),
		32_000, true, 8.0/6.0, 28.0/24.0),
	// Kimi (platform.moonshot.cn)
	"kimi-k3.1-pro":            cnyKimiK3Pricing(13, 68, 1.3),
	"kimi-k3.1-pro-highspeed":  cnyKimiK3Pricing(26, 136, 1.3),
	"kimi-k3":                  cnyKimiK3Pricing(20, 100, 2),
	"kimi-k2.7-code":           cnyTokenPricing(6.5, 27, 1.3),
	"kimi-k2.7-code-highspeed": cnyTokenPricing(13, 54, 2.6),
	"kimi-k2.6":                cnyTokenPricing(6.5, 27, 1.1),
	// MiniMax (platform.minimaxi.com); priority tier is 1.5x standard.
	"minimax-m3": withCNYLongContext(withCNYPriority(cnyTokenPricing(2.1, 8.4, 0.42), 1.5),
		minimaxM3LongContextInputThreshold, false, 2, 2),
	"minimax-m3.1-flash": cnyTokenPricing(1, 4, 0.1),
}

func cnyTokenPricing(inputPerMTok, outputPerMTok, cacheReadPerMTok float64) *domain.ModelPricing {
	return &domain.ModelPricing{
		InputPricePerToken:     inputPerMTok * 1e-6,
		OutputPricePerToken:    outputPerMTok * 1e-6,
		CacheReadPricePerToken: cacheReadPerMTok * 1e-6,
	}
}

func cnyKimiK3Pricing(inputPerMTok, outputPerMTok, cacheReadPerMTok float64) *domain.ModelPricing {
	pricing := cnyTokenPricing(inputPerMTok, outputPerMTok, cacheReadPerMTok)
	pricing.CacheCreationPricePerToken = pricing.InputPricePerToken
	pricing.CacheCreation5mPrice = pricing.InputPricePerToken
	pricing.CacheCreation1hPrice = pricing.InputPricePerToken * 2
	pricing.SupportsCacheBreakdown = true
	return pricing
}

func withCNYPriority(pricing *domain.ModelPricing, multiplier float64) *domain.ModelPricing {
	pricing.InputPricePerTokenPriority = pricing.InputPricePerToken * multiplier
	pricing.OutputPricePerTokenPriority = pricing.OutputPricePerToken * multiplier
	pricing.CacheReadPricePerTokenPriority = pricing.CacheReadPricePerToken * multiplier
	return pricing
}

func withCNYLongContext(pricing *domain.ModelPricing, threshold int, inclusive bool, inputMultiplier, outputMultiplier float64) *domain.ModelPricing {
	pricing.LongContextInputThreshold = threshold
	pricing.LongContextThresholdInclusive = inclusive
	pricing.LongContextInputMultiplier = inputMultiplier
	pricing.LongContextOutputMultiplier = outputMultiplier
	return pricing
}

// SetCNYPricingSource connects the gateway setting that selects RMB list
// prices for Chinese provider models. Without a source USD prices are used.
func (s *BillingService) SetCNYPricingSource(enabled func() bool) {
	if s != nil {
		s.cnyPricingEnabled = enabled
	}
}

// cnyOfficialPricing returns the RMB list price for a Chinese provider model
// when the setting is on. Token prices written by pricing.override_file replace
// only the fields they set.
func (s *BillingService) cnyOfficialPricing(modelLower string) *domain.ModelPricing {
	if s == nil || s.cnyPricingEnabled == nil {
		return nil
	}
	key := cnyOfficialPricingKey(modelLower)
	if key == "" || !s.cnyPricingEnabled() {
		return nil
	}
	card := cnyOfficialPrices[key]
	if s.pricingService != nil {
		if catalog := s.pricingService.GetModelPricing(modelLower); catalog != nil {
			if o := catalog.priceOverrides; o.Input || o.Output || o.CacheRead {
				cloned := *card
				if o.Input {
					cloned.InputPricePerToken = catalog.InputCostPerToken
				}
				if o.Output {
					cloned.OutputPricePerToken = catalog.OutputCostPerToken
				}
				if o.CacheRead {
					cloned.CacheReadPricePerToken = catalog.CacheReadInputTokenCost
				}
				if card.InputPricePerTokenPriority > 0 && card.InputPricePerToken > 0 {
					withCNYPriority(&cloned, card.InputPricePerTokenPriority/card.InputPricePerToken)
				}
				cloned.PriceOverrides = o
				return &cloned
			}
		}
	}
	return card
}

// CNYOfficialPricing returns the RMB list price billed for model, or nil when
// the model bills in USD (setting off, no RMB price, or an override file entry).
func (s *BillingService) CNYOfficialPricing(model string) *domain.ModelPricing {
	return s.cnyOfficialPricing(strings.ToLower(strings.TrimSpace(model)))
}

func cnyOfficialPricingKey(modelLower string) string {
	contains := func(names ...string) bool {
		for _, name := range names {
			if strings.Contains(modelLower, name) {
				return true
			}
		}
		return false
	}
	switch {
	case contains("deepseek-v4-pro"):
		return "deepseek-v4-pro"
	case strings.HasPrefix(modelLower, "deepseek-") || contains("deepseek-v4-flash"):
		return "deepseek-flash"
	case contains("glm-5.4"):
		return "glm-5.3"
	case contains("glm-5.3-flashx", "glm-5.3flashx"):
		return "glm-5.3-flashx"
	case contains("glm-5.3-flash", "glm-5.3flash"):
		return "glm-5.3-flash"
	case contains("glm-5.3"):
		return "glm-5.3"
	case contains("glm-5.2"):
		return "glm-5.2"
	case contains("glm-5.1"):
		return "glm-5.1"
	case contains("kimi-for-coding"):
		return ""
	case contains("k3.1-pro-highspeed", "k3-1-pro-highspeed"):
		return "kimi-k3.1-pro-highspeed"
	case contains("k3.1-pro", "k3-1-pro"):
		return "kimi-k3.1-pro"
	case modelLower == "kimi-k3" || strings.HasSuffix(modelLower, "/kimi-k3") ||
		modelLower == "k3" || modelLower == "k3-256k" ||
		strings.HasSuffix(modelLower, "/k3") || strings.HasSuffix(modelLower, "/k3-256k"):
		return "kimi-k3"
	case contains("kimi-k2.7-code-highspeed", "kimi-k2-7-code-highspeed"):
		return "kimi-k2.7-code-highspeed"
	case contains("kimi-k2.7-code", "kimi-k2-7-code"):
		return "kimi-k2.7-code"
	case contains("kimi-k2.6", "kimi-k2-6"):
		return "kimi-k2.6"
	case contains("minimax-m3.1-flash", "minimax-m3-1-flash"):
		return "minimax-m3.1-flash"
	case contains("minimax-m3"):
		return "minimax-m3"
	default:
		return ""
	}
}
