package gateway

import (
	"context"
	"sort"
	"testing"
	"time"

	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestSchedulerV2_PaginatesPastModelIncompatibleWindow(t *testing.T) {
	cache := NewSchedulerV2CacheStub()
	cache.state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusActive}
	bucket := domain.SchedulerBucket{Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}
	accounts := make([]domain.Account, 0, appsettings.DefaultSchedulerCandidateFetchLimit+1)
	for i := 1; i <= appsettings.DefaultSchedulerCandidateFetchLimit; i++ {
		account := testutil.SchedulerScenarioAccount(int64(i), domain.PlatformOpenAI, domain.AccountTypeAPIKey, 1, nil)
		account.Credentials = map[string]any{"model_mapping": map[string]any{"other-model": "other-model"}}
		accounts = append(accounts, account)
	}
	compatible := testutil.SchedulerScenarioAccount(1000, domain.PlatformOpenAI, domain.AccountTypeAPIKey, 2, nil)
	compatible.Credentials = map[string]any{"model_mapping": map[string]any{"gpt-target": "gpt-target"}}
	accounts = append(accounts, compatible)
	SetSchedulerV2StubIndex(t, cache, bucket, accounts)
	snapshot := appscheduler.NewSchedulerSnapshotService(cache, nil, nil, nil, nil)
	gateway := &OpenAIGatewayService{schedulerSnapshot: nilcontract.Normalize[GatewaySchedulerSnapshotReader](snapshot)}

	selected, err := gateway.InternalSelectAccountForModelWithExclusions(
		context.Background(), nil, domain.PlatformOpenAI, "", "gpt-target", nil, false, 0, "", false,
	)
	require.NoError(t, err)
	require.NotNil(t, selected)
	require.Equal(t, int64(1000), selected.ID)
	require.GreaterOrEqual(t, cache.candidateReads, 2)
	require.Zero(t, cache.legacyReads)
}

func TestSchedulerV2_OldAndNewActuallySelectWeightCompliantAccounts(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	older := now.Add(-time.Hour)
	cases := []struct {
		platform    string
		accountType string
	}{
		{domain.PlatformAnthropic, domain.AccountTypeAPIKey},
		{domain.PlatformAnthropic, domain.AccountTypeOAuth},
		{domain.PlatformAnthropic, domain.AccountTypeSetupToken},
		{domain.PlatformAnthropic, domain.AccountTypeBedrock},
		{domain.PlatformAnthropic, domain.AccountTypeServiceAccount},
		{domain.PlatformGemini, domain.AccountTypeAPIKey},
		{domain.PlatformGemini, domain.AccountTypeOAuth},
		{domain.PlatformGemini, domain.AccountTypeServiceAccount},
		{domain.PlatformAntigravity, domain.AccountTypeAPIKey},
		{domain.PlatformAntigravity, domain.AccountTypeOAuth},
		{domain.PlatformAntigravity, domain.AccountTypeUpstream},
	}
	for _, tc := range cases {
		t.Run(tc.platform+"/"+tc.accountType, func(t *testing.T) {
			accounts := []domain.Account{
				testutil.SchedulerScenarioAccount(1, tc.platform, tc.accountType, 2, nil),
				testutil.SchedulerScenarioAccount(2, tc.platform, tc.accountType, 1, &now),
				testutil.SchedulerScenarioAccount(3, tc.platform, tc.accountType, 1, &older),
			}
			cache := NewSchedulerV2CacheStub()
			cache.legacySnapshot = testutil.AccountPointers(accounts)
			for i := range accounts {
				copyAccount := accounts[i]
				cache.accounts[copyAccount.ID] = &copyAccount
			}
			bucket := domain.SchedulerBucket{Platform: tc.platform, Mode: appsettings.SchedulerModeForced}
			SetSchedulerV2StubIndex(t, cache, bucket, accounts)
			snapshot := appscheduler.NewSchedulerSnapshotService(cache, nil, nil, nil, nil)
			gateway := &GatewayService{schedulerSnapshot: nilcontract.Normalize[GatewaySchedulerSnapshotReader](snapshot), cfg: &config.Config{}}
			ctx := context.WithValue(context.Background(), ctxkey.ForcePlatform, tc.platform)

			cache.state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineLegacy, Status: appsettings.SchedulerEngineStatusDisabled}
			legacy, err := gateway.SelectAccountForModelWithExclusions(ctx, nil, "", "", nil)
			require.NoError(t, err)
			cache.state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusActive}
			v2, err := gateway.SelectAccountForModelWithExclusions(ctx, nil, "", "", nil)
			require.NoError(t, err)

			assertWeightCompliantSelection(t, legacy, 1, older)
			assertWeightCompliantSelection(t, v2, 1, older)
		})
	}
}

func TestSchedulerV2_OldAndNewOpenAICompatibleSelectionAcrossTypes(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	older := now.Add(-time.Hour)
	cases := []struct {
		platform    string
		accountType string
	}{
		{domain.PlatformOpenAI, domain.AccountTypeAPIKey},
		{domain.PlatformOpenAI, domain.AccountTypeOAuth},
		{domain.PlatformGrok, domain.AccountTypeAPIKey},
		{domain.PlatformGrok, domain.AccountTypeOAuth},
	}
	for _, tc := range cases {
		t.Run(tc.platform+"/"+tc.accountType, func(t *testing.T) {
			accounts := []domain.Account{
				testutil.SchedulerScenarioAccount(1, tc.platform, tc.accountType, 2, nil),
				testutil.SchedulerScenarioAccount(2, tc.platform, tc.accountType, 1, &now),
				testutil.SchedulerScenarioAccount(3, tc.platform, tc.accountType, 1, &older),
			}
			cache := NewSchedulerV2CacheStub()
			cache.legacySnapshot = testutil.AccountPointers(accounts)
			for i := range accounts {
				copyAccount := accounts[i]
				cache.accounts[copyAccount.ID] = &copyAccount
			}
			bucket := domain.SchedulerBucket{Platform: tc.platform, Mode: appsettings.SchedulerModeSingle}
			SetSchedulerV2StubIndex(t, cache, bucket, accounts)
			snapshot := appscheduler.NewSchedulerSnapshotService(cache, nil, nil, nil, nil)
			gateway := &OpenAIGatewayService{schedulerSnapshot: nilcontract.Normalize[GatewaySchedulerSnapshotReader](snapshot)}

			cache.state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineLegacy, Status: appsettings.SchedulerEngineStatusDisabled}
			legacy, err := gateway.InternalSelectAccountForModelWithExclusions(context.Background(), nil, tc.platform, "", "", nil, false, 0, "", false)
			require.NoError(t, err)
			cache.state = appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineV2, Status: appsettings.SchedulerEngineStatusActive}
			v2, err := gateway.InternalSelectAccountForModelWithExclusions(context.Background(), nil, tc.platform, "", "", nil, false, 0, "", false)
			require.NoError(t, err)

			assertWeightCompliantSelection(t, legacy, 1, older)
			assertWeightCompliantSelection(t, v2, 1, older)
		})
	}
}

func assertWeightCompliantSelection(t *testing.T, account *domain.Account, priority int, lastUsedAt time.Time) {
	t.Helper()
	require.NotNil(t, account)
	require.True(t, account.IsSchedulable())
	require.Equal(t, priority, account.Priority)
	require.NotNil(t, account.LastUsedAt)
	require.True(t, account.LastUsedAt.Equal(lastUsedAt))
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

func (c *schedulerV2CacheStub) UpdateLastUsed(context.Context, map[int64]time.Time) error {
	return nil
}

func (c *schedulerV2CacheStub) UpdateCandidateLastUsed(context.Context, map[int64]time.Time) error {
	return nil
}

func (c *schedulerV2CacheStub) UnlockBucket(context.Context, domain.SchedulerBucket) error {
	return nil
}

func (c *schedulerV2CacheStub) TryLockBucket(context.Context, domain.SchedulerBucket, time.Duration) (bool, error) {
	return true, nil
}

func (c *schedulerV2CacheStub) TryAcquireGroupLifecycleLease(_ context.Context, groupID int64, _ time.Duration) (domain.SchedulerGroupLifecycleLease, bool, error) {
	return domain.SchedulerGroupLifecycleLease{GroupID: groupID, OwnerToken: "test"}, true, nil
}

func (c *schedulerV2CacheStub) SetSnapshot(_ context.Context, bucket domain.SchedulerBucket, _ domain.SchedulerBucketWriteToken, accounts []domain.Account) error {
	c.legacySnapshot = testutil.AccountPointers(accounts)
	return nil
}

func (c *schedulerV2CacheStub) SetSchedulerV2Limits(_ context.Context, candidateLimit, scanLimit int) error {
	c.state.CandidateLimit = candidateLimit
	c.state.ScanLimit = scanLimit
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

func (c *schedulerV2CacheStub) SetOutboxWatermark(context.Context, int64) error {
	return nil
}

func (c *schedulerV2CacheStub) SetCandidateIndex(_ context.Context, bucket domain.SchedulerBucket, token domain.SchedulerBucketWriteToken, accounts []domain.Account) error {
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

func (c *schedulerV2CacheStub) SetAccount(_ context.Context, account *domain.Account) error {
	if account != nil {
		copyAccount := *account
		c.accounts[account.ID] = &copyAccount
	}
	return nil
}

func (c *schedulerV2CacheStub) RetireBucket(_ context.Context, bucket domain.SchedulerBucket) error {
	delete(c.candidates, bucket.String())
	delete(c.ready, bucket.String())
	return nil
}

func (c *schedulerV2CacheStub) ReplaceAccountCandidates(_ context.Context, account *domain.Account, buckets []domain.SchedulerBucket) error {
	c.replacedAccountID = account.ID
	c.replacedAccountIDs = append(c.replacedAccountIDs, account.ID)
	c.replacedBuckets = append([]domain.SchedulerBucket(nil), buckets...)
	return c.SetAccount(context.Background(), account)
}

func (c *schedulerV2CacheStub) ReopenBucket(_ context.Context, bucket domain.SchedulerBucket) (domain.SchedulerBucketWriteToken, error) {
	return domain.SchedulerBucketWriteToken{Bucket: bucket, Epoch: 1}, nil
}

func (c *schedulerV2CacheStub) ReleaseGroupLifecycleLease(context.Context, domain.SchedulerGroupLifecycleLease) error {
	return nil
}

func (c *schedulerV2CacheStub) ListBuckets(context.Context) ([]domain.SchedulerBucket, error) {
	buckets := make([]domain.SchedulerBucket, 0, len(c.candidates))
	for raw := range c.candidates {
		if bucket, ok := appscheduler.ParseSchedulerBucket(raw); ok {
			buckets = append(buckets, bucket)
		}
	}
	return buckets, nil
}

func (c *schedulerV2CacheStub) InvalidateLegacySnapshots(context.Context) error {
	c.invalidateCalls++
	c.operations = append(c.operations, "invalidate")
	c.legacySnapshot = nil
	return nil
}

func (c *schedulerV2CacheStub) GetSnapshot(context.Context, domain.SchedulerBucket) ([]*domain.Account, bool, error) {
	c.legacyReads++
	return c.legacySnapshot, true, nil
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

func (c *schedulerV2CacheStub) GetOutboxWatermark(context.Context) (int64, error) {
	return 0, nil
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

func (c *schedulerV2CacheStub) GetAccount(_ context.Context, accountID int64) (*domain.Account, error) {
	return c.accounts[accountID], nil
}

func (c *schedulerV2CacheStub) DeleteCandidateAccount(_ context.Context, accountID int64) error {
	c.deletedAccountIDs = append(c.deletedAccountIDs, accountID)
	delete(c.accounts, accountID)
	return nil
}

func (c *schedulerV2CacheStub) DeleteAccount(_ context.Context, accountID int64) error {
	delete(c.accounts, accountID)
	return nil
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

func (c *schedulerV2CacheStub) CaptureBucketWriteToken(_ context.Context, bucket domain.SchedulerBucket) (domain.SchedulerBucketWriteToken, error) {
	return domain.SchedulerBucketWriteToken{Bucket: bucket, Epoch: 1}, nil
}

func SetSchedulerV2StubIndex(t *testing.T, cache *schedulerV2CacheStub, bucket domain.SchedulerBucket, accounts []domain.Account) {
	t.Helper()
	token, err := cache.CaptureBucketWriteToken(context.Background(), bucket)
	require.NoError(t, err)
	require.NoError(t, cache.SetCandidateIndex(context.Background(), bucket, token, accounts))
}

func NewSchedulerV2CacheStub() *schedulerV2CacheStub {
	return &schedulerV2CacheStub{
		state:      appsettings.SchedulerEngineState{Engine: appsettings.SchedulerEngineLegacy, Status: appsettings.SchedulerEngineStatusDisabled},
		accounts:   map[int64]*domain.Account{},
		candidates: map[string][]*domain.Account{},
		ready:      map[string]bool{},
	}
}
