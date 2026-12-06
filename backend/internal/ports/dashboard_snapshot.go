package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/usagestats"
)

type DashboardUserInsightsRepository interface {
	GetDashboardUserInsights(context.Context, time.Time, time.Time, string, int, int, string) (*usagestats.DashboardUserInsights, error)
}
