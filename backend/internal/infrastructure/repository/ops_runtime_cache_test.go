package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	miniredis "github.com/alicebob/miniredis/v2"
	redis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func newOpsCacheForTest(t *testing.T) (*opsRuntimeCache, *redis.Client) {
	t.Helper()
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return NewOpsRuntimeCache(client), client
}

func TestRedisSystemLogStoreRetainsLatest500(t *testing.T) {
	store, client := newOpsCacheForTest(t)
	sink := ops.NewOpsSystemLogSink(nil)
	sink.ConfigureRedisOnlyStore(store, nil)
	t.Cleanup(sink.Stop)
	base := time.Date(2026, 7, 15, 1, 0, 0, 0, time.UTC)
	inputs := make([]*domain.OpsInsertSystemLogInput, 0, 600)
	for i := 0; i < 600; i++ {
		inputs = append(inputs, &domain.OpsInsertSystemLogInput{
			CreatedAt: base.Add(time.Duration(i) * time.Millisecond),
			Host:      "api-node-1",
			Level:     "warn",
			Component: "app",
			Message:   fmt.Sprintf("log-%03d", i),
			RequestID: fmt.Sprintf("req-%03d", i),
			ExtraJSON: `{"status_code":500}`,
		})
	}

	written, err := store.AppendRecentLogs(context.Background(), inputs)
	if err != nil {
		t.Fatalf("AppendRecentLogs() error: %v", err)
	}
	if written != 600 {
		t.Fatalf("written = %d, want 600", written)
	}
	if length := client.LLen(context.Background(), redisSystemLogKey).Val(); length != redisSystemLogLimit {
		t.Fatalf("redis list length = %d, want %d", length, redisSystemLogLimit)
	}

	result, err := sink.ListRedisSystemLogs(context.Background(), &domain.OpsSystemLogFilter{Page: 1, PageSize: 200})
	if err != nil {
		t.Fatalf("ListRedisSystemLogs() error: %v", err)
	}
	if result.Total != redisSystemLogLimit || len(result.Logs) != 200 {
		t.Fatalf("unexpected list result: total=%d len=%d", result.Total, len(result.Logs))
	}
	if result.Logs[0].Message != "log-599" {
		t.Fatalf("newest message = %q, want log-599", result.Logs[0].Message)
	}

	lastPage, err := sink.ListRedisSystemLogs(context.Background(), &domain.OpsSystemLogFilter{Page: 3, PageSize: 200})
	if err != nil {
		t.Fatalf("ListRedisSystemLogs(page 3) error: %v", err)
	}
	if len(lastPage.Logs) != 100 {
		t.Fatalf("last page length = %d, want 100", len(lastPage.Logs))
	}
	if lastPage.Logs[99].Message != "log-100" {
		t.Fatalf("oldest retained log = %q, want log-100", lastPage.Logs[99].Message)
	}
}

func TestOpsRuntimeCachePreservesKeysAndOwnerChecks(t *testing.T) {
	cache, client := newOpsCacheForTest(t)
	ctx := t.Context()
	const key = "ops:custom-lease"
	acquired, err := cache.TryAcquireLeaderLock(ctx, key, "first", time.Minute)
	require.NoError(t, err)
	require.True(t, acquired)
	require.Equal(t, "first", client.Get(ctx, key).Val())
	acquired, err = cache.TryAcquireLeaderLock(ctx, key, "second", time.Minute)
	require.NoError(t, err)
	require.False(t, acquired)
	require.NoError(t, cache.ReleaseLeaderLock(ctx, key, "second"))
	require.Equal(t, "first", client.Get(ctx, key).Val())
	require.NoError(t, cache.ReleaseLeaderLock(ctx, key, "first"))
	require.Zero(t, client.Exists(ctx, key).Val())

	at := time.Unix(1770000000, 0)
	require.NoError(t, cache.SaveLastReportRun(ctx, "daily", at))
	const dailyKey = "ops:scheduled_reports:last_run:daily"
	require.Equal(t, "1770000000", client.Get(ctx, dailyKey).Val())
	require.Equal(t, 14*24*time.Hour, client.TTL(ctx, dailyKey).Val())
	got, err := cache.LastReportRun(ctx, "daily")
	require.NoError(t, err)
	require.True(t, at.Equal(got))
	require.NoError(t, cache.Ping(ctx))
	total, idle, ok := cache.PoolStats()
	require.True(t, ok)
	require.GreaterOrEqual(t, total, idle)
	require.Nil(t, NewOpsRuntimeCache(nil))
}

func TestOpsRecentLogsDeleteOnlyMatchingRawRows(t *testing.T) {
	cache, client := newOpsCacheForTest(t)
	ctx := t.Context()
	_, err := cache.AppendRecentLogs(ctx, []*domain.OpsInsertSystemLogInput{
		{Message: "keep", Level: "warn"}, nil, {Message: "remove", Level: "error"},
	})
	require.NoError(t, err)
	require.NoError(t, client.LPush(ctx, redisSystemLogKey, "legacy-unreadable").Err())
	sink := ops.NewOpsSystemLogSink(nil)
	t.Cleanup(sink.Stop)
	sink.ConfigureRedisOnlyStore(cache, nil)
	removed, err := sink.DeleteRedisSystemLogs(ctx, &domain.OpsSystemLogCleanupFilter{Level: "ERROR"})
	require.NoError(t, err)
	require.EqualValues(t, 1, removed)
	items, err := cache.RecentLogs(ctx)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, "keep", items[0].Message)
	require.EqualValues(t, 2, client.LLen(ctx, redisSystemLogKey).Val())
}
