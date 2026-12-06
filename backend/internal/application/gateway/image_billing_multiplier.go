package gateway

import (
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
