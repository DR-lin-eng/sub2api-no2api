package billing

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
)

// Online inference per million completion tokens, checked 2026-12-22.
// https://www.volcengine.com/docs/ark/model-pricing?lang=zh
// https://docs.byteplus.com/en/docs/modelark/model-pricing
// These are independent lists, never converted at an exchange rate.
type seedanceRates struct {
	cny, cnyWithVideo, usd, usdWithVideo float64
}

var seedanceRatesByVersion = map[string]map[string]seedanceRates{
	"2-6": {
		"720p": {70, 42, 11.70, 7}, "1080p": {77, 46, 12.80, 7.70}, "4k": {31, 19, 5.20, 3.20},
	},
	"2-5": {
		"480p": {70, 42, 10.70, 6.40}, "720p": {70, 42, 10.70, 6.40},
		"1080p": {77, 46, 11.70, 7}, "4k": {31, 19, 4.70, 2.90},
	},
	"2-5-flash": {"480p": {46, 28, 7, 4.30}, "720p": {46, 28, 7, 4.30}},
	"2-0": {
		"480p": {46, 28, 7, 4.30}, "720p": {46, 28, 7, 4.30},
		"1080p": {51, 31, 7.70, 4.70}, "4k": {26, 16, 4, 2.40},
	},
	"2-0-fast": {"480p": {37, 22, 5.60, 3.30}, "720p": {37, 22, 5.60, 3.30}},
	"2-0-mini": {"480p": {23, 14, 3.50, 2.10}, "720p": {23, 14, 3.50, 2.10}},
}

// SeedanceVideoPricing selects the actual output tier and input modality.
// The shared catalog displays the 720p text/image rate. A file override
// replaces the output rate in both modes, as for other Chinese providers.
func (s *BillingService) SeedanceVideoPricing(model, resolution string, hasVideoInput bool) (*domain.ModelPricing, string) {
	model = strings.ToLower(strings.TrimSpace(model))
	version := mediaprotocol.SeedanceVersion(model)
	if version == "" || s == nil {
		return nil, ""
	}
	rates, ok := seedanceRatesByVersion[version][strings.ToLower(strings.TrimSpace(resolution))]
	if !ok {
		return nil, ""
	}
	amount, currency := rates.usd, "USD"
	if hasVideoInput {
		amount = rates.usdWithVideo
	}
	if s.cnyPricingEnabled != nil && s.cnyPricingEnabled() {
		amount, currency = rates.cny, "CNY"
		if hasVideoInput {
			amount = rates.cnyWithVideo
		}
	}
	price := &domain.ModelPricing{OutputPricePerToken: amount * 1e-6}
	if catalog := s.pricingService.GetIdentifiedModelPricing(model); catalog != nil && catalog.priceOverrides.Output {
		price.OutputPricePerToken = catalog.OutputCostPerToken
		price.PriceOverrides = catalog.priceOverrides
	}
	return price, currency
}
