package billing

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func ImagePriceConfigFromAPIKey(apiKey *domain.APIKey) *ImagePriceConfig {
	if apiKey == nil || apiKey.Group == nil {
		return nil
	}
	return &ImagePriceConfig{
		Price1K: apiKey.Group.ImagePrice1K,
		Price2K: apiKey.Group.ImagePrice2K,
		Price4K: apiKey.Group.ImagePrice4K,
		Price8K: apiKey.Group.ImagePrice8K,
	}
}

func VideoPriceConfigFromAPIKey(apiKey *domain.APIKey) *VideoPriceConfig {
	if apiKey == nil || apiKey.Group == nil {
		return nil
	}
	return &VideoPriceConfig{
		Platform:   apiKey.Group.Platform,
		Price480P:  apiKey.Group.VideoPrice480P,
		Price720P:  apiKey.Group.VideoPrice720P,
		Price1080P: apiKey.Group.VideoPrice1080P,
	}
}

func WebSearchPricePerCallFromAPIKey(apiKey *domain.APIKey) *float64 {
	if apiKey == nil || apiKey.Group == nil {
		return nil
	}
	return apiKey.Group.WebSearchPricePerCall
}
