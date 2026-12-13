//go:build unit

package gateway

import (
	"context"
	"log/slog"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type selectionSlotRecorder struct {
	mockConcurrencyCache
	attempts []int64
	released []int64
}

func (r *selectionSlotRecorder) AcquireAccountSlot(_ context.Context, id int64, _ int, _ string) (bool, error) {
	r.attempts = append(r.attempts, id)
	return r.acquireResults[id], nil
}

func (r *selectionSlotRecorder) ReleaseAccountSlot(_ context.Context, id int64, _ string) error {
	r.released = append(r.released, id)
	return nil
}

func gatewayLoadFixture(count int, slots *selectionSlotRecorder) *GatewayService {
	repo := &testutil.MockAccountRepoForPlatform{Accounts: make([]domain.Account, count)}
	for i := range repo.Accounts {
		repo.Accounts[i] = domain.Account{
			ID: int64(i + 1), Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey,
			Priority: i + 1, Concurrency: 1, Status: domain.StatusActive, Schedulable: true,
		}
	}
	cfg := testConfig()
	cfg.Gateway.Scheduling.LoadBatchEnabled = true
	return &GatewayService{
		cfg:                cfg,
		accountRepo:        repo,
		cache:              &mockGatewayCacheForPlatform{sessionBindings: map[string]int64{"held": 1}},
		concurrencyService: scheduler.NewConcurrencyService(slots),
	}
}

func TestGatewayLoadSelectionRetriesWithoutReusingExcludedStickyOrBusySlots(t *testing.T) {
	slots := &selectionSlotRecorder{}
	slots.acquireResults = map[int64]bool{5: true}
	svc := gatewayLoadFixture(8, slots)
	excluded := map[int64]struct{}{1: {}, 3: {}}
	got, err := svc.SelectAccountWithLoadAwareness(t.Context(), nil, "held", "", excluded, "", 0)
	require.NoError(t, err)
	require.True(t, got.Acquired)
	require.Equal(t, int64(5), got.Account.ID)
	require.Equal(t, []int64{2, 4, 5}, slots.attempts)
	require.Equal(t, map[int64]struct{}{1: {}, 3: {}}, excluded)
	require.Empty(t, slots.released)
	got.ReleaseFunc()
	require.Equal(t, []int64{5}, slots.released)
}

func BenchmarkGatewayLoadSelectionBusySlots(b *testing.B) {
	original := slog.Default()
	slog.SetDefault(slog.New(slog.DiscardHandler))
	b.Cleanup(func() { slog.SetDefault(original) })
	slots := &selectionSlotRecorder{}
	svc := gatewayLoadFixture(64, slots)
	ctx := b.Context()
	b.ReportAllocs()
	for b.Loop() {
		slots.attempts = slots.attempts[:0]
		got, err := svc.SelectAccountWithLoadAwareness(ctx, nil, "", "", nil, "", 0)
		if err != nil || got == nil || got.WaitPlan == nil || len(slots.attempts) != 64 {
			b.Fatalf("unexpected selection: err=%v attempts=%d", err, len(slots.attempts))
		}
	}
}
