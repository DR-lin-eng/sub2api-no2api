package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// ModelPlazaHealthRepository queries passive gateway logs for Model Plaza health aggregation.
type ModelPlazaHealthRepository interface {
	QueryPassiveHealthWindow(ctx context.Context, start60m, start15m, end time.Time) ([]domain.ModelPlazaSuccessAggRow, []domain.ModelPlazaFailureAggRow, error)
	QueryPassiveHealthBuckets6h(ctx context.Context, start6h, end time.Time) ([]domain.ModelPlazaBucketRow, error)
}

// ModelPlazaHealthCache caches serialized Model Plaza passive health snapshots (e.g. in Redis).
type ModelPlazaHealthCache interface {
	Get(ctx context.Context) (*domain.PlazaHealthSnapshot, bool)
	Set(ctx context.Context, snap *domain.PlazaHealthSnapshot, ttl time.Duration)
}
