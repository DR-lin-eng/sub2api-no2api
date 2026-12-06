package scheduler

import (
	"context"
	"errors"
	"sync"
	"testing"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type liveConcurrencyRecordingCache struct {
	testutil.StubConcurrencyCacheForTest

	mu            sync.Mutex
	acquireResult bool
	acquireErr    error
	acquireCalls  int
	releaseCalls  int
}

func (c *liveConcurrencyRecordingCache) GetUsersLoadBatch(
	context.Context,
	[]domain.UserWithConcurrency,
) (map[int64]*domain.UserLoadInfo, error) {
	return map[int64]*domain.UserLoadInfo{}, nil
}

func (c *liveConcurrencyRecordingCache) AcquireLiveLease(
	context.Context,
	int64,
	int,
	int64,
	int,
	int64,
	int,
	string,
	LiveConcurrencyReplacements,
) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.acquireCalls++
	return c.acquireResult, c.acquireErr
}

func (c *liveConcurrencyRecordingCache) RefreshLiveLease(
	context.Context,
	int64,
	int64,
	int64,
	string,
) (bool, error) {
	return true, nil
}

func (c *liveConcurrencyRecordingCache) ReleaseLiveLease(
	context.Context,
	int64,
	int64,
	int64,
	string,
) error {
	c.mu.Lock()
	c.releaseCalls++
	c.mu.Unlock()
	return nil
}

func requireStandaloneLiveCounts(
	t *testing.T,
	svc *ConcurrencyService,
	userID, apiKeyID int64,
	want int,
) {
	t.Helper()
	users, err := svc.GetUsersLoadBatch(context.Background(), []domain.UserWithConcurrency{{
		ID:             userID,
		MaxConcurrency: 1,
	}})
	require.NoError(t, err)
	require.Equal(t, want, users[userID].CurrentConcurrency)
	apiKeys, err := svc.GetAPIKeyConcurrencyBatch(context.Background(), []int64{apiKeyID})
	require.NoError(t, err)
	require.Equal(t, want, apiKeys[apiKeyID])
}

func TestStandaloneLiveAcquireFailureRollsBackLocalReservation(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		result bool
		err    error
	}{
		{name: "redis rejection"},
		{name: "redis error", err: errors.New("redis unavailable")},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			cache := &liveConcurrencyRecordingCache{
				acquireResult: testCase.result,
				acquireErr:    testCase.err,
			}
			svc := NewConcurrencyService(cache)
			svc.SetStandaloneRequestSlots(true)

			acquired, err := svc.AcquireLiveLease(
				context.Background(), 10, 1, 20, 1, 30, 1, "failed-live", LiveConcurrencyReplacements{},
			)
			if testCase.err != nil {
				require.ErrorIs(t, err, testCase.err)
			} else {
				require.NoError(t, err)
			}
			require.False(t, acquired)
			requireStandaloneLiveCounts(t, svc, 20, 30, 0)
			_, found := svc.localLiveLeases.Load("failed-live")
			require.False(t, found)
		})
	}
}
