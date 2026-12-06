//go:build unit

package accounts

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/usagestats"
	"github.com/stretchr/testify/require"
)

type accountUpstreamErrorStubRepo struct {
	ports.UsageLogRepository
	todayStats  *usagestats.AccountStats
	batchStats  map[int64]*usagestats.AccountStats
	usageStats  *usagestats.AccountUsageStatsResponse
	batchErrors map[int64]int64
	dailyErrors map[string]int64
}

func (r *accountUpstreamErrorStubRepo) GetAccountTodayStats(context.Context, int64) (*usagestats.AccountStats, error) {
	return r.todayStats, nil
}

func (r *accountUpstreamErrorStubRepo) GetAccountWindowStatsBatch(context.Context, []int64, time.Time) (map[int64]*usagestats.AccountStats, error) {
	return r.batchStats, nil
}

func (r *accountUpstreamErrorStubRepo) GetAccountUsageStats(context.Context, int64, time.Time, time.Time) (*usagestats.AccountUsageStatsResponse, error) {
	return r.usageStats, nil
}

func (r *accountUpstreamErrorStubRepo) GetAccountUpstreamErrorCountsBatch(context.Context, []int64, time.Time) (map[int64]int64, error) {
	return r.batchErrors, nil
}

func (r *accountUpstreamErrorStubRepo) GetAccountDailyUpstreamErrorCounts(context.Context, int64, time.Time, time.Time) (map[string]int64, error) {
	return r.dailyErrors, nil
}

func TestAccountUsageService_AttachesUpstreamErrors(t *testing.T) {
	todayStr := timezone.Now().Format("2006-01-02")
	repo := &accountUpstreamErrorStubRepo{
		todayStats: &usagestats.AccountStats{Requests: 10, Tokens: 500, Cost: 1.25},
		batchStats: map[int64]*usagestats.AccountStats{
			1: {Requests: 10, Tokens: 500, Cost: 1.25},
			2: {Requests: 4, Tokens: 100, Cost: 0.2},
		},
		usageStats: &usagestats.AccountUsageStatsResponse{
			History: []usagestats.AccountUsageHistory{
				{Date: "2026-11-20", Label: "11/20", Requests: 5},
			},
			Summary: usagestats.AccountUsageSummary{Days: 30, TotalRequests: 5},
		},
		batchErrors: map[int64]int64{1: 3},
		dailyErrors: map[string]int64{
			"2026-11-19": 2,
			"2026-11-20": 4,
			todayStr:     1,
		},
	}

	svc := &AccountUsageService{usageLogRepo: repo}
	single, err := svc.GetTodayStats(context.Background(), 1)
	require.NoError(t, err)
	require.Equal(t, int64(3), single.UpstreamErrors)

	batch, err := svc.GetTodayStatsBatch(context.Background(), []int64{1, 2})
	require.NoError(t, err)
	require.Equal(t, int64(3), batch[1].UpstreamErrors)
	require.Zero(t, batch[2].UpstreamErrors)

	detail, err := svc.GetAccountUsageStats(context.Background(), 1, time.Now().AddDate(0, 0, -29), time.Now())
	require.NoError(t, err)
	require.Equal(t, int64(7), detail.Summary.TotalUpstreamErrors)
	require.NotNil(t, detail.Summary.Today)
	require.Equal(t, int64(1), detail.Summary.Today.UpstreamErrors)
	require.Equal(t, "2026-11-19", detail.History[0].Date)
	require.Equal(t, int64(2), detail.History[0].UpstreamErrors)
	require.Equal(t, int64(4), detail.History[1].UpstreamErrors)
}
