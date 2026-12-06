package batchimage

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// ModelPricingReader is the model price projection consumed by batch settlement.
type ModelPricingReader interface {
	Resolve(context.Context, domain.PricingInput) *domain.ResolvedPricing
}
