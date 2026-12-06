package service

import (
	"context"
	"sort"
	"testing"
	"time"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type schedulerV2CacheStub struct {
	SchedulerCache
	state              SchedulerEngineState
	legacySnapshot     []*Account
	accounts           map[int64]*Account
	candidates         map[string][]*Account
	ready              map[string]bool
	legacyReads        int
	candidateReads     int
	candidateRowsRead  int
	invalidateCalls    int
	operations         []string
	replacedAccountID  int64
	replacedAccountIDs []int64
	replacedBuckets    []SchedulerBucket
	deletedAccountIDs  []int64
	setIndexCalls      int
	engineReads        int
	onSetIndex         func(int)
}

func (c *schedulerV2CacheStub) GetSnapshot(context.Context, SchedulerBucket) ([]*Account, bool, error) {
	c.legacyReads++
	return c.legacySnapshot, true, nil
}

func (c *schedulerV2CacheStub) CaptureBucketWriteToken(_ context.Context, bucket SchedulerBucket) (SchedulerBucketWriteToken, error) {
	return SchedulerBucketWriteToken{Bucket: bucket, Epoch: 1}, nil
}

func (c *schedulerV2CacheStub) SetSnapshot(_ context.Context, bucket SchedulerBucket, _ SchedulerBucketWriteToken, accounts []Account) error {
	c.legacySnapshot = testutil.AccountPointers(accounts)
	return nil
}

func (c *schedulerV2CacheStub) RetireBucket(_ context.Context, bucket SchedulerBucket) error {
	delete(c.candidates, bucket.String())
	delete(c.ready, bucket.String())
	return nil
}

func (c *schedulerV2CacheStub) ReopenBucket(_ context.Context, bucket SchedulerBucket) (SchedulerBucketWriteToken, error) {
	return SchedulerBucketWriteToken{Bucket: bucket, Epoch: 1}, nil
}

func (c *schedulerV2CacheStub) TryAcquireGroupLifecycleLease(_ context.Context, groupID int64, _ time.Duration) (SchedulerGroupLifecycleLease, bool, error) {
	return SchedulerGroupLifecycleLease{GroupID: groupID, OwnerToken: "test"}, true, nil
}

func (c *schedulerV2CacheStub) ReleaseGroupLifecycleLease(context.Context, SchedulerGroupLifecycleLease) error {
	return nil
}

func (c *schedulerV2CacheStub) GetAccount(_ context.Context, accountID int64) (*Account, error) {
	return c.accounts[accountID], nil
}

func (c *schedulerV2CacheStub) SetAccount(_ context.Context, account *Account) error {
	if account != nil {
		copyAccount := *account
		c.accounts[account.ID] = &copyAccount
	}
	return nil
}

func (c *schedulerV2CacheStub) DeleteAccount(_ context.Context, accountID int64) error {
	delete(c.accounts, accountID)
	return nil
}

func (c *schedulerV2CacheStub) UpdateLastUsed(context.Context, map[int64]time.Time) error {
	return nil
}

func (c *schedulerV2CacheStub) TryLockBucket(context.Context, SchedulerBucket, time.Duration) (bool, error) {
	return true, nil
}

func (c *schedulerV2CacheStub) UnlockBucket(context.Context, SchedulerBucket) error {
	return nil
}

func (c *schedulerV2CacheStub) ListBuckets(context.Context) ([]SchedulerBucket, error) {
	buckets := make([]SchedulerBucket, 0, len(c.candidates))
	for raw := range c.candidates {
		if bucket, ok := appscheduler.ParseSchedulerBucket(raw); ok {
			buckets = append(buckets, bucket)
		}
	}
	return buckets, nil
}

func (c *schedulerV2CacheStub) GetOutboxWatermark(context.Context) (int64, error) {
	return 0, nil
}

func (c *schedulerV2CacheStub) SetOutboxWatermark(context.Context, int64) error {
	return nil
}

func (c *schedulerV2CacheStub) GetSchedulerEngineState(context.Context) (SchedulerEngineState, error) {
	c.engineReads++
	state := c.state
	if appsettings.ValidateSchedulerV2Limits(state.CandidateLimit, state.ScanLimit) != nil {
		state.CandidateLimit = DefaultSchedulerCandidateFetchLimit
		state.ScanLimit = DefaultSchedulerCandidateScanLimit
	}
	return state, nil
}

func (c *schedulerV2CacheStub) SetSchedulerEngineState(_ context.Context, state SchedulerEngineState) error {
	if appsettings.ValidateSchedulerV2Limits(state.CandidateLimit, state.ScanLimit) != nil {
		state.CandidateLimit = c.state.CandidateLimit
		state.ScanLimit = c.state.ScanLimit
	}
	c.state = state
	c.operations = append(c.operations, "state:"+state.Engine)
	return nil
}

func (c *schedulerV2CacheStub) CompareAndSetSchedulerEngineState(_ context.Context, expectedEngine, expectedStatus string, state SchedulerEngineState) (bool, error) {
	if c.state.Engine != expectedEngine || c.state.Status != expectedStatus {
		return false, nil
	}
	if appsettings.ValidateSchedulerV2Limits(state.CandidateLimit, state.ScanLimit) != nil {
		state.CandidateLimit = c.state.CandidateLimit
		state.ScanLimit = c.state.ScanLimit
	}
	c.state = state
	c.operations = append(c.operations, "state:"+state.Engine)
	return true, nil
}

func (c *schedulerV2CacheStub) SetSchedulerV2Limits(_ context.Context, candidateLimit, scanLimit int) error {
	c.state.CandidateLimit = candidateLimit
	c.state.ScanLimit = scanLimit
	return nil
}

func (c *schedulerV2CacheStub) GetCandidatePage(_ context.Context, bucket SchedulerBucket, offset int64, limit int) (SchedulerCandidatePage, bool, error) {
	c.candidateReads++
	raw := bucket.String()
	if !c.ready[raw] {
		return SchedulerCandidatePage{}, false, nil
	}
	accounts := c.candidates[raw]
	if offset >= int64(len(accounts)) {
		return SchedulerCandidatePage{Accounts: []*Account{}, NextOffset: offset, Done: true}, true, nil
	}
	end := int(offset) + limit
	if end > len(accounts) {
		end = len(accounts)
	}
	c.candidateRowsRead += end - int(offset)
	return SchedulerCandidatePage{
		Accounts:   append([]*Account(nil), accounts[offset:end]...),
		NextOffset: int64(end),
		Done:       end == len(accounts),
	}, true, nil
}

func (c *schedulerV2CacheStub) SetCandidateIndex(_ context.Context, bucket SchedulerBucket, token SchedulerBucketWriteToken, accounts []Account) error {
	if !token.ValidFor(bucket) {
		return appscheduler.ErrSchedulerBucketWriteFenced
	}
	c.setIndexCalls++
	pointers := testutil.AccountPointers(accounts)
	sort.SliceStable(pointers, func(i, j int) bool {
		left := appscheduler.SchedulerCandidateScore(*pointers[i], bucket)
		right := appscheduler.SchedulerCandidateScore(*pointers[j], bucket)
		if left == right {
			return pointers[i].ID < pointers[j].ID
		}
		return left < right
	})
	c.candidates[bucket.String()] = pointers
	c.ready[bucket.String()] = true
	for _, account := range pointers {
		copyAccount := *account
		c.accounts[account.ID] = &copyAccount
	}
	if c.onSetIndex != nil {
		c.onSetIndex(c.setIndexCalls)
	}
	return nil
}

func (c *schedulerV2CacheStub) ReplaceAccountCandidates(_ context.Context, account *Account, buckets []SchedulerBucket) error {
	c.replacedAccountID = account.ID
	c.replacedAccountIDs = append(c.replacedAccountIDs, account.ID)
	c.replacedBuckets = append([]SchedulerBucket(nil), buckets...)
	return c.SetAccount(context.Background(), account)
}

func (c *schedulerV2CacheStub) DeleteCandidateAccount(_ context.Context, accountID int64) error {
	c.deletedAccountIDs = append(c.deletedAccountIDs, accountID)
	delete(c.accounts, accountID)
	return nil
}

func (c *schedulerV2CacheStub) UpdateCandidateLastUsed(context.Context, map[int64]time.Time) error {
	return nil
}

func (c *schedulerV2CacheStub) InvalidateLegacySnapshots(context.Context) error {
	c.invalidateCalls++
	c.operations = append(c.operations, "invalidate")
	c.legacySnapshot = nil
	return nil
}

func NewSchedulerV2CacheStub() *schedulerV2CacheStub {
	return &schedulerV2CacheStub{
		state:      appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineLegacy, Status: appsettings.SchedulerEngineStatusDisabled},
		accounts:   map[int64]*domain.Account{},
		candidates: map[string][]*domain.Account{},
		ready:      map[string]bool{},
	}
}

func SetSchedulerV2StubIndex(t *testing.T, cache *schedulerV2CacheStub, bucket domain.SchedulerBucket, accounts []domain.Account) {
	t.Helper()
	token, err := cache.CaptureBucketWriteToken(context.Background(), bucket)
	require.NoError(t, err)
	require.NoError(t, cache.SetCandidateIndex(context.Background(), bucket, token, accounts))
}
