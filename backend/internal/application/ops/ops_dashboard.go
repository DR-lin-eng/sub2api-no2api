package ops

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

func (s *OpsService) GetDashboardOverview(ctx context.Context, filter *domain.OpsDashboardFilter) (*domain.OpsDashboardOverview, error) {
	if err := s.RequireMonitoringEnabled(ctx); err != nil {
		return nil, err
	}
	if s.opsRepo == nil {
		return nil, infraerrors.ServiceUnavailable("OPS_REPO_UNAVAILABLE", "Ops repository not available")
	}
	if filter == nil {
		return nil, infraerrors.BadRequest("OPS_FILTER_REQUIRED", "filter is required")
	}
	if filter.StartTime.IsZero() || filter.EndTime.IsZero() {
		return nil, infraerrors.BadRequest("OPS_TIME_RANGE_REQUIRED", "start_time/end_time are required")
	}
	if filter.StartTime.After(filter.EndTime) {
		return nil, infraerrors.BadRequest("OPS_TIME_RANGE_INVALID", "start_time must be <= end_time")
	}

	// Resolve query mode (requested via query param, or DB default).
	filter.QueryMode = s.resolveOpsQueryMode(ctx, filter.QueryMode)

	overview, err := s.opsRepo.GetDashboardOverview(ctx, filter)
	if err != nil && shouldFallbackOpsPreagg(filter, err) {
		rawFilter := cloneOpsFilterWithMode(filter, domain.OpsQueryModeRaw)
		overview, err = s.opsRepo.GetDashboardOverview(ctx, rawFilter)
	}
	if err != nil {
		if errors.Is(err, ErrOpsPreaggregatedNotPopulated) {
			return nil, infraerrors.Conflict("OPS_PREAGG_NOT_READY", "Pre-aggregated ops metrics are not populated yet")
		}
		return nil, err
	}

	s.enrichDashboardOverview(ctx, overview)

	return overview, nil
}

func (s *OpsService) enrichDashboardOverview(ctx context.Context, overview *domain.OpsDashboardOverview) {
	if s == nil || s.opsRepo == nil || overview == nil {
		return
	}

	now := time.Now().UTC()

	// Best-effort system health + jobs; dashboard metrics should still render if these are missing.
	if metrics, err := s.opsRepo.GetLatestSystemMetrics(ctx, 1); err == nil {
		normalizeOpsRedisSnapshot(metrics, now, s.opsMetricsInterval())
		// Attach config-derived limits so the UI can show "current / max" for connection pools.
		// These are best-effort and should never block the dashboard rendering.
		if s != nil && s.cfg != nil {
			if s.cfg.Database.MaxOpenConns > 0 {
				metrics.DBMaxOpenConns = IntPtr(s.cfg.Database.MaxOpenConns)
			}
			if s.cfg.Redis.PoolSize > 0 {
				metrics.RedisPoolSize = IntPtr(s.cfg.Redis.PoolSize)
			}
		}
		overview.SystemMetrics = metrics
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.Printf("[Ops] GetLatestSystemMetrics failed: %v", err)
	}

	if heartbeats, err := s.opsRepo.ListJobHeartbeats(ctx); err == nil {
		overview.JobHeartbeats = heartbeats
	} else {
		log.Printf("[Ops] ListJobHeartbeats failed: %v", err)
	}

	overview.HealthScore = computeDashboardHealthScore(now, overview)
}

func (s *OpsService) opsMetricsInterval() time.Duration {
	if s != nil {
		if snapshot := s.runtimeSettings.Load(); snapshot != nil && snapshot.metricsInterval > 0 {
			return snapshot.metricsInterval
		}
	}
	return opsMetricsCollectorMinInterval
}

func normalizeOpsRedisSnapshot(metrics *domain.OpsSystemMetricsSnapshot, now time.Time, interval time.Duration) {
	if metrics == nil {
		return
	}
	if !opsMetricsSnapshotFresh(now, metrics.CreatedAt, interval) {
		metrics.RedisOK = nil
		metrics.RedisConnTotal = nil
		metrics.RedisConnIdle = nil
		return
	}
	if metrics.RedisConnTotal == nil || metrics.RedisConnIdle == nil {
		return
	}
	total, idle := normalizeOpsRedisPoolStats(*metrics.RedisConnTotal, *metrics.RedisConnIdle)
	metrics.RedisConnTotal = IntPtr(total)
	metrics.RedisConnIdle = IntPtr(idle)
}

func (s *OpsService) resolveOpsQueryMode(ctx context.Context, requested domain.OpsQueryMode) domain.OpsQueryMode {
	if requested.IsValid() {
		// Allow "auto" to be disabled via config until preagg is proven stable in production.
		// Forced `preagg` via query param still works.
		if requested == domain.OpsQueryModeAuto && s != nil && s.cfg != nil && !s.cfg.Ops.UsePreaggregatedTables {
			return domain.OpsQueryModeRaw
		}
		return requested
	}

	mode := domain.OpsQueryModeAuto
	if s != nil && s.settingRepo != nil {
		if raw, err := s.settingRepo.GetValue(ctx, domain.SettingKeyOpsQueryModeDefault); err == nil {
			mode = appsettings.ParseOpsQueryMode(raw)
		}
	}

	if mode == domain.OpsQueryModeAuto && s != nil && s.cfg != nil && !s.cfg.Ops.UsePreaggregatedTables {
		return domain.OpsQueryModeRaw
	}
	return mode
}
