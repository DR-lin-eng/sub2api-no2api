package scheduler

import (
	"context"
	"sort"
	"testing"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type schedulerV2AccountRepoStub struct {
	ports.AccountRepository
	accounts         []domain.Account
	getCalls         int
	listActiveCalls  int
	listByGroupCalls int
}

func (r *schedulerV2AccountRepoStub) GetByID(_ context.Context, id int64) (*domain.Account, error) {
	r.getCalls++
	for i := range r.accounts {
		if r.accounts[i].ID == id {
			copyAccount := r.accounts[i]
			return &copyAccount, nil
		}
	}
	return nil, domain.ErrAccountNotFound
}

func (r *schedulerV2AccountRepoStub) GetByIDs(_ context.Context, ids []int64) ([]*domain.Account, error) {
	wanted := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		wanted[id] = struct{}{}
	}
	result := make([]*domain.Account, 0, len(ids))
	for i := range r.accounts {
		if _, ok := wanted[r.accounts[i].ID]; ok {
			copyAccount := r.accounts[i]
			result = append(result, &copyAccount)
		}
	}
	return result, nil
}

func (r *schedulerV2AccountRepoStub) ListByGroup(_ context.Context, groupID int64) ([]domain.Account, error) {
	r.listByGroupCalls++
	result := make([]domain.Account, 0)
	for _, account := range r.accounts {
		for _, id := range account.GroupIDs {
			if id == groupID {
				result = append(result, account)
				break
			}
		}
	}
	return result, nil
}

func (r *schedulerV2AccountRepoStub) ListActive(context.Context) ([]domain.Account, error) {
	r.listActiveCalls++
	return append([]domain.Account(nil), r.accounts...), nil
}

func (r *schedulerV2AccountRepoStub) ListAllWithFilters(context.Context, string, string, string, string, int64, string) ([]domain.Account, error) {
	return append([]domain.Account(nil), r.accounts...), nil
}

func TestSchedulerSnapshotV2_NeverReadsLegacySnapshotOrFallback(t *testing.T) {
	cache := NewSchedulerV2CacheStub()
	cache.state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusActive}
	bucket := domain.SchedulerBucket{Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	account := testutil.SchedulerScenarioAccount(1, domain.PlatformOpenAI, domain.AccountTypeOAuth, 1, nil)
	SetSchedulerV2StubIndex(t, cache, bucket, []domain.Account{account})
	repo := &schedulerV2AccountRepoStub{accounts: []domain.Account{testutil.SchedulerScenarioAccount(99, domain.PlatformOpenAI, domain.AccountTypeOAuth, 1, nil)}}
	svc := NewSchedulerSnapshotService(cache, nil, repo, nil, nil)

	accounts, _, err := svc.ListSchedulableAccounts(context.Background(), nil, domain.PlatformOpenAI, false)
	require.NoError(t, err)
	require.Equal(t, []int64{1}, accountValueIDs(accounts))
	require.Zero(t, cache.legacyReads)
	require.Zero(t, repo.getCalls)
}

func TestSchedulerSnapshotV2_PaginatesPastBlockedAndExcludedCandidates(t *testing.T) {
	cache := NewSchedulerV2CacheStub()
	cache.state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusActive}
	bucket := domain.SchedulerBucket{Platform: domain.PlatformAnthropic, Mode: appsettings.SchedulerModeMixed}
	future := time.Now().Add(time.Hour)
	accounts := make([]domain.Account, 0, appsettings.DefaultSchedulerCandidateFetchLimit+1)
	excluded := make(map[int64]struct{}, appsettings.DefaultSchedulerCandidateFetchLimit/2)
	for i := 1; i <= appsettings.DefaultSchedulerCandidateFetchLimit; i++ {
		account := testutil.SchedulerScenarioAccount(int64(i), domain.PlatformAnthropic, domain.AccountTypeOAuth, 1, nil)
		if i <= appsettings.DefaultSchedulerCandidateFetchLimit/2 {
			account.TempUnschedulableUntil = &future
		} else {
			excluded[account.ID] = struct{}{}
		}
		accounts = append(accounts, account)
	}
	accounts = append(accounts, testutil.SchedulerScenarioAccount(1000, domain.PlatformAnthropic, domain.AccountTypeSetupToken, 2, nil))
	SetSchedulerV2StubIndex(t, cache, bucket, accounts)
	svc := NewSchedulerSnapshotService(cache, nil, nil, nil, nil)
	ctx := WithSchedulerCandidateExclusions(context.Background(), excluded)

	selected, _, err := svc.ListSchedulableAccounts(ctx, nil, domain.PlatformAnthropic, false)
	require.NoError(t, err)
	require.Equal(t, []int64{1000}, accountValueIDs(selected))
	require.GreaterOrEqual(t, cache.candidateReads, 2)
	require.Zero(t, cache.legacyReads)
}

func TestSchedulerSnapshotV2_ConfigurableCandidateAndScanLimits(t *testing.T) {
	cache := NewSchedulerV2CacheStub()
	cache.state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusActive}
	bucket := domain.SchedulerBucket{Platform: domain.PlatformAnthropic, Mode: appsettings.SchedulerModeMixed}
	future := time.Now().Add(time.Hour)
	indexed := make([]domain.Account, 0, 8)
	for i := 1; i <= 4; i++ {
		account := testutil.SchedulerScenarioAccount(int64(i), domain.PlatformAnthropic, domain.AccountTypeOAuth, 1, nil)
		account.TempUnschedulableUntil = &future
		indexed = append(indexed, account)
	}
	for i := 5; i <= 8; i++ {
		indexed = append(indexed, testutil.SchedulerScenarioAccount(int64(i), domain.PlatformAnthropic, domain.AccountTypeOAuth, 1, nil))
	}
	SetSchedulerV2StubIndex(t, cache, bucket, indexed)
	svc := NewSchedulerSnapshotService(cache, nil, nil, nil, nil)

	require.NoError(t, svc.ConfigureSchedulerV2Limits(context.Background(), 2, 4))
	accounts, _, err := svc.ListSchedulableAccounts(context.Background(), nil, domain.PlatformAnthropic, false)
	require.NoError(t, err)
	require.Empty(t, accounts, "an eligible account beyond the raw scan budget must not be inspected")
	require.Equal(t, 4, cache.candidateRowsRead)

	cache.candidateRowsRead = 0
	require.NoError(t, svc.ConfigureSchedulerV2Limits(context.Background(), 2, 6))
	accounts, _, err = svc.ListSchedulableAccounts(context.Background(), nil, domain.PlatformAnthropic, false)
	require.NoError(t, err)
	require.Equal(t, []int64{5, 6}, accountValueIDs(accounts))
	require.Equal(t, 6, cache.candidateRowsRead)
}

func TestSchedulerSnapshotV2_PriorityAccountBypassesOrdinaryScanWindow(t *testing.T) {
	cache := NewSchedulerV2CacheStub()
	cache.state = appsettings.SchedulerEngineState{
		Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusActive,
		CandidateLimit: 2, ScanLimit: 4,
	}
	bucket := domain.SchedulerBucket{Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	indexed := make([]domain.Account, 0, 9)
	for i := 1; i <= 8; i++ {
		indexed = append(indexed, testutil.SchedulerScenarioAccount(int64(i), domain.PlatformOpenAI, domain.AccountTypeOAuth, 1, nil))
	}
	owner := testutil.SchedulerScenarioAccount(999, domain.PlatformOpenAI, domain.AccountTypeOAuth, 1, nil)
	owner.Extra = map[string]any{domain.CodexVirtualClientKeyExtraKey: "chatgpt:owner-999"}
	indexed = append(indexed, owner)
	SetSchedulerV2StubIndex(t, cache, bucket, indexed)
	svc := NewSchedulerSnapshotService(cache, nil, nil, nil, nil)
	ctx := WithSchedulerCandidatePriorityIDs(context.Background(), []int64{owner.ID})
	ctx = WithSchedulerCandidatePredicate(ctx, func(account *domain.Account) bool {
		return account != nil && account.ID == owner.ID && account.CodexVirtualClientKey() == "chatgpt:owner-999"
	})

	accounts, _, err := svc.ListSchedulableAccounts(ctx, nil, domain.PlatformOpenAI, false)
	require.NoError(t, err)
	require.Equal(t, []int64{owner.ID}, accountValueIDs(accounts))
	require.Equal(t, 4, cache.candidateRowsRead, "ordinary scanning remains bounded by the configured scan limit")
}

func TestSchedulerSnapshotV2_LimitsPropagateThroughGlobalState(t *testing.T) {
	cache := NewSchedulerV2CacheStub()
	cache.state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusActive}
	first := NewSchedulerSnapshotService(cache, nil, nil, nil, nil)
	require.NoError(t, first.ConfigureSchedulerV2Limits(context.Background(), 24, 96))

	second := NewSchedulerSnapshotService(cache, nil, nil, nil, nil)
	state := second.SchedulerEngineState(context.Background())
	require.Equal(t, 24, state.CandidateLimit)
	require.Equal(t, 96, state.ScanLimit)
	candidateLimit, scanLimit := second.SchedulerV2Limits()
	require.Equal(t, 24, candidateLimit)
	require.Equal(t, 96, scanLimit)
}

func TestSchedulerSnapshotV2_EngineStateReadsAreLocallyBounded(t *testing.T) {
	cache := NewSchedulerV2CacheStub()
	cache.state = appsettings.SchedulerEngineState{
		Engine:         appsettings.SchedulerEngineV2,
		Status:         appsettings.SchedulerEngineStatusActive,
		CandidateLimit: appsettings.DefaultSchedulerCandidateFetchLimit,
		ScanLimit:      appsettings.DefaultSchedulerCandidateScanLimit,
	}
	svc := NewSchedulerSnapshotService(cache, nil, nil, nil, nil)

	for range 100 {
		require.True(t, svc.SchedulerEngineState(context.Background()).V2Enabled())
	}

	require.Equal(t, 1, cache.engineReads)
}

func TestSchedulerSnapshotV2_BatchFilterPaginatesPastUnavailableWindow(t *testing.T) {
	cache := NewSchedulerV2CacheStub()
	cache.state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusActive}
	bucket := domain.SchedulerBucket{Platform: domain.PlatformAnthropic, Mode: appsettings.SchedulerModeMixed}
	accounts := make([]domain.Account, 0, appsettings.DefaultSchedulerCandidateFetchLimit+1)
	for i := 1; i <= appsettings.DefaultSchedulerCandidateFetchLimit; i++ {
		accounts = append(accounts, testutil.SchedulerScenarioAccount(int64(i), domain.PlatformAnthropic, domain.AccountTypeOAuth, 1, nil))
	}
	accounts = append(accounts, testutil.SchedulerScenarioAccount(1000, domain.PlatformAnthropic, domain.AccountTypeSetupToken, 1, nil))
	SetSchedulerV2StubIndex(t, cache, bucket, accounts)
	svc := NewSchedulerSnapshotService(cache, nil, nil, nil, nil)
	batchCalls := 0
	ctx := WithSchedulerCandidateBatchPredicate(context.Background(), func(page []*domain.Account) []bool {
		batchCalls++
		matches := make([]bool, len(page))
		for i, account := range page {
			matches[i] = account != nil && account.ID == 1000
		}
		return matches
	})

	selected, _, err := svc.ListSchedulableAccounts(ctx, nil, domain.PlatformAnthropic, false)
	require.NoError(t, err)
	require.Equal(t, []int64{1000}, accountValueIDs(selected))
	require.GreaterOrEqual(t, batchCalls, 2)
	require.GreaterOrEqual(t, cache.candidateReads, 2)
}

func TestSchedulerSnapshotV2_AccountEventUsesIncrementalReplacement(t *testing.T) {
	cache := NewSchedulerV2CacheStub()
	cache.state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusActive}
	groupID := int64(77)
	account := testutil.SchedulerScenarioAccount(7, domain.PlatformAntigravity, domain.AccountTypeOAuth, 1, nil)
	account.Extra = map[string]any{"mixed_scheduling": true}
	account.GroupIDs = []int64{groupID}
	account.AccountGroups = []domain.AccountGroup{{AccountID: account.ID, GroupID: groupID, Group: &domain.Group{ID: groupID, Platform: domain.PlatformGemini}}}
	repo := &schedulerV2AccountRepoStub{accounts: []domain.Account{account}}
	svc := NewSchedulerSnapshotService(cache, nil, repo, nil, &config.Config{})

	require.NoError(t, svc.handleAccountEvent(context.Background(), domain.SchedulerOutboxEvent{
		EventType: domain.SchedulerOutboxEventAccountChanged,
		AccountID: &account.ID,
	}, nil))
	require.Equal(t, account.ID, cache.replacedAccountID)
	require.Contains(t, cache.replacedBuckets, domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformGemini, Mode: appsettings.SchedulerModeMixed})
	require.Contains(t, cache.replacedBuckets, domain.SchedulerBucket{GroupID: groupID, Platform: domain.PlatformAntigravity, Mode: appsettings.SchedulerModeForced})
	require.Zero(t, cache.legacyReads)
}

func TestSchedulerSnapshotV2_BulkEventIncrementallyUpdatesAndDeletes(t *testing.T) {
	cache := NewSchedulerV2CacheStub()
	cache.state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusActive}
	account := testutil.SchedulerScenarioAccount(21, domain.PlatformGemini, domain.AccountTypeServiceAccount, 1, nil)
	account.GroupIDs = []int64{9}
	account.AccountGroups = []domain.AccountGroup{{AccountID: account.ID, GroupID: 9, Group: &domain.Group{ID: 9, Platform: domain.PlatformGemini}}}
	repo := &schedulerV2AccountRepoStub{accounts: []domain.Account{account}}
	svc := NewSchedulerSnapshotService(cache, nil, repo, nil, &config.Config{})

	err := svc.handleBulkAccountEvent(context.Background(), map[string]any{
		"account_ids": []any{float64(account.ID), float64(22)},
		"group_ids":   []any{float64(9)},
	}, nil)
	require.NoError(t, err)
	require.Equal(t, []int64{account.ID}, cache.replacedAccountIDs)
	require.Equal(t, []int64{22}, cache.deletedAccountIDs)
	require.Zero(t, cache.legacyReads)
}

func TestSchedulerSnapshotV2_DisableInvalidatesLegacyBeforePublishingSwitch(t *testing.T) {
	cache := NewSchedulerV2CacheStub()
	cache.state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusActive}
	svc := NewSchedulerSnapshotService(cache, nil, nil, nil, nil)

	require.NoError(t, svc.SetSchedulerV2Enabled(context.Background(), false, appsettings.DefaultSchedulerCandidateFetchLimit, appsettings.DefaultSchedulerCandidateScanLimit))
	require.Equal(t, []string{"invalidate", "state:legacy"}, cache.operations)
	require.Equal(t, appsettings.SchedulerEngineLegacy, cache.state.Engine)
}

func TestSchedulerSnapshotV2_LateActivationCannotOverwriteDisable(t *testing.T) {
	cache := NewSchedulerV2CacheStub()
	cache.state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusBuilding}
	canonicalCount := schedulerCanonicalBucketCount()
	cache.onSetIndex = func(call int) {
		if call == canonicalCount {
			cache.state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineLegacy, Status: appsettings.SchedulerEngineStatusDisabled}
		}
	}
	repo := &schedulerV2AccountRepoStub{accounts: []domain.Account{
		testutil.SchedulerScenarioAccount(1, domain.PlatformOpenAI, domain.AccountTypeOAuth, 1, nil),
	}}
	svc := NewSchedulerSnapshotService(cache, nil, repo, nil, &config.Config{RunMode: config.RunModeSimple})

	svc.activateSchedulerV2("test_disable_race")

	require.Equal(t, canonicalCount, cache.setIndexCalls)
	require.Equal(t, 1, repo.listActiveCalls)
	require.Equal(t, appsettings.SchedulerEngineLegacy, cache.state.Engine)
	require.Equal(t, appsettings.SchedulerEngineStatusDisabled, cache.state.Status)
	require.Equal(t, appsettings.SchedulerEngineLegacy, svc.SchedulerEngineState(context.Background()).Engine)
}

func TestSchedulerSnapshotV2_RecoversMissingRedisStateFromPersistedTarget(t *testing.T) {
	cache := NewSchedulerV2CacheStub()
	cache.state = appsettings.SchedulerEngineState{}
	accountRepo := &schedulerV2AccountRepoStub{accounts: []domain.Account{
		testutil.SchedulerScenarioAccount(1, domain.PlatformOpenAI, domain.AccountTypeOAuth, 1, nil),
	}}
	settingRepo := &testutil.SchedulerV2SettingRepo{Values: map[string]string{domain.SettingKeySchedulerV2Enabled: "true"}}
	svc := NewSchedulerSnapshotService(cache, nil, accountRepo, nil, &config.Config{RunMode: config.RunModeSimple})
	svc.SetSchedulerEngineSettingRepository(settingRepo)

	state := svc.SchedulerEngineState(context.Background())
	require.True(t, state.V2Enabled(), "a missing Redis state must not send a persisted v2 deployment back to legacy")
	svc.Stop()

	state = svc.SchedulerEngineState(context.Background())
	require.Equal(t, appsettings.SchedulerEngineV2, state.Engine)
	require.Equal(t, appsettings.SchedulerEngineStatusActive, state.Status)
}

func TestSchedulerSnapshotV2_RejectsPartialEngineState(t *testing.T) {
	require.False(t, validSchedulerEngineState(appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2}))
	require.False(t, validSchedulerEngineState(appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineLegacy}))
	require.False(t, validSchedulerEngineState(appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusBuilding}))
	require.True(t, validSchedulerEngineState(appsettings.SchedulerEngineState{
		Engine:         appsettings.SchedulerEngineV2,
		Status:         appsettings.SchedulerEngineStatusBuilding,
		CandidateLimit: appsettings.DefaultSchedulerCandidateFetchLimit,
		ScanLimit:      appsettings.DefaultSchedulerCandidateScanLimit,
	}))
	require.True(t, validSchedulerEngineState(appsettings.SchedulerEngineState{
		Engine:         appsettings.SchedulerEngineLegacy,
		Status:         appsettings.SchedulerEngineStatusDisabled,
		CandidateLimit: appsettings.DefaultSchedulerCandidateFetchLimit,
		ScanLimit:      appsettings.DefaultSchedulerCandidateScanLimit,
	}))
}

func TestSchedulerV2_MixedSchedulingIncludesAntigravityAccounts(t *testing.T) {
	bucket := domain.SchedulerBucket{GroupID: 8, Platform: domain.PlatformGemini, Mode: appsettings.SchedulerModeMixed}
	account := testutil.SchedulerScenarioAccount(88, domain.PlatformAntigravity, domain.AccountTypeOAuth, 1, nil)
	account.Extra = map[string]any{"mixed_scheduling": true}
	account.GroupIDs = []int64{8}
	account.AccountGroups = []domain.AccountGroup{{AccountID: 88, GroupID: 8, Group: &domain.Group{ID: 8, Platform: domain.PlatformGemini}}}

	require.True(t, schedulerV2AccountBelongsToBucket(&account, bucket))
	svc := NewSchedulerSnapshotService(nil, nil, nil, nil, &config.Config{})
	require.Contains(t, svc.schedulerV2BucketsForAccount(&account), bucket)
}

func accountValueIDs(accounts []domain.Account) []int64 {
	ids := make([]int64, 0, len(accounts))
	for _, account := range accounts {
		ids = append(ids, account.ID)
	}
	return ids
}

func (c *schedulerV2CacheStub) SetCandidateIndex(_ context.Context, bucket domain.SchedulerBucket, token domain.SchedulerBucketWriteToken, accounts []domain.Account) error {
	if !token.ValidFor(bucket) {
		return ErrSchedulerBucketWriteFenced
	}
	c.setIndexCalls++
	pointers := testutil.AccountPointers(accounts)
	sort.SliceStable(pointers, func(i, j int) bool {
		left := SchedulerCandidateScore(*pointers[i], bucket)
		right := SchedulerCandidateScore(*pointers[j], bucket)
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

func (c *schedulerV2CacheStub) SetSchedulerEngineState(_ context.Context, state appsettings.SchedulerEngineState) error {
	if appsettings.ValidateSchedulerV2Limits(state.CandidateLimit, state.ScanLimit) != nil {
		state.CandidateLimit = c.state.CandidateLimit
		state.ScanLimit = c.state.ScanLimit
	}
	c.state = state
	c.operations = append(c.operations, "state:"+state.Engine)
	return nil
}

func (c *schedulerV2CacheStub) RetireBucket(_ context.Context, bucket domain.SchedulerBucket) error {
	delete(c.candidates, bucket.String())
	delete(c.ready, bucket.String())
	return nil
}

func (c *schedulerV2CacheStub) ListBuckets(context.Context) ([]domain.SchedulerBucket, error) {
	buckets := make([]domain.SchedulerBucket, 0, len(c.candidates))
	for raw := range c.candidates {
		if bucket, ok := ParseSchedulerBucket(raw); ok {
			buckets = append(buckets, bucket)
		}
	}
	return buckets, nil
}

func (c *schedulerV2CacheStub) GetSchedulerEngineState(context.Context) (appsettings.SchedulerEngineState, error) {
	c.engineReads++
	state := c.state
	if appsettings.ValidateSchedulerV2Limits(state.CandidateLimit, state.ScanLimit) != nil {
		state.CandidateLimit = appsettings.DefaultSchedulerCandidateFetchLimit
		state.ScanLimit = appsettings.DefaultSchedulerCandidateScanLimit
	}
	return state, nil
}

func (c *schedulerV2CacheStub) GetCandidatePage(_ context.Context, bucket domain.SchedulerBucket, offset int64, limit int) (domain.SchedulerCandidatePage, bool, error) {
	c.candidateReads++
	raw := bucket.String()
	if !c.ready[raw] {
		return domain.SchedulerCandidatePage{}, false, nil
	}
	accounts := c.candidates[raw]
	if offset >= int64(len(accounts)) {
		return domain.SchedulerCandidatePage{Accounts: []*domain.Account{}, NextOffset: offset, Done: true}, true, nil
	}
	end := int(offset) + limit
	if end > len(accounts) {
		end = len(accounts)
	}
	c.candidateRowsRead += end - int(offset)
	return domain.SchedulerCandidatePage{
		Accounts:   append([]*domain.Account(nil), accounts[offset:end]...),
		NextOffset: int64(end),
		Done:       end == len(accounts),
	}, true, nil
}

func (c *schedulerV2CacheStub) CompareAndSetSchedulerEngineState(_ context.Context, expectedEngine, expectedStatus string, state appsettings.SchedulerEngineState) (bool, error) {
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

type schedulerV2CacheStub struct {
	ports.SchedulerCache
	state              appsettings.SchedulerEngineState
	legacySnapshot     []*domain.Account
	accounts           map[int64]*domain.Account
	candidates         map[string][]*domain.Account
	ready              map[string]bool
	legacyReads        int
	candidateReads     int
	candidateRowsRead  int
	invalidateCalls    int
	operations         []string
	replacedAccountID  int64
	replacedAccountIDs []int64
	replacedBuckets    []domain.SchedulerBucket
	deletedAccountIDs  []int64
	setIndexCalls      int
	engineReads        int
	onSetIndex         func(int)
}

func (c *schedulerV2CacheStub) CaptureBucketWriteToken(_ context.Context, bucket domain.SchedulerBucket) (domain.SchedulerBucketWriteToken, error) {
	return domain.SchedulerBucketWriteToken{Bucket: bucket, Epoch: 1}, nil
}

func (c *schedulerV2CacheStub) DeleteAccount(_ context.Context, accountID int64) error {
	delete(c.accounts, accountID)
	return nil
}

func (c *schedulerV2CacheStub) DeleteCandidateAccount(_ context.Context, accountID int64) error {
	c.deletedAccountIDs = append(c.deletedAccountIDs, accountID)
	delete(c.accounts, accountID)
	return nil
}

func (c *schedulerV2CacheStub) GetAccount(_ context.Context, accountID int64) (*domain.Account, error) {
	return c.accounts[accountID], nil
}

func (c *schedulerV2CacheStub) GetOutboxWatermark(context.Context) (int64, error) {
	return 0, nil
}

func (c *schedulerV2CacheStub) GetSnapshot(context.Context, domain.SchedulerBucket) ([]*domain.Account, bool, error) {
	c.legacyReads++
	return c.legacySnapshot, true, nil
}

func (c *schedulerV2CacheStub) InvalidateLegacySnapshots(context.Context) error {
	c.invalidateCalls++
	c.operations = append(c.operations, "invalidate")
	c.legacySnapshot = nil
	return nil
}

func (c *schedulerV2CacheStub) ReleaseGroupLifecycleLease(context.Context, domain.SchedulerGroupLifecycleLease) error {
	return nil
}

func (c *schedulerV2CacheStub) ReopenBucket(_ context.Context, bucket domain.SchedulerBucket) (domain.SchedulerBucketWriteToken, error) {
	return domain.SchedulerBucketWriteToken{Bucket: bucket, Epoch: 1}, nil
}

func (c *schedulerV2CacheStub) ReplaceAccountCandidates(_ context.Context, account *domain.Account, buckets []domain.SchedulerBucket) error {
	c.replacedAccountID = account.ID
	c.replacedAccountIDs = append(c.replacedAccountIDs, account.ID)
	c.replacedBuckets = append([]domain.SchedulerBucket(nil), buckets...)
	return c.SetAccount(context.Background(), account)
}

func (c *schedulerV2CacheStub) SetAccount(_ context.Context, account *domain.Account) error {
	if account != nil {
		copyAccount := *account
		c.accounts[account.ID] = &copyAccount
	}
	return nil
}

func (c *schedulerV2CacheStub) SetOutboxWatermark(context.Context, int64) error {
	return nil
}

func (c *schedulerV2CacheStub) SetSchedulerV2Limits(_ context.Context, candidateLimit, scanLimit int) error {
	c.state.CandidateLimit = candidateLimit
	c.state.ScanLimit = scanLimit
	return nil
}

func (c *schedulerV2CacheStub) SetSnapshot(_ context.Context, bucket domain.SchedulerBucket, _ domain.SchedulerBucketWriteToken, accounts []domain.Account) error {
	c.legacySnapshot = testutil.AccountPointers(accounts)
	return nil
}

func (c *schedulerV2CacheStub) TryAcquireGroupLifecycleLease(_ context.Context, groupID int64, _ time.Duration) (domain.SchedulerGroupLifecycleLease, bool, error) {
	return domain.SchedulerGroupLifecycleLease{GroupID: groupID, OwnerToken: "test"}, true, nil
}

func (c *schedulerV2CacheStub) TryLockBucket(context.Context, domain.SchedulerBucket, time.Duration) (bool, error) {
	return true, nil
}

func (c *schedulerV2CacheStub) UnlockBucket(context.Context, domain.SchedulerBucket) error {
	return nil
}

func (c *schedulerV2CacheStub) UpdateCandidateLastUsed(context.Context, map[int64]time.Time) error {
	return nil
}

func (c *schedulerV2CacheStub) UpdateLastUsed(context.Context, map[int64]time.Time) error {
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
