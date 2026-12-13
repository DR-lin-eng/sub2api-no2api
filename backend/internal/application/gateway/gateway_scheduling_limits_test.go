//go:build unit

package gateway

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type groupRPMCache struct {
	ports.RPMCache
	counts map[int64]int
	ids    []int64
}

func (c *groupRPMCache) GetRPMBatch(_ context.Context, ids []int64) (map[int64]int, error) {
	c.ids = ids
	return c.counts, nil
}

func newGatewayLimitFixture(tb testing.TB, accounts []domain.Account) (*GatewayService, *groupRPMCache) {
	tb.Helper()
	cache := NewSchedulerV2CacheStub()
	cache.state = settings.SchedulerEngineState{
		Engine: settings.SchedulerEngineV2, Status: settings.SchedulerEngineStatusActive,
		CandidateLimit: len(accounts), ScanLimit: len(accounts),
	}
	bucket := domain.SchedulerBucket{Platform: domain.PlatformAnthropic, Mode: settings.SchedulerModeMixed}
	token, err := cache.CaptureBucketWriteToken(tb.Context(), bucket)
	require.NoError(tb, err)
	require.NoError(tb, cache.SetCandidateIndex(tb.Context(), bucket, token, accounts))
	rpm := &groupRPMCache{counts: map[int64]int{1: 50, 2: 0, 3: 0}}
	return &GatewayService{
		cfg:               testConfig(),
		schedulerSnapshot: scheduler.NewSchedulerSnapshotService(cache, nil, nil, nil, nil),
		sessionLimitCache: &sessionLimitCacheHotpathStub{batchData: map[int64]float64{1: 0, 2: 200, 3: 0}},
		usageLogRepo:      &usageLogWindowBatchRepoStub{},
		rpmCache:          rpm,
	}, rpm
}

func TestGatewayCandidatePageChecksBothLimits(t *testing.T) {
	var accounts []domain.Account
	for _, id := range []int64{1, 2, 3, 4} {
		account := testutil.SchedulerScenarioAccount(id, domain.PlatformAnthropic, domain.AccountTypeOAuth, int(id), nil)
		account.Extra = map[string]any{"window_cost_limit": 100.0, "base_rpm": 10}
		accounts = append(accounts, account)
	}
	accounts[2].Type = domain.AccountTypeSetupToken
	accounts[3].Type = domain.AccountTypeAPIKey
	svc, rpm := newGatewayLimitFixture(t, accounts)
	ctx := svc.withGatewaySchedulerCandidateFilter(t.Context(), domain.PlatformAnthropic, true, "")
	got, _, err := svc.listSchedulableAccounts(ctx, nil, domain.PlatformAnthropic, false)
	require.NoError(t, err)
	require.Equal(t, []int64{1, 2, 3}, rpm.ids)
	require.Len(t, got, 2)
	require.Equal(t, int64(3), got[0].ID)
	require.Equal(t, int64(4), got[1].ID)
}

func BenchmarkGatewayCandidatePage(b *testing.B) {
	accounts := make([]domain.Account, domain.DefaultSchedulerCandidateFetchLimit)
	for i := range accounts {
		accounts[i] = testutil.SchedulerScenarioAccount(int64(i+1), domain.PlatformAnthropic, domain.AccountTypeAPIKey, i, nil)
	}
	svc, _ := newGatewayLimitFixture(b, accounts)
	ctx := svc.withGatewaySchedulerCandidateFilter(b.Context(), domain.PlatformAnthropic, true, "")
	b.ReportAllocs()
	for b.Loop() {
		got, _, err := svc.listSchedulableAccounts(ctx, nil, domain.PlatformAnthropic, false)
		if err != nil || len(got) != len(accounts) {
			b.Fatalf("got %d accounts, err=%v", len(got), err)
		}
	}
}

func TestFilterSchedulingAccountsKeepsOriginalOrderAndSource(t *testing.T) {
	accounts := []domain.Account{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}}
	kept := filterSchedulingAccounts(accounts, func(a *domain.Account) bool { return a.ID%2 == 1 })
	require.Equal(t, []domain.Account{{ID: 1}, {ID: 3}}, kept)
	require.Equal(t, []domain.Account{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}}, accounts)
	require.Empty(t, filterSchedulingAccounts(accounts[:1], func(*domain.Account) bool { return false }))
	require.Empty(t, filterSchedulingAccounts(nil, func(*domain.Account) bool { return true }))
}
