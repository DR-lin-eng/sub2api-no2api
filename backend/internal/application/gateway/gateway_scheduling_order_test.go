//go:build unit

package gateway

import (
	"context"
	"math/rand/v2"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestLoadAttemptsPreserveLayeredOrder(t *testing.T) {
	now := time.Unix(100, 1)
	later := now.Add(time.Nanosecond)
	for _, duplicate := range []bool{false, true} {
		items := []AccountWithLoad{
			makeAccWithLoad(7, 5, 0, nil, domain.AccountTypeOAuth),
			makeAccWithLoad(6, 4, 15, nil, domain.AccountTypeOAuth),
			makeAccWithLoad(3, 4, 12, nil, domain.AccountTypeAPIKey),
			makeAccWithLoad(1, 1, 95, nil, domain.AccountTypeAPIKey),
			makeAccWithLoad(5, 4, 12, &later, domain.AccountTypeOAuth),
			makeAccWithLoad(2, 2, 54, nil, domain.AccountTypeAPIKey),
			makeAccWithLoad(4, 4, 12, &now, domain.AccountTypeAPIKey),
			makeAccWithLoad(8, 4, 12, &now, domain.AccountTypeOAuth),
		}
		if duplicate {
			items = append(items,
				makeAccWithLoad(1, 3, 0, nil, domain.AccountTypeAPIKey),
				makeAccWithLoad(4, 9, 0, nil, domain.AccountTypeAPIKey))
		}
		var got []int64
		for account := range loadAttempts(items, true, false) {
			got = append(got, account.ID)
		}
		require.Equal(t, []int64{1, 2, 3, 8, 4, 5, 6, 7}, got)
	}
}

func TestLoadAttemptsRecheckExpiredResetWindows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		items := make([]AccountWithLoad, 5)
		for i := range items {
			end := time.Now().Add(time.Duration(i+1) * time.Second)
			items[i] = accWithWindowEnd(int64(i+1), &end)
			items[i].loadInfo.LoadRate = 20 - i
		}
		var got []int64
		for account := range loadAttempts(items, false, true) {
			got = append(got, account.ID)
			if len(got) == 2 {
				// Third and fourth windows expire during the simulated slot wait.
				time.Sleep(4 * time.Second)
			}
		}
		require.Equal(t, []int64{1, 2, 5, 4, 3}, got)
	})
}

func TestGatewayLoadSelectionWaitKeepsSaturatedCandidates(t *testing.T) {
	slots := &selectionSlotRecorder{}
	slots.loadMap = map[int64]*domain.AccountLoadInfo{1: {AccountID: 1, LoadRate: 100}}
	slots.skipDefaultLoad = true
	svc := gatewayLoadFixture(6, slots)
	got, err := svc.SelectAccountWithLoadAwareness(t.Context(), nil, "", "", nil, "", 0)
	require.NoError(t, err)
	require.False(t, got.Acquired)
	require.Equal(t, []int64{2, 3, 4, 5, 6}, slots.attempts)
	require.NotNil(t, got.WaitPlan)
	require.Equal(t, int64(1), got.WaitPlan.AccountID)
	require.Empty(t, slots.released)
}

type rejectThirdSession struct{ ports.SessionLimitCache }

func (rejectThirdSession) RegisterSession(_ context.Context, id int64, _ string, _ int, _ time.Duration) (bool, error) {
	return id != 3, nil
}

func TestGatewayLoadSelectionReleasesRejectedRetryBeforeBinding(t *testing.T) {
	slots := &selectionSlotRecorder{}
	slots.acquireResults = map[int64]bool{3: true, 4: true, 5: true}
	svc := gatewayLoadFixture(5, slots)
	svc.sessionLimitCache = rejectThirdSession{}
	repo, ok := svc.accountRepo.(*testutil.MockAccountRepoForPlatform)
	require.True(t, ok)
	accounts := repo.Accounts
	for i := range accounts {
		accounts[i].Type = domain.AccountTypeOAuth
		accounts[i].Extra = map[string]any{"max_sessions": 2}
	}
	got, err := svc.SelectAccountWithLoadAwareness(t.Context(), nil, "fresh", "", nil, "", 0)
	require.NoError(t, err)
	require.True(t, got.Acquired)
	require.Equal(t, []int64{1, 2, 3, 4}, slots.attempts)
	require.Equal(t, []int64{3}, slots.released)
	bound, err := svc.cache.GetSessionAccountID(t.Context(), 0, "fresh")
	require.NoError(t, err)
	require.Equal(t, int64(4), bound)
	got.ReleaseFunc()
	require.Equal(t, []int64{3, 4}, slots.released)
}

// Replaying the same account snapshot in different orders must never skip a
// candidate or move a higher load ahead of a lower one at the same priority.
func TestLoadAttemptsShuffledSnapshots(t *testing.T) {
	random := rand.New(rand.NewPCG(43, 17))
	for trial := range 100 {
		items := make([]AccountWithLoad, 1+random.IntN(96))
		for i := range items {
			items[i] = makeAccWithLoad(int64(i+1), random.IntN(4), random.IntN(8), nil, domain.AccountTypeAPIKey)
		}
		random.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
		left := slices.Clone(items)
		for account := range loadAttempts(items, false, trial%2 == 0) {
			i := slices.IndexFunc(left, func(item AccountWithLoad) bool { return item.account == account })
			require.NotEqual(t, -1, i)
			for _, item := range left {
				if item.account.Priority < account.Priority ||
					(item.account.Priority == account.Priority && item.loadInfo.LoadRate < left[i].loadInfo.LoadRate) {
					t.Fatalf("trial %d: account %d should precede %d", trial, item.account.ID, account.ID)
				}
			}
			left = slices.Delete(left, i, i+1)
		}
		require.Empty(t, left)
	}
}
