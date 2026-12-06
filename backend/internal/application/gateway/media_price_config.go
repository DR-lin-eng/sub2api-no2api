package gateway

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// imageCountBillingEnabled is opt-in; missing fields from old nodes remain false.
func imageCountBillingEnabled(apiKey *domain.APIKey) bool {
	return apiKey != nil && apiKey.Group != nil && apiKey.Group.ImageCountBilling
}

// Mixed Responses, Chat and WS output must retain its text token charges.
func imageCountBillingApplies(apiKey *domain.APIKey, imageEndpoint bool) bool {
	return imageEndpoint && imageCountBillingEnabled(apiKey)
}

func apiKeyHasConfiguredImagePrice(apiKey *domain.APIKey, imageSize string) bool {
	return apiKey != nil && apiKey.Group != nil && apiKey.Group.GetImagePrice(imageSize) != nil
}

func apiKeyHasConfiguredVideoPrice(apiKey *domain.APIKey, resolution string) bool {
	return apiKey != nil && apiKey.Group != nil && apiKey.Group.GetVideoPrice(resolution) != nil
}

func groupSearchPricePer1kFromAPIKey(apiKey *domain.APIKey) *float64 {
	if apiKey == nil || apiKey.Group == nil {
		return nil
	}
	return apiKey.Group.SearchPricePer1k
}
