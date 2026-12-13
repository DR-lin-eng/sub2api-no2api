package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pgsql"
	"github.com/redis/go-redis/v9"
)

const (
	usageBillingPendingPrefix       = "billing:usage:pending:"
	usageBillingMutationPrefix      = "billing:usage:mutation:"
	usageBillingOverlayPrefix       = "billing:usage:overlay:"
	usageBillingCompletedPrefix     = "billing:usage:completed:"
	usageBillingEnqueueBatchMaxSize = 64
	usageBillingEnqueueBatchWindow  = time.Millisecond
	usageBillingEnqueueQueueSize    = 32768
	usageBillingMutationTTL         = 24 * time.Hour
	// A producer can be delayed after PostgreSQL commits (for example during a
	// rolling restart). Keep the completion marker for at least as long as the
	// pending mutation overlay; otherwise a late producer could recreate a
	// settled overlay after the marker expired.
	usageBillingCompletionTTL = usageBillingMutationTTL
)

var errUsageBillingJobPayloadInvalid = errors.New("usage billing job payload is invalid")

// All four lookups have a unique (request_id, api_key_id) index. Keep them
// tied to this small input, even when queue size changes faster than ANALYZE.
const usageBillingEnqueueBatchSQL = `
	WITH input AS (
		SELECT i.request_id, i.api_key_id, i.request_fingerprint, i.payload,
			COALESCE(j.request_fingerprint, d.request_fingerprint, a.request_fingerprint, '') AS stored_fingerprint,
			CASE
				WHEN j.id IS NOT NULL THEN 'pending'
				WHEN d.id IS NOT NULL OR a.request_id IS NOT NULL THEN 'applied'
				WHEN dl.id IS NOT NULL THEN 'conflict'
			END AS existing_status
		FROM unnest($1::text[], $2::bigint[], $3::text[], $4::text[])
			AS i(request_id, api_key_id, request_fingerprint, payload)
		LEFT JOIN LATERAL (
			SELECT id, request_fingerprint FROM usage_billing_jobs
			WHERE request_id = i.request_id AND api_key_id = i.api_key_id LIMIT 1
		) j ON true
		LEFT JOIN LATERAL (
			SELECT id, request_fingerprint FROM usage_billing_dedup
			WHERE request_id = i.request_id AND api_key_id = i.api_key_id LIMIT 1
		) d ON true
		LEFT JOIN LATERAL (
			SELECT request_id, request_fingerprint FROM usage_billing_dedup_archive
			WHERE request_id = i.request_id AND api_key_id = i.api_key_id LIMIT 1
		) a ON true
		LEFT JOIN LATERAL (
			SELECT id FROM usage_billing_dead_letters
			WHERE request_id = i.request_id AND api_key_id = i.api_key_id LIMIT 1
		) dl ON true
	),
	inserted AS (
		INSERT INTO usage_billing_jobs (request_id, api_key_id, request_fingerprint, payload)
		SELECT request_id, api_key_id, request_fingerprint, payload::jsonb
		FROM input
		WHERE existing_status IS NULL
		ON CONFLICT (request_id, api_key_id) DO NOTHING
		RETURNING request_id, api_key_id
	)
	SELECT i.request_id, i.api_key_id, i.stored_fingerprint,
		CASE WHEN ins.request_id IS NOT NULL THEN 'inserted'
			ELSE COALESCE(i.existing_status, 'recheck') END AS status
	FROM input i
	LEFT JOIN inserted ins USING (request_id, api_key_id)
`

const usageBillingClaimBatchSQL = `
	WITH input AS (
		SELECT id AS job_id, request_id, api_key_id, request_fingerprint
		FROM usage_billing_jobs
		WHERE id = ANY($1::bigint[])
	),
	eligible AS (
		SELECT i.*
		FROM input i
		LEFT JOIN usage_billing_dedup_archive a
			ON a.request_id = i.request_id AND a.api_key_id = i.api_key_id
		WHERE a.request_id IS NULL
	),
	inserted AS (
		INSERT INTO usage_billing_dedup (request_id, api_key_id, request_fingerprint)
		SELECT request_id, api_key_id, request_fingerprint
		FROM eligible
		ON CONFLICT (request_id, api_key_id) DO NOTHING
		RETURNING request_id, api_key_id, request_fingerprint
	)
	SELECT
		i.job_id,
		CASE
			WHEN ins.request_id IS NOT NULL THEN 'inserted'
			WHEN d.id IS NOT NULL AND d.request_fingerprint = i.request_fingerprint THEN 'applied'
			WHEN d.id IS NOT NULL THEN 'conflict'
			WHEN a.request_id IS NOT NULL AND a.request_fingerprint = i.request_fingerprint THEN 'applied'
			ELSE 'conflict'
		END AS status
	FROM input i
	LEFT JOIN inserted ins
		ON ins.request_id = i.request_id AND ins.api_key_id = i.api_key_id
	LEFT JOIN LATERAL (
		SELECT id, request_fingerprint FROM usage_billing_dedup
		WHERE request_id = i.request_id AND api_key_id = i.api_key_id LIMIT 1
	) d ON true
	LEFT JOIN usage_billing_dedup_archive a
		ON a.request_id = i.request_id AND a.api_key_id = i.api_key_id
`

var usageBillingOverlayScript = redis.NewScript(`
	local completed = redis.call('GET', KEYS[15])
	if completed then
		if completed == ARGV[6] then
			return 0
		end
		return redis.error_reply('usage billing completion fingerprint conflict')
	end

	local existing = redis.call('GET', KEYS[13])
	if existing then
		if existing == ARGV[6] then
			return 0
		end
		return redis.error_reply('usage billing overlay fingerprint conflict')
	end

	redis.call('SET', KEYS[13], ARGV[6])
	local balance_cost = tonumber(ARGV[1]) or 0
	local subscription_cost = tonumber(ARGV[2]) or 0
	local api_quota_cost = tonumber(ARGV[3]) or 0
	local rate_limit_cost = tonumber(ARGV[4]) or 0
	local api_usage_cost = tonumber(ARGV[7]) or 0

	if balance_cost > 0 then
		redis.call('INCRBYFLOAT', KEYS[3], balance_cost)
		redis.call('INCR', KEYS[10])
		redis.call('EXPIRE', KEYS[10], ARGV[5])
	end
	if subscription_cost > 0 then
		redis.call('INCRBYFLOAT', KEYS[4], subscription_cost)
		redis.call('INCR', KEYS[11])
		redis.call('EXPIRE', KEYS[11], ARGV[5])
	end
	if api_quota_cost > 0 then
		redis.call('INCRBYFLOAT', KEYS[5], api_quota_cost)
	end
	if rate_limit_cost > 0 then
		redis.call('INCRBYFLOAT', KEYS[6], rate_limit_cost)
		redis.call('INCR', KEYS[12])
		redis.call('EXPIRE', KEYS[12], ARGV[5])
	end
	if api_usage_cost > 0 then
		redis.call('INCRBYFLOAT', KEYS[14], api_usage_cost)
	end
	return 1
`)

var usageBillingCompleteOverlayScript = redis.NewScript(`
	local function subtract_pending(key, amount)
		if amount <= 0 then
			return
		end
		local current = tonumber(redis.call('GET', key) or '0')
		local updated = current - amount
		if updated <= 0.0000000001 then
			redis.call('DEL', key)
		else
			redis.call('SET', key, tostring(updated))
		end
	end

	local balance_cost = tonumber(ARGV[1]) or 0
	local subscription_cost = tonumber(ARGV[2]) or 0
	local api_quota_cost = tonumber(ARGV[3]) or 0
	local rate_limit_cost = tonumber(ARGV[4]) or 0
	local api_usage_cost = tonumber(ARGV[7]) or 0
	local marker = redis.call('GET', KEYS[13])
	if marker == ARGV[6] then
		subtract_pending(KEYS[3], balance_cost)
		subtract_pending(KEYS[4], subscription_cost)
		subtract_pending(KEYS[5], api_quota_cost)
		subtract_pending(KEYS[6], rate_limit_cost)
		subtract_pending(KEYS[14], api_usage_cost)
		redis.call('DEL', KEYS[13])
	end

	if balance_cost > 0 then
		redis.call('DEL', KEYS[7])
		redis.call('INCR', KEYS[10])
		redis.call('EXPIRE', KEYS[10], ARGV[5])
	end
	if subscription_cost > 0 then
		redis.call('DEL', KEYS[8])
		redis.call('INCR', KEYS[11])
		redis.call('EXPIRE', KEYS[11], ARGV[5])
	end
	if rate_limit_cost > 0 then
		redis.call('DEL', KEYS[9])
		redis.call('INCR', KEYS[12])
		redis.call('EXPIRE', KEYS[12], ARGV[5])
	end
	redis.call('SET', KEYS[15], ARGV[6], 'EX', ARGV[8])
	return 1
`)

type usageBillingEnqueueStatus string

const (
	usageBillingEnqueueInserted usageBillingEnqueueStatus = "inserted"
	usageBillingEnqueuePending  usageBillingEnqueueStatus = "pending"
	usageBillingEnqueueApplied  usageBillingEnqueueStatus = "applied"
	usageBillingEnqueueConflict usageBillingEnqueueStatus = "conflict"
	usageBillingEnqueueRecheck  usageBillingEnqueueStatus = "recheck"
)

type usageBillingEnqueueRequest struct {
	cmd      domain.UsageBillingCommand
	payload  json.RawMessage
	resultCh chan usageBillingEnqueueResult
}

type usageBillingEnqueueResult struct {
	status usageBillingEnqueueStatus
	err    error
}

// One database record can answer several requests. Only a new insert takes
// its fingerprint from the first request; retries must match the stored one.
type usageBillingEnqueueRecord struct {
	usageBillingEnqueueResult
	storedFingerprint string
}

func (record usageBillingEnqueueRecord) forRequest(req, first *usageBillingEnqueueRequest) usageBillingEnqueueResult {
	result := record.usageBillingEnqueueResult
	if result.err != nil {
		return result
	}
	switch result.status {
	case usageBillingEnqueueInserted:
		if req.cmd.RequestFingerprint != first.cmd.RequestFingerprint {
			result.status = usageBillingEnqueueConflict
		} else if req != first {
			result.status = usageBillingEnqueuePending
		}
	case usageBillingEnqueuePending, usageBillingEnqueueApplied:
		if req.cmd.RequestFingerprint != record.storedFingerprint {
			result.status = usageBillingEnqueueConflict
		}
	}
	return result
}

type usageBillingBatchInput struct {
	RequestID          string
	APIKeyID           int64
	RequestFingerprint string
	Payload            json.RawMessage
}

type usageBillingJob struct {
	id                 int64
	requestID          string
	apiKeyID           int64
	requestFingerprint string
	payload            []byte
	attempts           int
	createdAt          time.Time
}

type usageBillingPlatformQuotaAggregate struct {
	userID   int64
	platform string
	amount   float64
}

type queuedUsageBillingRepository struct {
	direct                      *usageBillingRepository
	db                          *sql.DB
	rdb                         *redis.Client
	consumerCount               int
	readBatchSize               int
	cleanupBatchSize            int
	pollInterval                time.Duration
	commandTimeout              time.Duration
	maxRetryDelay               time.Duration
	clusterMaxConsumers         int
	pubSubWakeupEnabled         bool
	autoMinConsumers            int
	autoScaleInterval           time.Duration
	autoScaleCooldown           time.Duration
	autoCPUHighPercent          float64
	autoCPULowPercent           float64
	autoInFlightHigh            int64
	autoUsageWorkerBacklogHigh  int64
	autoDBPoolWaitHigh          time.Duration
	rescueStaleAfter            time.Duration
	rescueScanInterval          time.Duration
	rescueBatchSize             int
	rescueCleanupBatchSize      int
	rescueClusterMaxConcurrency int
	retryAlertAttempts          int
	oldestAgeAlert              time.Duration
	reconcileRetryDelay         time.Duration
	runtime                     *usageBillingQueueRuntime

	enqueueCh     chan usageBillingEnqueueRequest
	wakeCh        chan struct{}
	wakePublishCh chan struct{}
	cancel        context.CancelFunc
	wg            sync.WaitGroup
	stopped       atomic.Bool
	lifecycle     sync.RWMutex
}

// ProvideUsageBillingRepository uses a PostgreSQL WAL-backed queue in
// production. Redis is optional and only accelerates pending-usage visibility.
func ProvideUsageBillingRepository(_ *dbent.Client, sqlDB *sql.DB, rdb *redis.Client, cfg *config.Config) ports.UsageBillingRepository {
	direct := &usageBillingRepository{db: sqlDB}
	if cfg == nil || !cfg.Billing.Queue.Enabled || sqlDB == nil {
		return direct
	}
	queueCfg := cfg.Billing.Queue
	consumerCount := max(1, queueCfg.ConsumerCount)
	if queueCfg.MaxConsumerCount > 0 {
		consumerCount = min(consumerCount, queueCfg.MaxConsumerCount)
	}
	repo := &queuedUsageBillingRepository{
		direct:                      direct,
		db:                          sqlDB,
		rdb:                         rdb,
		consumerCount:               consumerCount,
		readBatchSize:               max(1, queueCfg.ReadBatchSize),
		cleanupBatchSize:            max(1, queueCfg.CleanupBatchSize),
		pollInterval:                time.Duration(max(1, queueCfg.ReadBlockMilliseconds)) * time.Millisecond,
		commandTimeout:              time.Duration(max(1, queueCfg.CommandTimeoutSeconds)) * time.Second,
		maxRetryDelay:               time.Duration(max(1, queueCfg.MaxRetryDelaySeconds)) * time.Second,
		clusterMaxConsumers:         max(0, queueCfg.ClusterMaxConsumers),
		pubSubWakeupEnabled:         queueCfg.PubSubWakeupEnabled,
		autoMinConsumers:            max(0, queueCfg.Auto.MinConsumers),
		autoScaleInterval:           time.Duration(max(1, queueCfg.Auto.ScaleIntervalSeconds)) * time.Second,
		autoScaleCooldown:           time.Duration(max(1, queueCfg.Auto.ScaleCooldownSeconds)) * time.Second,
		autoCPUHighPercent:          queueCfg.Auto.CPUHighPercent,
		autoCPULowPercent:           queueCfg.Auto.CPULowPercent,
		autoInFlightHigh:            max(int64(1), queueCfg.Auto.InFlightHigh),
		autoUsageWorkerBacklogHigh:  max(int64(1), queueCfg.Auto.UsageWorkerBacklogHigh),
		autoDBPoolWaitHigh:          time.Duration(max(1, queueCfg.Auto.DBPoolWaitHighMilliseconds)) * time.Millisecond,
		rescueStaleAfter:            time.Duration(max(1, queueCfg.Rescue.StaleAfterSeconds)) * time.Second,
		rescueScanInterval:          time.Duration(max(1, queueCfg.Rescue.ScanIntervalSeconds)) * time.Second,
		rescueBatchSize:             max(1, queueCfg.Rescue.BatchSize),
		rescueCleanupBatchSize:      max(1, queueCfg.Rescue.CleanupBatchSize),
		rescueClusterMaxConcurrency: max(1, queueCfg.Rescue.ClusterMaxConcurrency),
		retryAlertAttempts:          max(1, queueCfg.Rescue.RetryAlertAttempts),
		oldestAgeAlert:              time.Duration(max(1, queueCfg.Rescue.OldestAgeAlertSeconds)) * time.Second,
		reconcileRetryDelay:         time.Duration(max(1, queueCfg.Rescue.ReconcileRetrySeconds)) * time.Second,
		enqueueCh:                   make(chan usageBillingEnqueueRequest, usageBillingEnqueueQueueSize),
		wakeCh:                      make(chan struct{}, consumerCount),
		wakePublishCh:               make(chan struct{}, 1),
	}
	repo.runtime = newUsageBillingQueueRuntime(queueCfg, consumerCount)
	repo.recoverPendingOverlays()
	repo.start()
	return repo
}

func (r *queuedUsageBillingRepository) Apply(ctx context.Context, cmd *domain.UsageBillingCommand) (*domain.UsageBillingApplyResult, error) {
	if cmd == nil {
		return &domain.UsageBillingApplyResult{}, nil
	}
	if r == nil || r.db == nil {
		return nil, errors.New("durable usage billing queue db is nil")
	}
	cloned := cloneUsageBillingCommand(cmd)
	cloned.Normalize()
	if cloned.RequestID == "" {
		return nil, appbilling.ErrUsageBillingRequestIDRequired
	}
	payload, err := json.Marshal(&cloned)
	if err != nil {
		return nil, fmt.Errorf("marshal usage billing command: %w", err)
	}
	req := usageBillingEnqueueRequest{
		cmd:      cloned,
		payload:  payload,
		resultCh: make(chan usageBillingEnqueueResult, 1),
	}

	r.lifecycle.RLock()
	if r.stopped.Load() {
		r.lifecycle.RUnlock()
		return nil, errors.New("durable usage billing queue is stopped")
	}
	select {
	case r.enqueueCh <- req:
		r.lifecycle.RUnlock()
	case <-ctx.Done():
		r.lifecycle.RUnlock()
		return nil, ctx.Err()
	}

	select {
	case result := <-req.resultCh:
		if result.err != nil {
			return nil, result.err
		}
		switch result.status {
		case usageBillingEnqueueInserted:
			r.reconcilePendingOverlay(&cloned)
			// The PostgreSQL row is visible before the Redis overlay is rebuilt.
			// Wake only after reconciliation so a cross-node consumer cannot
			// settle and remove an overlay that the producer has not published yet.
			r.signalConsumersAfterCommit()
			return &domain.UsageBillingApplyResult{Applied: true, Deferred: true}, nil
		case usageBillingEnqueuePending:
			// Rebuild the Redis overlay after a Redis restart without double-counting.
			r.reconcilePendingOverlay(&cloned)
			r.signalConsumersAfterCommit()
			return &domain.UsageBillingApplyResult{Applied: false, Deferred: true}, nil
		case usageBillingEnqueueApplied:
			return &domain.UsageBillingApplyResult{Applied: false}, nil
		default:
			return nil, domain.ErrUsageBillingRequestConflict
		}
	case <-ctx.Done():
		// The batcher uses its own context and will still durably persist this
		// accepted request. A retry is safe because request_id is idempotent.
		return nil, ctx.Err()
	}
}

func cloneUsageBillingCommand(cmd *domain.UsageBillingCommand) domain.UsageBillingCommand {
	cloned := *cmd
	if cmd.SubscriptionID != nil {
		subscriptionID := *cmd.SubscriptionID
		cloned.SubscriptionID = &subscriptionID
	}
	return cloned
}

func (r *queuedUsageBillingRepository) ReserveBatchImageBalance(ctx context.Context, cmd *domain.BatchImageBalanceHoldCommand) (*domain.BatchImageBalanceHoldResult, error) {
	return r.direct.ReserveBatchImageBalance(ctx, cmd)
}

func (r *queuedUsageBillingRepository) CaptureBatchImageBalance(ctx context.Context, cmd *domain.BatchImageBalanceHoldCommand) (*domain.BatchImageBalanceHoldResult, error) {
	return r.direct.CaptureBatchImageBalance(ctx, cmd)
}

func (r *queuedUsageBillingRepository) ReleaseBatchImageBalance(ctx context.Context, cmd *domain.BatchImageBalanceHoldCommand) (*domain.BatchImageBalanceHoldResult, error) {
	return r.direct.ReleaseBatchImageBalance(ctx, cmd)
}

func (r *queuedUsageBillingRepository) start() {
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	r.wg.Add(1)
	go r.runEnqueueBatcher(ctx)
	r.wg.Add(1)
	go r.runLoadController(ctx)
	if r.pubSubWakeupEnabled && r.rdb != nil {
		r.wg.Add(1)
		go r.runWakePublisher(ctx)
	}
	normalConsumers := r.runtime == nil ||
		(r.runtime.mode == config.UsageBillingConsumerModeActive || r.runtime.mode == config.UsageBillingConsumerModeAuto)
	if normalConsumers && r.pubSubWakeupEnabled && r.rdb != nil {
		r.wg.Add(1)
		go r.runWakeSubscriber(ctx)
	}
	if normalConsumers {
		for i := 0; i < r.consumerCount; i++ {
			r.wg.Add(1)
			go r.runConsumer(ctx, i)
		}
	}
	if r.runtime != nil && r.runtime.rescueEnabled {
		r.wg.Add(1)
		go r.runRescue(ctx)
	}
}

func (r *queuedUsageBillingRepository) Stop() {
	if r == nil {
		return
	}
	r.lifecycle.Lock()
	if !r.stopped.CompareAndSwap(false, true) {
		r.lifecycle.Unlock()
		return
	}
	r.lifecycle.Unlock()
	if r.cancel != nil {
		r.cancel()
	}
	r.wg.Wait()
}

func (r *queuedUsageBillingRepository) runEnqueueBatcher(ctx context.Context) {
	defer r.wg.Done()
	for {
		select {
		case first := <-r.enqueueCh:
			batch := r.collectEnqueueBatch(ctx, first)
			r.flushEnqueueBatch(batch)
		case <-ctx.Done():
			for {
				select {
				case first := <-r.enqueueCh:
					batch := r.collectEnqueueBatch(context.Background(), first)
					r.flushEnqueueBatch(batch)
				default:
					return
				}
			}
		}
	}
}

func (r *queuedUsageBillingRepository) collectEnqueueBatch(ctx context.Context, first usageBillingEnqueueRequest) []usageBillingEnqueueRequest {
	batch := make([]usageBillingEnqueueRequest, 0, usageBillingEnqueueBatchMaxSize)
	batch = append(batch, first)
	timer := time.NewTimer(usageBillingEnqueueBatchWindow)
	defer timer.Stop()
	for len(batch) < usageBillingEnqueueBatchMaxSize {
		select {
		case req := <-r.enqueueCh:
			batch = append(batch, req)
		case <-timer.C:
			return batch
		case <-ctx.Done():
			return batch
		}
	}
	return batch
}

func (r *queuedUsageBillingRepository) flushEnqueueBatch(batch []usageBillingEnqueueRequest) {
	if len(batch) == 0 {
		return
	}
	// Submit one candidate per key. All retries wait for the database record.
	keys := make([]string, len(batch))
	first := make(map[string]int, len(batch))
	inputs := make([]usageBillingBatchInput, 0, len(batch))
	for i := range batch {
		req := &batch[i]
		key := usageBillingRequestKey(req.cmd.RequestID, req.cmd.APIKeyID)
		keys[i] = key
		if _, exists := first[key]; exists {
			continue
		}
		first[key] = i
		inputs = append(inputs, usageBillingBatchInput{
			RequestID:          req.cmd.RequestID,
			APIKeyID:           req.cmd.APIKeyID,
			RequestFingerprint: req.cmd.RequestFingerprint,
			Payload:            req.payload,
		})
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.commandTimeout)
	results, err := r.insertEnqueueBatch(ctx, inputs)
	cancel()
	if err != nil {
		for _, req := range batch {
			req.resultCh <- usageBillingEnqueueResult{err: err}
		}
		return
	}
	inserted := 0
	for _, result := range results {
		if result.status == usageBillingEnqueueInserted {
			inserted++
		}
	}
	// The caller reconciles its Redis overlay after receiving the result. Do not
	// wake consumers here: doing so creates a commit-before-overlay race during
	// rolling upgrades. Context-cancelled producers are still recovered by the
	// PostgreSQL polling leader.
	r.notifyConsumersAfterCommit(inserted)

	for i, key := range keys {
		req := &batch[i]
		record, ok := results[key]
		if !ok {
			req.resultCh <- usageBillingEnqueueResult{err: errors.New("durable usage billing enqueue result missing")}
			continue
		}
		req.resultCh <- record.forRequest(req, &batch[first[key]])
	}
}

func (r *queuedUsageBillingRepository) insertEnqueueBatch(ctx context.Context, inputs []usageBillingBatchInput) (map[string]usageBillingEnqueueRecord, error) {
	results, needsRecheck, err := r.queryEnqueueBatch(ctx, inputs)
	if err != nil || !needsRecheck {
		return results, err
	}
	// ON CONFLICT can see a different writer's commit that was invisible to
	// this statement's snapshot. Only those keys need a fresh snapshot.
	var retry []usageBillingBatchInput
	for _, input := range inputs {
		key := usageBillingRequestKey(input.RequestID, input.APIKeyID)
		if results[key].status == usageBillingEnqueueRecheck {
			retry = append(retry, input)
		}
	}
	rechecked, _, err := r.queryEnqueueBatch(ctx, retry)
	for _, input := range retry {
		key := usageBillingRequestKey(input.RequestID, input.APIKeyID)
		result, ok := rechecked[key]
		if err != nil {
			result.err = err
		} else if !ok || result.status == usageBillingEnqueueRecheck {
			result.err = errors.New("durable usage billing enqueue could not confirm concurrent write")
		}
		results[key] = result
	}
	return results, nil
}

// Pass the already encoded command as text. PostgreSQL decodes only the
// individual JSONB payloads, without a second JSON envelope for the batch.
func (r *queuedUsageBillingRepository) queryEnqueueBatch(ctx context.Context, inputs []usageBillingBatchInput) (map[string]usageBillingEnqueueRecord, bool, error) {
	requestIDs := make([]string, len(inputs))
	apiKeyIDs := make([]int64, len(inputs))
	fingerprints := make([]string, len(inputs))
	payloads := make([]string, len(inputs))
	for i, in := range inputs {
		requestIDs[i] = in.RequestID
		apiKeyIDs[i] = in.APIKeyID
		fingerprints[i] = in.RequestFingerprint
		payloads[i] = string(in.Payload)
	}
	rows, err := r.db.QueryContext(ctx, usageBillingEnqueueBatchSQL,
		pgsql.Array(requestIDs), pgsql.Array(apiKeyIDs), pgsql.Array(fingerprints), pgsql.Array(payloads))
	if err != nil {
		return nil, false, fmt.Errorf("insert durable usage billing batch: %w", err)
	}
	defer func() { _ = rows.Close() }()
	results := make(map[string]usageBillingEnqueueRecord, len(inputs))
	needsRecheck := false
	for rows.Next() {
		var requestID string
		var record usageBillingEnqueueRecord
		var apiKeyID int64
		if err := rows.Scan(&requestID, &apiKeyID, &record.storedFingerprint, &record.status); err != nil {
			return nil, false, err
		}
		needsRecheck = needsRecheck || record.status == usageBillingEnqueueRecheck
		results[usageBillingRequestKey(requestID, apiKeyID)] = record
	}
	return results, needsRecheck, rows.Err()
}
