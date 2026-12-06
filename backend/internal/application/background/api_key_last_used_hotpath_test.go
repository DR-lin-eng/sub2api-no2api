//go:build unit

package background

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type deferredBatchAPIKeyRepo struct {
	*testutil.ApiKeyRepoStub
	mu      sync.Mutex
	batches []map[int64]time.Time
	err     error
}

func (r *deferredBatchAPIKeyRepo) BatchUpdateLastUsed(_ context.Context, updates map[int64]time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copyOfUpdates := make(map[int64]time.Time, len(updates))
	for id, ts := range updates {
		copyOfUpdates[id] = ts
	}
	r.batches = append(r.batches, copyOfUpdates)
	return r.err
}

func TestDeferredServiceFlushesCoalescedAPIKeyLastUsedBatch(t *testing.T) {
	repo := &deferredBatchAPIKeyRepo{ApiKeyRepoStub: &testutil.ApiKeyRepoStub{}}
	svc := &DeferredService{apiKeyRepo: repo}
	first := time.Now().Add(-time.Second)
	latest := time.Now()

	require.True(t, svc.ScheduleAPIKeyLastUsedUpdate(1, first))
	require.True(t, svc.ScheduleAPIKeyLastUsedUpdate(1, latest))
	require.True(t, svc.ScheduleAPIKeyLastUsedUpdate(2, latest))
	svc.flushAPIKeyLastUsed()

	repo.mu.Lock()
	defer repo.mu.Unlock()
	require.Len(t, repo.batches, 1)
	require.Len(t, repo.batches[0], 2)
	require.Equal(t, latest, repo.batches[0][1])
	require.Zero(t, svc.apiKeyLastUsedPending.Load())
}

func TestDeferredServiceRequeuesFailedAPIKeyLastUsedBatch(t *testing.T) {
	repo := &deferredBatchAPIKeyRepo{
		ApiKeyRepoStub: &testutil.ApiKeyRepoStub{},
		err:            errors.New("db unavailable"),
	}
	svc := &DeferredService{apiKeyRepo: repo}
	require.True(t, svc.ScheduleAPIKeyLastUsedUpdate(1, time.Now()))

	svc.flushAPIKeyLastUsed()

	require.Equal(t, int64(1), svc.apiKeyLastUsedPending.Load())
	_, exists := svc.apiKeyLastUsedUpdates.Load(int64(1))
	require.True(t, exists)
}
