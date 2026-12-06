package ops

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// OpsDashboardCoreSnapshot groups metrics that can share the same usage/error
// bucket sources. It is intentionally separate from switch-event expansion,
// which is substantially slower on large error windows.
type OpsDashboardCoreSnapshot struct {
	Overview          *domain.OpsDashboardOverview
	ThroughputTrend   *domain.OpsThroughputTrendResponse
	LatencyHistogram  *domain.OpsLatencyHistogramResponse
	ErrorTrend        *domain.OpsErrorTrendResponse
	ErrorDistribution *domain.OpsErrorDistributionResponse
}
