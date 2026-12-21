package gateway

import (
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func tokenImageRateMultiplier(apiKey *domain.APIKey, imageMultiplier float64) *float64 {
	if apiKey == nil || apiKey.Group == nil || !apiKey.Group.ImageRateIndependent {
		return nil
	}
	return &imageMultiplier
}

func resolveVideoRateMultiplier(apiKey *domain.APIKey, effectiveGroupMultiplier float64) float64 {
	if apiKey != nil && apiKey.Group != nil && apiKey.Group.VideoRateIndependent {
		if apiKey.Group.VideoRateMultiplier < 0 {
			return 0
		}
		return apiKey.Group.VideoRateMultiplier
	}
	return effectiveGroupMultiplier
}

// Keep text-only token bills at the text multiplier even for an image model.
func imageUsageHasIndependentRate(key *domain.APIKey, cost *appbilling.CostBreakdown) bool {
	return cost == nil || cost.BillingMode != string(domain.BillingModeToken) || (key != nil && key.Group != nil && key.Group.ImageRateIndependent && (cost.ImageInputCost > 0 || cost.ImageOutputCost > 0))
}
