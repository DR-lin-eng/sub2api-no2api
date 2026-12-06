package billing

import (
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// March 1, 2027 00:00 Pacific is 08:00 UTC (before the daylight-saving switch).
var gpt62UltrafastPromotionEnd = time.Date(2027, time.March, 1, 8, 0, 0, 0, time.UTC)

// Attach the policy to a copy so dynamic/channel price snapshots stay immutable.
// Other models keep their existing behavior until an official card is available.
func applyOpenAIUltrafastPricingPolicy(model string, pricing *domain.ModelPricing, pricingAt time.Time) *domain.ModelPricing {
	if pricing == nil || (!domain.IsOpenAIGPT6AstraModel(model) && !domain.IsOpenAIGPT61SolModel(model) && !domain.IsOpenAIGPT62Model(model)) {
		return pricing
	}
	cloned := *pricing
	cloned.UltrafastCostMultiplier = 6
	if domain.IsOpenAIGPT62Model(model) && pricingAt.Before(gpt62UltrafastPromotionEnd) {
		cloned.UltrafastCostMultiplier = 3
	}
	return &cloned
}
