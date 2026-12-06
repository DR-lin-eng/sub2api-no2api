package ops

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

func (s *OpsService) GetUserUsageStats(ctx context.Context, filter *domain.OpsUserUsageStatsFilter) (*domain.OpsUserUsageStatsResponse, error) {
	if err := s.RequireMonitoringEnabled(ctx); err != nil {
		return nil, err
	}
	if s.opsRepo == nil {
		return nil, infraerrors.ServiceUnavailable("OPS_REPO_UNAVAILABLE", "Ops repository not available")
	}
	if err := validateAndNormalizeOpsRankedStatsFilter(filter); err != nil {
		return nil, err
	}
	return s.opsRepo.GetUserUsageStats(ctx, filter)
}
