package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type ImageTaskStore interface {
	// CompareAndSwap must not recreate an expired record. A zero ttl
	// preserves the existing retention during the upload claim.
	CompareAndSwap(ctx context.Context, before, after *domain.ImageTaskRecord, ttl time.Duration) (bool, error)
	Save(ctx context.Context, task *domain.ImageTaskRecord, ttl time.Duration) error
	Get(ctx context.Context, id string) (*domain.ImageTaskRecord, error)
}
