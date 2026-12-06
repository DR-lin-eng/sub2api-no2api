//go:build unit

package accounts

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestAddSevenDayWindowStatsCachesPerWindowStart(t *testing.T) {
	repo := &accountUsageByStartBatchRepoStub{}
	svc := &AccountUsageService{usageLogRepo: repo, cache: NewUsageCache()}
	account := &domain.Account{ID: 42}
	resetsAt := time.Now().Add(24 * time.Hour)

	usage := &domain.UsageInfo{SevenDay: &domain.UsageProgress{ResetsAt: &resetsAt}}
	svc.addSevenDayWindowStats(context.Background(), account, usage)
	require.NotNil(t, usage.SevenDay.WindowStats)
	require.Equal(t, float64(42), usage.SevenDay.WindowStats.StandardCost)
	require.Equal(t, int64(1), repo.singleCalls.Load())

	// Same upstream window: served from the bounded cache.
	again := &domain.UsageInfo{SevenDay: &domain.UsageProgress{ResetsAt: &resetsAt}}
	svc.addSevenDayWindowStats(context.Background(), account, again)
	require.NotNil(t, again.SevenDay.WindowStats)
	require.Equal(t, int64(1), repo.singleCalls.Load())

	// Upstream window rolled over: the cached entry must not be reused.
	nextReset := resetsAt.Add(7 * 24 * time.Hour).Add(-23 * time.Hour)
	rolled := &domain.UsageInfo{SevenDay: &domain.UsageProgress{ResetsAt: &nextReset}}
	svc.addSevenDayWindowStats(context.Background(), account, rolled)
	require.Equal(t, int64(1), repo.singleCalls.Load(), "window start in the future is skipped")

	shifted := resetsAt.Add(time.Hour)
	moved := &domain.UsageInfo{SevenDay: &domain.UsageProgress{ResetsAt: &shifted}}
	svc.addSevenDayWindowStats(context.Background(), account, moved)
	require.NotNil(t, moved.SevenDay.WindowStats)
	require.Equal(t, int64(2), repo.singleCalls.Load())
}

func TestAddSevenDayWindowStatsSkipsUnknownOrExpiredWindow(t *testing.T) {
	repo := &accountUsageByStartBatchRepoStub{}
	svc := &AccountUsageService{usageLogRepo: repo, cache: NewUsageCache()}
	account := &domain.Account{ID: 7}

	svc.addSevenDayWindowStats(context.Background(), account, &domain.UsageInfo{})
	svc.addSevenDayWindowStats(context.Background(), account, &domain.UsageInfo{SevenDay: &domain.UsageProgress{}})
	past := time.Now().Add(-time.Minute)
	expired := &domain.UsageInfo{SevenDay: &domain.UsageProgress{ResetsAt: &past}}
	svc.addSevenDayWindowStats(context.Background(), account, expired)

	require.Nil(t, expired.SevenDay.WindowStats)
	require.Zero(t, repo.singleCalls.Load())
}
