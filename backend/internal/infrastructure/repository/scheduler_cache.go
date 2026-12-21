package repository

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/redis/go-redis/v9"
)

const (
	schedulerBucketSetKey          = "sched:buckets"
	schedulerOutboxWatermarkKey    = "sched:outbox:watermark"
	schedulerAccountPrefix         = "sched:acc:"
	schedulerAccountMetaPrefix     = "sched:meta:"
	schedulerAccountLastUsedPrefix = "sched:acc:last_used:"
	schedulerActivePrefix          = "sched:active:"
	schedulerReadyPrefix           = "sched:ready:"
	schedulerVersionPrefix         = "sched:ver:"
	schedulerEpochPrefix           = "sched:epoch:"
	schedulerRetiredPrefix         = "sched:retired:"
	schedulerSnapshotPrefix        = "sched:"
	schedulerLockPrefix            = "sched:lock:"
	schedulerEngineKey             = "sched:engine"
	schedulerEngineStatusKey       = "sched:engine:status"
	schedulerEngineErrorKey        = "sched:engine:error"
	schedulerCandidateLimitKey     = "sched:v2:candidate-limit"
	schedulerScanLimitKey          = "sched:v2:scan-limit"
	schedulerCandidatePrefix       = "sched:v2:cand:"
	schedulerCandidateReady        = "sched:v2:ready:"
	schedulerCandidateCount        = "sched:v2:count:"
	schedulerCandidateBuckets      = "sched:v2:buckets"
	schedulerAccountBuckets        = "sched:v2:acc-buckets:"

	defaultSchedulerSnapshotMGetChunkSize  = 128
	defaultSchedulerSnapshotWriteChunkSize = 256
	schedulerLastUsedUpdateChunkSize       = 256

	// snapshotGraceTTLSeconds 旧快照过期的宽限期（秒）。
	// 替代立即 DEL，让正在读取旧版本的 reader 有足够时间完成 ZRANGE。
	snapshotGraceTTLSeconds = 60
)

const (
	schedulerGroupLifecycleLockPrefix      = "sched:group:lifecycle-lock:"
	schedulerGroupLifecycleOwnerTokenBytes = 16
)

type schedulerCache struct {
	rdb            *redis.Client
	mgetChunkSize  int
	writeChunkSize int
	decodeMemo     *schedulerDecodeMemo
}

func NewSchedulerCache(rdb *redis.Client) ports.SchedulerCache {
	return newSchedulerCacheWithChunkSizes(rdb, defaultSchedulerSnapshotMGetChunkSize, defaultSchedulerSnapshotWriteChunkSize)
}

func newSchedulerCacheWithChunkSizes(rdb *redis.Client, mgetChunkSize, writeChunkSize int) ports.SchedulerCache {
	if mgetChunkSize <= 0 {
		mgetChunkSize = defaultSchedulerSnapshotMGetChunkSize
	}
	if writeChunkSize <= 0 {
		writeChunkSize = defaultSchedulerSnapshotWriteChunkSize
	}
	return &schedulerCache{
		rdb:            rdb,
		mgetChunkSize:  mgetChunkSize,
		writeChunkSize: writeChunkSize,
		decodeMemo:     newSchedulerDecodeMemo(defaultSchedulerDecodeMemoMaxBytes),
	}
}

func (c *schedulerCache) GetSnapshot(ctx context.Context, bucket domain.SchedulerBucket) ([]*domain.Account, bool, error) {
	state, err := c.rdb.MGet(ctx,
		schedulerBucketKey(schedulerReadyPrefix, bucket),
		schedulerBucketKey(schedulerActivePrefix, bucket),
	).Result()
	if err != nil {
		return nil, false, err
	}
	readyVal, readyOK := state[0].(string)
	activeVal, activeOK := state[1].(string)
	if !readyOK || readyVal != "1" || !activeOK {
		return nil, false, nil
	}

	snapshotKey := schedulerSnapshotKey(bucket, activeVal)
	ids, err := c.rdb.ZRange(ctx, snapshotKey, 0, -1).Result()
	if err != nil {
		return nil, false, err
	}
	if len(ids) == 0 {
		// 空快照视为缓存未命中，触发数据库回退查询
		// 这解决了新分组创建后立即绑定账号时的竞态条件问题
		return nil, false, nil
	}

	values, lastUsedValues, err := c.mgetMetaAndLastUsed(ctx, ids)
	if err != nil {
		return nil, false, err
	}
	accounts, ok, err := c.decodeSchedulerAccounts(ctx, ids, values, lastUsedValues)
	if err != nil || !ok {
		return nil, false, err
	}
	return accounts, true, nil
}

// mgetMetaAndLastUsed reads metadata and last_used values for ids in one
// pipelined round trip while keeping every MGET bounded by mgetChunkSize.
func (c *schedulerCache) mgetMetaAndLastUsed(ctx context.Context, ids []string) ([]any, []any, error) {
	chunkSize := c.mgetChunkSize
	if chunkSize <= 0 {
		chunkSize = defaultSchedulerSnapshotMGetChunkSize
	}
	metaKeys := make([]string, len(ids))
	lastUsedKeys := make([]string, len(ids))
	for i, id := range ids {
		metaKeys[i] = schedulerAccountMetaKey(id)
		lastUsedKeys[i] = schedulerLastUsedKey(id)
	}
	pipe := c.rdb.Pipeline()
	chunks := (len(ids) + chunkSize - 1) / chunkSize
	metaCmds := make([]*redis.SliceCmd, 0, chunks)
	lastUsedCmds := make([]*redis.SliceCmd, 0, chunks)
	for start := 0; start < len(ids); start += chunkSize {
		end := min(start+chunkSize, len(ids))
		metaCmds = append(metaCmds, pipe.MGet(ctx, metaKeys[start:end]...))
		lastUsedCmds = append(lastUsedCmds, pipe.MGet(ctx, lastUsedKeys[start:end]...))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, nil, err
	}
	values := make([]any, 0, len(ids))
	lastUsedValues := make([]any, 0, len(ids))
	for i := range metaCmds {
		values = append(values, metaCmds[i].Val()...)
		lastUsedValues = append(lastUsedValues, lastUsedCmds[i].Val()...)
	}
	if len(values) != len(ids) || len(lastUsedValues) != len(ids) {
		return nil, nil, fmt.Errorf("scheduler snapshot mget returned %d/%d values for %d ids", len(values), len(lastUsedValues), len(ids))
	}
	return values, lastUsedValues, nil
}

// decodeSchedulerAccounts converts metadata payloads into request-private
// accounts. A missing payload makes the read incomplete (ok=false) so callers
// rebuild instead of silently skipping an account.
func (c *schedulerCache) decodeSchedulerAccounts(ctx context.Context, ids []string, values, lastUsedValues []any) ([]*domain.Account, bool, error) {
	payloads := make([]string, len(values))
	accountIDs := make([]int64, len(values))
	for i, value := range values {
		if value == nil {
			return nil, false, nil
		}
		payload, err := schedulerCachePayload(value)
		if err != nil {
			return nil, false, err
		}
		payloads[i] = payload
		accountIDs[i], _ = strconv.ParseInt(ids[i], 10, 64)
	}
	decoded := make([]domain.Account, len(payloads))
	if err := c.decodeMemo.decodeInto(decoded, payloads, accountIDs); err != nil {
		return nil, false, err
	}
	if complete, err := c.restoreLegacySystemOneMetadata(ctx, ids, decoded); !complete || err != nil {
		return nil, false, err
	}
	accounts := make([]*domain.Account, len(decoded))
	for i := range decoded {
		if err := applySchedulerLastUsed(&decoded[i], lastUsedValues[i]); err != nil {
			return nil, false, err
		}
		accounts[i] = &decoded[i]
	}
	return accounts, true, nil
}

func (c *schedulerCache) GetAccount(ctx context.Context, accountID int64) (*domain.Account, error) {
	id := strconv.FormatInt(accountID, 10)
	values, err := c.rdb.MGet(ctx, schedulerAccountKey(id), schedulerLastUsedKey(id)).Result()
	if err != nil {
		return nil, err
	}
	if len(values) != 2 || values[0] == nil {
		return nil, nil
	}
	account, err := decodeCachedAccount(values[0])
	if err != nil {
		return nil, err
	}
	if err := applySchedulerLastUsed(account, values[1]); err != nil {
		return nil, err
	}
	return account, nil
}

func (c *schedulerCache) SetAccount(ctx context.Context, account *domain.Account) error {
	if account == nil || account.ID <= 0 {
		return nil
	}
	accountIDs, err := c.writeAccountIDs(ctx, []domain.Account{*account})
	if err != nil {
		return err
	}
	if len(accountIDs) == 0 {
		return c.DeleteAccount(ctx, account.ID)
	}
	return nil
}

func (c *schedulerCache) DeleteAccount(ctx context.Context, accountID int64) error {
	if accountID <= 0 {
		return nil
	}
	id := strconv.FormatInt(accountID, 10)
	err := c.rdb.Del(ctx, schedulerAccountKey(id), schedulerAccountMetaKey(id), schedulerLastUsedKey(id)).Err()
	c.decodeMemo.forget(accountID)
	return err
}

func (c *schedulerCache) UpdateLastUsed(ctx context.Context, updates map[int64]time.Time) error {
	if len(updates) == 0 {
		return nil
	}

	pipe := c.rdb.Pipeline()
	queued := 0
	keys := make([]string, 0, schedulerLastUsedUpdateChunkSize*2)
	args := make([]any, 0, schedulerLastUsedUpdateChunkSize)
	queueBatch := func() {
		if len(args) == 0 {
			return
		}
		updateSchedulerLastUsedScript.Eval(ctx, pipe, keys, args...)
		queued++
		keys = make([]string, 0, schedulerLastUsedUpdateChunkSize*2)
		args = make([]any, 0, schedulerLastUsedUpdateChunkSize)
	}
	for id, usedAt := range updates {
		if id <= 0 {
			continue
		}
		millis, err := schedulerLastUsedMillis(usedAt)
		if err != nil {
			slog.Warn("scheduler cache removes account with unencodable payload",
				"account_id", id,
				"error", err,
			)
			idText := strconv.FormatInt(id, 10)
			pipe.Del(ctx, schedulerAccountKey(idText), schedulerAccountMetaKey(idText), schedulerLastUsedKey(idText))
			queued++
			continue
		}
		idText := strconv.FormatInt(id, 10)
		keys = append(keys, schedulerAccountKey(idText), schedulerLastUsedKey(idText))
		args = append(args, millis)
		if len(args) >= schedulerLastUsedUpdateChunkSize {
			queueBatch()
		}
	}
	queueBatch()
	if queued == 0 {
		return nil
	}
	_, err := pipe.Exec(ctx)
	return err
}

func (c *schedulerCache) TryLockBucket(ctx context.Context, bucket domain.SchedulerBucket, ttl time.Duration) (bool, error) {
	key := schedulerBucketKey(schedulerLockPrefix, bucket)
	return c.rdb.SetNX(ctx, key, time.Now().UnixNano(), ttl).Result()
}

func (c *schedulerCache) UnlockBucket(ctx context.Context, bucket domain.SchedulerBucket) error {
	key := schedulerBucketKey(schedulerLockPrefix, bucket)
	return c.rdb.Del(ctx, key).Err()
}

func (c *schedulerCache) ListBuckets(ctx context.Context) ([]domain.SchedulerBucket, error) {
	raw, err := c.rdb.SMembers(ctx, schedulerBucketSetKey).Result()
	if err != nil {
		return nil, err
	}
	out := make([]domain.SchedulerBucket, 0, len(raw))
	for _, entry := range raw {
		bucket, ok := appscheduler.ParseSchedulerBucket(entry)
		if !ok {
			continue
		}
		out = append(out, bucket)
	}
	return out, nil
}

func (c *schedulerCache) GetOutboxWatermark(ctx context.Context) (int64, error) {
	val, err := c.rdb.Get(ctx, schedulerOutboxWatermarkKey).Result()
	if err == redis.Nil {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	id, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (c *schedulerCache) SetOutboxWatermark(ctx context.Context, id int64) error {
	return c.rdb.Set(ctx, schedulerOutboxWatermarkKey, strconv.FormatInt(id, 10), 0).Err()
}

func schedulerBucketKey(prefix string, bucket domain.SchedulerBucket) string {
	return fmt.Sprintf("%s%d:%s:%s", prefix, bucket.GroupID, bucket.Platform, bucket.Mode)
}

func schedulerGroupLifecycleLockKey(groupID int64) string {
	return schedulerGroupLifecycleLockPrefix + strconv.FormatInt(groupID, 10)
}

func schedulerSnapshotKey(bucket domain.SchedulerBucket, version string) string {
	return fmt.Sprintf("%s%d:%s:%s:v%s", schedulerSnapshotPrefix, bucket.GroupID, bucket.Platform, bucket.Mode, version)
}

func schedulerAccountKey(id string) string {
	return schedulerAccountPrefix + id
}

func schedulerAccountMetaKey(id string) string {
	return schedulerAccountMetaPrefix + id
}

func schedulerCandidateKey(bucket domain.SchedulerBucket) string {
	return schedulerBucketKey(schedulerCandidatePrefix, bucket)
}

func schedulerAccountCandidateBucketsKey(id string) string {
	return schedulerAccountBuckets + id
}

func schedulerLastUsedKey(id string) string {
	return schedulerAccountLastUsedPrefix + id
}
