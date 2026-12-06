package billing

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type InflightPricingResolver interface {
	Resolve(context.Context, domain.PricingInput) *domain.ResolvedPricing
	GetIntervalPricing(*domain.ResolvedPricing, int) *domain.ModelPricing
}
type CostPricingResolver interface {
	InflightPricingResolver
	GetRequestTierPrice(*domain.ResolvedPricing, string) float64
	GetRequestTierPriceByContext(*domain.ResolvedPricing, int) float64
}
type InflightBillingEngine interface {
	GetModelPricing(string) (*domain.ModelPricing, error)
	CalculateImageCost(string, string, int, *ImagePriceConfig, float64) *CostBreakdown
	CalculateVideoCost(string, string, int, int, *VideoPriceConfig, float64) (*CostBreakdown, error)
	CalculateWebSearchCost(int, *float64, float64) *CostBreakdown
}
type AccountStatsBillingEngine interface {
	CalculateCostUnified(CostInput) (*CostBreakdown, error)
}
