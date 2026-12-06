//go:build unit

package scheduler

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type priorityAdmissionBenchmarkCache struct {
	testutil.StubConcurrencyCacheForTest
}

func (c *priorityAdmissionBenchmarkCache) AcquireAccountSlot(context.Context, int64, int, string) (bool, error) {
	return true, nil
}

func (c *priorityAdmissionBenchmarkCache) ReleaseAccountSlot(context.Context, int64, string) error {
	return nil
}

func (c *priorityAdmissionBenchmarkCache) AcquirePriorityAccountSlot(context.Context, domain.PriorityAccountAdmissionRequest) (domain.PriorityAccountAdmissionStatus, error) {
	return PriorityAccountAdmissionAcquired, nil
}

func (c *priorityAdmissionBenchmarkCache) CancelPriorityAccountWait(context.Context, int64, string) error {
	return nil
}

func (c *priorityAdmissionBenchmarkCache) AcquirePriorityUserSlot(context.Context, domain.PriorityUserAdmissionRequest) (domain.PriorityAccountAdmissionStatus, error) {
	return PriorityAccountAdmissionAcquired, nil
}

func (c *priorityAdmissionBenchmarkCache) CancelPriorityUserWait(context.Context, int64, string) error {
	return nil
}

func TestPriorityAdmissionFeatureOffUsesLegacyPathOnly(t *testing.T) {
	cache := &testutil.PriorityAdmissionCacheForTest{}
	cache.AcquireResult = true
	svc := NewConcurrencyService(cache)
	ctx := WithRequestSchedulingTier(context.Background(), domain.RequestSchedulingTierLow)

	result, err := svc.AcquireAccountSlot(ctx, 41, 1)
	require.NoError(t, err)
	require.True(t, result.Acquired)
	result.ReleaseFunc()
	require.Equal(t, 1, cache.LegacyAcquireCalls)
	require.Zero(t, cache.PriorityAcquireCalls)
}

func TestPriorityAdmissionEnabledUsesExplicitGatewayTier(t *testing.T) {
	cache := &testutil.PriorityAdmissionCacheForTest{
		PriorityStatuses: []domain.PriorityAccountAdmissionStatus{PriorityAccountAdmissionRejected},
	}
	cache.AcquireResult = true
	svc := NewConcurrencyService(cache)
	enablePriorityAdmissionForTest(svc, 256, 256<<20)

	// Untagged internal work stays on the legacy path.
	legacyResult, err := svc.AcquireAccountSlot(context.Background(), 42, 1)
	require.NoError(t, err)
	require.True(t, legacyResult.Acquired)
	legacyResult.ReleaseFunc()

	ctx := WithRequestSchedulingTier(context.Background(), domain.RequestSchedulingTierLow)
	priorityResult, err := svc.AcquireAccountSlotForTier(ctx, 42, 1, domain.RequestSchedulingTierLow)
	require.NoError(t, err)
	require.False(t, priorityResult.Acquired)
	require.Equal(t, 1, cache.LegacyAcquireCalls)
	require.Equal(t, 1, cache.PriorityAcquireCalls)
	require.Equal(t, domain.RequestSchedulingTierLow, cache.PriorityRequests[0].Tier)
	require.False(t, cache.PriorityRequests[0].Register)
}

func TestPriorityAdmissionEnabledFailsClosedWhenCacheErrors(t *testing.T) {
	cache := &testutil.PriorityAdmissionCacheForTest{PriorityErr: errors.New("redis down")}
	svc := NewConcurrencyService(cache)
	enablePriorityAdmissionForTest(svc, 256, 256<<20)

	ctx := WithRequestSchedulingTier(context.Background(), domain.RequestSchedulingTierNormal)
	result, err := svc.AcquireAccountSlotForTier(ctx, 43, 1, domain.RequestSchedulingTierNormal)
	require.Nil(t, result)
	require.ErrorIs(t, err, ErrPriorityAdmissionUnavailable)
}

func TestPriorityAdmissionInstanceBudgetReservesQuarterForOtherTier(t *testing.T) {
	cache := &testutil.PriorityAdmissionCacheForTest{}
	cache.WaitAllowed = true
	svc := NewConcurrencyService(cache)
	enablePriorityAdmissionForTest(svc, 4, 100)

	var leases []*PriorityUserWaitLease
	for i := 0; i < 3; i++ {
		lease, allowed, err := svc.BeginPriorityUserWait(int64(i+1), 1, 20, domain.RequestSchedulingTierNormal, 25, time.Second)
		require.NoError(t, err)
		require.True(t, allowed)
		leases = append(leases, lease)
	}
	lease, allowed, err := svc.BeginPriorityUserWait(10, 1, 20, domain.RequestSchedulingTierNormal, 1, time.Second)
	require.NoError(t, err)
	require.False(t, allowed, "normal tier must stop at 75% of the instance budget")
	require.Nil(t, lease)

	priorityLease, allowed, err := svc.BeginPriorityUserWait(11, 1, 20, domain.RequestSchedulingTierPriority, 25, time.Second)
	require.NoError(t, err)
	require.True(t, allowed, "the reserved quarter remains available to priority traffic")
	leases = append(leases, priorityLease)

	lease, allowed, err = svc.BeginPriorityUserWait(12, 1, 20, domain.RequestSchedulingTierPriority, 1, time.Second)
	require.NoError(t, err)
	require.False(t, allowed, "the global count and byte limits are hard caps")
	require.Nil(t, lease)
	require.Equal(t, PriorityAdmissionPendingSnapshot{
		PriorityCount: 1,
		NormalCount:   3,
		TotalCount:    4,
		PriorityBytes: 25,
		NormalBytes:   75,
		TotalBytes:    100,
	}, svc.PriorityAdmissionPendingSnapshot())

	for _, activeLease := range leases {
		activeLease.Close()
	}
	require.Equal(t, PriorityAdmissionPendingSnapshot{}, svc.PriorityAdmissionPendingSnapshot())
}

func TestPriorityAdmissionInstanceTierBudgetUsesStrictFloor(t *testing.T) {
	for _, tc := range []struct {
		limit        int
		allowedFirst int
	}{
		{limit: 1, allowedFirst: 0},
		{limit: 2, allowedFirst: 1},
		{limit: 3, allowedFirst: 2},
	} {
		t.Run(fmt.Sprintf("limit_%d", tc.limit), func(t *testing.T) {
			cache := &testutil.PriorityAdmissionCacheForTest{}
			svc := NewConcurrencyService(cache)
			enablePriorityAdmissionForTest(svc, tc.limit, 1024)

			var leases []*PriorityUserWaitLease
			for i := 0; i < tc.allowedFirst; i++ {
				lease, allowed, err := svc.BeginPriorityUserWait(int64(i+1), 1, 20, domain.RequestSchedulingTierPriority, 0, time.Second)
				require.NoError(t, err)
				require.True(t, allowed)
				leases = append(leases, lease)
			}
			lease, allowed, err := svc.BeginPriorityUserWait(100, 1, 20, domain.RequestSchedulingTierPriority, 0, time.Second)
			require.NoError(t, err)
			require.False(t, allowed)
			require.Nil(t, lease)

			for _, active := range leases {
				active.Close()
			}
		})
	}
}

func TestPriorityAdmissionRequestSnapshotSurvivesGlobalDisable(t *testing.T) {
	cache := &testutil.PriorityAdmissionCacheForTest{
		PriorityUserStatuses: []domain.PriorityAccountAdmissionStatus{PriorityAccountAdmissionRejected},
	}
	svc := NewConcurrencyService(cache)
	enablePriorityAdmissionForTest(svc, 4, 100)
	ctx, enabled := svc.WithPriorityAdmissionRequestSnapshot(context.Background(), domain.RequestSchedulingTierNormal)
	require.True(t, enabled)
	svc.SetPriorityAdmissionRuntimeConfig(DefaultPriorityAdmissionRuntimeConfig())

	result, err := svc.AcquireUserSlotForTier(ctx, 1, 1, domain.RequestSchedulingTierNormal)
	require.NoError(t, err)
	require.False(t, result.Acquired)
	require.Len(t, cache.PriorityUserRequests, 1)

	lease, allowed, err := svc.BeginPriorityUserWaitForContext(ctx, 1, 1, 4, domain.RequestSchedulingTierNormal, 10, time.Second)
	require.NoError(t, err)
	require.True(t, allowed)
	lease.Close()
}

func TestPriorityAdmissionLowTierAccountSnapshotAttemptsRedisOnce(t *testing.T) {
	cache := &testutil.PriorityAdmissionCacheForTest{
		PriorityStatuses: []domain.PriorityAccountAdmissionStatus{PriorityAccountAdmissionRejected},
	}
	svc := NewConcurrencyService(cache)
	enablePriorityAdmissionForTest(svc, 4, 100)
	ctx, enabled := svc.WithPriorityAdmissionRequestSnapshot(context.Background(), domain.RequestSchedulingTierLow)
	require.True(t, enabled)

	for i := 0; i < 2; i++ {
		result, err := svc.AcquireAccountSlotForTier(ctx, int64(i+1), 1, domain.RequestSchedulingTierLow)
		require.NoError(t, err)
		require.False(t, result.Acquired)
		require.True(t, result.PriorityAdmissionTerminal)
	}
	require.Equal(t, 1, cache.PriorityAcquireCalls)
}

func TestPriorityAdmissionRefreshStartsNewWebSocketTurn(t *testing.T) {
	cache := &testutil.PriorityAdmissionCacheForTest{
		PriorityStatuses: []domain.PriorityAccountAdmissionStatus{
			PriorityAccountAdmissionRejected,
			PriorityAccountAdmissionRejected,
		},
	}
	svc := NewConcurrencyService(cache)
	enablePriorityAdmissionForTest(svc, 4, 100)
	ctx, enabled := svc.RefreshPriorityAdmissionRequestSnapshot(context.Background(), domain.RequestSchedulingTierLow)
	require.True(t, enabled)

	result, err := svc.AcquireAccountSlotForTier(ctx, 1, 1, domain.RequestSchedulingTierLow)
	require.NoError(t, err)
	require.True(t, result.PriorityAdmissionTerminal)
	ctx, enabled = svc.RefreshPriorityAdmissionRequestSnapshot(ctx, domain.RequestSchedulingTierLow)
	require.True(t, enabled)
	refreshedSnapshot := ctx.Value(priorityAdmissionRequestSnapshotContextKey{}).(*priorityAdmissionRequestSnapshot)
	require.Nil(t, refreshedSnapshot.baseContext.Value(priorityAdmissionRequestSnapshotContextKey{}), "per-turn refresh must not retain an ever-growing snapshot context chain")
	result, err = svc.AcquireAccountSlotForTier(ctx, 2, 1, domain.RequestSchedulingTierLow)
	require.NoError(t, err)
	require.True(t, result.PriorityAdmissionTerminal)
	require.Equal(t, 2, cache.PriorityAcquireCalls)

	svc.SetPriorityAdmissionRuntimeConfig(DefaultPriorityAdmissionRuntimeConfig())
	ctx, enabled = svc.RefreshPriorityAdmissionRequestSnapshot(ctx, domain.RequestSchedulingTierLow)
	require.False(t, enabled)
	require.False(t, svc.PriorityAdmissionEnabledForRequest(ctx))
}

func TestPriorityAdmissionLowTierNeverCreatesWaitLease(t *testing.T) {
	cache := &testutil.PriorityAdmissionCacheForTest{}
	cache.WaitAllowed = true
	svc := NewConcurrencyService(cache)
	enablePriorityAdmissionForTest(svc, 256, 256<<20)

	userLease, allowed, err := svc.BeginPriorityUserWait(1, 1, 20, domain.RequestSchedulingTierLow, 10, time.Second)
	require.NoError(t, err)
	require.False(t, allowed)
	require.Nil(t, userLease)
	accountWaiter, allowed, err := svc.BeginPriorityAccountWait(1, 1, 20, domain.RequestSchedulingTierLow, 10, time.Second)
	require.NoError(t, err)
	require.False(t, allowed)
	require.Nil(t, accountWaiter)
	require.Equal(t, PriorityAdmissionPendingSnapshot{}, svc.PriorityAdmissionPendingSnapshot())
}

func TestPriorityAccountWaiterKeepsStableIDAndReleasesBudgetOnAcquire(t *testing.T) {
	cache := &testutil.PriorityAdmissionCacheForTest{
		PriorityStatuses: []domain.PriorityAccountAdmissionStatus{
			PriorityAccountAdmissionWaiting,
			PriorityAccountAdmissionAcquired,
		},
	}
	svc := NewConcurrencyService(cache)
	enablePriorityAdmissionForTest(svc, 4, 100)

	waiter, allowed, err := svc.BeginPriorityAccountWait(9, 1, 4, domain.RequestSchedulingTierPriority, 30, time.Second)
	require.NoError(t, err)
	require.True(t, allowed)
	require.Equal(t, int64(1), svc.PriorityAdmissionPendingSnapshot().TotalCount)

	result, status, err := waiter.TryAcquire(context.Background())
	require.NoError(t, err)
	require.Nil(t, result)
	require.Equal(t, PriorityAccountAdmissionWaiting, status)
	result, status, err = waiter.TryAcquire(context.Background())
	require.NoError(t, err)
	require.Equal(t, PriorityAccountAdmissionAcquired, status)
	require.True(t, result.Acquired)
	require.Equal(t, cache.PriorityRequests[0].RequestID, cache.PriorityRequests[1].RequestID)
	require.Zero(t, svc.PriorityAdmissionPendingSnapshot().TotalCount)
	result.ReleaseFunc()
	waiter.Close()
	require.Empty(t, cache.CancelledRequestIDs, "known successful acquisition must not add a cleanup RTT")
}

func TestPriorityUserWaitFailsClosedOnRedisError(t *testing.T) {
	cache := &testutil.PriorityAdmissionCacheForTest{PriorityUserErr: errors.New("redis timeout")}
	svc := NewConcurrencyService(cache)
	enablePriorityAdmissionForTest(svc, 4, 100)

	lease, allowed, err := svc.BeginPriorityUserWait(1, 1, 20, domain.RequestSchedulingTierNormal, 10, time.Second)
	require.NoError(t, err)
	require.True(t, allowed)
	result, status, err := lease.TryAcquire(context.Background())
	require.Nil(t, result)
	require.Equal(t, PriorityAccountAdmissionRejected, status)
	require.ErrorIs(t, err, ErrPriorityAdmissionUnavailable)
	require.Equal(t, PriorityAdmissionPendingSnapshot{}, svc.PriorityAdmissionPendingSnapshot())
	require.Len(t, cache.CancelledUserIDs, 1, "Redis failure still requires bounded explicit cleanup in addition to TTL expiry")
}

func BenchmarkPriorityAdmissionAccountAcquire(b *testing.B) {
	legacyCtx := context.Background()
	priorityCtx := WithRequestSchedulingTier(context.Background(), domain.RequestSchedulingTierPriority)
	b.Run("legacy_direct", func(b *testing.B) {
		svc := NewConcurrencyService(&priorityAdmissionBenchmarkCache{})
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			result, err := svc.acquireAccountSlotLegacy(legacyCtx, 1, 1)
			if err != nil || !result.Acquired {
				b.Fatalf("legacy acquire failed: %v", err)
			}
			result.ReleaseFunc()
		}
	})
	b.Run("feature_off_public", func(b *testing.B) {
		svc := NewConcurrencyService(&priorityAdmissionBenchmarkCache{})
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			result, err := svc.AcquireAccountSlot(legacyCtx, 1, 1)
			if err != nil || !result.Acquired {
				b.Fatalf("feature-off acquire failed: %v", err)
			}
			result.ReleaseFunc()
		}
	})
	b.Run("enabled_unsaturated", func(b *testing.B) {
		svc := NewConcurrencyService(&priorityAdmissionBenchmarkCache{})
		enablePriorityAdmissionForTest(svc, 256, 256<<20)
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			result, err := svc.AcquireAccountSlotForTier(priorityCtx, 1, 1, domain.RequestSchedulingTierPriority)
			if err != nil || !result.Acquired {
				b.Fatalf("enabled acquire failed: %v", err)
			}
			result.ReleaseFunc()
		}
	})
}

func enablePriorityAdmissionForTest(svc *ConcurrencyService, count int, bytes int64) {
	svc.SetPriorityAdmissionRuntimeConfig(PriorityAdmissionRuntimeConfig{
		Enabled:                 true,
		PendingLimitPerInstance: count,
		PendingBytesPerInstance: bytes,
	})
}
