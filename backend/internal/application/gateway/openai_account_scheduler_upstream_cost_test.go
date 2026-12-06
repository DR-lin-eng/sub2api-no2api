package gateway

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type upstreamCostTrackingConcurrencyCache struct {
	ports.ConcurrencyCache
	loadMap       map[int64]*domain.AccountLoadInfo
	acquireLimits map[int64][]int
	releases      map[int64]int
	rejectAcquire bool
}

func (c *upstreamCostTrackingConcurrencyCache) AcquireAccountSlot(_ context.Context, accountID int64, maxConcurrency int, _ string) (bool, error) {
	if c.acquireLimits == nil {
		c.acquireLimits = make(map[int64][]int)
	}
	c.acquireLimits[accountID] = append(c.acquireLimits[accountID], maxConcurrency)
	return !c.rejectAcquire, nil
}

func (c *upstreamCostTrackingConcurrencyCache) ReleaseAccountSlot(_ context.Context, accountID int64, _ string) error {
	if c.releases == nil {
		c.releases = make(map[int64]int)
	}
	c.releases[accountID]++
	return nil
}

func (c *upstreamCostTrackingConcurrencyCache) GetAccountsLoadBatch(_ context.Context, accounts []domain.AccountWithConcurrency) (map[int64]*domain.AccountLoadInfo, error) {
	out := make(map[int64]*domain.AccountLoadInfo, len(accounts))
	for _, account := range accounts {
		if load := c.loadMap[account.ID]; load != nil {
			copied := *load
			out[account.ID] = &copied
		}
	}
	return out, nil
}

func (c *upstreamCostTrackingConcurrencyCache) limits(accountID int64) []int {
	return append([]int(nil), c.acquireLimits[accountID]...)
}

func (c *upstreamCostTrackingConcurrencyCache) releaseCount(accountID int64) int {
	return c.releases[accountID]
}

func (c *upstreamCostTrackingConcurrencyCache) totalAcquires() int {
	total := 0
	for _, limits := range c.acquireLimits {
		total += len(limits)
	}
	return total
}

type upstreamCostCountingAccountRepo struct {
	ports.AccountRepository
	accounts map[int64]*domain.Account
	getCalls int
}

func (r *upstreamCostCountingAccountRepo) GetByID(_ context.Context, accountID int64) (*domain.Account, error) {
	r.getCalls++
	account := r.accounts[accountID]
	if account == nil {
		return nil, errors.New("account not found")
	}
	cloned := *account
	return &cloned, nil
}

func (r *upstreamCostCountingAccountRepo) calls() int {
	return r.getCalls
}

func TestAdvancedCostSchedulerUsesTopKOverflowWhenPreferredAccountIsKnownFull(t *testing.T) {
	appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
	defer appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()

	now := time.Now()
	cheap := testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.03, now.Add(-time.Minute), 30*time.Minute)
	expensive := testutil.UpstreamCostTestAccount(2, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.8, now.Add(-time.Minute), 30*time.Minute)
	for _, account := range []*domain.Account{cheap, expensive} {
		account.Status = domain.StatusActive
		account.Schedulable = true
		account.Concurrency = 1
	}
	cache := &upstreamCostTrackingConcurrencyCache{loadMap: map[int64]*domain.AccountLoadInfo{
		cheap.ID:     {AccountID: cheap.ID, CurrentConcurrency: 1, LoadRate: 100},
		expensive.ID: {AccountID: expensive.ID},
	}}
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.LBTopK = 1
	cfg.Gateway.OpenAIWS.SchedulerScoreWeights.UpstreamCost = 1
	svc := &OpenAIGatewayService{
		accountRepo:        schedulerTestOpenAIAccountRepo{accounts: []domain.Account{*cheap, *expensive}},
		cfg:                cfg,
		rateLimitService:   nilcontract.Normalize[GatewayRateLimitPolicy](newOpenAIAdvancedSchedulerRateLimitService("true")),
		concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(cache)),
	}
	groupID := int64(1)

	selection, _, err := svc.SelectAccountWithScheduler(context.Background(), &groupID, "", "", "gpt-5.4", nil, domain.OpenAIUpstreamTransportAny, false)
	require.NoError(t, err)
	require.Equal(t, expensive.ID, selection.Account.ID)
	require.Empty(t, cache.limits(cheap.ID))
	require.Equal(t, []int{1}, cache.limits(expensive.ID))
	selection.ReleaseFunc()
}

func TestAdvancedSchedulerCapsRejectedCostOverflowAcquires(t *testing.T) {
	selectionOrder := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, 15_000)
	for id := int64(1); id <= 15_000; id++ {
		account := &domain.Account{ID: id, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, Concurrency: 1}
		selectionOrder = append(selectionOrder, gatewayprotocol.OpenAIAccountCandidateScore{
			Account: account, LoadInfo: &domain.AccountLoadInfo{AccountID: id}, LoadKnown: false,
		})
	}
	cache := &upstreamCostTrackingConcurrencyCache{rejectAcquire: true}
	scheduler := NewDefaultOpenAIAccountSchedulerState(&OpenAIGatewayService{
		concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(cache)),
	}, nil)

	selection, _, err := scheduler.TryAcquireOpenAISelectionOrder(
		context.Background(), domain.OpenAIAccountScheduleRequest{Platform: domain.PlatformOpenAI}, selectionOrder,
	)

	require.NoError(t, err)
	require.Nil(t, selection)
	require.Equal(t, appsettings.OpenAIAccountSelectionProbeLimit, cache.totalAcquires())
}

func TestAdvancedSchedulerKnownFullOverflowStillFindsAvailableAccount(t *testing.T) {
	selectionOrder := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, appsettings.OpenAIAccountSelectionProbeLimit+2)
	for id := int64(1); id <= appsettings.OpenAIAccountSelectionProbeLimit+1; id++ {
		account := &domain.Account{ID: id, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, Concurrency: 1}
		selectionOrder = append(selectionOrder, gatewayprotocol.OpenAIAccountCandidateScore{
			Account:   account,
			LoadInfo:  &domain.AccountLoadInfo{AccountID: id, CurrentConcurrency: 1, LoadRate: 100},
			LoadKnown: true,
		})
	}
	availableID := int64(appsettings.OpenAIAccountSelectionProbeLimit + 2)
	available := &domain.Account{ID: availableID, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, Concurrency: 1}
	selectionOrder = append(selectionOrder, gatewayprotocol.OpenAIAccountCandidateScore{
		Account: available, LoadInfo: &domain.AccountLoadInfo{AccountID: availableID}, LoadKnown: true,
	})
	cache := &upstreamCostTrackingConcurrencyCache{}
	scheduler := NewDefaultOpenAIAccountSchedulerState(&OpenAIGatewayService{
		concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(cache)),
	}, nil)

	selection, _, err := scheduler.TryAcquireOpenAISelectionOrder(
		context.Background(), domain.OpenAIAccountScheduleRequest{Platform: domain.PlatformOpenAI}, selectionOrder,
	)

	require.NoError(t, err)
	require.NotNil(t, selection)
	require.Equal(t, availableID, selection.Account.ID)
	require.Equal(t, 1, cache.totalAcquires())
	selection.ReleaseFunc()
}

func TestAdvancedSchedulerSharesProbeBudgetWithFallbackDBRechecks(t *testing.T) {
	const size = 15_000
	latestAccounts := make(map[int64]*domain.Account, size)
	snapshotAccounts := make(map[int64]*domain.Account, size)
	selectionOrder := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, size)
	for id := int64(1); id <= size; id++ {
		stale := &domain.Account{ID: id, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, Concurrency: 1}
		latest := *stale
		latest.Status = domain.StatusDisabled
		snapshotAccounts[id] = stale
		latestAccounts[id] = &latest
		selectionOrder = append(selectionOrder, gatewayprotocol.OpenAIAccountCandidateScore{
			Account: stale, LoadInfo: &domain.AccountLoadInfo{AccountID: id}, LoadKnown: false,
		})
	}
	repo := &upstreamCostCountingAccountRepo{accounts: latestAccounts}
	cache := &upstreamCostTrackingConcurrencyCache{}
	scheduler := NewDefaultOpenAIAccountSchedulerState(&OpenAIGatewayService{
		accountRepo:        repo,
		schedulerSnapshot:  nilcontract.Normalize[GatewaySchedulerSnapshotReader](appscheduler.NewSchedulerSnapshotService(&openAISnapshotCacheStub{accountsByID: snapshotAccounts}, nil, nil, nil, nil)),
		concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(cache)),
	}, nil)
	budget := appscheduler.NewOpenAISelectionProbeBudget()
	budget.EnableLimit()
	req := domain.OpenAIAccountScheduleRequest{Platform: domain.PlatformOpenAI}

	selection, _, err := scheduler.TryAcquireOpenAISelectionOrderWithBudget(context.Background(), req, selectionOrder, budget)
	require.NoError(t, err)
	require.Nil(t, selection)
	selection, _, _, _, err = scheduler.FinishLoadBalanceSelectionFallback(
		context.Background(), nil, req, appscheduler.OpenAIAccountLoadSelectionAttempt{SelectionOrder: selectionOrder}, budget,
	)

	require.Error(t, err)
	require.Nil(t, selection)
	require.Equal(t, appsettings.OpenAIAccountSelectionProbeLimit, cache.totalAcquires())
	require.Equal(t, appsettings.OpenAIAccountSelectionProbeLimit, repo.calls())
}

func TestAdvancedCostSchedulerKeepsCompactSupportedOverflowAheadOfUnknown(t *testing.T) {
	appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
	defer appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()

	now := time.Now()
	preferred := testutil.UpstreamCostTestAccount(11, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.01, now.Add(-time.Minute), 30*time.Minute)
	overflow := testutil.UpstreamCostTestAccount(12, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.1, now.Add(-time.Minute), 30*time.Minute)
	unknown := testutil.UpstreamCostTestAccount(13, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.001, now.Add(-time.Minute), 30*time.Minute)
	preferred.Extra["openai_compact_supported"] = true
	overflow.Extra["openai_compact_supported"] = true
	for _, account := range []*domain.Account{preferred, overflow, unknown} {
		account.Status = domain.StatusActive
		account.Schedulable = true
		account.Concurrency = 1
	}
	cache := &upstreamCostTrackingConcurrencyCache{loadMap: map[int64]*domain.AccountLoadInfo{
		preferred.ID: {AccountID: preferred.ID, CurrentConcurrency: 1, LoadRate: 100},
		overflow.ID:  {AccountID: overflow.ID},
		unknown.ID:   {AccountID: unknown.ID},
	}}
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.LBTopK = 1
	cfg.Gateway.OpenAIWS.SchedulerScoreWeights.UpstreamCost = 1
	svc := &OpenAIGatewayService{
		accountRepo:        schedulerTestOpenAIAccountRepo{accounts: []domain.Account{*preferred, *overflow, *unknown}},
		cfg:                cfg,
		rateLimitService:   nilcontract.Normalize[GatewayRateLimitPolicy](newOpenAIAdvancedSchedulerRateLimitService("true")),
		concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(cache)),
	}
	groupID := int64(1)

	selection, _, err := svc.SelectAccountWithScheduler(context.Background(), &groupID, "", "", "gpt-5.4", nil, domain.OpenAIUpstreamTransportAny, true)
	require.NoError(t, err)
	require.Equal(t, overflow.ID, selection.Account.ID)
	require.Empty(t, cache.limits(preferred.ID))
	require.Equal(t, []int{1}, cache.limits(overflow.ID))
	require.Empty(t, cache.limits(unknown.ID))
	selection.ReleaseFunc()
}

func TestAdvancedSchedulerUnknownLoadFailsOpen(t *testing.T) {
	account := &domain.Account{ID: 21, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, Concurrency: 1}
	cache := &upstreamCostTrackingConcurrencyCache{}
	scheduler := NewDefaultOpenAIAccountSchedulerState(&OpenAIGatewayService{concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(cache))}, nil)

	selection, _, err := scheduler.TryAcquireOpenAISelectionOrder(context.Background(), domain.OpenAIAccountScheduleRequest{Platform: domain.PlatformOpenAI}, []gatewayprotocol.OpenAIAccountCandidateScore{{
		Account: account, LoadInfo: &domain.AccountLoadInfo{AccountID: account.ID, CurrentConcurrency: 99}, LoadKnown: false,
	}})
	require.NoError(t, err)
	require.NotNil(t, selection)
	require.Equal(t, []int{1}, cache.limits(account.ID))
	selection.ReleaseFunc()
}

func TestAdvancedSchedulerReleasesSlotWhenDBDisablesCandidate(t *testing.T) {
	stale := &domain.Account{ID: 31, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, Concurrency: 1}
	backup := &domain.Account{ID: 32, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, Concurrency: 1}
	disabled := *stale
	disabled.Status = domain.StatusDisabled
	repo := &upstreamCostCountingAccountRepo{accounts: map[int64]*domain.Account{stale.ID: &disabled, backup.ID: backup}}
	snapshot := &openAISnapshotCacheStub{accountsByID: map[int64]*domain.Account{stale.ID: stale, backup.ID: backup}}
	cache := &upstreamCostTrackingConcurrencyCache{}
	scheduler := NewDefaultOpenAIAccountSchedulerState(&OpenAIGatewayService{
		accountRepo:        repo,
		schedulerSnapshot:  nilcontract.Normalize[GatewaySchedulerSnapshotReader](appscheduler.NewSchedulerSnapshotService(snapshot, nil, nil, nil, nil)),
		concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(cache)),
	}, nil)

	selection, _, err := scheduler.TryAcquireOpenAISelectionOrder(context.Background(), domain.OpenAIAccountScheduleRequest{Platform: domain.PlatformOpenAI}, []gatewayprotocol.OpenAIAccountCandidateScore{
		{Account: stale, LoadInfo: &domain.AccountLoadInfo{AccountID: stale.ID}, LoadKnown: true},
		{Account: backup, LoadInfo: &domain.AccountLoadInfo{AccountID: backup.ID}, LoadKnown: true},
	})
	require.NoError(t, err)
	require.Equal(t, backup.ID, selection.Account.ID)
	require.Equal(t, 1, cache.releaseCount(stale.ID))
	selection.ReleaseFunc()
}

func TestAdvancedSchedulerReacquiresOnceWhenDBConcurrencyChanges(t *testing.T) {
	stale := &domain.Account{ID: 41, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, Concurrency: 10}
	latest := *stale
	latest.Concurrency = 1
	repo := &upstreamCostCountingAccountRepo{accounts: map[int64]*domain.Account{stale.ID: &latest}}
	snapshot := &openAISnapshotCacheStub{accountsByID: map[int64]*domain.Account{stale.ID: stale}}
	cache := &upstreamCostTrackingConcurrencyCache{}
	scheduler := NewDefaultOpenAIAccountSchedulerState(&OpenAIGatewayService{
		accountRepo:        repo,
		schedulerSnapshot:  nilcontract.Normalize[GatewaySchedulerSnapshotReader](appscheduler.NewSchedulerSnapshotService(snapshot, nil, nil, nil, nil)),
		concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(cache)),
	}, nil)

	selection, _, err := scheduler.TryAcquireOpenAISelectionOrder(context.Background(), domain.OpenAIAccountScheduleRequest{Platform: domain.PlatformOpenAI}, []gatewayprotocol.OpenAIAccountCandidateScore{{
		Account: stale, LoadInfo: &domain.AccountLoadInfo{AccountID: stale.ID}, LoadKnown: true,
	}})
	require.NoError(t, err)
	require.Equal(t, 1, selection.Account.Concurrency)
	require.Equal(t, []int{10, 1}, cache.limits(stale.ID))
	require.Equal(t, 1, cache.releaseCount(stale.ID))
	selection.ReleaseFunc()
}

func TestAdvancedSchedulerKnownFullPoolsDoNotRecheckDB(t *testing.T) {
	for _, size := range []int{100, 15_000} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			accounts := make(map[int64]*domain.Account, size)
			selectionOrder := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, size)
			for i := 1; i <= size; i++ {
				account := &domain.Account{ID: int64(i), Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, Concurrency: 1}
				accounts[account.ID] = account
				selectionOrder = append(selectionOrder, gatewayprotocol.OpenAIAccountCandidateScore{
					Account:   account,
					LoadInfo:  &domain.AccountLoadInfo{AccountID: account.ID, CurrentConcurrency: 1, LoadRate: 100},
					LoadKnown: true,
				})
			}
			repo := &upstreamCostCountingAccountRepo{accounts: accounts}
			cache := &upstreamCostTrackingConcurrencyCache{}
			scheduler := NewDefaultOpenAIAccountSchedulerState(&OpenAIGatewayService{
				accountRepo:        repo,
				schedulerSnapshot:  nilcontract.Normalize[GatewaySchedulerSnapshotReader](appscheduler.NewSchedulerSnapshotService(&openAISnapshotCacheStub{accountsByID: accounts}, nil, nil, nil, nil)),
				concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(cache)),
			}, nil)

			selection, _, err := scheduler.TryAcquireOpenAISelectionOrder(context.Background(), domain.OpenAIAccountScheduleRequest{Platform: domain.PlatformOpenAI}, selectionOrder)
			require.NoError(t, err)
			require.Nil(t, selection)
			require.Zero(t, repo.calls())
			require.Zero(t, cache.totalAcquires())
		})
	}
}

func TestOpenAIGatewayServiceLegacyLowRatePriorityUsesConfiguredOAuthReference(t *testing.T) {
	appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
	defer appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()

	now := time.Now()
	cheap := testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.02, now.Add(-time.Minute), 30*time.Minute)
	oauth := testutil.UpstreamCostTestOAuthAccount(2)
	expensive := testutil.UpstreamCostTestAccount(3, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.12, now.Add(-time.Minute), 30*time.Minute)
	for _, account := range []*domain.Account{cheap, oauth, expensive} {
		account.Status = domain.StatusActive
		account.Schedulable = true
		account.Concurrency = 1
	}
	cheap.Priority, oauth.Priority, expensive.Priority = 20, 10, 0

	settings := &openAIAdvancedSchedulerSettingRepoStub{values: map[string]string{
		appsettings.OpenAIAdvancedSchedulerSettingKey:         "false",
		domain.SettingKeyOpenAILowUpstreamRatePriorityEnabled: "true",
		domain.SettingKeyOpenAIOAuthSchedulingRateMultiplier:  "0.05",
	}}
	cfg := &config.Config{}
	svc := &OpenAIGatewayService{
		accountRepo: schedulerTestOpenAIAccountRepo{accounts: []domain.Account{*cheap, *oauth, *expensive}},
		cache:       &schedulerTestGatewayCache{},
		cfg:         cfg,
		rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](func() *appscheduler.RateLimitService {
			fixture :=
				appscheduler.NewRateLimitService(nil, nil,
					nil, nil,
					nil)
			fixture.
				SetSettingService(appsettings.NewSettingService(settings, cfg))
			return fixture
		}()),
	}
	groupID := int64(1)

	first, _, err := svc.SelectAccountWithScheduler(context.Background(), &groupID, "", "", "gpt-5.4", nil, domain.OpenAIUpstreamTransportAny, false)
	require.NoError(t, err)
	require.Equal(t, cheap.ID, first.Account.ID)

	second, _, err := svc.SelectAccountWithScheduler(context.Background(), &groupID, "", "", "gpt-5.4", map[int64]struct{}{cheap.ID: {}}, domain.OpenAIUpstreamTransportAny, false)
	require.NoError(t, err)
	require.Equal(t, oauth.ID, second.Account.ID)
}

func TestOpenAIModelsSelectionIgnoresTokenCostSignal(t *testing.T) {
	appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
	defer appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()

	now := time.Now()
	cheap := testutil.UpstreamCostTestAccount(51, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.02, now.Add(-time.Minute), 30*time.Minute)
	expensive := testutil.UpstreamCostTestAccount(52, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.8, now.Add(-time.Minute), 30*time.Minute)
	for _, account := range []*domain.Account{cheap, expensive} {
		account.Status = domain.StatusActive
		account.Schedulable = true
		account.Concurrency = 1
	}
	cheap.Priority = 10
	expensive.Priority = 0
	settings := &openAIAdvancedSchedulerSettingRepoStub{values: map[string]string{
		domain.SettingKeyOpenAILowUpstreamRatePriorityEnabled: "true",
	}}
	cfg := &config.Config{}
	svc := &OpenAIGatewayService{
		accountRepo: schedulerTestOpenAIAccountRepo{accounts: []domain.Account{*cheap, *expensive}},
		cfg:         cfg,
		rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](func() *appscheduler.RateLimitService {
			fixture :=
				appscheduler.NewRateLimitService(nil, nil,
					nil, nil,
					nil)
			fixture.
				SetSettingService(appsettings.NewSettingService(settings, cfg))
			return fixture
		}()),
	}

	account, err := svc.SelectAccountForModelWithExclusions(context.Background(), nil, "", "", nil)
	require.NoError(t, err)
	require.Equal(t, expensive.ID, account.ID)
}

func TestOpenAIGatewayServiceLegacyLowRatePriorityIsIndependentFromAdvancedScheduler(t *testing.T) {
	now := time.Now()
	cheap := testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.03, now.Add(-time.Minute), 30*time.Minute)
	cheap.Status, cheap.Schedulable, cheap.Concurrency, cheap.Priority = domain.StatusActive, true, 1, 10
	expensive := testutil.UpstreamCostTestAccount(2, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.8, now.Add(-time.Minute), 30*time.Minute)
	expensive.Status, expensive.Schedulable, expensive.Concurrency, expensive.Priority = domain.StatusActive, true, 1, 0
	accounts := []domain.Account{*cheap, *expensive}
	groupID := int64(1)

	tests := []struct {
		name      string
		enabled   bool
		loadBatch bool
		loadErr   error
		wantID    int64
	}{
		{name: "switch off keeps priority first", loadBatch: true, wantID: 2},
		{name: "load batch", enabled: true, loadBatch: true, wantID: 1},
		{name: "load batch disabled", enabled: true, wantID: 1},
		{name: "load lookup failure", enabled: true, loadBatch: true, loadErr: errors.New("load unavailable"), wantID: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
			settings := &openAIAdvancedSchedulerSettingRepoStub{values: map[string]string{
				appsettings.OpenAIAdvancedSchedulerSettingKey:         "false",
				domain.SettingKeyOpenAILowUpstreamRatePriorityEnabled: strconv.FormatBool(tt.enabled),
			}}
			cfg := &config.Config{}
			cfg.Gateway.Scheduling.LoadBatchEnabled = tt.loadBatch
			svc := &OpenAIGatewayService{
				accountRepo: schedulerTestOpenAIAccountRepo{accounts: accounts},
				cache:       &schedulerTestGatewayCache{},
				cfg:         cfg,
				rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](func() *appscheduler.RateLimitService {
					fixture :=
						appscheduler.NewRateLimitService(nil, nil,
							nil, nil,
							nil)
					fixture.
						SetSettingService(appsettings.NewSettingService(settings, cfg))
					return fixture
				}()),

				concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(schedulerTestConcurrencyCache{
					loadBatchErr: tt.loadErr,
					loadMap: map[int64]*domain.AccountLoadInfo{
						1: {AccountID: 1, LoadRate: 90},
						2: {AccountID: 2, LoadRate: 10},
					},
				})),
			}

			selection, _, err := svc.SelectAccountWithScheduler(context.Background(), &groupID, "", "", "gpt-5.4", nil, domain.OpenAIUpstreamTransportAny, false)
			require.NoError(t, err)
			require.Equal(t, tt.wantID, selection.Account.ID)
			if selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
		})
	}
}

func TestOpenAIGatewayServiceAdvancedSchedulerIgnoresLegacyLowRateSwitch(t *testing.T) {
	appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
	defer appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
	now := time.Now()
	cheap := testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.03, now.Add(-time.Minute), 30*time.Minute)
	cheap.Status, cheap.Schedulable, cheap.Concurrency, cheap.Priority = domain.StatusActive, true, 1, 10
	expensive := testutil.UpstreamCostTestAccount(2, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.8, now.Add(-time.Minute), 30*time.Minute)
	expensive.Status, expensive.Schedulable, expensive.Concurrency, expensive.Priority = domain.StatusActive, true, 1, 0
	settings := &openAIAdvancedSchedulerSettingRepoStub{values: map[string]string{
		appsettings.OpenAIAdvancedSchedulerSettingKey:         "true",
		domain.SettingKeyOpenAILowUpstreamRatePriorityEnabled: "true",
	}}
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.LBTopK = 1
	cfg.Gateway.OpenAIWS.SchedulerScoreWeights.Priority = 1
	svc := &OpenAIGatewayService{
		accountRepo: schedulerTestOpenAIAccountRepo{accounts: []domain.Account{*cheap, *expensive}},
		cache:       &schedulerTestGatewayCache{},
		cfg:         cfg,
		rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](func() *appscheduler.RateLimitService {
			fixture :=
				appscheduler.NewRateLimitService(nil, nil,
					nil, nil,
					nil)
			fixture.
				SetSettingService(appsettings.NewSettingService(settings, cfg))
			return fixture
		}()),

		concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(schedulerTestConcurrencyCache{})),
	}
	groupID := int64(1)

	selection, _, err := svc.SelectAccountWithScheduler(context.Background(), &groupID, "", "", "gpt-5.4", nil, domain.OpenAIUpstreamTransportAny, false)
	require.NoError(t, err)
	require.Equal(t, int64(2), selection.Account.ID)
	if selection.ReleaseFunc != nil {
		selection.ReleaseFunc()
	}
}

func TestOpenAIGatewayServiceLegacyLowRatePrioritySkipsCooledDownAccount(t *testing.T) {
	appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
	defer appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()

	now := time.Now()
	cheap := testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.03, now.Add(-time.Minute), 30*time.Minute)
	cheap.Status, cheap.Schedulable, cheap.Concurrency, cheap.Priority = domain.StatusActive, true, 1, 10
	cooldownUntil := now.Add(time.Minute)
	cheap.TempUnschedulableUntil = &cooldownUntil
	expensive := testutil.UpstreamCostTestAccount(2, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.8, now.Add(-time.Minute), 30*time.Minute)
	expensive.Status, expensive.Schedulable, expensive.Concurrency, expensive.Priority = domain.StatusActive, true, 1, 0
	settings := &openAIAdvancedSchedulerSettingRepoStub{values: map[string]string{
		appsettings.OpenAIAdvancedSchedulerSettingKey:         "false",
		domain.SettingKeyOpenAILowUpstreamRatePriorityEnabled: "true",
	}}
	cfg := &config.Config{}
	cfg.Gateway.Scheduling.LoadBatchEnabled = true
	svc := &OpenAIGatewayService{
		accountRepo: schedulerTestOpenAIAccountRepo{accounts: []domain.Account{*cheap, *expensive}},
		cache:       &schedulerTestGatewayCache{},
		cfg:         cfg,
		rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](func() *appscheduler.RateLimitService {
			fixture :=
				appscheduler.NewRateLimitService(nil, nil,
					nil, nil,
					nil)
			fixture.
				SetSettingService(appsettings.NewSettingService(settings, cfg))
			return fixture
		}()),

		concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(schedulerTestConcurrencyCache{loadMap: map[int64]*domain.AccountLoadInfo{
			1: {AccountID: 1},
			2: {AccountID: 2},
		}})),
	}
	groupID := int64(1)

	selection, _, err := svc.SelectAccountWithScheduler(context.Background(), &groupID, "", "", "gpt-5.4", nil, domain.OpenAIUpstreamTransportAny, false)
	require.NoError(t, err)
	require.Equal(t, int64(2), selection.Account.ID)
	if selection.ReleaseFunc != nil {
		selection.ReleaseFunc()
	}
}

func TestBuildOpenAIAccountLoadPlanUsesCostOnlyForTokenScope(t *testing.T) {
	appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
	defer appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()

	now := time.Now()
	accounts := []*domain.Account{
		testutil.UpstreamCostTestAccount(1, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.03, now.Add(-time.Minute), 30*time.Minute),
		testutil.UpstreamCostTestOAuthAccount(2),
		testutil.UpstreamCostTestAccount(3, gatewayprotocol.UpstreamBillingProbeStatusOK, 0.8, now.Add(-time.Minute), 30*time.Minute),
	}
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.LBTopK = 1
	cfg.Gateway.OpenAIWS.SchedulerScoreWeights.UpstreamCost = 1.5
	settings := &openAIAdvancedSchedulerSettingRepoStub{values: map[string]string{
		domain.SettingKeyOpenAIOAuthSchedulingRateMultiplier: "0.05",
	}}
	scheduler := NewDefaultOpenAIAccountSchedulerState(&OpenAIGatewayService{
		cfg: cfg,
		rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](func() *appscheduler.RateLimitService {
			fixture :=
				appscheduler.NewRateLimitService(nil, nil,
					nil, nil,
					nil)
			fixture.
				SetSettingService(appsettings.NewSettingService(settings, cfg))
			return fixture
		}()),
	}, nil)
	loadMap := map[int64]*domain.AccountLoadInfo{
		1: {AccountID: 1},
		2: {AccountID: 2},
		3: {AccountID: 3},
	}

	tokenPlan := scheduler.BuildOpenAIAccountLoadPlan(context.Background(), domain.OpenAIAccountScheduleRequest{UseUpstreamTokenCost: true}, accounts, loadMap)
	require.Greater(t, tokenPlan.Candidates[0].Score, tokenPlan.Candidates[1].Score)
	require.Greater(t, tokenPlan.Candidates[1].Score, tokenPlan.Candidates[2].Score)
	require.True(t, tokenPlan.IncludeOverflowFallback)

	otherPlan := scheduler.BuildOpenAIAccountLoadPlan(context.Background(), domain.OpenAIAccountScheduleRequest{}, accounts, loadMap)
	require.Equal(t, otherPlan.Candidates[0].Score, otherPlan.Candidates[1].Score)
	require.Equal(t, otherPlan.Candidates[1].Score, otherPlan.Candidates[2].Score)
	require.False(t, otherPlan.IncludeOverflowFallback)
}
