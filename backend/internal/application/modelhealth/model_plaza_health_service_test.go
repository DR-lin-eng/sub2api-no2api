//go:build unit

package modelhealth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/leaderlock"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func f64Ptr(v float64) *float64 { return &v }

type stubModelPlazaHealthRepo struct {
	succRows   []domain.ModelPlazaSuccessAggRow
	failRows   []domain.ModelPlazaFailureAggRow
	bucketRows []domain.ModelPlazaBucketRow
	err        error
	trendErr   error
	calls      int
	trendCalls int
}

func (s *stubModelPlazaHealthRepo) QueryPassiveHealthWindow(
	_ context.Context,
	_, _, _ time.Time,
) ([]domain.ModelPlazaSuccessAggRow, []domain.ModelPlazaFailureAggRow, error) {
	s.calls++
	if s.err != nil {
		return nil, nil, s.err
	}
	return s.succRows, s.failRows, nil
}

func (s *stubModelPlazaHealthRepo) QueryPassiveHealthBuckets6h(
	_ context.Context,
	_, _ time.Time,
) ([]domain.ModelPlazaBucketRow, error) {
	s.trendCalls++
	if s.trendErr != nil {
		return nil, s.trendErr
	}
	return s.bucketRows, nil
}

func TestBuildPlazaHealthSnapshot_WindowsAndStateMachine(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	succRows := []domain.ModelPlazaSuccessAggRow{
		// Group 10, claude-sonnet-4-5: 15m has >= 5 samples (100 succ, 0 fail) -> healthy, 15m window
		{
			GroupID:    10,
			ModelKey:   "Claude-Sonnet-4-5",
			Succ15m:    100,
			Succ60m:    300,
			P50TTFT15m: f64Ptr(1120.4),
			P95TTFT15m: f64Ptr(2650.2),
			OutTok15m:  76400,
			GenMs15m:   1000000,
		},
		// Group 10, slow-model: 15m >= 5 samples, 100% success, but p50_ttft_ms >= 10000 -> degraded
		{
			GroupID:    10,
			ModelKey:   "slow-model",
			Succ15m:    10,
			Succ60m:    20,
			P50TTFT15m: f64Ptr(10500),
			P95TTFT15m: f64Ptr(18000),
			OutTok15m:  2000,
			GenMs15m:   100000,
		},
		// Group 10, fallback-60m: 15m has 2 samples (< 5), 60m has 9 succ + 1 fail = 10 -> 90% degraded, 60m window
		{
			GroupID:    10,
			ModelKey:   "fallback-60m",
			Succ15m:    2,
			Succ60m:    9,
			P50TTFT60m: f64Ptr(1800),
			P95TTFT60m: f64Ptr(3500),
			OutTok60m:  5000,
			GenMs60m:   100000,
		},
		// Group 10, idle-model: 60m total < 3 (2 succ, 0 fail) -> idle, nil metrics
		{
			GroupID:    10,
			ModelKey:   "idle-model",
			Succ15m:    1,
			Succ60m:    2,
			P50TTFT60m: f64Ptr(900),
		},
		// Group 10, low-fail-degraded: 1 succ + 2 fail = 3 total (33.3%), fail < 3 -> degraded (not unhealthy)
		{
			GroupID:  10,
			ModelKey: "low-fail-degraded",
			Succ15m:  1,
			Succ60m:  1,
		},
		// Group 20, broken-model: 5 succ + 5 fail = 10 total (50%), fail >= 3 -> unhealthy
		{
			GroupID:  20,
			ModelKey: "broken-model",
			Succ15m:  5,
			Succ60m:  5,
		},
		// Group 30, gpt-image-1: media model with avg_duration_ms
		{
			GroupID:        30,
			ModelKey:       "gpt-image-1",
			Succ15m:        6,
			Succ60m:        20,
			MediaAvgDur60m: f64Ptr(12400.6),
		},
	}

	failRows := []domain.ModelPlazaFailureAggRow{
		{GroupID: 10, ModelKey: "fallback-60m", Fail15m: 0, Fail60m: 1},
		{GroupID: 10, ModelKey: "low-fail-degraded", Fail15m: 2, Fail60m: 2},
		{GroupID: 20, ModelKey: "broken-model", Fail15m: 5, Fail60m: 5},
	}

	bucketRows := []domain.ModelPlazaBucketRow{
		{GroupID: 10, ModelKey: "claude-sonnet-4-5", BucketIndex: 0, SuccessCount: 10, FailureCount: 0},  // g
		{GroupID: 10, ModelKey: "claude-sonnet-4-5", BucketIndex: 1, SuccessCount: 9, FailureCount: 1},   // w (90%)
		{GroupID: 10, ModelKey: "claude-sonnet-4-5", BucketIndex: 2, SuccessCount: 1, FailureCount: 3},   // r (25%)
		{GroupID: 10, ModelKey: "claude-sonnet-4-5", BucketIndex: 3, SuccessCount: 1, FailureCount: 0},   // i (<2)
		{GroupID: 10, ModelKey: "claude-sonnet-4-5", BucketIndex: 11, SuccessCount: 20, FailureCount: 0}, // g
	}

	snap := BuildPlazaHealthSnapshot(now, succRows, failRows, bucketRows)
	require.Equal(t, now, snap.UpdatedAt)
	require.Len(t, snap.Groups, 3)

	// Group 10 checks
	g10 := snap.Groups[10]
	require.NotNil(t, g10)
	require.Equal(t, PlazaHealthStatusHealthy, g10.Status)
	require.Equal(t, "15m", g10.WindowUsed)
	require.Equal(t, 3, g10.DegradedModels)
	require.Equal(t, 0, g10.UnhealthyModels)

	sonnet := g10.Models["claude-sonnet-4-5"]
	require.NotNil(t, sonnet)
	require.Equal(t, PlazaHealthStatusHealthy, sonnet.Status)
	require.Equal(t, "15m", sonnet.WindowUsed)
	require.Equal(t, int64(100), sonnet.SampleCount)
	require.InDelta(t, 100.0, *sonnet.SuccessRate, 1e-6)
	require.Equal(t, 1120, *sonnet.P50TTFTMs)
	require.Equal(t, 2650, *sonnet.P95TTFTMs)
	require.InDelta(t, 76.4, *sonnet.AvgTPS, 1e-6)
	require.Nil(t, sonnet.AvgDurationMs)
	require.Equal(t, "gwriiiiiiiig", sonnet.Buckets6h)

	slow := g10.Models["slow-model"]
	require.Equal(t, PlazaHealthStatusDegraded, slow.Status)
	require.InDelta(t, 100.0, *slow.SuccessRate, 1e-6)

	fb := g10.Models["fallback-60m"]
	require.Equal(t, PlazaHealthStatusDegraded, fb.Status)
	require.Equal(t, "60m", fb.WindowUsed)
	require.Equal(t, int64(10), fb.SampleCount)
	require.InDelta(t, 90.0, *fb.SuccessRate, 1e-6)
	require.Equal(t, 1800, *fb.P50TTFTMs)
	require.InDelta(t, 50.0, *fb.AvgTPS, 1e-6)

	idle := g10.Models["idle-model"]
	require.Equal(t, PlazaHealthStatusIdle, idle.Status)
	require.Nil(t, idle.SuccessRate)
	require.Nil(t, idle.P50TTFTMs)
	require.Nil(t, idle.AvgTPS)

	lowFail := g10.Models["low-fail-degraded"]
	require.Equal(t, PlazaHealthStatusDegraded, lowFail.Status)

	// Group 20 checks
	g20 := snap.Groups[20]
	require.NotNil(t, g20)
	require.Equal(t, PlazaHealthStatusUnhealthy, g20.Status)
	require.Equal(t, 1, g20.UnhealthyModels)
	broken := g20.Models["broken-model"]
	require.Equal(t, PlazaHealthStatusUnhealthy, broken.Status)
	require.InDelta(t, 50.0, *broken.SuccessRate, 1e-6)

	// Group 30 media checks
	g30 := snap.Groups[30]
	img := g30.Models["gpt-image-1"]
	require.Equal(t, PlazaHealthStatusHealthy, img.Status)
	require.Nil(t, img.P50TTFTMs)
	require.Nil(t, img.AvgTPS)
	require.NotNil(t, img.AvgDurationMs)
	require.Equal(t, 12401, *img.AvgDurationMs)
}

func TestFilterPlazaHealthSnapshot_PreservesMetricsForVisibleGroups(t *testing.T) {
	snap := &domain.PlazaHealthSnapshot{
		UpdatedAt: time.Now().UTC(),
		Groups: map[int64]*domain.PlazaGroupHealth{
			1: {Status: PlazaHealthStatusUnhealthy, SampleCount: 25, Models: map[string]*domain.PlazaModelHealth{
				"listed": {Status: PlazaHealthStatusHealthy}, "observed": {Status: PlazaHealthStatusUnhealthy},
			}},
			2: {Models: map[string]*domain.PlazaModelHealth{"listed": {Status: PlazaHealthStatusUnhealthy}}},
		},
	}

	pruned := FilterPlazaHealthSnapshot(snap, []routing.PlazaGroup{{ID: 1, Models: []routing.PlazaModel{{Name: " LISTED "}}}})
	require.Equal(t, snap.UpdatedAt, pruned.UpdatedAt)
	require.Len(t, pruned.Groups, 1)
	require.Equal(t, snap.Groups[1].Models, pruned.Groups[1].Models)
	require.Equal(t, int64(25), pruned.Groups[1].SampleCount)
	require.NotContains(t, pruned.Groups, int64(2))
	require.Len(t, snap.Groups[1].Models, 2, "shared data must remain immutable")
}

type stubPlazaHealthCache struct {
	snapshot *domain.PlazaHealthSnapshot
	gets     int
}

func (c *stubPlazaHealthCache) Get(context.Context) (*domain.PlazaHealthSnapshot, bool) {
	c.gets++
	return c.snapshot, c.snapshot != nil
}

func (c *stubPlazaHealthCache) Set(_ context.Context, snapshot *domain.PlazaHealthSnapshot, _ time.Duration) {
	c.snapshot = snapshot
}

func testPlazaHealthService(repo ports.ModelPlazaHealthRepository, cache ports.ModelPlazaHealthCache, locks leaderlock.LeaderLockCache) *ModelPlazaHealthService {
	return &ModelPlazaHealthService{
		repo: repo, cache: cache, locks: locks, nowFn: time.Now, enabled: true, workerEnabled: true,
	}
}

func TestModelPlazaHealthService_LeaseLimitsRefreshAndSnapshotExpires(t *testing.T) {
	ctx := context.Background()
	repo := &stubModelPlazaHealthRepo{
		succRows: []domain.ModelPlazaSuccessAggRow{{GroupID: 1, ModelKey: "gpt-5.4", Succ15m: 10, Succ60m: 10}},
	}
	cache := &stubPlazaHealthCache{}
	locks := &testutil.FakeLeaderLockCache{}
	first := testPlazaHealthService(repo, cache, locks)
	second := testPlazaHealthService(repo, cache, locks)
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	first.nowFn = func() time.Time { return now }
	second.nowFn = first.nowFn

	require.NotNil(t, first.GetSnapshot(ctx), "a cold worker can refresh as part of a request")
	for range 10 {
		require.Same(t, cache.snapshot, first.GetSnapshot(ctx))
	}
	require.Equal(t, 1, cache.gets)
	require.NoError(t, second.refresh(ctx))
	require.Equal(t, 1, repo.calls)
	require.Equal(t, cache.snapshot, second.GetSnapshot(ctx))

	now = now.Add(plazaHealthRefreshInterval)
	require.NoError(t, second.refresh(ctx))
	require.Equal(t, 1, repo.calls, "a stale cache still requires the cluster lease")

	now = now.Add(plazaHealthRedisTTL)
	require.Nil(t, second.GetSnapshot(ctx))
	locks.AcquireErr = errors.New("Redis unavailable")
	require.Error(t, second.refresh(ctx))
	require.Same(t, cache.snapshot, second.GetSnapshot(ctx), "a refresh error preserves the previous snapshot")
	require.Equal(t, 1, repo.calls, "Redis outage must not fan out into database scans")
}

func TestModelPlazaHealthService_APIOnlyReadsSharedSnapshot(t *testing.T) {
	ctx := context.Background()
	repo := &stubModelPlazaHealthRepo{}
	cache := &stubPlazaHealthCache{}
	locks := &testutil.FakeLeaderLockCache{AcquireErr: errors.New("API-only node attempted to acquire the lease")}
	reader := testPlazaHealthService(repo, cache, locks)
	reader.workerEnabled = false
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	reader.nowFn = func() time.Time { return now }

	require.Nil(t, reader.GetSnapshot(ctx))

	cache.snapshot = &domain.PlazaHealthSnapshot{UpdatedAt: now}
	require.Same(t, cache.snapshot, reader.GetSnapshot(ctx))

	now = now.Add(plazaHealthRedisTTL)
	require.Nil(t, reader.GetSnapshot(ctx))
	require.Equal(t, 3, cache.gets)
	require.Zero(t, repo.calls)
	require.Zero(t, repo.trendCalls)
}

func TestModelPlazaHealthService_RefreshesTrendsWithEachSnapshot(t *testing.T) {
	ctx := context.Background()
	repo := &stubModelPlazaHealthRepo{bucketRows: []domain.ModelPlazaBucketRow{
		{GroupID: 1, ModelKey: "gpt-5.4", BucketIndex: 11, SuccessCount: 6},
	}}
	locks := &testutil.FakeLeaderLockCache{}
	svc := testPlazaHealthService(repo, &stubPlazaHealthCache{}, locks)
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	svc.nowFn = func() time.Time { return now }

	require.NoError(t, svc.refresh(ctx))
	require.Equal(t, 1, repo.trendCalls)
	now = now.Add(plazaHealthRefreshInterval)
	require.NoError(t, locks.ReleaseLeaderLock(ctx, plazaHealthRefreshLease, locks.HeldBy(plazaHealthRefreshLease)))
	repo.bucketRows = nil
	require.NoError(t, svc.refresh(ctx))
	require.Equal(t, 2, repo.trendCalls)
	lastSnapshot := svc.GetSnapshot(ctx)
	require.Equal(t, now, lastSnapshot.TrendUpdatedAt)

	now = now.Add(plazaHealthRefreshInterval)
	require.NoError(t, locks.ReleaseLeaderLock(ctx, plazaHealthRefreshLease, locks.HeldBy(plazaHealthRefreshLease)))
	repo.trendErr = context.DeadlineExceeded
	repo.succRows = []domain.ModelPlazaSuccessAggRow{{GroupID: 1, ModelKey: "gpt-5.4", Succ15m: 5, Succ60m: 5}}
	require.ErrorIs(t, svc.refresh(ctx), context.DeadlineExceeded)
	require.Same(t, lastSnapshot, svc.GetSnapshot(ctx))
}

func TestModelPlazaHealthService_DisabledDoesNotReadRedisOrLogs(t *testing.T) {
	repo := &stubModelPlazaHealthRepo{}
	cache := &stubPlazaHealthCache{}
	svc := testPlazaHealthService(repo, cache, &testutil.FakeLeaderLockCache{})
	svc.opsMonitorEnabled = func(context.Context) bool { return false }

	require.Nil(t, svc.GetSnapshot(context.Background()))
	require.NoError(t, svc.refresh(context.Background()))
	require.Zero(t, cache.gets)
	require.Zero(t, repo.calls)
}

func TestBuildPlazaHealthSnapshot_UsesGroupRollupMedian(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	snap := BuildPlazaHealthSnapshot(now, []domain.ModelPlazaSuccessAggRow{
		{GroupID: 1, ModelKey: "fast-model", Succ15m: 5, Succ60m: 5, P50TTFT15m: f64Ptr(500)},
		{GroupID: 1, ModelKey: "slow-model", Succ15m: 5, Succ60m: 5, P50TTFT15m: f64Ptr(12000)},
		// True request-level group median from GROUPING SETS rollup
		{GroupID: 1, ModelKey: "", Succ15m: 10, Succ60m: 10, P50TTFT15m: f64Ptr(950)},
	}, nil, nil)

	g1 := snap.Groups[1]
	require.NotNil(t, g1)
	require.NotNil(t, g1.P50TTFTMs)
	require.Equal(t, 950, *g1.P50TTFTMs)
	require.Equal(t, PlazaHealthStatusHealthy, g1.Status)
}
