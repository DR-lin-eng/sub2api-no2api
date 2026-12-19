package repository

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func taskRedisClients(t *testing.T) (*redis.Client, *redis.Client) {
	t.Helper()
	addr := os.Getenv("SUB2API_TASK_TEST_REDIS")
	if addr == "" {
		addr = miniredis.RunT(t).Addr()
	}
	client := func() *redis.Client {
		c := redis.NewClient(&redis.Options{Addr: addr})
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
	a, b := client(), client()
	require.Eventually(t, func() bool { return a.Ping(t.Context()).Err() == nil }, 5*time.Second, 20*time.Millisecond)
	return a, b
}

// Only the object-storage boundary is isolated. The task, uploader and both
// Redis clients are real. A second upload would overwrite the same public key.
type taskUploadBarrier struct {
	writes  atomic.Int64
	entered chan struct{}
	resume  chan struct{}
}

func (b *taskUploadBarrier) Save(ctx context.Context, key, contentType string, data []byte) (string, error) {
	if b.writes.Add(1) == 1 {
		close(b.entered)
		select {
		case <-b.resume:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return "https://storage.test/" + key, nil
}

func TestImageTerminalIsolation(t *testing.T) {
	a, b := taskRedisClients(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	owner := service.ImageTaskOwner{UserID: 9007199254740993, APIKeyID: 9007199254740995}
	result := json.RawMessage(`{"data":[{"b64_json":"c3ludGhldGlj"}]}`)
	failure := json.RawMessage(`{"type":"api_error","message":"synthetic"}`)
	create := func(t *testing.T, svc *service.ImageTaskService) string {
		task, err := svc.Create(ctx, owner)
		require.NoError(t, err)
		return task.ID
	}
	t.Run("late failure cannot overwrite completion or extend retention", func(t *testing.T) {
		first := service.NewImageTaskServiceWithOptions(NewImageTaskStore(a), time.Minute, time.Second)
		second := service.NewImageTaskServiceWithOptions(NewImageTaskStore(b), time.Hour, time.Second)
		id := create(t, first)
		require.NoError(t, first.Complete(ctx, id, 200, []byte(`{"data":[{"url":"https://storage.test/saved"}]}`)))
		before, err := a.Get(ctx, imageTaskKey(id)).Result()
		require.NoError(t, err)
		require.NoError(t, second.Fail(ctx, id, 504, failure))
		after, err := b.Get(ctx, imageTaskKey(id)).Result()
		require.NoError(t, err)
		require.Equal(t, before, after)
		require.LessOrEqual(t, b.PTTL(ctx, imageTaskKey(id)).Val(), time.Minute)
		for _, other := range []service.ImageTaskOwner{{UserID: owner.UserID, APIKeyID: owner.APIKeyID - 1}, {UserID: owner.UserID - 1, APIKeyID: owner.APIKeyID}} {
			_, err := second.Get(ctx, other, id)
			require.ErrorIs(t, err, service.ErrImageTaskNotFound)
		}
	})
	t.Run("two workers one upload", func(t *testing.T) {
		gate := &taskUploadBarrier{entered: make(chan struct{}), resume: make(chan struct{})}
		up := service.NewImageResultUploader(gate, "images/", 0, nil)
		first := service.NewImageTaskServiceWithUploader(NewImageTaskStore(a), up, time.Minute, time.Second)
		second := service.NewImageTaskServiceWithUploader(NewImageTaskStore(b), up, time.Minute, time.Second)
		id := create(t, first)
		done := make(chan error, 1)
		go func() { done <- first.Complete(ctx, id, 200, result) }()
		select {
		case <-gate.entered:
		case <-ctx.Done():
			t.Fatal("upload did not start")
		}
		var wg sync.WaitGroup
		for range 12 {
			wg.Go(func() {
				if err := second.Complete(ctx, id, 200, result); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		pending, err := second.Get(ctx, owner, id)
		close(gate.resume)
		require.NoError(t, <-done)
		require.NoError(t, err)
		require.EqualValues(t, 1, gate.writes.Load())
		require.Equal(t, service.ImageTaskStatusProcessing, pending.Status)
		got, err := second.Get(ctx, owner, id)
		require.NoError(t, err)
		require.Equal(t, service.ImageTaskStatusCompleted, got.Status)
		require.NotContains(t, string(got.Result), "b64_json")
		require.NotEmpty(t, got.ImageURL)
	})
	t.Run("expired record cannot be recreated by a late upload", func(t *testing.T) {
		gate := &taskUploadBarrier{entered: make(chan struct{}), resume: make(chan struct{})}
		svc := service.NewImageTaskServiceWithUploader(NewImageTaskStore(a), service.NewImageResultUploader(gate, "", 0, nil), time.Minute, time.Second)
		id := create(t, svc)
		done := make(chan error, 1)
		go func() { done <- svc.Complete(ctx, id, 200, result) }()
		select {
		case <-gate.entered:
		case <-ctx.Done():
			t.Fatal("upload did not start")
		}
		require.True(t, b.PExpire(ctx, imageTaskKey(id), 0).Val())
		close(gate.resume)
		require.ErrorIs(t, <-done, service.ErrImageTaskNotFound)
		require.Zero(t, a.Exists(ctx, imageTaskKey(id)).Val())
	})
	t.Run("owner poll resolves expired claim without publishing stale bytes", func(t *testing.T) {
		store := NewImageTaskStore(a)
		svc := service.NewImageTaskService(store)
		id := create(t, svc)
		pending, err := store.Get(ctx, id)
		require.NoError(t, err)
		claim := *pending
		claim.UploadClaim = "interrupted"
		claim.UploadUntil = time.Now().Add(-time.Second).UnixMilli()
		won, err := store.CompareAndSwap(ctx, pending, &claim, 0)
		require.NoError(t, err)
		require.True(t, won)
		restarted := service.NewImageTaskService(NewImageTaskStore(b))
		_, err = restarted.Get(ctx, service.ImageTaskOwner{UserID: owner.UserID, APIKeyID: 9}, id)
		require.ErrorIs(t, err, service.ErrImageTaskNotFound)
		untouched, err := store.Get(ctx, id)
		require.NoError(t, err)
		require.Equal(t, claim, *untouched)
		got, err := restarted.Get(ctx, owner, id)
		require.NoError(t, err)
		require.Equal(t, service.ImageTaskStatusFailed, got.Status)
		require.Equal(t, 504, got.HTTPStatus)
		late := claim
		late.Status = service.ImageTaskStatusCompleted
		late.Result = result
		won, err = store.CompareAndSwap(ctx, &claim, &late, time.Hour)
		require.NoError(t, err)
		require.False(t, won)
		final, err := svc.Get(ctx, owner, id)
		require.NoError(t, err)
		require.Equal(t, got, final)
	})
	t.Run("abandoned before upload becomes a terminal timeout", func(t *testing.T) {
		first := service.NewImageTaskServiceWithOptions(NewImageTaskStore(a), time.Hour, 100*time.Millisecond)
		id := create(t, first)
		restarted := service.NewImageTaskService(NewImageTaskStore(b))
		require.Eventually(t, func() bool {
			got, err := restarted.Get(ctx, owner, id)
			return err == nil && got.Status == service.ImageTaskStatusFailed && got.HTTPStatus == 504 && len(got.Result) == 0
		}, 2*time.Second, 20*time.Millisecond)
		require.NoError(t, first.Complete(ctx, id, 200, result))
		got, err := restarted.Get(ctx, owner, id)
		require.NoError(t, err)
		require.Equal(t, 504, got.HTTPStatus)
	})
	t.Run("missing image envelope cannot persist raw data", func(t *testing.T) {
		gate := &taskUploadBarrier{entered: make(chan struct{}), resume: make(chan struct{})}
		close(gate.resume)
		svc := service.NewImageTaskServiceWithUploader(NewImageTaskStore(a), service.NewImageResultUploader(gate, "", 0, nil), time.Minute, time.Second)
		for _, raw := range []string{`{"b64_json":"c3ludGhldGlj"}`, `{"data":[],"url":"https://provider.test/raw"}`} {
			id := create(t, svc)
			require.NoError(t, svc.Complete(ctx, id, 200, []byte(raw)))
			got, err := svc.Get(ctx, owner, id)
			require.NoError(t, err)
			require.Equal(t, service.ImageTaskStatusFailed, got.Status)
			require.Equal(t, 502, got.HTTPStatus)
			stored, err := b.Get(ctx, imageTaskKey(id)).Result()
			require.NoError(t, err)
			require.NotContains(t, stored, "c3ludGhldGlj")
			require.NotContains(t, stored, "provider.test")
		}
	})
	t.Run("failed task never uploads", func(t *testing.T) {
		gate := &taskUploadBarrier{entered: make(chan struct{}), resume: make(chan struct{})}
		close(gate.resume)
		svc := service.NewImageTaskServiceWithUploader(NewImageTaskStore(a), service.NewImageResultUploader(gate, "", 0, nil), time.Minute, time.Second)
		id := create(t, svc)
		require.NoError(t, svc.Fail(ctx, id, 504, failure))
		require.NoError(t, svc.Complete(ctx, id, 200, result))
		got, err := svc.Get(ctx, owner, id)
		require.NoError(t, err)
		require.Equal(t, service.ImageTaskStatusFailed, got.Status)
		require.Zero(t, gate.writes.Load())
	})
}

func TestImageTaskShortTTLAndLegacyRecords(t *testing.T) {
	a, b := taskRedisClients(t)
	ctx := context.Background()
	owner := service.ImageTaskOwner{UserID: 1, APIKeyID: 3}
	first := NewImageTaskStore(a)
	peer := NewImageTaskStore(b)
	svc := service.NewImageTaskServiceWithOptions(first, time.Hour, time.Minute)
	task, err := svc.Create(ctx, owner)
	require.NoError(t, err)
	legacy := &service.ImageTaskRecord{ID: task.ID, UserID: owner.UserID, APIKeyID: owner.APIKeyID, Status: service.ImageTaskStatusProcessing, ExpiresAt: task.ExpiresAt}
	require.NoError(t, first.Save(ctx, legacy, time.Hour))
	old, err := peer.Get(ctx, task.ID)
	require.NoError(t, err)
	require.Zero(t, old.ExecutionUntil)
	done := *old
	done.Status = service.ImageTaskStatusFailed
	done.ExpiresAt = time.Now().Add(time.Second).Unix()
	ok, err := peer.CompareAndSwap(ctx, old, &done, time.Second)
	require.NoError(t, err)
	require.True(t, ok)
	require.Positive(t, b.PTTL(ctx, imageTaskKey(task.ID)).Val())
	require.LessOrEqual(t, b.PTTL(ctx, imageTaskKey(task.ID)).Val(), time.Second)
	got, err := peer.Get(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, service.ImageTaskStatusFailed, got.Status)
	require.NoError(t, a.Del(ctx, imageTaskKey(task.ID)).Err())
	require.Eventually(t, func() bool { _, err := peer.Get(ctx, task.ID); return err != nil }, 2*time.Second, 20*time.Millisecond)
}
