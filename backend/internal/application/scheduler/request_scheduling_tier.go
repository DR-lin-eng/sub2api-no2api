package scheduler

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func NormalizeRequestSchedulingTier(t domain.RequestSchedulingTier) domain.RequestSchedulingTier {
	if !t.Valid() {
		return domain.RequestSchedulingTierNormal
	}
	return t
}

type RequestSchedulingTierContextKey struct{}

func WithRequestSchedulingTier(ctx context.Context, tier domain.RequestSchedulingTier) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, RequestSchedulingTierContextKey{}, NormalizeRequestSchedulingTier(tier))
}
