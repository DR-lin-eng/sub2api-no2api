package ports

import (
	"context"
	"time"
)

// GroupUsageRollupRepository is the optional persistence capability used by
// the dashboard aggregation service to publish closed group-usage day buckets.
type GroupUsageRollupRepository interface {
	SyncGroupUsageRollups(ctx context.Context, todayStart time.Time) error
}
