package domain

import (
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
)

const (
	DefaultDashboardAggregationTimeout         = 2 * time.Minute
	DefaultDashboardAggregationBackfillTimeout = 30 * time.Minute
	DashboardAggregationRetentionInterval      = 6 * time.Hour
	// AccountUsageDisplayDays is the fixed account/channel statistics window.
	// Its durable aggregates have an Ops lifecycle independent of usage_logs.
	AccountUsageDisplayDays = 30

	// dashboardAggregationLeaderLockKey gates the periodic scheduled aggregation so
	// that only one instance runs it per cycle in a multi-replica deployment.
	DashboardAggregationLeaderLockKey = "dashboard:aggregation:leader"
	// dashboardAggregationLeaderLockTTL must exceed the job's worst-case runtime
	// (defaultDashboardAggregationTimeout) so the lock never expires mid-run.
	DashboardAggregationLeaderLockTTL = 5 * time.Minute

	// Startup history backfill can take much longer than the periodic pass. It
	// uses a separate singleton lock whose TTL exceeds the bounded job timeout.
	DashboardAggregationGroupUsageBackfillLeaderLockKey = "dashboard:aggregation:group-usage-backfill:leader"
	DashboardAggregationGroupUsageBackfillLeaderLockTTL = DefaultDashboardAggregationBackfillTimeout + time.Minute
)

func AccountUsageDisplayRange(now time.Time) (time.Time, time.Time) {
	loc := timezone.Location()
	localNow := now.In(loc)
	today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	return today.AddDate(0, 0, -AccountUsageDisplayDays+1), today.AddDate(0, 0, 1)
}
