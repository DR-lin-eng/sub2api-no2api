package billing

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// channelServiceTierMultiplierOverride returns the channel-configured tier
// multiplier for serviceTier, if any. Channel prices are Standard prices, so the
// override replaces the default tier multiplier on the final cost.
func ChannelServiceTierMultiplierOverride(serviceTier string, pricing *domain.ModelPricing) (float64, bool) {
	if pricing == nil {
		return 0, false
	}
	var override *float64
	switch NormalizeBillingServiceTier(serviceTier) {
	case "priority":
		override = pricing.FastMultiplierOverride
	case "flex":
		override = pricing.FlexMultiplierOverride
	case "ultrafast":
		override = pricing.UltrafastMultiplierOverride
	}
	if override == nil || *override <= 0 {
		return 0, false
	}
	return *override, true
}

func ApplyChannelServiceTierMultipliers(pricing *domain.ModelPricing, fast, flex, ultrafast *float64) {
	if pricing == nil {
		return
	}
	pricing.FastMultiplierOverride = fast
	pricing.FlexMultiplierOverride = flex
	pricing.UltrafastMultiplierOverride = ultrafast
}

const (
	openAIGPT54LongContextInputThreshold   = 272000
	openAIGPT54LongContextInputMultiplier  = 2.0
	openAIGPT54LongContextOutputMultiplier = 1.5
)

func NormalizeBillingServiceTier(serviceTier string) string {
	normalized := strings.ToLower(strings.TrimSpace(serviceTier))
	if normalized == "fast" {
		return "priority"
	}
	return normalized
}

func usePriorityServiceTierPricing(serviceTier string, pricing *domain.ModelPricing) bool {
	if pricing == nil || NormalizeBillingServiceTier(serviceTier) != "priority" {
		return false
	}
	return pricing.InputPricePerTokenPriority > 0 || pricing.OutputPricePerTokenPriority > 0 ||
		pricing.CacheCreationPricePerTokenPriority > 0 || pricing.CacheReadPricePerTokenPriority > 0
}

func serviceTierCostMultiplier(serviceTier string) float64 {
	switch NormalizeBillingServiceTier(serviceTier) {
	case "priority":
		return 2.0
	case "flex":
		return 0.5
	default:
		return 1.0
	}
}
