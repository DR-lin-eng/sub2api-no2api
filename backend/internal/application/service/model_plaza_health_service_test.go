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
	calls      int
}

func (s *stubModelPlazaHealthRepo) QueryPassiveHealthWindow(
	_ context.Context,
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
	_, _ time.Time,
) ([]ModelPlazaBucketRow, error) {
	if s.err != nil {
		return nil, s.err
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
		{GroupID: 10, ModelKey: "claude-sonnet-4-5", BucketIndex: 0, SuccessCount: 10, FailureCount: 0}, // g
		{GroupID: 10, ModelKey: "claude-sonnet-4-5", BucketIndex: 1, SuccessCount: 9, FailureCount: 1},  // w (90%)
		{GroupID: 10, ModelKey: "claude-sonnet-4-5", BucketIndex: 2, SuccessCount: 1, FailureCount: 3},  // r (25%)
		{GroupID: 10, ModelKey: "claude-sonnet-4-5", BucketIndex: 3, SuccessCount: 1, FailureCount: 0},  // i (<2)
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

func TestFilterSnapshotByGroups_PrunesInvisibleGroups(t *testing.T) {
	snap := &PlazaHealthSnapshot{
		UpdatedAt: time.Now().UTC(),
		Groups: map[int64]*PlazaGroupHealth{
			1: {Status: PlazaHealthStatusHealthy},
			2: {Status: PlazaHealthStatusUnhealthy},
			3: {Status: PlazaHealthStatusDegraded},
		},
	}

	pruned := FilterSnapshotByGroups(snap, map[int64]struct{}{1: {}, 3: {}})
	require.Len(t, pruned.Groups, 2)
	require.Contains(t, pruned.Groups, int64(1))
	require.Contains(t, pruned.Groups, int64(3))
	require.NotContains(t, pruned.Groups, int64(2))
}

func TestModelPlazaHealthService_PreservesLastSnapshotOnError(t *testing.T) {
	repo := &stubModelPlazaHealthRepo{
		succRows: []ModelPlazaSuccessAggRow{
			{GroupID: 1, ModelKey: "gpt-5.4", Succ15m: 10, Succ60m: 10, P50TTFT15m: f64Ptr(840)},
		},
	}
	svc := NewModelPlazaHealthService(repo, nil)
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	svc.nowFn = func() time.Time { return now }

	snap1, err := svc.GetSnapshot(context.Background())
	require.NoError(t, err)
	require.Contains(t, snap1.Groups, int64(1))
	require.Equal(t, 1, repo.calls)

	// Fresh cache hit within 90s should not hit repo again.
	now = now.Add(30 * time.Second)
	snap2, err := svc.GetSnapshot(context.Background())
	require.NoError(t, err)
	require.Equal(t, snap1, snap2)
	require.Equal(t, 1, repo.calls)

	// After 90s, repo fails -> stale snapshot must be preserved.
	now = now.Add(70 * time.Second)
	repo.err = errors.New("db timeout")
	snap3, err := svc.GetSnapshot(context.Background())
	require.NoError(t, err)
	require.Equal(t, snap1, snap3)
	require.Equal(t, 2, repo.calls)
}

func TestModelPlazaHealthService_EmptyWhenOpsMonitoringDisabled(t *testing.T) {
	repo := &stubModelPlazaHealthRepo{
		succRows: []ModelPlazaSuccessAggRow{
			{GroupID: 1, ModelKey: "gpt-5.4", Succ15m: 20, Succ60m: 20, P50TTFT15m: f64Ptr(840)},
		},
	}
	svc := NewModelPlazaHealthService(repo, nil)
	svc.opsMonitorEnabled = func(context.Context) bool { return false }

	snap, err := svc.GetSnapshot(context.Background())
	require.NoError(t, err)
	require.Empty(t, snap.Groups)
	require.Equal(t, 0, repo.calls)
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
