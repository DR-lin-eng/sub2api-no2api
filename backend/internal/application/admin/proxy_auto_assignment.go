package admin

import (
	"context"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

func (s *adminServiceImpl) proxyAssignmentRepository() (ports.ProxyAutoAssignmentRepository, error) {
	repo, ok := s.proxyRepo.(ports.ProxyAutoAssignmentRepository)
	if !ok || repo == nil {
		return nil, appsettings.ErrProxyAutoAssignmentUnavailable
	}
	return repo, nil
}

func (s *adminServiceImpl) GetProxyAutoAssignmentSettings(ctx context.Context) (*appsettings.ProxyAutoAssignmentSettings, error) {
	if s.settingService == nil {
		return appsettings.DefaultProxyAutoAssignmentSettings(), nil
	}
	return s.settingService.GetProxyAutoAssignmentSettings(ctx)
}

func (s *adminServiceImpl) UpdateProxyAutoAssignmentSettings(ctx context.Context, requested *appsettings.ProxyAutoAssignmentSettings) (*appsettings.ProxyAutoAssignmentSettings, error) {
	if s.settingService == nil {
		return nil, appsettings.ErrProxyAutoAssignmentUnavailable
	}
	if err := appsettings.ValidateProxyAutoAssignmentSettings(requested); err != nil {
		return nil, err
	}
	previous, err := s.settingService.GetProxyAutoAssignmentSettings(ctx)
	if err != nil {
		return nil, err
	}
	if requested.Enabled {
		repo, err := s.proxyAssignmentRepository()
		if err != nil {
			return nil, err
		}
		if _, err := repo.SelectLeastLoadedActiveProxy(ctx, time.Now()); err != nil {
			return nil, err
		}
	}
	if err := s.settingService.SetProxyAutoAssignmentSettings(ctx, requested); err != nil {
		return nil, err
	}
	if requested.Enabled {
		if _, err := s.RebalanceProxyAssignments(ctx); err != nil {
			_ = s.settingService.SetProxyAutoAssignmentSettings(context.Background(), previous)
			return nil, err
		}
	}
	return requested, nil
}

func (s *adminServiceImpl) RebalanceProxyAssignments(ctx context.Context) (int64, error) {
	settings, err := s.GetProxyAutoAssignmentSettings(ctx)
	if err != nil {
		return 0, err
	}
	if !settings.Enabled {
		return 0, infraerrors.Conflict("PROXY_AUTO_ASSIGNMENT_DISABLED", "proxy auto-assignment is disabled")
	}
	repo, err := s.proxyAssignmentRepository()
	if err != nil {
		return 0, err
	}
	return repo.RebalanceActiveProxyAccounts(ctx, time.Now())
}

func (s *adminServiceImpl) rebalanceProxyAssignmentsIfEnabled(ctx context.Context) (int64, error) {
	settings, err := s.GetProxyAutoAssignmentSettings(ctx)
	if err != nil {
		return 0, err
	}
	if !settings.Enabled {
		return 0, nil
	}
	repo, err := s.proxyAssignmentRepository()
	if err != nil {
		return 0, err
	}
	return repo.RebalanceActiveProxyAccounts(ctx, time.Now())
}

// forcedProxyAssignment returns the authoritative proxy id while the global
// switch is enabled. Callers must fail closed when no active proxy is available.
func (s *adminServiceImpl) forcedProxyAssignment(ctx context.Context) (*int64, bool, error) {
	settings, err := s.GetProxyAutoAssignmentSettings(ctx)
	if err != nil {
		return nil, false, err
	}
	if !settings.Enabled {
		return nil, false, nil
	}
	repo, err := s.proxyAssignmentRepository()
	if err != nil {
		return nil, true, err
	}
	id, err := repo.SelectLeastLoadedActiveProxy(ctx, time.Now())
	if err != nil {
		return nil, true, err
	}
	return id, true, nil
}
