//go:build unit

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func f64Ptr(v float64) *float64 { return &v }

type stubModelPlazaHealthRepo struct {
	succRows   []ModelPlazaSuccessAggRow
	failRows   []ModelPlazaFailureAggRow
	bucketRows []ModelPlazaBucketRow
	err        error
	trendErr   error
	calls      int
	trendCalls int
}

func (s *stubModelPlazaHealthRepo) QueryPassiveHealthWindow(
	_ context.Context,
	_ PlazaHealthScope,
	_, _, _ time.Time,
) ([]ModelPlazaSuccessAggRow, []ModelPlazaFailureAggRow, error) {
	s.calls++
	if s.err != nil {
		return nil, nil, s.err
	}
	return s.succRows, s.failRows, nil
}

func (s *stubModelPlazaHealthRepo) QueryPassiveHealthBuckets6h(
	_ context.Context,
	_ PlazaHealthScope,
	_, _ time.Time,
) ([]ModelPlazaBucketRow, error) {
	s.trendCalls++
	if s.trendErr != nil {
		return nil, s.trendErr
	}
	return s.bucketRows, nil
}

func TestBuildPlazaHealthSnapshot_WindowsAndStateMachine(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	succRows := []ModelPlazaSuccessAggRow{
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

	failRows := []ModelPlazaFailureAggRow{
		{GroupID: 10, ModelKey: "fallback-60m", Fail15m: 0, Fail60m: 1},
		{GroupID: 10, ModelKey: "low-fail-degraded", Fail15m: 2, Fail60m: 2},
		{GroupID: 20, ModelKey: "broken-model", Fail15m: 5, Fail60m: 5},
	}

	bucketRows := []ModelPlazaBucketRow{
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

func TestFilterPlazaHealthSnapshot_UsesCurrentGroupAndModelVisibility(t *testing.T) {
	snap := &PlazaHealthSnapshot{
		UpdatedAt: time.Now().UTC(),
		Groups: map[int64]*PlazaGroupHealth{
			1: {Status: PlazaHealthStatusUnhealthy, SampleCount: 25, Models: map[string]*PlazaModelHealth{
				"listed": {Status: PlazaHealthStatusHealthy}, "old-private-model": {Status: PlazaHealthStatusUnhealthy},
			}},
			2: {Models: map[string]*PlazaModelHealth{"listed": {Status: PlazaHealthStatusUnhealthy}}},
		},
	}

	pruned := FilterPlazaHealthSnapshot(snap, []PlazaGroup{{ID: 1, Models: []PlazaModel{{Name: " LISTED "}}}})
	require.Equal(t, snap.UpdatedAt, pruned.UpdatedAt)
	require.Len(t, pruned.Groups, 1)
	require.Equal(t, map[string]*PlazaModelHealth{"listed": {Status: PlazaHealthStatusHealthy}}, pruned.Groups[1].Models)
	require.Zero(t, pruned.Groups[1].SampleCount)
	require.Len(t, snap.Groups[1].Models, 2, "shared data must remain immutable")
}

type stubPlazaHealthCache struct {
	snapshot *PlazaHealthSnapshot
	gets     int
}

func (c *stubPlazaHealthCache) Get(context.Context) (*PlazaHealthSnapshot, bool) {
	c.gets++
	return c.snapshot, c.snapshot != nil
}

func (c *stubPlazaHealthCache) Set(_ context.Context, snapshot *PlazaHealthSnapshot, _ time.Duration) {
	c.snapshot = snapshot
}

func testPlazaHealthService(repo ModelPlazaHealthRepository, cache ModelPlazaHealthCache, locks LeaderLockCache) *ModelPlazaHealthService {
	return &ModelPlazaHealthService{
		repo: repo, cache: cache, locks: locks, nowFn: time.Now, enabled: true, workerEnabled: true,
		loadScope: func(context.Context) (PlazaHealthScope, error) {
			return PlazaHealthScope{1: {"gpt-5.4"}}, nil
		},
	}
}

func TestModelPlazaHealthService_LeaseLimitsRefreshAndSnapshotExpires(t *testing.T) {
	ctx := context.Background()
	repo := &stubModelPlazaHealthRepo{
		succRows: []ModelPlazaSuccessAggRow{{GroupID: 1, ModelKey: "gpt-5.4", Succ15m: 10, Succ60m: 10}},
	}
	cache := &stubPlazaHealthCache{}
	locks := &fakeLeaderLockCache{}
	first := testPlazaHealthService(repo, cache, locks)
	second := testPlazaHealthService(repo, cache, locks)
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	first.nowFn = func() time.Time { return now }
	second.nowFn = first.nowFn

	for range 10 {
		require.Nil(t, first.GetSnapshot(ctx))
	}
	require.Zero(t, repo.calls)
	require.Zero(t, cache.gets)
	require.NoError(t, first.refresh(ctx))
	require.NoError(t, second.refresh(ctx))
	require.Equal(t, 1, repo.calls)
	require.Equal(t, cache.snapshot, second.GetSnapshot(ctx))

	now = now.Add(plazaHealthRefreshInterval)
	require.NoError(t, second.refresh(ctx))
	require.Equal(t, 1, repo.calls, "a stale cache still requires the cluster lease")

	now = now.Add(plazaHealthRedisTTL)
	require.Nil(t, second.GetSnapshot(ctx))
	locks.acquireErr = errors.New("Redis unavailable")
	require.Error(t, second.refresh(ctx))
	require.Equal(t, 1, repo.calls, "Redis outage must not fan out into database scans")
}

func TestModelPlazaHealthService_APIOnlyReadsSharedSnapshot(t *testing.T) {
	ctx := context.Background()
	repo := &stubModelPlazaHealthRepo{}
	cache := &stubPlazaHealthCache{}
	locks := &fakeLeaderLockCache{acquireErr: errors.New("API-only node attempted to acquire the lease")}
	reader := testPlazaHealthService(repo, cache, locks)
	reader.workerEnabled = false
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	reader.nowFn = func() time.Time { return now }

	require.NoError(t, reader.refresh(ctx))
	require.Nil(t, reader.GetSnapshot(ctx))

	cache.snapshot = &PlazaHealthSnapshot{UpdatedAt: now}
	require.NoError(t, reader.refresh(ctx))
	require.Same(t, cache.snapshot, reader.GetSnapshot(ctx))

	now = now.Add(plazaHealthRedisTTL)
	require.NoError(t, reader.refresh(ctx))
	require.Nil(t, reader.GetSnapshot(ctx))
	require.Equal(t, 3, cache.gets)
	require.Zero(t, repo.calls)
	require.Zero(t, repo.trendCalls)
}

func TestModelPlazaHealthService_ReusesTrendsUntilRefreshIsDue(t *testing.T) {
	ctx := context.Background()
	repo := &stubModelPlazaHealthRepo{bucketRows: []ModelPlazaBucketRow{
		{GroupID: 1, ModelKey: "gpt-5.4", BucketIndex: 11, SuccessCount: 6},
	}}
	locks := &fakeLeaderLockCache{}
	svc := testPlazaHealthService(repo, &stubPlazaHealthCache{}, locks)
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	svc.nowFn = func() time.Time { return now }

	require.NoError(t, svc.refresh(ctx))
	require.Equal(t, 1, repo.trendCalls)
	first := svc.GetSnapshot(ctx)

	now = now.Add(plazaHealthRefreshInterval)
	require.NoError(t, locks.ReleaseLeaderLock(ctx, plazaHealthRefreshLease, locks.heldBy(plazaHealthRefreshLease)))
	repo.bucketRows = nil
	require.NoError(t, svc.refresh(ctx))
	require.Equal(t, 1, repo.trendCalls)
	require.Equal(t, first.TrendUpdatedAt, svc.GetSnapshot(ctx).TrendUpdatedAt)
	require.Equal(t, first.Groups[1].Models["gpt-5.4"].Buckets6h, svc.GetSnapshot(ctx).Groups[1].Models["gpt-5.4"].Buckets6h)

	now = now.Add(plazaHealthTrendInterval)
	require.NoError(t, locks.ReleaseLeaderLock(ctx, plazaHealthRefreshLease, locks.heldBy(plazaHealthRefreshLease)))
	require.NoError(t, svc.refresh(ctx))
	require.Equal(t, 2, repo.trendCalls)
	require.Equal(t, now, svc.GetSnapshot(ctx).TrendUpdatedAt)

	now = now.Add(plazaHealthTrendInterval)
	require.NoError(t, locks.ReleaseLeaderLock(ctx, plazaHealthRefreshLease, locks.heldBy(plazaHealthRefreshLease)))
	repo.trendErr = context.DeadlineExceeded
	repo.succRows = []ModelPlazaSuccessAggRow{{GroupID: 1, ModelKey: "gpt-5.4", Succ15m: 5, Succ60m: 5}}
	require.NoError(t, svc.refresh(ctx))
	latest := svc.GetSnapshot(ctx)
	require.Equal(t, now, latest.UpdatedAt)
	require.Equal(t, now.Add(-plazaHealthTrendInterval), latest.TrendUpdatedAt)
	require.Equal(t, PlazaHealthStatusHealthy, latest.Groups[1].Models["gpt-5.4"].Status)
}

func TestModelPlazaHealthService_DisabledDoesNotReadRedisOrLogs(t *testing.T) {
	repo := &stubModelPlazaHealthRepo{}
	cache := &stubPlazaHealthCache{}
	svc := testPlazaHealthService(repo, cache, &fakeLeaderLockCache{})
	svc.opsMonitorEnabled = func(context.Context) bool { return false }

	require.Nil(t, svc.GetSnapshot(context.Background()))
	require.NoError(t, svc.refresh(context.Background()))
	require.Zero(t, cache.gets)
	require.Zero(t, repo.calls)
}

func TestBuildPlazaHealthSnapshot_UsesGroupRollupMedian(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	snap := BuildPlazaHealthSnapshot(now, []ModelPlazaSuccessAggRow{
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
