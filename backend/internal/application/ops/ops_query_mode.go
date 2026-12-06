package ops

import (
	"errors"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// ErrOpsPreaggregatedNotPopulated indicates that raw logs exist for a window, but the
// pre-aggregation tables are not populated yet. This is primarily used to implement
// the forced `preagg` mode UX.
var ErrOpsPreaggregatedNotPopulated = errors.New("ops pre-aggregated tables not populated")

func shouldFallbackOpsPreagg(filter *domain.OpsDashboardFilter, err error) bool {
	return filter != nil &&
		filter.QueryMode == domain.OpsQueryModeAuto &&
		errors.Is(err, ErrOpsPreaggregatedNotPopulated)
}

func cloneOpsFilterWithMode(filter *domain.OpsDashboardFilter, mode domain.OpsQueryMode) *domain.OpsDashboardFilter {
	if filter == nil {
		return nil
	}
	cloned := *filter
	cloned.QueryMode = mode
	return &cloned
}
