//go:build unit

package gateway

import (
	"context"
	"fmt"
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

// Measure the selector separately from repository fixture construction. All
// slots report available in the load snapshot and may be busy at acquisition.
func BenchmarkGatewayGroupLoad(b *testing.B) {
	for _, n := range []int{64, 512} {
		for _, tc := range []struct {
			name      string
			acquireID int64
			tie       bool
		}{
			{"first", 1, false},
			{"second", 2, false},
			{"busy", 0, false},
			{"tied", 0, true},
			{"mixed", 0, false},
		} {
			b.Run(fmt.Sprintf("%d/%s", n, tc.name), func(b *testing.B) {
				slots := &selectionSlotRecorder{}
				slots.acquireResults = map[int64]bool{tc.acquireID: true}
				svc := gatewayLoadFixture(n, slots)
				repo, ok := svc.accountRepo.(*testutil.MockAccountRepoForPlatform)
				require.True(b, ok)
				accounts := repo.Accounts
				slots.loadMap = make(map[int64]*domain.AccountLoadInfo, n)
				for i := range accounts {
					if tc.tie {
						accounts[i].Priority = 1
					}
					if tc.name == "mixed" {
						accounts[i].ID = int64((i*53)%n + 1)
						accounts[i].Priority = i % 5
					}
					id := accounts[i].ID
					load := &domain.AccountLoadInfo{AccountID: id}
					if tc.name == "mixed" {
						load.LoadRate = int((id * 37) % 99)
					}
					slots.loadMap[id] = load
				}
				cfg := svc.schedulingConfig()
				sel := groupLoadSelection{platform: domain.PlatformAnthropic, cfg: &cfg}
				ctx := b.Context()
				b.ReportAllocs()
				for b.Loop() {
					slots.attempts = slots.attempts[:0]
					slots.released = slots.released[:0]
					got, err := svc.selectByGroupLoad(ctx, &sel, accounts)
					if err != nil || got == nil {
						b.Fatalf("selection failed: %v", err)
					}
					if tc.acquireID != 0 {
						if !got.Acquired || got.Account.ID != tc.acquireID {
							b.Fatalf("wanted account %d", tc.acquireID)
						}
						got.ReleaseFunc()
					} else if got.WaitPlan == nil || len(slots.attempts) != n {
						b.Fatalf("expected a wait plan after %d attempts", n)
					}
				}
			})
		}
	}
}
