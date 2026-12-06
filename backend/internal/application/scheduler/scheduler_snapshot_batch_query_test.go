//go:build unit

package scheduler

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

type batchAccountQueryKey struct {
	groupID  int64
	platform string
	mixed    bool
}

type batchAccountQueryResult struct {
	accounts []domain.Account
	err      error
}

type batchAccountQueryRepo struct {
	ports.AccountRepository

	mu        sync.Mutex
	calls     map[batchAccountQueryKey]int
	results   map[batchAccountQueryKey][]batchAccountQueryResult
	beforeRun func(batchAccountQueryKey)
}

func newBatchAccountQueryRepo() *batchAccountQueryRepo {
	return &batchAccountQueryRepo{
		calls:   make(map[batchAccountQueryKey]int),
		results: make(map[batchAccountQueryKey][]batchAccountQueryResult),
	}
}

func (r *batchAccountQueryRepo) ListSchedulableByGroupIDAndPlatform(_ context.Context, groupID int64, platform string) ([]domain.Account, error) {
	return r.run(batchAccountQueryKey{groupID: groupID, platform: platform})
}

func (r *batchAccountQueryRepo) ListSchedulableByGroupIDAndPlatforms(_ context.Context, groupID int64, platforms []string) ([]domain.Account, error) {
	return r.run(batchAccountQueryKey{groupID: groupID, platform: platforms[0], mixed: true})
}

func (r *batchAccountQueryRepo) ListSchedulableUngroupedByPlatform(_ context.Context, platform string) ([]domain.Account, error) {
	return r.run(batchAccountQueryKey{platform: platform})
}

func (r *batchAccountQueryRepo) ListSchedulableUngroupedByPlatforms(_ context.Context, platforms []string) ([]domain.Account, error) {
	return r.run(batchAccountQueryKey{platform: platforms[0], mixed: true})
}

func (r *batchAccountQueryRepo) ListModelAvailabilityCandidates(_ context.Context, groupID *int64, platforms []string, _ bool) ([]domain.Account, error) {
	key := batchAccountQueryKey{platform: platforms[0], mixed: len(platforms) > 1}
	if groupID != nil {
		key.groupID = *groupID
	}
	return r.run(key)
}

func (r *batchAccountQueryRepo) ListSchedulableByPlatform(_ context.Context, platform string) ([]domain.Account, error) {
	return r.run(batchAccountQueryKey{platform: platform})
}

func (r *batchAccountQueryRepo) ListSchedulableByPlatforms(_ context.Context, platforms []string) ([]domain.Account, error) {
	return r.run(batchAccountQueryKey{platform: platforms[0], mixed: true})
}

func (r *batchAccountQueryRepo) run(key batchAccountQueryKey) ([]domain.Account, error) {
	r.mu.Lock()
	r.calls[key]++
	call := r.calls[key]
	results := r.results[key]
	beforeRun := r.beforeRun
	r.mu.Unlock()

	if beforeRun != nil {
		beforeRun(key)
	}
	if call <= len(results) {
		result := results[call-1]
		return append([]domain.Account(nil), result.accounts...), result.err
	}
	return []domain.Account{{
		ID:          int64(call),
		Name:        "source",
		Platform:    key.platform,
		Status:      domain.StatusActive,
		Schedulable: true,
	}}, nil
}

func (r *batchAccountQueryRepo) callCount(key batchAccountQueryKey) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls[key]
}

type batchSnapshotWrite struct {
	token    domain.SchedulerBucketWriteToken
	accounts []domain.Account
}

type batchSnapshotCache struct {
	ports.SchedulerCache

	mu          sync.Mutex
	nextEpoch   int64
	captures    []domain.SchedulerBucket
	captured    map[domain.SchedulerBucket]domain.SchedulerBucketWriteToken
	locks       map[domain.SchedulerBucket]int
	lockBusy    map[domain.SchedulerBucket]bool
	lockErrors  map[domain.SchedulerBucket]error
	setErrors   map[domain.SchedulerBucket]error
	setAttempts map[domain.SchedulerBucket]int
	writes      map[domain.SchedulerBucket][]batchSnapshotWrite
	versions    map[domain.SchedulerBucket]int
	beforeSet   func()
}

type batchSnapshotAccountIDCache struct {
	*batchSnapshotCache

	reuseMu     sync.Mutex
	fullCalls   map[domain.SchedulerBucket]int
	idOnlyCalls map[domain.SchedulerBucket]int
	idOnlyError map[domain.SchedulerBucket]error
	fullLateErr map[domain.SchedulerBucket]error
	returnEmpty bool
}

func newBatchSnapshotAccountIDCache() *batchSnapshotAccountIDCache {
	return &batchSnapshotAccountIDCache{
		batchSnapshotCache: newBatchSnapshotCache(),
		fullCalls:          make(map[domain.SchedulerBucket]int),
		idOnlyCalls:        make(map[domain.SchedulerBucket]int),
		idOnlyError:        make(map[domain.SchedulerBucket]error),
		fullLateErr:        make(map[domain.SchedulerBucket]error),
	}
}

func (c *batchSnapshotAccountIDCache) SetSnapshotAndReturnAccountIDs(ctx context.Context, bucket domain.SchedulerBucket, token domain.SchedulerBucketWriteToken, accounts []domain.Account) ([]int64, error) {
	c.reuseMu.Lock()
	c.fullCalls[bucket]++
	c.reuseMu.Unlock()
	if err := c.batchSnapshotCache.SetSnapshot(ctx, bucket, token, accounts); err != nil {
		return nil, err
	}
	c.reuseMu.Lock()
	lateErr := c.fullLateErr[bucket]
	returnEmpty := c.returnEmpty
	c.reuseMu.Unlock()
	if lateErr != nil {
		return nil, lateErr
	}
	if returnEmpty {
		return []int64{}, nil
	}
	ids := make([]int64, 0, len(accounts))
	for _, account := range accounts {
		ids = append(ids, account.ID)
	}
	return ids, nil
}

func (c *batchSnapshotAccountIDCache) SetSnapshotByAccountIDs(ctx context.Context, bucket domain.SchedulerBucket, token domain.SchedulerBucketWriteToken, accountIDs []int64) error {
	c.reuseMu.Lock()
	c.idOnlyCalls[bucket]++
	err := c.idOnlyError[bucket]
	c.reuseMu.Unlock()
	if err != nil {
		return err
	}
	accounts := make([]domain.Account, 0, len(accountIDs))
	for _, id := range accountIDs {
		accounts = append(accounts, domain.Account{ID: id})
	}
	return c.batchSnapshotCache.SetSnapshot(ctx, bucket, token, accounts)
}

func (c *batchSnapshotAccountIDCache) reuseCounts(bucket domain.SchedulerBucket) (full, idOnly int) {
	c.reuseMu.Lock()
	defer c.reuseMu.Unlock()
	return c.fullCalls[bucket], c.idOnlyCalls[bucket]
}

func newBatchSnapshotCache() *batchSnapshotCache {
	return &batchSnapshotCache{
		captured:    make(map[domain.SchedulerBucket]domain.SchedulerBucketWriteToken),
		locks:       make(map[domain.SchedulerBucket]int),
		lockBusy:    make(map[domain.SchedulerBucket]bool),
		lockErrors:  make(map[domain.SchedulerBucket]error),
		setErrors:   make(map[domain.SchedulerBucket]error),
		setAttempts: make(map[domain.SchedulerBucket]int),
		writes:      make(map[domain.SchedulerBucket][]batchSnapshotWrite),
		versions:    make(map[domain.SchedulerBucket]int),
	}
}

func (c *batchSnapshotCache) CaptureBucketWriteToken(_ context.Context, bucket domain.SchedulerBucket) (domain.SchedulerBucketWriteToken, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextEpoch++
	token := domain.SchedulerBucketWriteToken{Bucket: bucket, Epoch: c.nextEpoch}
	c.captures = append(c.captures, bucket)
	c.captured[bucket] = token
	return token, nil
}

func (c *batchSnapshotCache) TryLockBucket(_ context.Context, bucket domain.SchedulerBucket, _ time.Duration) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.locks[bucket]++
	if err := c.lockErrors[bucket]; err != nil {
		return false, err
	}
	return !c.lockBusy[bucket], nil
}

func (c *batchSnapshotCache) UnlockBucket(context.Context, domain.SchedulerBucket) error {
	return nil
}

func (c *batchSnapshotCache) SetSnapshot(_ context.Context, bucket domain.SchedulerBucket, token domain.SchedulerBucketWriteToken, accounts []domain.Account) error {
	if c.beforeSet != nil {
		c.beforeSet()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.setAttempts[bucket]++
	if token != c.captured[bucket] || !token.ValidFor(bucket) {
		return ErrSchedulerBucketWriteFenced
	}
	if err := c.setErrors[bucket]; err != nil {
		return err
	}
	c.versions[bucket]++
	c.writes[bucket] = append(c.writes[bucket], batchSnapshotWrite{
		token:    token,
		accounts: append([]domain.Account(nil), accounts...),
	})
	return nil
}

func (c *batchSnapshotCache) captureCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.captures)
}

func (c *batchSnapshotCache) bucketState(bucket domain.SchedulerBucket) (locks, attempts, version int, writes []batchSnapshotWrite) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.locks[bucket], c.setAttempts[bucket], c.versions[bucket], append([]batchSnapshotWrite(nil), c.writes[bucket]...)
}

func newBatchQueryTestService(cache ports.SchedulerCache, accounts ports.AccountRepository, runMode string) *SchedulerSnapshotService {
	return NewSchedulerSnapshotService(cache, nil, accounts, nil, &config.Config{RunMode: runMode})
}

func TestSchedulerRebuildBatchReusesSingleForcedQueryAndKeepsSnapshotsIndependent(t *testing.T) {
	const groupID int64 = 201
	single := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	forced := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced}
	cache := newBatchSnapshotCache()
	repo := newBatchAccountQueryRepo()
	wantCaptures := 2
	repo.beforeRun = func(batchAccountQueryKey) {
		require.Equal(t, wantCaptures, cache.captureCount(), "all tokens must be prepared before the first DB query")
		wantCaptures += 2
	}
	svc := newBatchQueryTestService(cache, repo, config.RunModeStandard)

	require.NoError(t, svc.rebuildBuckets(context.Background(), []domain.SchedulerBucket{single, forced}, "first"))
	queryKey := batchAccountQueryKey{groupID: groupID, platform: domain.PlatformOpenAI}
	require.Equal(t, 1, repo.callCount(queryKey))
	for _, bucket := range []domain.SchedulerBucket{single, forced} {
		locks, attempts, version, writes := cache.bucketState(bucket)
		require.Equal(t, 1, locks, bucket.String())
		require.Equal(t, 1, attempts, bucket.String())
		require.Equal(t, 1, version, bucket.String())
		require.Len(t, writes, 1, bucket.String())
		require.Equal(t, "source", writes[0].accounts[0].Name, bucket.String())
		require.Equal(t, bucket, writes[0].token.Bucket)
	}
	_, _, _, singleWrites := cache.bucketState(single)
	_, _, _, forcedWrites := cache.bucketState(forced)
	require.NotEqual(t, singleWrites[0].token.Epoch, forcedWrites[0].token.Epoch)

	require.NoError(t, svc.rebuildBuckets(context.Background(), []domain.SchedulerBucket{single, forced}, "second"))
	require.Equal(t, 2, repo.callCount(queryKey), "successful results must not be cached across rebuild batches")
	for _, bucket := range []domain.SchedulerBucket{single, forced} {
		locks, attempts, version, writes := cache.bucketState(bucket)
		require.Equal(t, 2, locks, bucket.String())
		require.Equal(t, 2, attempts, bucket.String())
		require.Equal(t, 2, version, bucket.String())
		require.Len(t, writes, 2, bucket.String())
		require.Equal(t, "source", writes[1].accounts[0].Name, bucket.String())
	}
}

func TestSchedulerRebuildBatchReusesAccountPayloadForSingleForced(t *testing.T) {
	const groupID int64 = 211
	single := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	forced := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced}
	cache := newBatchSnapshotAccountIDCache()
	repo := newBatchAccountQueryRepo()
	svc := newBatchQueryTestService(cache, repo, config.RunModeStandard)

	for run := 1; run <= 2; run++ {
		require.NoError(t, svc.rebuildBuckets(context.Background(), []domain.SchedulerBucket{single, forced}, "reuse"))
		full, idOnly := cache.reuseCounts(single)
		require.Equal(t, run, full)
		require.Zero(t, idOnly)
		full, idOnly = cache.reuseCounts(forced)
		require.Zero(t, full)
		require.Equal(t, run, idOnly)
	}
	require.Equal(t, 2, repo.callCount(batchAccountQueryKey{groupID: groupID, platform: domain.PlatformOpenAI}), "账号载荷不得跨重建批次复用")
}

func TestSchedulerRebuildBatchDoesNotReuseAccountPayloadAfterFirstWriterFailure(t *testing.T) {
	const groupID int64 = 212
	single := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	forced := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced}
	wantErr := errors.New("snapshot write failed")
	cache := newBatchSnapshotAccountIDCache()
	cache.setErrors[single] = wantErr
	svc := newBatchQueryTestService(cache, newBatchAccountQueryRepo(), config.RunModeStandard)

	err := svc.rebuildBuckets(context.Background(), []domain.SchedulerBucket{single, forced}, "failure")
	require.ErrorIs(t, err, wantErr)
	full, idOnly := cache.reuseCounts(single)
	require.Equal(t, 1, full)
	require.Zero(t, idOnly)
	full, idOnly = cache.reuseCounts(forced)
	require.Zero(t, full)
	require.Zero(t, idOnly)
	_, attempts, _, writes := cache.bucketState(forced)
	require.Equal(t, 1, attempts, "首次完整写失败后，后续桶必须走原 SetSnapshot")
	require.Len(t, writes, 1)
}

func TestSchedulerRebuildBatchDoesNotReuseAccountPayloadAfterLateFirstWriterFailure(t *testing.T) {
	const groupID int64 = 216
	single := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	forced := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced}
	wantErr := errors.New("snapshot activation failed")
	cache := newBatchSnapshotAccountIDCache()
	cache.fullLateErr[single] = wantErr
	svc := newBatchQueryTestService(cache, newBatchAccountQueryRepo(), config.RunModeStandard)

	err := svc.rebuildBuckets(context.Background(), []domain.SchedulerBucket{single, forced}, "late-failure")
	require.ErrorIs(t, err, wantErr)
	full, idOnly := cache.reuseCounts(single)
	require.Equal(t, 1, full)
	require.Zero(t, idOnly)
	full, idOnly = cache.reuseCounts(forced)
	require.Zero(t, full)
	require.Zero(t, idOnly)
	_, attempts, _, writes := cache.bucketState(forced)
	require.Equal(t, 1, attempts, "首次激活失败后不得登记可复用 ID")
	require.Len(t, writes, 1)
}

func TestSchedulerRebuildBatchDoesNotReuseAccountPayloadAfterLockBusy(t *testing.T) {
	const groupID int64 = 213
	single := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	forced := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced}
	cache := newBatchSnapshotAccountIDCache()
	cache.lockBusy[single] = true
	svc := newBatchQueryTestService(cache, newBatchAccountQueryRepo(), config.RunModeStandard)

	require.NoError(t, svc.rebuildBuckets(context.Background(), []domain.SchedulerBucket{single, forced}, "busy"))
	full, idOnly := cache.reuseCounts(single)
	require.Zero(t, full)
	require.Zero(t, idOnly)
	full, idOnly = cache.reuseCounts(forced)
	require.Zero(t, full)
	require.Zero(t, idOnly)
	_, attempts, _, writes := cache.bucketState(forced)
	require.Equal(t, 1, attempts)
	require.Len(t, writes, 1)
}

func TestSchedulerRebuildBatchKeepsMixedAndDifferentQueriesOnFullWrites(t *testing.T) {
	const groupID int64 = 214
	openAISingle := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	openAIForced := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced}
	anthropicSingle := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformAnthropic, Mode: appsettings.SchedulerModeSingle}
	anthropicMixed := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformAnthropic, Mode: appsettings.SchedulerModeMixed}
	cache := newBatchSnapshotAccountIDCache()
	svc := newBatchQueryTestService(cache, newBatchAccountQueryRepo(), config.RunModeStandard)

	require.NoError(t, svc.rebuildBuckets(context.Background(), []domain.SchedulerBucket{openAISingle, openAIForced, anthropicSingle, anthropicMixed}, "scope"))
	full, idOnly := cache.reuseCounts(openAISingle)
	require.Equal(t, 1, full)
	require.Zero(t, idOnly)
	full, idOnly = cache.reuseCounts(openAIForced)
	require.Zero(t, full)
	require.Equal(t, 1, idOnly)
	full, idOnly = cache.reuseCounts(anthropicSingle)
	require.Zero(t, full)
	require.Zero(t, idOnly)
	_, attempts, _, writes := cache.bucketState(anthropicSingle)
	require.Equal(t, 1, attempts)
	require.Len(t, writes, 1)
	full, idOnly = cache.reuseCounts(anthropicMixed)
	require.Zero(t, full)
	require.Zero(t, idOnly)
	_, attempts, _, _ = cache.bucketState(anthropicMixed)
	require.Equal(t, 1, attempts, "mixed 桶必须继续走原 SetSnapshot")
}

func TestSchedulerRebuildBatchPropagatesAccountIDOnlyWriteFailure(t *testing.T) {
	const groupID int64 = 215
	single := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	forced := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced}
	wantErr := errors.New("id-only write failed")
	cache := newBatchSnapshotAccountIDCache()
	cache.idOnlyError[forced] = wantErr
	svc := newBatchQueryTestService(cache, newBatchAccountQueryRepo(), config.RunModeStandard)

	err := svc.rebuildBuckets(context.Background(), []domain.SchedulerBucket{single, forced}, "id-error")
	require.ErrorIs(t, err, wantErr)
	full, idOnly := cache.reuseCounts(forced)
	require.Zero(t, full, "ID-only 失败不得静默回退为完整写")
	require.Equal(t, 1, idOnly)
}

func TestSchedulerRebuildBatchReusesSuccessfulEmptyAccountIDs(t *testing.T) {
	const groupID int64 = 217
	single := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	forced := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced}
	cache := newBatchSnapshotAccountIDCache()
	cache.returnEmpty = true
	svc := newBatchQueryTestService(cache, newBatchAccountQueryRepo(), config.RunModeStandard)

	require.NoError(t, svc.rebuildBuckets(context.Background(), []domain.SchedulerBucket{single, forced}, "empty"))
	full, idOnly := cache.reuseCounts(single)
	require.Equal(t, 1, full)
	require.Zero(t, idOnly)
	full, idOnly = cache.reuseCounts(forced)
	require.Zero(t, full)
	require.Equal(t, 1, idOnly, "已成功缓存的空 ID 集也必须通过 map presence 复用")
	_, _, _, writes := cache.bucketState(forced)
	require.Len(t, writes, 1)
	require.Empty(t, writes[0].accounts)
}

func TestSchedulerRebuildBatchReusesAccountPayloadForSimpleGroupZero(t *testing.T) {
	single := domain.SchedulerBucket{GroupID: 0, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	forced := domain.SchedulerBucket{GroupID: 0, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced}
	cache := newBatchSnapshotAccountIDCache()
	svc := newBatchQueryTestService(cache, newBatchAccountQueryRepo(), config.RunModeSimple)

	require.NoError(t, svc.rebuildBuckets(context.Background(), []domain.SchedulerBucket{single, forced}, "simple"))
	full, idOnly := cache.reuseCounts(single)
	require.Equal(t, 1, full)
	require.Zero(t, idOnly)
	full, idOnly = cache.reuseCounts(forced)
	require.Zero(t, full)
	require.Equal(t, 1, idOnly)
}

func TestSchedulerAccountQueryCacheReleasesSnapshotAccountIDs(t *testing.T) {
	single := schedulerBucketWriteTask{bucket: domain.SchedulerBucket{GroupID: 218, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}}
	forced := schedulerBucketWriteTask{bucket: domain.SchedulerBucket{GroupID: 218, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced}}
	queries := newSchedulerAccountQueryCache([]schedulerBucketWriteTask{single, forced})
	key, ok := schedulerAccountQueryKeyForBucket(single.bucket)
	require.True(t, ok)
	queries.snapshotAccountIDs[key] = []int64{1, 2}

	queries.release(single.bucket)
	require.Contains(t, queries.snapshotAccountIDs, key)
	queries.release(forced.bucket)
	require.NotContains(t, queries.snapshotAccountIDs, key)
	require.Empty(t, queries.remaining)
	require.Empty(t, queries.accounts)
}

func TestSchedulerRebuildBatchKeepsMixedAndDifferentKeysIndependent(t *testing.T) {
	const groupID int64 = 202
	buckets := []domain.SchedulerBucket{
		{GroupID: groupID, Platform: domain.PlatformAnthropic, Mode: appsettings.SchedulerModeSingle},
		{GroupID: groupID, Platform: domain.PlatformAnthropic, Mode: appsettings.SchedulerModeForced},
		{GroupID: groupID, Platform: domain.PlatformAnthropic, Mode: appsettings.SchedulerModeMixed},
		{GroupID: groupID + 1, Platform: domain.PlatformAnthropic, Mode: appsettings.SchedulerModeSingle},
		{GroupID: groupID, Platform: domain.PlatformGemini, Mode: appsettings.SchedulerModeForced},
		{GroupID: 0, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle},
		{GroupID: -1, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced},
	}
	cache := newBatchSnapshotCache()
	repo := newBatchAccountQueryRepo()
	svc := newBatchQueryTestService(cache, repo, config.RunModeStandard)

	require.NoError(t, svc.rebuildBuckets(context.Background(), buckets, "test"))
	require.Equal(t, 1, repo.callCount(batchAccountQueryKey{groupID: groupID, platform: domain.PlatformAnthropic}))
	require.Equal(t, 1, repo.callCount(batchAccountQueryKey{groupID: groupID, platform: domain.PlatformAnthropic, mixed: true}))
	require.Equal(t, 1, repo.callCount(batchAccountQueryKey{groupID: groupID + 1, platform: domain.PlatformAnthropic}))
	require.Equal(t, 1, repo.callCount(batchAccountQueryKey{groupID: groupID, platform: domain.PlatformGemini}))
	require.Equal(t, 2, repo.callCount(batchAccountQueryKey{platform: domain.PlatformOpenAI}), "group0 and a negative historical group must not share")
	for _, bucket := range buckets {
		locks, attempts, version, _ := cache.bucketState(bucket)
		require.Equal(t, 1, locks, bucket.String())
		require.Equal(t, 1, attempts, bucket.String())
		require.Equal(t, 1, version, bucket.String())
	}
}

func TestSchedulerRebuildBatchKeepsSimpleModeBucketGroupsIndependent(t *testing.T) {
	single := domain.SchedulerBucket{GroupID: 204, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	forced := domain.SchedulerBucket{GroupID: 0, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced}
	cache := newBatchSnapshotCache()
	repo := newBatchAccountQueryRepo()
	svc := newBatchQueryTestService(cache, repo, config.RunModeSimple)

	require.NoError(t, svc.rebuildBuckets(context.Background(), []domain.SchedulerBucket{single, forced}, "test"))
	require.Equal(t, 2, repo.callCount(batchAccountQueryKey{platform: domain.PlatformOpenAI}))
}

func TestSchedulerRebuildBatchDoesNotCacheMixedOrHistoricalQueries(t *testing.T) {
	for _, tc := range []struct {
		name   string
		bucket domain.SchedulerBucket
		key    batchAccountQueryKey
	}{
		{
			name:   "mixed",
			bucket: domain.SchedulerBucket{GroupID: 204, Platform: domain.PlatformAnthropic, Mode: appsettings.SchedulerModeMixed},
			key:    batchAccountQueryKey{groupID: 204, platform: domain.PlatformAnthropic, mixed: true},
		},
		{
			name:   "historical",
			bucket: domain.SchedulerBucket{GroupID: 204, Platform: domain.PlatformOpenAI, Mode: "unknown"},
			key:    batchAccountQueryKey{groupID: 204, platform: domain.PlatformOpenAI},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cache := newBatchSnapshotCache()
			token, err := cache.CaptureBucketWriteToken(context.Background(), tc.bucket)
			require.NoError(t, err)
			repo := newBatchAccountQueryRepo()
			svc := newBatchQueryTestService(cache, repo, config.RunModeStandard)
			tasks := []schedulerBucketWriteTask{
				{bucket: tc.bucket, token: token},
				{bucket: tc.bucket, token: token},
			}
			queries := newSchedulerAccountQueryCache(tasks)

			require.NoError(t, svc.rebuildPreparedBucketTasks(context.Background(), tasks, "test", false, queries))
			require.Equal(t, 2, repo.callCount(tc.key))
			require.Empty(t, queries.accounts)
			locks, attempts, version, _ := cache.bucketState(tc.bucket)
			require.Equal(t, 2, locks)
			require.Equal(t, 2, attempts)
			require.Equal(t, 2, version)
		})
	}
}

func TestSchedulerRebuildBatchRetriesQueryFailureForFollowingBucket(t *testing.T) {
	const groupID int64 = 205
	single := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	forced := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced}
	wantErr := errors.New("first query failed")
	key := batchAccountQueryKey{groupID: groupID, platform: domain.PlatformOpenAI}
	repo := newBatchAccountQueryRepo()
	repo.results[key] = []batchAccountQueryResult{
		{err: wantErr},
		{accounts: []domain.Account{{ID: 2051, Name: "retry", Platform: domain.PlatformOpenAI}}},
	}
	cache := newBatchSnapshotCache()
	svc := newBatchQueryTestService(cache, repo, config.RunModeStandard)

	err := svc.rebuildBuckets(context.Background(), []domain.SchedulerBucket{single, forced}, "test")
	require.ErrorIs(t, err, wantErr)
	require.Equal(t, 2, repo.callCount(key), "failed queries must not enter the batch cache")
	_, singleAttempts, singleVersion, _ := cache.bucketState(single)
	_, forcedAttempts, forcedVersion, forcedWrites := cache.bucketState(forced)
	require.Zero(t, singleAttempts)
	require.Zero(t, singleVersion)
	require.Equal(t, 1, forcedAttempts)
	require.Equal(t, 1, forcedVersion)
	require.Equal(t, "retry", forcedWrites[0].accounts[0].Name)
}

func TestSchedulerFullRebuildSharesSuccessfulQueryAcrossStrictAndOrdinarySegments(t *testing.T) {
	const groupID int64 = 206
	single := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	forced := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced}
	cache := newBatchSnapshotCache()
	cache.setErrors[single] = ErrSchedulerBucketWriteFenced
	singleToken, err := cache.CaptureBucketWriteToken(context.Background(), single)
	require.NoError(t, err)
	forcedToken, err := cache.CaptureBucketWriteToken(context.Background(), forced)
	require.NoError(t, err)
	repo := newBatchAccountQueryRepo()
	svc := newBatchQueryTestService(cache, repo, config.RunModeStandard)

	err = svc.prepareAndRebuildFullSnapshot(
		context.Background(),
		[]schedulerBucketWriteTask{{bucket: forced, token: forcedToken}},
		[]schedulerBucketWriteTask{{bucket: single, token: singleToken}},
		nil,
		"test",
	)
	require.ErrorIs(t, err, ErrSchedulerBucketWriteFenced)
	require.Equal(t, 1, repo.callCount(batchAccountQueryKey{groupID: groupID, platform: domain.PlatformOpenAI}), "SetSnapshot failure must not discard a successful query")
	_, singleAttempts, singleVersion, _ := cache.bucketState(single)
	_, forcedAttempts, forcedVersion, _ := cache.bucketState(forced)
	require.Equal(t, 1, singleAttempts)
	require.Zero(t, singleVersion)
	require.Equal(t, 1, forcedAttempts)
	require.Equal(t, 1, forcedVersion)
}

func TestSchedulerRebuildBatchPreservesLockBusyAndFencingPolicy(t *testing.T) {
	const groupID int64 = 207
	single := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	forced := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced}

	t.Run("ordinary lock busy skips only that bucket", func(t *testing.T) {
		cache := newBatchSnapshotCache()
		cache.lockBusy[single] = true
		repo := newBatchAccountQueryRepo()
		svc := newBatchQueryTestService(cache, repo, config.RunModeStandard)

		require.NoError(t, svc.rebuildBuckets(context.Background(), []domain.SchedulerBucket{single, forced}, "test"))
		require.Equal(t, 1, repo.callCount(batchAccountQueryKey{groupID: groupID, platform: domain.PlatformOpenAI}))
		_, singleAttempts, _, _ := cache.bucketState(single)
		_, forcedAttempts, forcedVersion, _ := cache.bucketState(forced)
		require.Zero(t, singleAttempts)
		require.Equal(t, 1, forcedAttempts)
		require.Equal(t, 1, forcedVersion)
	})

	t.Run("strict lock busy is returned while ordinary work continues", func(t *testing.T) {
		cache := newBatchSnapshotCache()
		cache.lockBusy[single] = true
		singleToken, err := cache.CaptureBucketWriteToken(context.Background(), single)
		require.NoError(t, err)
		forcedToken, err := cache.CaptureBucketWriteToken(context.Background(), forced)
		require.NoError(t, err)
		repo := newBatchAccountQueryRepo()
		svc := newBatchQueryTestService(cache, repo, config.RunModeStandard)

		err = svc.prepareAndRebuildFullSnapshot(
			context.Background(),
			[]schedulerBucketWriteTask{{bucket: forced, token: forcedToken}},
			[]schedulerBucketWriteTask{{bucket: single, token: singleToken}},
			nil,
			"test",
		)
		require.ErrorIs(t, err, ErrSchedulerBucketRebuildBusy)
		require.Equal(t, 1, repo.callCount(batchAccountQueryKey{groupID: groupID, platform: domain.PlatformOpenAI}))
		_, forcedAttempts, forcedVersion, _ := cache.bucketState(forced)
		require.Equal(t, 1, forcedAttempts)
		require.Equal(t, 1, forcedVersion)
	})

	t.Run("ordinary fencing stays non-fatal", func(t *testing.T) {
		cache := newBatchSnapshotCache()
		cache.setErrors[single] = ErrSchedulerBucketWriteFenced
		repo := newBatchAccountQueryRepo()
		svc := newBatchQueryTestService(cache, repo, config.RunModeStandard)

		require.NoError(t, svc.rebuildBuckets(context.Background(), []domain.SchedulerBucket{single, forced}, "test"))
		require.Equal(t, 1, repo.callCount(batchAccountQueryKey{groupID: groupID, platform: domain.PlatformOpenAI}))
		_, singleAttempts, singleVersion, _ := cache.bucketState(single)
		_, forcedAttempts, forcedVersion, _ := cache.bucketState(forced)
		require.Equal(t, 1, singleAttempts)
		require.Zero(t, singleVersion)
		require.Equal(t, 1, forcedAttempts)
		require.Equal(t, 1, forcedVersion)
	})
}

func TestSchedulerRebuildBatchReleasesResultsAfterLastConsumer(t *testing.T) {
	const groups = 128
	cache := newBatchSnapshotCache()
	repo := newBatchAccountQueryRepo()
	tasks := make([]schedulerBucketWriteTask, 0, groups*2)
	wantLockErr := errors.New("lock failed")
	for i := 1; i <= groups; i++ {
		groupID := int64(300 + i)
		single := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
		forced := domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced}
		if i == 1 {
			cache.lockBusy[single] = true
		}
		if i == 2 {
			cache.lockErrors[single] = wantLockErr
		}
		for _, bucket := range []domain.SchedulerBucket{single, forced} {
			token, err := cache.CaptureBucketWriteToken(context.Background(), bucket)
			require.NoError(t, err)
			tasks = append(tasks, schedulerBucketWriteTask{bucket: bucket, token: token})
		}
	}
	queries := newSchedulerAccountQueryCache(tasks)
	maxResident := 0
	cache.beforeSet = func() {
		if resident := len(queries.accounts); resident > maxResident {
			maxResident = resident
		}
	}
	svc := newBatchQueryTestService(cache, repo, config.RunModeStandard)

	err := svc.rebuildPreparedBucketTasks(context.Background(), tasks, "test", false, queries)
	require.ErrorIs(t, err, wantLockErr)
	require.LessOrEqual(t, maxResident, 1, "adjacent single/forced pairs must not accumulate full-batch results")
	require.Empty(t, queries.accounts)
	require.Empty(t, queries.remaining)
	for i := 1; i <= groups; i++ {
		key := batchAccountQueryKey{groupID: int64(300 + i), platform: domain.PlatformOpenAI}
		require.Equal(t, 1, repo.callCount(key), key)
	}
}

type batchQueryBenchmarkRepo struct {
	ports.AccountRepository
	accounts []domain.Account
}

func (r *batchQueryBenchmarkRepo) ListModelAvailabilityCandidates(context.Context, *int64, []string, bool) ([]domain.Account, error) {
	return r.accounts, nil
}

type batchQueryBenchmarkCache struct {
	ports.SchedulerCache
}

func (c *batchQueryBenchmarkCache) CaptureBucketWriteToken(_ context.Context, bucket domain.SchedulerBucket) (domain.SchedulerBucketWriteToken, error) {
	return domain.SchedulerBucketWriteToken{Bucket: bucket, Epoch: 1}, nil
}

func (c *batchQueryBenchmarkCache) TryLockBucket(context.Context, domain.SchedulerBucket, time.Duration) (bool, error) {
	return true, nil
}

func (c *batchQueryBenchmarkCache) UnlockBucket(context.Context, domain.SchedulerBucket) error {
	return nil
}

var batchQueryBenchmarkAccountCount int

func (c *batchQueryBenchmarkCache) SetSnapshot(_ context.Context, _ domain.SchedulerBucket, _ domain.SchedulerBucketWriteToken, accounts []domain.Account) error {
	batchQueryBenchmarkAccountCount = len(accounts)
	return nil
}

func BenchmarkSchedulerRebuildBatchQueryReuse(b *testing.B) {
	const groupID int64 = 208
	buckets := []domain.SchedulerBucket{
		{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle},
		{GroupID: groupID, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeForced},
	}
	for _, tc := range []struct {
		name string
		size int
	}{
		{name: "1_account", size: 1},
		{name: "10000_accounts", size: 10_000},
	} {
		b.Run(tc.name, func(b *testing.B) {
			accounts := make([]domain.Account, tc.size)
			svc := newBatchQueryTestService(
				&batchQueryBenchmarkCache{},
				&batchQueryBenchmarkRepo{accounts: accounts},
				config.RunModeStandard,
			)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := svc.rebuildBuckets(context.Background(), buckets, "benchmark"); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
