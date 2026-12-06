package service

import (
	"context"
	"errors"
	"testing"
	"time"

	background "github.com/DR-lin-eng/sub2api-no2api/internal/application/background"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	appdashboard "github.com/DR-lin-eng/sub2api-no2api/internal/application/dashboard"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type dashboardRepoStub struct {
	recomputeErr         error
	preserveErr          error
	recomputeCalls       int
	preserveAccountCalls int
}

func (s *dashboardRepoStub) AggregateRange(ctx context.Context, start, end time.Time) error {
	return nil
}

func (s *dashboardRepoStub) AggregateAccountUsageRange(ctx context.Context, start, end time.Time) error {
	s.preserveAccountCalls++
	return s.preserveErr
}

func (s *dashboardRepoStub) RecomputeRange(ctx context.Context, start, end time.Time) error {
	s.recomputeCalls++
	return s.recomputeErr
}

func (s *dashboardRepoStub) GetAggregationWatermark(ctx context.Context) (time.Time, error) {
	return time.Time{}, nil
}

func (s *dashboardRepoStub) UpdateAggregationWatermark(ctx context.Context, aggregatedAt time.Time) error {
	return nil
}

func (s *dashboardRepoStub) CleanupAggregates(ctx context.Context, hourlyCutoff, dailyCutoff time.Time) error {
	return nil
}

func (s *dashboardRepoStub) CleanupUsageLogs(ctx context.Context, cutoff time.Time) error {
	return nil
}

func (s *dashboardRepoStub) CleanupUsageBillingDedup(ctx context.Context, cutoff time.Time) error {
	return nil
}

func (s *dashboardRepoStub) EnsureUsageLogsPartitions(ctx context.Context, now time.Time) error {
	return nil
}

func TestUsageCleanupServiceExecuteTaskDashboardRecomputeError(t *testing.T) {
	dashboardRepo := &dashboardRepoStub{recomputeErr: errors.New("recompute failed")}
	repo := &testutil.CleanupRepoStub{
		DeleteQueue: []testutil.CleanupDeleteResponse{
			{Deleted: 0},
		},
	}
	dashboard := appdashboard.NewDashboardAggregationService(dashboardRepo, nil, &config.Config{
		DashboardAgg: config.DashboardAggregationConfig{Enabled: true},
	})
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true, BatchSize: 2}}
	svc := appbilling.NewUsageCleanupService(repo, nil, dashboard, cfg)
	task := &UsageCleanupTask{
		ID: 14,
		Filters: UsageCleanupFilters{
			StartTime: time.Now().UTC(),
			EndTime:   time.Now().UTC().Add(time.Hour),
		},
	}

	svc.ExecuteTask(context.Background(), task)

	repo.Mu.Lock()
	defer repo.Mu.Unlock()
	require.Len(t, repo.MarkSucceeded, 1)
	require.Eventually(t, func() bool { return dashboardRepo.recomputeCalls == 1 }, time.Second, 10*time.Millisecond)
}

func TestUsageCleanupServiceExecuteTaskDashboardRecomputeSuccess(t *testing.T) {
	dashboardRepo := &dashboardRepoStub{}
	repo := &testutil.CleanupRepoStub{
		DeleteQueue: []testutil.CleanupDeleteResponse{
			{Deleted: 0},
		},
	}
	dashboard := appdashboard.NewDashboardAggregationService(dashboardRepo, nil, &config.Config{
		DashboardAgg: config.DashboardAggregationConfig{Enabled: true},
	})
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true, BatchSize: 2}}
	svc := appbilling.NewUsageCleanupService(repo, nil, dashboard, cfg)
	task := &UsageCleanupTask{
		ID: 15,
		Filters: UsageCleanupFilters{
			StartTime: time.Now().UTC(),
			EndTime:   time.Now().UTC().Add(time.Hour),
		},
	}

	svc.ExecuteTask(context.Background(), task)

	repo.Mu.Lock()
	defer repo.Mu.Unlock()
	require.Len(t, repo.MarkSucceeded, 1)
	require.Eventually(t, func() bool { return dashboardRepo.recomputeCalls == 1 }, time.Second, 10*time.Millisecond)
}

func TestUsageCleanupServiceExecuteTaskPreserveFailureSkipsDelete(t *testing.T) {
	dashboardRepo := &dashboardRepoStub{preserveErr: errors.New("preserve failed")}
	repo := &testutil.CleanupRepoStub{}
	dashboard := appdashboard.NewDashboardAggregationService(dashboardRepo, nil, &config.Config{
		DashboardAgg: config.DashboardAggregationConfig{Enabled: true},
	})
	svc := appbilling.NewUsageCleanupService(repo, nil, dashboard, &config.Config{
		UsageCleanup: config.UsageCleanupConfig{Enabled: true, BatchSize: 2},
	})
	task := &UsageCleanupTask{
		ID: 16,
		Filters: UsageCleanupFilters{
			StartTime: time.Now().UTC().Add(-time.Hour),
			EndTime:   time.Now().UTC().Add(time.Hour),
		},
	}

	svc.ExecuteTask(context.Background(), task)

	repo.Mu.Lock()
	defer repo.Mu.Unlock()
	require.Equal(t, 1, dashboardRepo.preserveAccountCalls)
	require.Empty(t, repo.DeleteCalls)
	require.Empty(t, repo.MarkSucceeded)
	require.Len(t, repo.MarkFailed, 1)
	require.Contains(t, repo.MarkFailed[0].ErrMsg, "preserve account usage statistics")
}

func TestUsageCleanupServiceDefaultsAndLifecycle(t *testing.T) {
	var nilSvc *UsageCleanupService
	require.Equal(t, 31, nilSvc.MaxRangeDays())
	require.Equal(t, 5000, nilSvc.BatchSize())
	require.Equal(t, 10*time.Second, nilSvc.WorkerInterval())
	require.Equal(t, 30*time.Minute, nilSvc.TaskTimeout())
	nilSvc.Start()
	nilSvc.Stop()

	repo := &testutil.CleanupRepoStub{}
	cfgDisabled := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: false}}
	svcDisabled := appbilling.NewUsageCleanupService(repo, nil, nil, cfgDisabled)
	svcDisabled.Start()
	svcDisabled.Stop()

	timingWheel, err := background.NewTimingWheelService()
	require.NoError(t, err)

	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true, WorkerIntervalSeconds: 5}}
	svc := appbilling.NewUsageCleanupService(repo, timingWheel, nil, cfg)
	require.Equal(t, 5*time.Second, svc.WorkerInterval())
	svc.Start()
	svc.Stop()

	cfgFallback := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}}
	svcFallback := appbilling.NewUsageCleanupService(repo, timingWheel, nil, cfgFallback)
	require.Equal(t, 31, svcFallback.MaxRangeDays())
	require.Equal(t, 5000, svcFallback.BatchSize())
	require.Equal(t, 10*time.Second, svcFallback.WorkerInterval())

	svcMissingDeps := appbilling.NewUsageCleanupService(nil, nil, nil, cfgFallback)
	svcMissingDeps.Start()
}
