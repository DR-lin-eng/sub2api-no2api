package repository

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"time"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/redis/go-redis/v9"
)

func (c *schedulerCache) GetSchedulerEngineState(ctx context.Context) (appsettings.SchedulerEngineState, error) {
	values, err := c.rdb.MGet(ctx,
		schedulerEngineKey,
		schedulerEngineStatusKey,
		schedulerEngineErrorKey,
		schedulerCandidateLimitKey,
		schedulerScanLimitKey,
	).Result()
	if err != nil {
		return appsettings.SchedulerEngineState{}, err
	}
	state := appsettings.SchedulerEngineState{}
	if len(values) > 0 && values[0] != nil {
		state.Engine = fmt.Sprint(values[0])
	}
	if len(values) > 1 && values[1] != nil {
		state.Status = fmt.Sprint(values[1])
	}
	if len(values) > 2 && values[2] != nil {
		state.LastError = fmt.Sprint(values[2])
	}
	if len(values) > 3 && values[3] != nil {
		state.CandidateLimit, _ = strconv.Atoi(fmt.Sprint(values[3]))
	}
	if len(values) > 4 && values[4] != nil {
		state.ScanLimit, _ = strconv.Atoi(fmt.Sprint(values[4]))
	}
	return state, nil
}

func (c *schedulerCache) SetSchedulerV2Limits(ctx context.Context, candidateLimit, scanLimit int) error {
	if err := appsettings.ValidateSchedulerV2Limits(candidateLimit, scanLimit); err != nil {
		return err
	}
	return c.rdb.MSet(ctx,
		schedulerCandidateLimitKey, candidateLimit,
		schedulerScanLimitKey, scanLimit,
	).Err()
}

func (c *schedulerCache) SetSchedulerEngineState(ctx context.Context, state appsettings.SchedulerEngineState) error {
	if state.Engine != appsettings.SchedulerEngineV2 {
		state.Engine = appsettings.SchedulerEngineLegacy
	}
	if state.Status == "" {
		if state.Engine == appsettings.SchedulerEngineV2 {
			state.Status = appsettings.SchedulerEngineStatusBuilding
		} else {
			state.Status = appsettings.SchedulerEngineStatusDisabled
		}
	}
	values := []any{
		schedulerEngineKey, state.Engine,
		schedulerEngineStatusKey, state.Status,
		schedulerEngineErrorKey, state.LastError,
	}
	if appsettings.ValidateSchedulerV2Limits(state.CandidateLimit, state.ScanLimit) == nil {
		values = append(values,
			schedulerCandidateLimitKey, state.CandidateLimit,
			schedulerScanLimitKey, state.ScanLimit,
		)
	}
	return c.rdb.MSet(ctx, values...).Err()
}

func (c *schedulerCache) CompareAndSetSchedulerEngineState(ctx context.Context, expectedEngine, expectedStatus string, state appsettings.SchedulerEngineState) (bool, error) {
	if state.Engine != appsettings.SchedulerEngineV2 {
		state.Engine = appsettings.SchedulerEngineLegacy
	}
	if state.Status == "" {
		if state.Engine == appsettings.SchedulerEngineV2 {
			state.Status = appsettings.SchedulerEngineStatusBuilding
		} else {
			state.Status = appsettings.SchedulerEngineStatusDisabled
		}
	}
	result, err := compareAndSetSchedulerEngineScript.Run(ctx, c.rdb, []string{
		schedulerEngineKey,
		schedulerEngineStatusKey,
		schedulerEngineErrorKey,
	}, expectedEngine, expectedStatus, state.Engine, state.Status, state.LastError).Int64()
	if err != nil {
		return false, err
	}
	return result == 1, nil
}

func (c *schedulerCache) GetCandidatePage(ctx context.Context, bucket domain.SchedulerBucket, offset int64, limit int) (domain.SchedulerCandidatePage, bool, error) {
	if offset < 0 {
		offset = 0
	}
	if limit < appsettings.MinSchedulerCandidateFetchLimit {
		limit = appsettings.MinSchedulerCandidateFetchLimit
	}

	result, err := readCandidatePageScript.Run(ctx, c.rdb, []string{
		schedulerBucketKey(schedulerCandidateReady, bucket),
		schedulerBucketKey(schedulerCandidateCount, bucket),
		schedulerCandidateKey(bucket),
	}, offset, limit, appsettings.SchedulerCandidateIndexVersion).Slice()
	if err != nil {
		return domain.SchedulerCandidatePage{}, false, err
	}
	if len(result) == 0 || toRedisInt64(result[0]) != 1 {
		return domain.SchedulerCandidatePage{}, false, nil
	}
	if len(result) < 2 {
		return domain.SchedulerCandidatePage{}, false, nil
	}
	count := toRedisInt64(result[1])
	if count == 0 || offset >= count {
		return domain.SchedulerCandidatePage{Accounts: []*domain.Account{}, NextOffset: offset, Done: true}, true, nil
	}
	ids := make([]string, 0, len(result)-2)
	for _, raw := range result[2:] {
		ids = append(ids, fmt.Sprint(raw))
	}
	if len(ids) == 0 {
		return domain.SchedulerCandidatePage{}, false, nil
	}
	keys := make([]string, 0, len(ids)*2)
	for _, id := range ids {
		keys = append(keys, schedulerAccountMetaKey(id))
	}
	for _, id := range ids {
		keys = append(keys, schedulerLastUsedKey(id))
	}
	values, err := c.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		return domain.SchedulerCandidatePage{}, false, err
	}
	if len(values) != len(ids)*2 {
		return domain.SchedulerCandidatePage{}, false, nil
	}
	accounts, ok, err := c.decodeSchedulerAccounts(ctx, ids, values[:len(ids)], values[len(ids):])
	if err != nil {
		return domain.SchedulerCandidatePage{}, false, err
	}
	if !ok {
		// A ready index with missing metadata is incomplete. The caller will
		// rebuild this bucket instead of silently skipping an account.
		return domain.SchedulerCandidatePage{}, false, nil
	}
	next := offset + int64(len(ids))
	return domain.SchedulerCandidatePage{
		Accounts:   accounts,
		NextOffset: next,
		Done:       next >= count,
	}, true, nil
}

func (c *schedulerCache) SetCandidateIndex(ctx context.Context, bucket domain.SchedulerBucket, token domain.SchedulerBucketWriteToken, accounts []domain.Account) error {
	if !token.ValidFor(bucket) {
		return fmt.Errorf("%w: bucket=%s", appscheduler.ErrSchedulerBucketWriteFenced, bucket.String())
	}
	cacheableAccounts, err := c.writeAccounts(ctx, accounts)
	if err != nil {
		return err
	}

	candidateKey := schedulerCandidateKey(bucket)
	tmpKey := fmt.Sprintf("%s:tmp:%d", candidateKey, time.Now().UnixNano())
	newIDs := make(map[string]struct{}, len(cacheableAccounts))
	members := make([]redis.Z, 0, len(cacheableAccounts))
	for _, account := range cacheableAccounts {
		if account.ID <= 0 {
			continue
		}
		id := strconv.FormatInt(account.ID, 10)
		if _, exists := newIDs[id]; exists {
			continue
		}
		newIDs[id] = struct{}{}
		members = append(members, redis.Z{
			Score:  appscheduler.SchedulerCandidateScore(account, bucket),
			Member: id,
		})
	}
	if err := c.rdb.Del(ctx, tmpKey).Err(); err != nil {
		return err
	}
	if len(members) > 0 {
		pipe := c.rdb.Pipeline()
		for start := 0; start < len(members); start += c.writeChunkSize {
			end := start + c.writeChunkSize
			if end > len(members) {
				end = len(members)
			}
			pipe.ZAdd(ctx, tmpKey, members[start:end]...)
		}
		if _, err := pipe.Exec(ctx); err != nil {
			return err
		}
	}

	result, err := activateCandidateIndexScript.Run(ctx, c.rdb, []string{
		schedulerBucketKey(schedulerEpochPrefix, bucket),
		schedulerBucketKey(schedulerRetiredPrefix, bucket),
		tmpKey,
		candidateKey,
		schedulerBucketKey(schedulerCandidateCount, bucket),
		schedulerBucketKey(schedulerCandidateReady, bucket),
		schedulerCandidateBuckets,
		schedulerBucketSetKey,
	}, token.Epoch, bucket.String(), appsettings.SchedulerCandidateIndexVersion, schedulerAccountBuckets).Int64()
	if err != nil {
		return err
	}
	return schedulerBucketWriteResultError(result, bucket)
}

func (c *schedulerCache) ReplaceAccountCandidates(ctx context.Context, account *domain.Account, buckets []domain.SchedulerBucket) error {
	if account == nil || account.ID <= 0 {
		return nil
	}
	if err := c.SetAccount(ctx, account); err != nil {
		return err
	}
	id := strconv.FormatInt(account.ID, 10)
	oldRaw, err := c.rdb.SMembers(ctx, schedulerAccountCandidateBucketsKey(id)).Result()
	if err != nil {
		return err
	}
	old := make(map[string]domain.SchedulerBucket, len(oldRaw))
	for _, raw := range oldRaw {
		if bucket, ok := appscheduler.ParseSchedulerBucket(raw); ok {
			old[raw] = bucket
		}
	}
	requested := make(map[string]domain.SchedulerBucket, len(buckets))
	for _, bucket := range buckets {
		requested[bucket.String()] = bucket
	}
	all := make(map[string]domain.SchedulerBucket, len(old)+len(requested))
	for raw, bucket := range old {
		all[raw] = bucket
	}
	for raw, bucket := range requested {
		all[raw] = bucket
	}
	ordered := make([]string, 0, len(all))
	for raw := range all {
		ordered = append(ordered, raw)
	}
	sort.Strings(ordered)

	actual := make([]string, 0, len(requested))
	for _, raw := range ordered {
		bucket := all[raw]
		if err := c.withCandidateBucketLock(ctx, bucket, func() error {
			_, want := requested[raw]
			if want {
				result, err := c.upsertCandidate(ctx, bucket, id, appscheduler.SchedulerCandidateScore(*account, bucket))
				if err != nil {
					return err
				}
				if result < 0 {
					return nil
				}
				actual = append(actual, raw)
				return nil
			}
			_, err := c.removeCandidate(ctx, bucket, id)
			return err
		}); err != nil {
			return err
		}
	}

	pipe := c.rdb.Pipeline()
	pipe.Del(ctx, schedulerAccountCandidateBucketsKey(id))
	if len(actual) > 0 {
		members := make([]any, 0, len(actual))
		for _, raw := range actual {
			members = append(members, raw)
		}
		pipe.SAdd(ctx, schedulerAccountCandidateBucketsKey(id), members...)
	}
	if _, err = pipe.Exec(ctx); err != nil {
		return err
	}
	// A bucket rebuild that started before this account event may have written
	// older metadata while the event waited on its lock. Publish the event's DB
	// snapshot once more after all bucket mutations so the newer state wins.
	return c.SetAccount(ctx, account)
}

func (c *schedulerCache) DeleteCandidateAccount(ctx context.Context, accountID int64) error {
	if accountID <= 0 {
		return nil
	}
	id := strconv.FormatInt(accountID, 10)
	rawBuckets, err := c.rdb.SMembers(ctx, schedulerAccountCandidateBucketsKey(id)).Result()
	if err != nil {
		return err
	}
	sort.Strings(rawBuckets)
	for _, raw := range rawBuckets {
		bucket, ok := appscheduler.ParseSchedulerBucket(raw)
		if !ok {
			continue
		}
		if err := c.withCandidateBucketLock(ctx, bucket, func() error {
			_, err := c.removeCandidate(ctx, bucket, id)
			return err
		}); err != nil {
			return err
		}
	}
	return c.rdb.Del(ctx, schedulerAccountCandidateBucketsKey(id), schedulerAccountKey(id), schedulerAccountMetaKey(id)).Err()
}

func (c *schedulerCache) UpdateCandidateLastUsed(ctx context.Context, updates map[int64]time.Time) error {
	for accountID, lastUsedAt := range updates {
		if err := c.updateCandidateLastUsed(ctx, accountID, lastUsedAt); err != nil {
			return err
		}
	}
	return nil
}

func (c *schedulerCache) updateCandidateLastUsed(ctx context.Context, accountID int64, lastUsedAt time.Time) error {
	if accountID <= 0 {
		return nil
	}
	id := strconv.FormatInt(accountID, 10)
	value, err := c.rdb.Get(ctx, schedulerAccountKey(id)).Result()
	if err == redis.Nil {
		return nil
	}
	if err != nil {
		return err
	}
	account, err := decodeCachedAccount(value)
	if err != nil {
		return err
	}
	account.LastUsedAt = ptrTime(lastUsedAt)
	rawBuckets, err := c.rdb.SMembers(ctx, schedulerAccountCandidateBucketsKey(id)).Result()
	if err != nil {
		return err
	}
	for _, raw := range rawBuckets {
		bucket, ok := appscheduler.ParseSchedulerBucket(raw)
		if !ok {
			continue
		}
		if err := c.withCandidateBucketLock(ctx, bucket, func() error {
			return c.rdb.ZAddXX(ctx, schedulerCandidateKey(bucket), redis.Z{
				Score:  appscheduler.SchedulerCandidateScore(*account, bucket),
				Member: id,
			}).Err()
		}); err != nil {
			return err
		}
	}
	return c.SetAccount(ctx, account)
}

func (c *schedulerCache) InvalidateLegacySnapshots(ctx context.Context) error {
	buckets, err := c.ListBuckets(ctx)
	if err != nil {
		return err
	}
	for start := 0; start < len(buckets); start += c.writeChunkSize {
		end := start + c.writeChunkSize
		if end > len(buckets) {
			end = len(buckets)
		}
		activeKeys := make([]string, 0, end-start)
		for _, bucket := range buckets[start:end] {
			activeKeys = append(activeKeys, schedulerBucketKey(schedulerActivePrefix, bucket))
		}
		activeVersions, err := c.rdb.MGet(ctx, activeKeys...).Result()
		if err != nil {
			return err
		}
		pipe := c.rdb.Pipeline()
		for i, bucket := range buckets[start:end] {
			pipe.Del(ctx,
				schedulerBucketKey(schedulerReadyPrefix, bucket),
				schedulerBucketKey(schedulerActivePrefix, bucket),
			)
			if activeVersions[i] != nil {
				pipe.Del(ctx, schedulerSnapshotKey(bucket, fmt.Sprint(activeVersions[i])))
			}
		}
		if _, err := pipe.Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (c *schedulerCache) withCandidateBucketLock(ctx context.Context, bucket domain.SchedulerBucket, fn func() error) error {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		acquired, err := c.TryLockBucket(ctx, bucket, 30*time.Second)
		if err != nil {
			return err
		}
		if acquired {
			defer func() { _ = c.UnlockBucket(context.Background(), bucket) }()
			return fn()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (c *schedulerCache) upsertCandidate(ctx context.Context, bucket domain.SchedulerBucket, id string, score float64) (int64, error) {
	return upsertCandidateScript.Run(ctx, c.rdb, []string{
		schedulerCandidateKey(bucket),
		schedulerBucketKey(schedulerCandidateCount, bucket),
		schedulerBucketKey(schedulerCandidateReady, bucket),
	}, score, id, appsettings.SchedulerCandidateIndexVersion).Int64()
}

func (c *schedulerCache) removeCandidate(ctx context.Context, bucket domain.SchedulerBucket, id string) (int64, error) {
	return removeCandidateScript.Run(ctx, c.rdb, []string{
		schedulerCandidateKey(bucket),
		schedulerBucketKey(schedulerCandidateCount, bucket),
		schedulerBucketKey(schedulerCandidateReady, bucket),
	}, id, appsettings.SchedulerCandidateIndexVersion).Int64()
}
