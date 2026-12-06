package gateway

import (
	"context"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func RequestSchedulingTierFromContextOK(ctx context.Context) (domain.RequestSchedulingTier, bool) {
	if ctx == nil {
		return domain.RequestSchedulingTierNormal, false
	}
	tier, ok := ctx.Value(appscheduler.RequestSchedulingTierContextKey{}).(domain.RequestSchedulingTier)
	if !ok || !tier.Valid() {
		return domain.RequestSchedulingTierNormal, false
	}
	return tier, true
}

func RequestSchedulingTierFromContext(ctx context.Context) domain.RequestSchedulingTier {
	tier, _ := RequestSchedulingTierFromContextOK(ctx)
	return tier
}
