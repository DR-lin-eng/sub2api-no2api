package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type ImageTaskStore interface {
	Save(ctx context.Context, task *domain.ImageTaskRecord, ttl time.Duration) error
	Get(ctx context.Context, id string) (*domain.ImageTaskRecord, error)
}
