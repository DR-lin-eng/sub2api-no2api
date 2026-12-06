package ports

import (
	"context"
	"time"
)

type ApiKeyLastUsedBatchRepository interface {
	BatchUpdateLastUsed(ctx context.Context, updates map[int64]time.Time) error
}
