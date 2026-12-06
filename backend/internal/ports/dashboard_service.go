package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/usagestats"
)

// DashboardStatsCache 定义仪表盘统计缓存接口。
type DashboardStatsCache interface {
	GetDashboardStats(ctx context.Context) (string, error)
	SetDashboardStats(ctx context.Context, data string, ttl time.Duration) error
	DeleteDashboardStats(ctx context.Context) error
}

type UserUsageTrendByMetricRepository interface {
	GetUserUsageTrendByMetric(context.Context, time.Time, time.Time, string, int, string) ([]usagestats.UserUsageTrendPoint, error)
}
