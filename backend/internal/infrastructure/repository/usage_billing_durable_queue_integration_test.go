//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func newDurableBillingQueueIntegrationRepo() *queuedUsageBillingRepository {
	return &queuedUsageBillingRepository{
		direct:         &usageBillingRepository{db: integrationDB},
		db:             integrationDB,
		rdb:            integrationRedis,
		consumerCount:  2,
		readBatchSize:  128,
		pollInterval:   10 * time.Millisecond,
		commandTimeout: 15 * time.Second,
		maxRetryDelay:  time.Second,
		enqueueCh:      make(chan usageBillingEnqueueRequest, usageBillingEnqueueQueueSize),
		wakeCh:         make(chan struct{}, 2),
	}
}

func resetDurableBillingQueueTables(t *testing.T) {
	t.Helper()
	_, err := integrationDB.ExecContext(context.Background(), `
		TRUNCATE usage_billing_jobs, usage_billing_dead_letters, usage_billing_dedup RESTART IDENTITY
	`)
	require.NoError(t, err)
	require.NoError(t, integrationRedis.FlushDB(context.Background()).Err())
}

func TestDurableUsageBillingQueueSurvivesRedisLoss(t *testing.T) {
	resetDurableBillingQueueTables(t)
	ctx := context.Background()
	client := testEntClient(t)
	user := mustCreateUser(t, client, &service.User{
		Email:        fmt.Sprintf("durable-billing-%d@example.com", time.Now().UnixNano()),
		PasswordHash: "hash",
		Balance:      100,
	})
	apiKey := mustCreateApiKey(t, client, &service.APIKey{
		UserID: user.ID,
		Key:    "sk-durable-" + uuid.NewString(),
		Name:   "durable",
		Quota:  100,
	})
	account := mustCreateAccount(t, client, &service.Account{
		Name: "durable-account-" + uuid.NewString(),
		Type: service.AccountTypeAPIKey,
	})
	cmd := service.UsageBillingCommand{
		RequestID:             uuid.NewString(),
		APIKeyID:              apiKey.ID,
		UserID:                user.ID,
		AccountID:             account.ID,
		AccountType:           service.AccountTypeAPIKey,
		BalanceCost:           1.25,
		APIKeyQuotaCost:       1.25,
		QuotaPlatform:         service.PlatformOpenAI,
		UserPlatformQuotaCost: 1.25,
	}
	cmd.Normalize()
	payload, err := json.Marshal(&cmd)
	require.NoError(t, err)
	input := []usageBillingBatchInput{{
		RequestID:          cmd.RequestID,
		APIKeyID:           cmd.APIKeyID,
		RequestFingerprint: cmd.RequestFingerprint,
		Payload:            payload,
	}}

	// Stop before a memory-only request has reached the batcher. Its caller
	// has received no success, and may reconcile/retry with the original ID.
	abandoned := newDurableBillingQueueIntegrationRepo()
	interrupted, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { _, err := abandoned.Apply(interrupted, &cmd); done <- err }()
	select {
	case req := <-abandoned.enqueueCh:
		require.Equal(t, cmd.RequestFingerprint, req.cmd.RequestFingerprint)
	case <-time.After(3 * time.Second):
		t.Fatal("failed to exercise pre-commit window")
	}
	cancel()
	require.ErrorIs(t, <-done, context.Canceled)
	abandoned.Stop()
	var before int
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM usage_billing_jobs WHERE request_id=$1", cmd.RequestID).Scan(&before))
	require.Zero(t, before)
	repo := newDurableBillingQueueIntegrationRepo()
	statuses, err := repo.insertEnqueueBatch(ctx, input)
	require.NoError(t, err)
	require.Equal(t, usageBillingEnqueueInserted, statuses[usageBillingRequestKey(cmd.RequestID, cmd.APIKeyID)].status)
	repo.reconcilePendingOverlay(&cmd)

	// A fresh process after a lost commit acknowledgement must see pending,
	// retain the fingerprint and avoid a second job.
	repo.Stop()
	repo = newDurableBillingQueueIntegrationRepo()
	pending, err := repo.insertEnqueueBatch(ctx, input)
	require.NoError(t, err)
	require.Equal(t, usageBillingEnqueuePending, pending[usageBillingRequestKey(cmd.RequestID, cmd.APIKeyID)].status)
	var fingerprint string
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT request_fingerprint FROM usage_billing_jobs WHERE request_id=$1 AND api_key_id=$2", cmd.RequestID, cmd.APIKeyID).Scan(&fingerprint))
	require.Equal(t, cmd.RequestFingerprint, fingerprint)
	// Simulate total Redis data loss before PostgreSQL settlement.
	require.NoError(t, integrationRedis.FlushDB(ctx).Err())
	repo.recoverPendingOverlays()
	require.InDelta(t, 1.25, mustRedisFloat(t, integrationRedis, usageBillingPendingBalanceKey(user.ID)), 1e-9)
	require.InDelta(t, 1.25, mustRedisFloat(t, integrationRedis, usageBillingPendingAPIKeyUsageKey(apiKey.ID)), 1e-9)
	processed, err := repo.processUsageBillingCycle(ctx, 0, false)
	require.NoError(t, err)
	require.Equal(t, 1, processed)

	var balance, quotaUsed float64
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT balance FROM users WHERE id = $1", user.ID).Scan(&balance))
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT quota_used FROM api_keys WHERE id = $1", apiKey.ID).Scan(&quotaUsed))
	require.InDelta(t, 98.75, balance, 1e-9)
	require.InDelta(t, 1.25, quotaUsed, 1e-9)
	var platformUsage float64
	require.NoError(t, integrationDB.QueryRowContext(ctx, `
		SELECT daily_usage_usd FROM user_platform_quotas
		WHERE user_id = $1 AND platform = $2 AND deleted_at IS NULL
	`, user.ID, service.PlatformOpenAI).Scan(&platformUsage))
	require.InDelta(t, 1.25, platformUsage, 1e-9)

	var jobs, dedup int
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM usage_billing_jobs").Scan(&jobs))
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM usage_billing_dedup WHERE request_id = $1 AND api_key_id = $2", cmd.RequestID, cmd.APIKeyID).Scan(&dedup))
	require.Zero(t, jobs)
	require.Equal(t, 1, dedup)
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT request_fingerprint FROM usage_billing_dedup WHERE request_id=$1 AND api_key_id=$2", cmd.RequestID, cmd.APIKeyID).Scan(&fingerprint))
	require.Equal(t, cmd.RequestFingerprint, fingerprint)
	t.Logf("unacknowledged before commit=%d jobs, after replay balance=%.2f jobs=%d dedup=%d", before, balance, jobs, dedup)
	require.Zero(t, mustRedisFloat(t, integrationRedis, usageBillingPendingAPIKeyUsageKey(apiKey.ID)))

	statuses, err = repo.insertEnqueueBatch(ctx, input)
	require.NoError(t, err)
	require.Equal(t, usageBillingEnqueueApplied, statuses[usageBillingRequestKey(cmd.RequestID, cmd.APIKeyID)].status)
}

func TestDurableUsageBillingBatchUsesPersistedFingerprintForEachRetry(t *testing.T) {
	resetDurableBillingQueueTables(t)
	repo := newDurableBillingQueueIntegrationRepo()
	ctx := t.Context()
	client := testEntClient(t)
	user := mustCreateUser(t, client, &service.User{
		Email: uuid.NewString() + "@billing.invalid", PasswordHash: "hash", Balance: 100,
	})
	key := mustCreateApiKey(t, client, &service.APIKey{
		UserID: user.ID, Key: "sk-billing-" + uuid.NewString(), Name: "retry",
	})
	original := service.UsageBillingCommand{
		RequestID: uuid.NewString(), APIKeyID: key.ID, UserID: user.ID, BalanceCost: 1.25,
	}
	changed := original
	changed.BalanceCost = 2
	original.Normalize()
	changed.Normalize()
	require.NotEqual(t, original.RequestFingerprint, changed.RequestFingerprint)
	flush := func(cmds ...service.UsageBillingCommand) []usageBillingEnqueueStatus {
		t.Helper()
		batch := make([]usageBillingEnqueueRequest, len(cmds))
		for i, cmd := range cmds {
			payload, err := json.Marshal(cmd)
			require.NoError(t, err)
			batch[i] = usageBillingEnqueueRequest{cmd: cmd, payload: payload, resultCh: make(chan usageBillingEnqueueResult, 1)}
		}
		repo.flushEnqueueBatch(batch)
		statuses := make([]usageBillingEnqueueStatus, len(batch))
		for i, req := range batch {
			result := <-req.resultCh
			require.NoError(t, result.err)
			statuses[i] = result.status
		}
		return statuses
	}
	require.Equal(t, []usageBillingEnqueueStatus{usageBillingEnqueueInserted, usageBillingEnqueueConflict, usageBillingEnqueuePending},
		flush(original, changed, original))
	// A conflicting retry can arrive first. Its fingerprint must never
	// override the one committed by a previous producer.
	require.Equal(t, []usageBillingEnqueueStatus{usageBillingEnqueueConflict, usageBillingEnqueuePending, usageBillingEnqueueConflict},
		flush(changed, original, changed))
	count, err := repo.processUsageBillingCycle(ctx, 0, false)
	require.NoError(t, err)
	require.Equal(t, 1, count)
	want := []usageBillingEnqueueStatus{usageBillingEnqueueConflict, usageBillingEnqueueApplied}
	require.Equal(t, want, flush(changed, original))
	_, err = integrationDB.ExecContext(ctx, `
		WITH archived AS (
			DELETE FROM usage_billing_dedup WHERE request_id=$1 AND api_key_id=$2
			RETURNING request_id, api_key_id, request_fingerprint, created_at
		)
		INSERT INTO usage_billing_dedup_archive (request_id, api_key_id, request_fingerprint, created_at)
		SELECT * FROM archived`, original.RequestID, key.ID)
	require.NoError(t, err)
	require.Equal(t, want, flush(changed, original))
	count, err = repo.processUsageBillingCycle(ctx, 0, false)
	require.NoError(t, err)
	require.Zero(t, count)
	var balance float64
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT balance FROM users WHERE id=$1", user.ID).Scan(&balance))
	require.Equal(t, 98.75, balance)
}

func TestDurableUsageBillingQueueRetriesOverlayCompletionAfterPostgresCommit(t *testing.T) {
	resetDurableBillingQueueTables(t)
	ctx := context.Background()
	client := testEntClient(t)
	user := mustCreateUser(t, client, &service.User{
		Email:        fmt.Sprintf("durable-billing-overlay-retry-%d@example.com", time.Now().UnixNano()),
		PasswordHash: "hash",
		Balance:      100,
	})
	apiKey := mustCreateApiKey(t, client, &service.APIKey{
		UserID: user.ID,
		Key:    "sk-durable-overlay-retry-" + uuid.NewString(),
		Name:   "durable-overlay-retry",
	})
	account := mustCreateAccount(t, client, &service.Account{
		Name: "durable-overlay-retry-account-" + uuid.NewString(),
		Type: service.AccountTypeAPIKey,
	})
	cmd := service.UsageBillingCommand{
		RequestID:       "durable-overlay-retry-" + uuid.NewString(),
		APIKeyID:        apiKey.ID,
		UserID:          user.ID,
		AccountID:       account.ID,
		AccountType:     service.AccountTypeAPIKey,
		BalanceCost:     1.25,
		APIKeyQuotaCost: 1.25,
	}
	cmd.Normalize()
	payload, err := json.Marshal(&cmd)
	require.NoError(t, err)
	input := []usageBillingBatchInput{{
		RequestID:          cmd.RequestID,
		APIKeyID:           cmd.APIKeyID,
		RequestFingerprint: cmd.RequestFingerprint,
		Payload:            payload,
	}}

	repo := newDurableBillingQueueIntegrationRepo()
	statuses, err := repo.insertEnqueueBatch(ctx, input)
	require.NoError(t, err)
	require.Equal(t, usageBillingEnqueueInserted, statuses[usageBillingRequestKey(cmd.RequestID, cmd.APIKeyID)].status)
	repo.reconcilePendingOverlay(&cmd)
	require.InDelta(t, 1.25, mustRedisFloat(t, integrationRedis, usageBillingPendingAPIKeyUsageKey(apiKey.ID)), 1e-9)

	workingRedis := repo.rdb
	brokenRedis := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		DialTimeout:  25 * time.Millisecond,
		ReadTimeout:  25 * time.Millisecond,
		WriteTimeout: 25 * time.Millisecond,
		MaxRetries:   0,
	})
	repo.rdb = brokenRedis
	processed, err := repo.processUsageBillingCycle(ctx, 0, false)
	require.Equal(t, 1, processed)
	require.Error(t, err)
	require.NoError(t, brokenRedis.Close())
	repo.Stop()
	repo = newDurableBillingQueueIntegrationRepo()
	repo.rdb = workingRedis

	var balance float64
	var jobs int
	var settledAt *time.Time
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT balance FROM users WHERE id = $1", user.ID).Scan(&balance))
	require.InDelta(t, 98.75, balance, 1e-9)
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM usage_billing_jobs").Scan(&jobs))
	require.Equal(t, 1, jobs)
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT settled_at FROM usage_billing_jobs WHERE request_id = $1", cmd.RequestID).Scan(&settledAt))
	require.NotNil(t, settledAt)

	// Startup reconciliation treats settled jobs as completed and removes any
	// stale Redis overlay left by the failed post-commit cleanup.
	repo.recoverPendingOverlays()
	require.Zero(t, mustRedisFloat(t, integrationRedis, usageBillingPendingAPIKeyUsageKey(apiKey.ID)))
	_, err = integrationDB.ExecContext(ctx, "UPDATE usage_billing_jobs SET available_at = NOW()")
	require.NoError(t, err)
	processed, err = repo.processUsageBillingCycle(ctx, 0, false)
	require.NoError(t, err)
	require.Equal(t, 1, processed)
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM usage_billing_jobs").Scan(&jobs))
	require.Zero(t, jobs)
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT balance FROM users WHERE id = $1", user.ID).Scan(&balance))
	require.InDelta(t, 98.75, balance, 1e-9)
}

func TestDurableUsageBillingPermanentFailureCleansOverlayAndBlocksAutoRequeue(t *testing.T) {
	resetDurableBillingQueueTables(t)
	ctx := context.Background()
	cmd := service.UsageBillingCommand{
		RequestID:       "durable-permanent-" + uuid.NewString(),
		APIKeyID:        987654321,
		UserID:          987654321,
		BalanceCost:     1.25,
		APIKeyQuotaCost: 1.25,
	}
	cmd.Normalize()
	payload, err := json.Marshal(&cmd)
	require.NoError(t, err)
	_, err = integrationDB.ExecContext(ctx, `
		INSERT INTO usage_billing_jobs (request_id, api_key_id, request_fingerprint, payload)
		VALUES ($1, $2, $3, $4)
	`, cmd.RequestID, cmd.APIKeyID, cmd.RequestFingerprint, payload)
	require.NoError(t, err)
	repo := newDurableBillingQueueIntegrationRepo()
	repo.reconcilePendingOverlay(&cmd)
	require.InDelta(t, cmd.BalanceCost, mustRedisFloat(t, integrationRedis, usageBillingPendingBalanceKey(cmd.UserID)), 1e-9)

	processed, err := repo.processUsageBillingCycle(ctx, 0, false)
	require.NoError(t, err)
	require.Equal(t, 1, processed)

	var deadLetters, jobs int
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM usage_billing_dead_letters WHERE request_id = $1", cmd.RequestID).Scan(&deadLetters))
	require.Equal(t, 1, deadLetters)
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM usage_billing_jobs WHERE request_id = $1", cmd.RequestID).Scan(&jobs))
	require.Zero(t, jobs, "dead-letter cleanup should remove the settled queue row")
	require.Zero(t, mustRedisFloat(t, integrationRedis, usageBillingPendingBalanceKey(cmd.UserID)))

	input := []usageBillingBatchInput{{
		RequestID:          cmd.RequestID,
		APIKeyID:           cmd.APIKeyID,
		RequestFingerprint: cmd.RequestFingerprint,
		Payload:            payload,
	}}
	statuses, err := repo.insertEnqueueBatch(ctx, input)
	require.NoError(t, err)
	require.Equal(t, usageBillingEnqueueConflict, statuses[usageBillingRequestKey(cmd.RequestID, cmd.APIKeyID)].status)
}

func TestDurableUsageBillingQueueConcurrentConsumersApplyExactlyOnce(t *testing.T) {
	resetDurableBillingQueueTables(t)
	ctx := context.Background()
	client := testEntClient(t)
	user := mustCreateUser(t, client, &service.User{
		Email:        fmt.Sprintf("durable-billing-load-%d@example.com", time.Now().UnixNano()),
		PasswordHash: "hash",
		Balance:      10000,
	})
	apiKey := mustCreateApiKey(t, client, &service.APIKey{
		UserID: user.ID,
		Key:    "sk-durable-load-" + uuid.NewString(),
		Name:   "durable-load",
	})
	account := mustCreateAccount(t, client, &service.Account{
		Name: "durable-load-account-" + uuid.NewString(),
		Type: service.AccountTypeAPIKey,
	})

	const jobCount = 1000
	inputs := make([]usageBillingBatchInput, 0, jobCount)
	for i := 0; i < jobCount; i++ {
		cmd := service.UsageBillingCommand{
			RequestID:   fmt.Sprintf("durable-load-%s-%d", uuid.NewString(), i),
			APIKeyID:    apiKey.ID,
			UserID:      user.ID,
			AccountID:   account.ID,
			AccountType: service.AccountTypeAPIKey,
			BalanceCost: 0.01,
		}
		cmd.Normalize()
		payload, err := json.Marshal(&cmd)
		require.NoError(t, err)
		inputs = append(inputs, usageBillingBatchInput{
			RequestID:          cmd.RequestID,
			APIKeyID:           cmd.APIKeyID,
			RequestFingerprint: cmd.RequestFingerprint,
			Payload:            payload,
		})
	}
	repoA := newDurableBillingQueueIntegrationRepo()
	statuses, err := repoA.insertEnqueueBatch(ctx, inputs)
	require.NoError(t, err)
	require.Len(t, statuses, jobCount)
	repoB := newDurableBillingQueueIntegrationRepo()

	var wg sync.WaitGroup
	errCh := make(chan error, 2)
	for _, repo := range []*queuedUsageBillingRepository{repoA, repoB} {
		wg.Add(1)
		go func(repo *queuedUsageBillingRepository) {
			defer wg.Done()
			for {
				processed, processErr := repo.processUsageBillingCycle(ctx, 0, false)
				if processErr != nil {
					errCh <- processErr
					return
				}
				if processed == 0 {
					return
				}
			}
		}(repo)
	}
	wg.Wait()
	close(errCh)
	for processErr := range errCh {
		require.NoError(t, processErr)
	}

	var balance float64
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT balance FROM users WHERE id = $1", user.ID).Scan(&balance))
	require.InDelta(t, 9990, balance, 1e-7)
	var jobs, dedup int
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM usage_billing_jobs").Scan(&jobs))
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM usage_billing_dedup WHERE api_key_id = $1", apiKey.ID).Scan(&dedup))
	require.Zero(t, jobs)
	require.Equal(t, jobCount, dedup)
}

func TestDurableUsageBillingQueueConcurrent50000(t *testing.T) {
	if os.Getenv("SUB2API_RUN_50K_BILLING_TEST") != "1" {
		t.Skip("set SUB2API_RUN_50K_BILLING_TEST=1 to run the 50k billing stress test")
	}

	resetDurableBillingQueueTables(t)
	client := testEntClient(t)
	const (
		jobCount         = 50_000
		userCount        = 3_000
		primaryHotJobs   = 2_000
		secondaryHotJobs = 200
		initialBalance   = 100_000.0
		costPerJob       = 0.001
	)
	type hotUserTarget struct {
		user    *service.User
		apiKey  *service.APIKey
		account *service.Account
		jobs    int
	}
	targets := make([]hotUserTarget, userCount)
	for i := range targets {
		user := mustCreateUser(t, client, &service.User{
			Email:        fmt.Sprintf("durable-billing-50k-%d-%d@example.com", time.Now().UnixNano(), i),
			PasswordHash: "hash",
			Balance:      initialBalance,
		})
		targets[i] = hotUserTarget{
			user: user,
			apiKey: mustCreateApiKey(t, client, &service.APIKey{
				UserID: user.ID,
				Key:    fmt.Sprintf("sk-durable-50k-%d-%s", i, uuid.NewString()),
				Name:   fmt.Sprintf("durable-50k-%d", i),
			}),
			account: mustCreateAccount(t, client, &service.Account{
				Name: fmt.Sprintf("durable-50k-account-%d-%s", i, uuid.NewString()),
				Type: service.AccountTypeAPIKey,
			}),
		}
	}

	prefix := uuid.NewString()
	commands := make([]service.UsageBillingCommand, jobCount)
	for i := range commands {
		targetIndex := 0
		switch {
		case i < primaryHotJobs:
			targetIndex = 0
		case i < primaryHotJobs+secondaryHotJobs:
			targetIndex = 1
		default:
			targetIndex = 2 + (i-primaryHotJobs-secondaryHotJobs)%(userCount-2)
		}
		target := &targets[targetIndex]
		target.jobs++
		commands[i] = service.UsageBillingCommand{
			RequestID:   fmt.Sprintf("durable-50k-%s-%d", prefix, i),
			APIKeyID:    target.apiKey.ID,
			UserID:      target.user.ID,
			AccountID:   target.account.ID,
			AccountType: service.AccountTypeAPIKey,
			BalanceCost: costPerJob,
		}
	}

	repo := newDurableBillingQueueIntegrationRepo()
	repo.consumerCount = 4
	repo.cleanupBatchSize = 128
	repo.wakeCh = make(chan struct{}, repo.consumerCount)
	repo.start()
	defer repo.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	start := make(chan struct{})
	var ready sync.WaitGroup
	var done sync.WaitGroup
	var failures atomic.Int64
	firstErr := make(chan error, 1)
	ready.Add(jobCount)
	done.Add(jobCount)
	for i := range commands {
		go func(cmd *service.UsageBillingCommand) {
			defer done.Done()
			ready.Done()
			<-start
			if _, err := repo.Apply(ctx, cmd); err != nil {
				failures.Add(1)
				select {
				case firstErr <- err:
				default:
				}
			}
		}(&commands[i])
	}

	ready.Wait()
	startedAt := time.Now()
	close(start)
	done.Wait()
	enqueueElapsed := time.Since(startedAt)
	if failures.Load() != 0 {
		t.Fatalf("%d of %d billing submissions failed: %v", failures.Load(), jobCount, <-firstErr)
	}

	drainStartedAt := time.Now()
	var jobs, dedup int
	for {
		require.NoError(t, integrationDB.QueryRowContext(ctx, `
			SELECT
				(SELECT COUNT(*) FROM usage_billing_jobs),
				(SELECT COUNT(*) FROM usage_billing_dedup WHERE request_id LIKE $1)
		`, fmt.Sprintf("durable-50k-%s-%%", prefix)).Scan(&jobs, &dedup))
		if jobs == 0 && dedup == jobCount {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("billing queue did not drain: jobs=%d dedup=%d: %v", jobs, dedup, ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
	drainElapsed := time.Since(drainStartedAt)
	repo.Stop()

	for _, target := range targets {
		var balance float64
		require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT balance FROM users WHERE id = $1", target.user.ID).Scan(&balance))
		require.InDelta(t, initialBalance-float64(target.jobs)*costPerJob, balance, 1e-6)
	}
	require.Zero(t, jobs)
	require.Equal(t, jobCount, dedup)
	pendingBalance := 0.0
	for {
		pendingBalance = 0
		for _, target := range targets {
			pending, pendingErr := integrationRedis.Get(ctx, usageBillingPendingBalanceKey(target.user.ID)).Float64()
			if errors.Is(pendingErr, redis.Nil) {
				pending = 0
			} else {
				require.NoError(t, pendingErr)
			}
			pendingBalance += pending
		}
		if pendingBalance == 0 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("billing Redis overlay did not settle: pending_balance=%f", pendingBalance)
		case <-time.After(50 * time.Millisecond):
		}
	}
	activeMarkers := 0
	var cursor uint64
	for {
		keys, next, scanErr := integrationRedis.Scan(ctx, cursor, usageBillingOverlayPrefix+"*", 1000).Result()
		require.NoError(t, scanErr)
		activeMarkers += len(keys)
		cursor = next
		if cursor == 0 {
			break
		}
	}
	require.Zero(t, pendingBalance)
	for _, target := range targets {
		require.Zero(t, mustRedisFloat(t, integrationRedis, usageBillingPendingAPIKeyUsageKey(target.apiKey.ID)))
	}
	require.Zero(t, activeMarkers)
	t.Logf(
		"jobs=%d concurrent=%d enqueue_elapsed=%s enqueue_rate=%.0f jobs/s drain_elapsed=%s balance=%.3f dedup=%d pending_balance=%.3f active_overlays=%d",
		jobCount,
		jobCount,
		enqueueElapsed,
		float64(jobCount)/enqueueElapsed.Seconds(),
		drainElapsed,
		initialBalance*float64(len(targets))-jobCount*costPerJob,
		dedup,
		pendingBalance,
		activeMarkers,
	)
}

func BenchmarkDurableUsageBillingQueueEnqueue(b *testing.B) {
	_, err := integrationDB.ExecContext(context.Background(), `
		TRUNCATE usage_billing_jobs, usage_billing_dead_letters, usage_billing_dedup RESTART IDENTITY
	`)
	require.NoError(b, err)
	repo := &queuedUsageBillingRepository{
		direct:         &usageBillingRepository{db: integrationDB},
		db:             integrationDB,
		consumerCount:  4,
		readBatchSize:  128,
		pollInterval:   50 * time.Millisecond,
		commandTimeout: 15 * time.Second,
		maxRetryDelay:  30 * time.Second,
		enqueueCh:      make(chan usageBillingEnqueueRequest, usageBillingEnqueueQueueSize),
		wakeCh:         make(chan struct{}, 4),
	}
	repo.start()
	defer repo.Stop()

	var sequence atomic.Uint64
	started := time.Now()
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			n := sequence.Add(1)
			cmd := &service.UsageBillingCommand{
				RequestID: fmt.Sprintf("billing-benchmark-%d", n),
				APIKeyID:  1,
				UserID:    1,
			}
			if _, applyErr := repo.Apply(context.Background(), cmd); applyErr != nil {
				b.Error(applyErr)
				return
			}
		}
	})
	b.StopTimer()
	elapsed := time.Since(started)
	b.ReportMetric(float64(b.N)/elapsed.Minutes(), "rpm")
}

func TestDurableUsageBillingBalanceBatchRollbackAndPrecision(t *testing.T) {
	ctx := t.Context()
	client := testEntClient(t)
	makeUser := func(balance float64) int64 {
		return mustCreateUser(t, client, &service.User{Email: uuid.NewString() + "@fixture.invalid", Balance: balance}).ID
	}
	first, second := makeUser(1.00000001), makeUser(0.2)
	tx, err := integrationDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	require.NoError(t, deductQueuedUsageBalances(ctx, tx, map[int64]float64{
		first: 0.00000001, second: 0.30000001,
	}))
	var a, b string
	readBalances := func() {
		require.NoError(t, tx.QueryRowContext(ctx, "SELECT a.balance::text, b.balance::text FROM users a, users b WHERE a.id=$1 AND b.id=$2", first, second).Scan(&a, &b))
	}
	readBalances()
	require.Equal(t, "1.00000000", a)
	require.Equal(t, "-0.10000001", b, "already consumed usage may overdraw a balance")
	_, err = tx.ExecContext(ctx, "SAVEPOINT before_batch")
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, "UPDATE users SET deleted_at=now() WHERE id=$1", second)
	require.NoError(t, err)
	require.ErrorIs(t, deductQueuedUsageBalances(ctx, tx, map[int64]float64{first: 1, second: 1}), service.ErrUserNotFound)
	_, err = tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT before_batch")
	require.NoError(t, err)
	readBalances()
	require.Equal(t, "1.00000000", a)
	require.Equal(t, "-0.10000001", b)
}

func TestDurableUsageBillingOverlappingProducers(t *testing.T) {
	resetDurableBillingQueueTables(t)
	t.Cleanup(func() { resetDurableBillingQueueTables(t) })
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := service.UsageBillingCommand{RequestID: "overlap-" + uuid.NewString(), APIKeyID: 71, UserID: 1, BalanceCost: 1, Model: "fixture \"test\""}
	cmd.Normalize()
	start := make(chan struct{})
	const producers = 8
	results := make(chan *service.UsageBillingApplyResult, producers)
	errs := make(chan error, producers)
	for range producers {
		repo := newDurableBillingQueueIntegrationRepo()
		batchCtx, stop := context.WithCancel(ctx)
		repo.cancel = stop
		repo.wg.Add(1)
		go repo.runEnqueueBatcher(batchCtx)
		t.Cleanup(repo.Stop)
		go func() {
			<-start
			result, err := repo.Apply(ctx, &cmd)
			results <- result
			errs <- err
		}()
	}
	close(start)
	inserted := 0
	for range producers {
		require.NoError(t, <-errs)
		result := <-results
		require.True(t, result.Deferred)
		if result.Applied {
			inserted++
		}
	}
	require.Equal(t, 1, inserted)
	require.Equal(t, float64(1), mustRedisFloat(t, integrationRedis, usageBillingPendingBalanceKey(1)))
	var count int
	require.NoError(t, integrationDB.QueryRowContext(ctx, "SELECT count(*) FROM usage_billing_jobs WHERE request_id=$1 AND payload->>'Model'=$2", cmd.RequestID, cmd.Model).Scan(&count))
	require.Equal(t, 1, count)
}
