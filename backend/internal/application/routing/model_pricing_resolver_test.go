//go:build unit

package routing

import (
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
)

func newTestBillingServiceForResolver() *appbilling.BillingService {
	return appbilling.NewBillingServiceWithFallbackPrices(nil, map[string]*domain.ModelPricing{
		"claude-sonnet-4": {
			InputPricePerToken: 3e-6, OutputPricePerToken: 15e-6,
			CacheCreationPricePerToken: 3.75e-6, CacheReadPricePerToken: 0.3e-6,
			SupportsCacheBreakdown: false,
		},
	})
}
