package repository

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func newDurableUsageBillingRedisTestRepository(t *testing.T) (*queuedUsageBillingRepository, *redis.Client) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return &queuedUsageBillingRepository{rdb: rdb}, rdb
}

func TestDurableUsageBillingOverlayIsIdempotentAndCompletes(t *testing.T) {
	repo, rdb := newDurableUsageBillingRedisTestRepository(t)
	ctx := context.Background()
	cmd := &service.UsageBillingCommand{
		RequestID:           "durable-overlay",
		APIKeyID:            17,
		UserID:              15,
		GroupID:             16,
		BalanceCost:         2.25,
		SubscriptionCost:    3.5,
		APIKeyQuotaCost:     4.75,
		APIKeyRateLimitCost: 5.25,
	}
	cmd.Normalize()

	repo.reconcilePendingOverlay(cmd)
	repo.reconcilePendingOverlay(cmd)
	require.InDelta(t, 2.25, mustRedisFloat(t, rdb, usageBillingPendingBalanceKey(15)), 1e-9)
	require.InDelta(t, 3.5, mustRedisFloat(t, rdb, usageBillingPendingSubscriptionKey(15, 16)), 1e-9)
	require.InDelta(t, 4.75, mustRedisFloat(t, rdb, usageBillingPendingAPIKeyQuotaKey(17)), 1e-9)
	require.InDelta(t, 5.25, mustRedisFloat(t, rdb, usageBillingPendingAPIKeyRateLimitKey(17)), 1e-9)
	require.InDelta(t, 5.25, mustRedisFloat(t, rdb, usageBillingPendingAPIKeyUsageKey(17)), 1e-9)
	require.EqualValues(t, 1, rdb.Exists(ctx, usageBillingOverlayKey(cmd.RequestID, cmd.APIKeyID)).Val())

	require.NoError(t, rdb.Set(ctx, billingBalanceKey(15), 100, time.Hour).Err())
	require.NoError(t, rdb.HSet(ctx, billingSubKey(15, 16), "status", "active").Err())
	require.NoError(t, rdb.HSet(ctx, billingRateLimitKey(17), "usage_5h", 1).Err())
	require.NoError(t, repo.completePendingOverlay(cmd))

	require.Zero(t, mustRedisFloat(t, rdb, usageBillingPendingBalanceKey(15)))
	require.Zero(t, mustRedisFloat(t, rdb, usageBillingPendingSubscriptionKey(15, 16)))
	require.Zero(t, mustRedisFloat(t, rdb, usageBillingPendingAPIKeyQuotaKey(17)))
	require.Zero(t, mustRedisFloat(t, rdb, usageBillingPendingAPIKeyRateLimitKey(17)))
	require.Zero(t, mustRedisFloat(t, rdb, usageBillingPendingAPIKeyUsageKey(17)))
	require.Zero(t, rdb.Exists(ctx, usageBillingOverlayKey(cmd.RequestID, cmd.APIKeyID)).Val())
	require.Zero(t, rdb.Exists(ctx, billingBalanceKey(15), billingSubKey(15, 16), billingRateLimitKey(17)).Val())
	require.EqualValues(t, 1, rdb.Exists(ctx, usageBillingCompletedKey(cmd.RequestID, cmd.APIKeyID)).Val())

	// A cross-node wake can complete the job before the producer publishes its
	// Redis overlay. The completion marker makes that late projection a no-op.
	repo.reconcilePendingOverlay(cmd)
	require.Zero(t, mustRedisFloat(t, rdb, usageBillingPendingBalanceKey(15)))
	require.Zero(t, rdb.Exists(ctx, usageBillingOverlayKey(cmd.RequestID, cmd.APIKeyID)).Val())
}

func TestDurableUsageBillingCompletionMarkerOutlivesMutationOverlay(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	repo := &queuedUsageBillingRepository{rdb: rdb}
	cmd := &service.UsageBillingCommand{RequestID: "completion-marker-ttl", APIKeyID: 41, UserID: 42, BalanceCost: 1}
	cmd.Normalize()

	repo.reconcilePendingOverlay(cmd)
	require.NoError(t, repo.completePendingOverlay(cmd))
	marker := usageBillingCompletedKey(cmd.RequestID, cmd.APIKeyID)
	require.EqualValues(t, 1, rdb.Exists(context.Background(), marker).Val())

	// A delayed producer must still be a no-op after the old five-minute window;
	// the marker is deliberately aligned with the mutation overlay TTL.
	mr.FastForward(usageBillingCompletionTTL - time.Second)
	require.EqualValues(t, 1, rdb.Exists(context.Background(), marker).Val())
	repo.reconcilePendingOverlay(cmd)
	require.Zero(t, mustRedisFloat(t, rdb, usageBillingPendingBalanceKey(cmd.UserID)))
}

func TestDurableUsageBillingOverlayCanRebuildAfterRedisLoss(t *testing.T) {
	repo, rdb := newDurableUsageBillingRedisTestRepository(t)
	ctx := context.Background()
	cmd := &service.UsageBillingCommand{RequestID: "redis-rebuild", APIKeyID: 7, UserID: 9, BalanceCost: 1.5}
	cmd.Normalize()

	repo.reconcilePendingOverlay(cmd)
	require.NoError(t, rdb.FlushDB(ctx).Err())
	repo.reconcilePendingOverlay(cmd)
	require.InDelta(t, 1.5, mustRedisFloat(t, rdb, usageBillingPendingBalanceKey(9)), 1e-9)
	require.InDelta(t, 1.5, mustRedisFloat(t, rdb, usageBillingPendingAPIKeyUsageKey(7)), 1e-9)
}

func TestPendingAPIKeyUsageCostsUsesBatchedRedisRead(t *testing.T) {
	_, rdb := newDurableUsageBillingRedisTestRepository(t)
	ctx := context.Background()
	require.NoError(t, rdb.Set(ctx, usageBillingPendingAPIKeyUsageKey(7), "1.25", 0).Err())
	require.NoError(t, rdb.Set(ctx, usageBillingPendingAPIKeyUsageKey(9), "2.5", 0).Err())

	cache := &billingCache{rdb: rdb}
	costs, err := cache.GetPendingAPIKeyUsageCosts(ctx, []int64{7, 8, 9})
	require.NoError(t, err)
	require.Equal(t, map[int64]float64{7: 1.25, 8: 0, 9: 2.5}, costs)
}

func TestDurableUsageBillingInsertBatchReturnsStatuses(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := &queuedUsageBillingRepository{db: db}

	rows := sqlmock.NewRows([]string{"request_id", "api_key_id", "stored_fingerprint", "status"}).
		AddRow("inserted", int64(1), "", "inserted").
		AddRow("pending", int64(2), "original", "pending").
		AddRow("applied", int64(3), "original", "applied").
		AddRow("conflict", int64(4), "", "conflict")
	mock.ExpectQuery(regexp.QuoteMeta("FROM unnest(")).WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).WillReturnRows(rows)

	results, err := repo.insertEnqueueBatch(context.Background(), []usageBillingBatchInput{
		{RequestID: "inserted", APIKeyID: 1}, {RequestID: "pending", APIKeyID: 2},
		{RequestID: "applied", APIKeyID: 3}, {RequestID: "conflict", APIKeyID: 4},
	})
	require.NoError(t, err)
	require.Equal(t, usageBillingEnqueueInserted, results[usageBillingRequestKey("inserted", 1)].status)
	require.Equal(t, usageBillingEnqueuePending, results[usageBillingRequestKey("pending", 2)].status)
	require.Equal(t, usageBillingEnqueueApplied, results[usageBillingRequestKey("applied", 3)].status)
	require.Equal(t, usageBillingEnqueueConflict, results[usageBillingRequestKey("conflict", 4)].status)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDurableUsageBillingFlushBatchDeduplicatesInMemory(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := &queuedUsageBillingRepository{
		db:             db,
		commandTimeout: time.Second,
		consumerCount:  1,
		wakeCh:         make(chan struct{}, 1),
	}
	first := service.UsageBillingCommand{RequestID: "same", APIKeyID: 5, UserID: 1, BalanceCost: 1}
	first.Normalize()
	conflict := first
	conflict.BalanceCost = 2
	conflict.RequestFingerprint = ""
	conflict.Normalize()
	payload, err := json.Marshal(&first)
	require.NoError(t, err)

	rows := sqlmock.NewRows([]string{"request_id", "api_key_id", "stored_fingerprint", "status"}).
		AddRow("same", int64(5), "", "inserted")
	mock.ExpectQuery(regexp.QuoteMeta("FROM unnest(")).WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).WillReturnRows(rows)

	batch := []usageBillingEnqueueRequest{
		{cmd: first, payload: payload, resultCh: make(chan usageBillingEnqueueResult, 1)},
		{cmd: first, payload: payload, resultCh: make(chan usageBillingEnqueueResult, 1)},
		{cmd: conflict, payload: payload, resultCh: make(chan usageBillingEnqueueResult, 1)},
	}
	repo.flushEnqueueBatch(batch)
	require.Equal(t, usageBillingEnqueueInserted, (<-batch[0].resultCh).status)
	require.Equal(t, usageBillingEnqueuePending, (<-batch[1].resultCh).status)
	require.Equal(t, usageBillingEnqueueConflict, (<-batch[2].resultCh).status)
	require.Empty(t, repo.wakeCh, "the batcher must wait for overlay reconciliation before waking consumers")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageBillingRetryDelayIsBounded(t *testing.T) {
	require.Equal(t, time.Second, usageBillingRetryDelay(1, 30*time.Second))
	require.Equal(t, 8*time.Second, usageBillingRetryDelay(4, 30*time.Second))
	require.Equal(t, 30*time.Second, usageBillingRetryDelay(20, 30*time.Second))
}

func TestUsageBillingConsumerWaitOnlyLeaderPolls(t *testing.T) {
	repo := &queuedUsageBillingRepository{
		pollInterval: 10 * time.Millisecond,
		wakeCh:       make(chan struct{}, 2),
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.True(t, repo.waitForConsumer(ctx, 0), "leader should wake on fallback timer")

	followerDone := make(chan bool, 1)
	go func() { followerDone <- repo.waitForConsumer(ctx, 1) }()
	select {
	case <-followerDone:
		t.Fatal("non-leader consumer polled without an explicit wake")
	case <-time.After(30 * time.Millisecond):
	}
	repo.wakeCh <- struct{}{}
	require.True(t, <-followerDone)
}

func TestUsageBillingAutoModeWakesFromDurableReadyBacklog(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	mock.ExpectQuery(regexp.QuoteMeta("SELECT EXISTS")).WillReturnRows(
		sqlmock.NewRows([]string{"exists"}).AddRow(true),
	)

	repo := &queuedUsageBillingRepository{
		db:                         db,
		commandTimeout:             time.Second,
		autoMinConsumers:           0,
		autoScaleCooldown:          time.Second,
		autoInFlightHigh:           100,
		autoUsageWorkerBacklogHigh: 100,
		autoDBPoolWaitHigh:         time.Second,
		runtime: &usageBillingQueueRuntime{
			mode:                "auto",
			configuredConsumers: 4,
			effectiveConsumers:  atomic.Int64{},
			retryClassTotals:    make(map[string]uint64),
		},
		wakeCh: make(chan struct{}, 4),
	}
	repo.runtime.effectiveConsumers.Store(0)
	repo.sampleAndAdjustUsageBillingLoad(context.Background())
	require.Equal(t, int64(1), repo.runtime.effectiveConsumers.Load())
	require.True(t, repo.runtime.readyBacklog)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestTruncateUsageBillingError(t *testing.T) {
	require.Empty(t, truncateUsageBillingError(nil))
	require.Len(t, truncateUsageBillingError(errors.New(string(make([]byte, 3000)))), 2000)
}

func mustRedisFloat(t *testing.T, rdb *redis.Client, key string) float64 {
	t.Helper()
	value, err := rdb.Get(context.Background(), key).Float64()
	if errors.Is(err, redis.Nil) {
		return 0
	}
	require.NoError(t, err)
	return value
}

func TestUsageBillingClaimBatchAndPollBounds(t *testing.T) {
	repo := &queuedUsageBillingRepository{
		readBatchSize: 128, rescueBatchSize: 7, runtime: &usageBillingQueueRuntime{},
	}
	for _, tc := range []struct {
		active int64
		want   int
	}{{1, 128}, {2, 64}, {4, 32}, {8, 32}} {
		repo.runtime.activeBatches.Store(tc.active)
		require.Equal(t, tc.want, repo.claimBatchSize(false))
		require.Equal(t, 7, repo.claimBatchSize(true))
	}
	repo.readBatchSize = 5
	require.Equal(t, 5, repo.claimBatchSize(false))
	for range 100 {
		delay := usageBillingPollDelay(time.Second)
		require.GreaterOrEqual(t, delay, 800*time.Millisecond)
		require.LessOrEqual(t, delay, time.Second)
	}
}

func TestDurableUsageBillingFailedBatchNeverAcknowledgesPartialResults(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := &queuedUsageBillingRepository{
		db: db, commandTimeout: time.Second, runtime: &usageBillingQueueRuntime{},
	}
	failure := errors.New("write not committed")
	rows := sqlmock.NewRows([]string{"request_id", "api_key_id", "stored_fingerprint", "status"}).
		AddRow("one", 1, "", "inserted").AddRow("two", 2, "", "inserted").RowError(1, failure)
	mock.ExpectQuery("FROM unnest").WillReturnRows(rows).RowsWillBeClosed()
	batch := []usageBillingEnqueueRequest{
		{cmd: service.UsageBillingCommand{RequestID: "one", APIKeyID: 1}, resultCh: make(chan usageBillingEnqueueResult, 1)},
		{cmd: service.UsageBillingCommand{RequestID: "two", APIKeyID: 2}, resultCh: make(chan usageBillingEnqueueResult, 1)},
	}
	repo.flushEnqueueBatch(batch)
	for _, in := range batch {
		result := <-in.resultCh
		require.ErrorIs(t, result.err, failure)
		require.Empty(t, result.status)
	}
	require.Zero(t, repo.runtime.enqueuedTotal.Load())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDurableUsageBillingConcurrentInsertRechecksOnce(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := &queuedUsageBillingRepository{db: db}
	inputs := []usageBillingBatchInput{{RequestID: "one", APIKeyID: 1}, {RequestID: "two", APIKeyID: 2}}
	cols := []string{"request_id", "api_key_id", "stored_fingerprint", "status"}
	for _, status := range []string{"pending", "applied", "conflict", "recheck"} {
		mock.ExpectQuery("FROM unnest").WillReturnRows(sqlmock.NewRows(cols).
			AddRow("one", 1, "", "inserted").AddRow("two", 2, "", "recheck"))
		mock.ExpectQuery("FROM unnest").WithArgs(sqlmock.AnyArg(), "{2}", sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(cols).AddRow("two", 2, "original", status))
		results, err := repo.insertEnqueueBatch(t.Context(), inputs)
		require.NoError(t, err)
		require.Equal(t, usageBillingEnqueueInserted, results[usageBillingRequestKey("one", 1)].status)
		rechecked := results[usageBillingRequestKey("two", 2)]
		if status == "recheck" {
			require.Error(t, rechecked.err)
		} else {
			require.NoError(t, rechecked.err)
			require.EqualValues(t, status, rechecked.status)
		}
		if status == "pending" || status == "applied" {
			wrong := &usageBillingEnqueueRequest{cmd: service.UsageBillingCommand{RequestFingerprint: "changed"}}
			right := &usageBillingEnqueueRequest{cmd: service.UsageBillingCommand{RequestFingerprint: "original"}}
			require.Equal(t, usageBillingEnqueueConflict, rechecked.forRequest(wrong, wrong).status)
			require.EqualValues(t, status, rechecked.forRequest(right, wrong).status)
		}
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDurableUsageBillingCleanupPipelineIsolatesFailures(t *testing.T) {
	repo, rdb := newDurableUsageBillingRedisTestRepository(t)
	ctx := t.Context()
	commands := []*service.UsageBillingCommand{
		{RequestID: "a", APIKeyID: 1, UserID: 4, BalanceCost: 1},
		{RequestID: "b", APIKeyID: 2, UserID: 4, BalanceCost: 2},
		{RequestID: "c", APIKeyID: 3, UserID: 4, BalanceCost: 3, APIKeyQuotaCost: 3, APIKeyAuthCacheKey: "fixture"},
	}
	for _, cmd := range commands {
		cmd.Normalize()
		repo.reconcilePendingOverlay(cmd)
	}
	key := apiKeyAuthCacheKey("fixture")
	require.NoError(t, rdb.Set(ctx, key, "cached", time.Hour).Err())
	// Cold Lua cache after restart. Each command still gets a confirmed result.
	require.NoError(t, rdb.ScriptFlush(ctx).Err())
	for _, err := range repo.completePendingOverlays(ctx, commands) {
		require.NoError(t, err)
	}
	require.Zero(t, rdb.Exists(ctx, key).Val())
	require.Zero(t, mustRedisFloat(t, rdb, usageBillingPendingBalanceKey(4)))
	for _, cmd := range commands {
		cmd.RequestID += "-next"
		repo.reconcilePendingOverlay(cmd)
	}
	broken := usageBillingOverlayKey(commands[1].RequestID, 2)
	require.NoError(t, rdb.Del(ctx, broken).Err())
	require.NoError(t, rdb.LPush(ctx, broken, "wrong type").Err())
	errs := repo.completePendingOverlays(ctx, commands)
	require.NoError(t, errs[0])
	require.Error(t, errs[1])
	require.NoError(t, errs[2])
	require.Equal(t, float64(2), mustRedisFloat(t, rdb, usageBillingPendingBalanceKey(4)))
	require.NoError(t, rdb.Set(ctx, broken, commands[1].RequestFingerprint, 0).Err())
	require.NoError(t, repo.completePendingOverlay(commands[1]))
	require.Zero(t, mustRedisFloat(t, rdb, usageBillingPendingBalanceKey(4)))
}

func TestDurableUsageBillingBatchSizeAndWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := &queuedUsageBillingRepository{enqueueCh: make(chan usageBillingEnqueueRequest, 80)}
		start := time.Now()
		first := usageBillingEnqueueRequest{}
		require.Len(t, repo.collectEnqueueBatch(t.Context(), first), 1)
		require.Equal(t, time.Millisecond, time.Since(start))
		for range cap(repo.enqueueCh) {
			repo.enqueueCh <- first
		}
		start = time.Now()
		require.Len(t, repo.collectEnqueueBatch(t.Context(), first), 64)
		require.Zero(t, time.Since(start))
		require.Len(t, repo.enqueueCh, 17)
	})
}
