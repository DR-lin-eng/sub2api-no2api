package ops

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
)

// JobLease uses the established Ops keys verbatim, including administrator
// configured keys. This keeps mixed versions on the same lease namespace.
type JobLease interface {
	leaderlock.LeaderLockCache
}

type MetricsCache interface {
	JobLease
	Ping(context.Context) error
	PoolStats() (total, idle int, ok bool)
}

type ReportCache interface {
	JobLease
	LastReportRun(context.Context, string) (time.Time, error)
	SaveLastReportRun(context.Context, string, time.Time) error
}

// RecentLogStore retains a bounded window. Filtering and cleanup policy
// remain in the application, including validation of explicit clear-all.
type RecentLogStore interface {
	AppendRecentLogs(context.Context, []*domain.OpsInsertSystemLogInput) (int, error)
	RecentLogs(context.Context) ([]*domain.OpsSystemLog, error)
	RemoveRecentLogs(context.Context, func(*domain.OpsSystemLog) bool) (int64, error)
}
