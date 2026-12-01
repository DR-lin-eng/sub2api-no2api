//go:build integration

package repository

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func newInflightTestCache(t *testing.T) *billingCache {
	return NewBillingCache(testRedis(t)).(*billingCache)
}

func TestBillingInflightReservationConcurrentNoOverdraft(t *testing.T) {
	ctx := context.Background()
	cache := newInflightTestCache(t)
	const userID = int64(81001)

	var allowed atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			res, err := cache.ReserveInflight(ctx, userID, fmt.Sprintf("tok-%d", i), 1, 10, time.Minute, 256)
			require.NoError(t, err)
			if res.Allowed {
				allowed.Add(1)
			}
		}(i)
	}
	wg.Wait()
	require.Equal(t, int32(10), allowed.Load(), "balance 10 / amount 1 admits exactly 10 concurrent requests")

	res, err := cache.ReserveInflight(ctx, userID, "probe", 1, 10, time.Minute, 256)
	require.NoError(t, err)
	require.False(t, res.Allowed)
	require.InDelta(t, 10, res.Inflight, 1e-9)
}

func TestBillingInflightReservationReleaseAndGrace(t *testing.T) {
	ctx := context.Background()
	cache := newInflightTestCache(t)
	const userID = int64(81002)

	res, err := cache.ReserveInflight(ctx, userID, "a", 3, 5, time.Minute, 256)
	require.NoError(t, err)
	require.True(t, res.Allowed)
	res, err = cache.ReserveInflight(ctx, userID, "b", 3, 5, time.Minute, 256)
	require.NoError(t, err)
	require.False(t, res.Allowed, "5 - 3 < 3")

	require.NoError(t, cache.ReleaseInflight(ctx, userID, "a", 0))
	require.NoError(t, cache.ReleaseInflight(ctx, userID, "a", 0), "release is idempotent")
	res, err = cache.ReserveInflight(ctx, userID, "b", 3, 5, time.Minute, 256)
	require.NoError(t, err)
	require.True(t, res.Allowed, "first in-flight request after release is admitted")

	require.NoError(t, cache.ReleaseInflight(ctx, userID, "b", 150*time.Millisecond))
	res, err = cache.ReserveInflight(ctx, userID, "c", 3, 5, time.Minute, 256)
	require.NoError(t, err)
	require.False(t, res.Allowed, "grace keeps the released amount until settlement becomes visible")
	time.Sleep(250 * time.Millisecond)
	res, err = cache.ReserveInflight(ctx, userID, "c", 3, 5, time.Minute, 256)
	require.NoError(t, err)
	require.True(t, res.Allowed)
	require.InDelta(t, 3, res.Inflight, 1e-9)
}

func TestBillingInflightReservationBoundedAndExpires(t *testing.T) {
	ctx := context.Background()
	cache := newInflightTestCache(t)
	const userID = int64(81003)

	for i := 0; i < 4; i++ {
		res, err := cache.ReserveInflight(ctx, userID, fmt.Sprintf("t%d", i), 0.01, 1000, 100*time.Millisecond, 4)
		require.NoError(t, err)
		require.True(t, res.Allowed)
	}
	res, err := cache.ReserveInflight(ctx, userID, "over", 0.01, 1000, time.Minute, 4)
	require.NoError(t, err)
	require.False(t, res.Allowed)
	require.True(t, res.AtCapacity)

	time.Sleep(200 * time.Millisecond)
	res, err = cache.ReserveInflight(ctx, userID, "after", 0.01, 1000, time.Minute, 4)
	require.NoError(t, err)
	require.True(t, res.Allowed, "expired reservations are cleaned without a renewal goroutine")
	require.InDelta(t, 0.01, res.Inflight, 1e-9)
}

func BenchmarkBillingInflightReservation(b *testing.B) {
	if integrationRedis == nil {
		b.Skip("integration redis unavailable")
	}
	ctx := context.Background()
	cache := NewBillingCache(integrationRedis).(*billingCache)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		token := fmt.Sprintf("bench-%d", i)
		if _, err := cache.ReserveInflight(ctx, 81999, token, 0.01, 1e9, time.Minute, 256); err != nil {
			b.Fatal(err)
		}
		if err := cache.ReleaseInflight(ctx, 81999, token, 0); err != nil {
			b.Fatal(err)
		}
	}
}
