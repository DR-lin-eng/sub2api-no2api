//go:build integration

package repository

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSessionLimitLeaseReleaseOnlyByOwner(t *testing.T) {
	ctx := context.Background()
	cache := NewSessionLimitCache(testRedis(t), 5).(*sessionLimitCache)
	const accountID = int64(9101)

	allowed, created, err := cache.RegisterSessionLease(ctx, accountID, "s1", 1, time.Minute, "tok-a")
	require.NoError(t, err)
	require.True(t, allowed)
	require.True(t, created)

	allowed, _, err = cache.RegisterSessionLease(ctx, accountID, "s2", 1, time.Minute, "tok-b")
	require.NoError(t, err)
	require.False(t, allowed, "slot is full")

	released, err := cache.ReleaseSessionLease(ctx, accountID, "s1", "tok-other")
	require.NoError(t, err)
	require.False(t, released)

	released, err = cache.ReleaseSessionLease(ctx, accountID, "s1", "tok-a")
	require.NoError(t, err)
	require.True(t, released)
	released, err = cache.ReleaseSessionLease(ctx, accountID, "s1", "tok-a")
	require.NoError(t, err)
	require.False(t, released, "release is idempotent")

	allowed, created, err = cache.RegisterSessionLease(ctx, accountID, "s2", 1, time.Minute, "tok-b")
	require.NoError(t, err)
	require.True(t, allowed)
	require.True(t, created)
}

func TestSessionLimitLeaseRevokedByConcurrentRegistration(t *testing.T) {
	ctx := context.Background()
	cache := NewSessionLimitCache(testRedis(t), 5).(*sessionLimitCache)
	const accountID = int64(9102)

	_, created, err := cache.RegisterSessionLease(ctx, accountID, "shared", 2, time.Minute, "creator")
	require.NoError(t, err)
	require.True(t, created)

	// 旧路径（未启用租约的实例）注册/刷新同一会话也必须撤销创建者释放权。
	allowed, err := cache.RegisterSession(ctx, accountID, "shared", 2, time.Minute)
	require.NoError(t, err)
	require.True(t, allowed)
	released, err := cache.ReleaseSessionLease(ctx, accountID, "shared", "creator")
	require.NoError(t, err)
	require.False(t, released)
	active, err := cache.IsSessionActive(ctx, accountID, "shared")
	require.NoError(t, err)
	require.True(t, active)

	_, created, err = cache.RegisterSessionLease(ctx, accountID, "refreshed", 2, time.Minute, "creator2")
	require.NoError(t, err)
	require.True(t, created)
	require.NoError(t, cache.RefreshSession(ctx, accountID, "refreshed", time.Minute))
	released, err = cache.ReleaseSessionLease(ctx, accountID, "refreshed", "creator2")
	require.NoError(t, err)
	require.False(t, released)
}

func TestSessionLimitLeaseConcurrentSameSessionNeverClearsServedRequest(t *testing.T) {
	ctx := context.Background()
	cache := NewSessionLimitCache(testRedis(t), 5).(*sessionLimitCache)
	const accountID = int64(9103)
	const workers = 64

	var wg sync.WaitGroup
	createdCount := make(chan string, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			token := fmt.Sprintf("tok-%d", i)
			allowed, created, err := cache.RegisterSessionLease(ctx, accountID, "hot", 1, time.Minute, token)
			require.NoError(t, err)
			require.True(t, allowed)
			if created {
				createdCount <- token
			}
		}(i)
	}
	wg.Wait()
	close(createdCount)
	var creators []string
	for token := range createdCount {
		creators = append(creators, token)
	}
	require.Len(t, creators, 1)

	// 所有请求都“失败”并尝试释放；后续注册已撤销创建者租约，会话必须保留。
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			released, err := cache.ReleaseSessionLease(ctx, accountID, "hot", fmt.Sprintf("tok-%d", i))
			require.NoError(t, err)
			require.False(t, released)
		}(i)
	}
	wg.Wait()
	active, err := cache.IsSessionActive(ctx, accountID, "hot")
	require.NoError(t, err)
	require.True(t, active)
}
