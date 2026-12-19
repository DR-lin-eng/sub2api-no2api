package media

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

type imageTaskMemoryStore struct {
	task    *domain.ImageTaskRecord
	ttl     time.Duration
	saveErr error
	getErr  error
}

func (s *imageTaskMemoryStore) Save(_ context.Context, task *domain.ImageTaskRecord, ttl time.Duration) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	copy := *task
	s.task = &copy
	s.ttl = ttl
	return nil
}

func (s *imageTaskMemoryStore) Get(_ context.Context, _ string) (*domain.ImageTaskRecord, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	if s.task == nil {
		return nil, ErrImageTaskNotFound
	}
	copy := *s.task
	return &copy, nil
}

func TestImageTaskServiceLifecycleAndOwnership(t *testing.T) {
	store := &imageTaskMemoryStore{}
	svc := NewImageTaskServiceWithOptions(store, time.Hour, 10*time.Minute)
	owner := domain.ImageTaskOwner{UserID: 7, APIKeyID: 9}

	created, err := svc.Create(context.Background(), owner)
	require.NoError(t, err)
	require.Equal(t, ImageTaskStatusProcessing, created.Status)
	require.Equal(t, created.ID, created.TaskID)
	require.Equal(t, "image.generation.task", created.Object)
	require.Equal(t, time.Hour, store.ttl)
	require.Equal(t, owner.UserID, store.task.UserID)
	require.Equal(t, owner.APIKeyID, store.task.APIKeyID)

	_, err = svc.Get(context.Background(), domain.ImageTaskOwner{UserID: 7, APIKeyID: 10}, created.ID)
	require.ErrorIs(t, err, ErrImageTaskNotFound)

	result := json.RawMessage(`{"created":123,"data":[{"url":"https://example.test/image.png"}]}`)
	require.NoError(t, svc.Complete(context.Background(), created.ID, http.StatusOK, result))

	completed, err := svc.Get(context.Background(), owner, created.ID)
	require.NoError(t, err)
	require.Equal(t, ImageTaskStatusCompleted, completed.Status)
	require.Equal(t, http.StatusOK, completed.HTTPStatus)
	require.Equal(t, "https://example.test/image.png", completed.ImageURL)
	require.JSONEq(t, string(result), string(completed.Result))
	require.NotNil(t, completed.CompletedAt)
}

func TestImageTaskServiceInvalidResultBecomesFailed(t *testing.T) {
	store := &imageTaskMemoryStore{}
	svc := NewImageTaskServiceWithOptions(store, time.Hour, time.Minute)
	created, err := svc.Create(context.Background(), domain.ImageTaskOwner{UserID: 1, APIKeyID: 2})
	require.NoError(t, err)

	require.NoError(t, svc.Complete(context.Background(), created.ID, http.StatusOK, json.RawMessage(`not-json`)))
	got, err := svc.Get(context.Background(), domain.ImageTaskOwner{UserID: 1, APIKeyID: 2}, created.ID)
	require.NoError(t, err)
	require.Equal(t, ImageTaskStatusFailed, got.Status)
	require.Equal(t, http.StatusBadGateway, got.HTTPStatus)
	require.Contains(t, string(got.Error), "non-JSON")
}

func TestImageTaskServiceNeverPersistsOversizedResultOrError(t *testing.T) {
	owner := domain.ImageTaskOwner{UserID: 1, APIKeyID: 2}

	t.Run("result", func(t *testing.T) {
		store := &imageTaskMemoryStore{}
		svc := NewImageTaskServiceWithOptions(store, time.Hour, time.Minute)
		created, err := svc.Create(context.Background(), owner)
		require.NoError(t, err)

		oversized := json.RawMessage(`"` + strings.Repeat("x", MaxImageTaskResultBytes) + `"`)
		require.NoError(t, svc.Complete(context.Background(), created.ID, http.StatusOK, oversized))
		require.Equal(t, ImageTaskStatusFailed, store.task.Status)
		require.Empty(t, store.task.Result)
		require.LessOrEqual(t, len(store.task.Error), MaxImageTaskErrorBytes)
	})

	t.Run("error", func(t *testing.T) {
		store := &imageTaskMemoryStore{}
		svc := NewImageTaskServiceWithOptions(store, time.Hour, time.Minute)
		created, err := svc.Create(context.Background(), owner)
		require.NoError(t, err)

		oversized := json.RawMessage(`"` + strings.Repeat("x", MaxImageTaskErrorBytes) + `"`)
		require.NoError(t, svc.Fail(context.Background(), created.ID, http.StatusBadGateway, oversized))
		require.Equal(t, ImageTaskStatusFailed, store.task.Status)
		require.LessOrEqual(t, len(store.task.Error), MaxImageTaskErrorBytes)
		require.NotContains(t, string(store.task.Error), strings.Repeat("x", 100))
	})
}

func TestImageTaskServiceMapsStoreFailures(t *testing.T) {
	store := &imageTaskMemoryStore{saveErr: errors.New("redis down")}
	svc := NewImageTaskService(store)

	_, err := svc.Create(context.Background(), domain.ImageTaskOwner{UserID: 1, APIKeyID: 2})
	require.ErrorIs(t, err, ErrImageTaskUnavailable)
}

func (s *imageTaskMemoryStore) CompareAndSwap(ctx context.Context, before, after *domain.ImageTaskRecord, ttl time.Duration) (bool, error) {
	if !reflect.DeepEqual(s.task, before) {
		return false, nil
	}
	if ttl == 0 {
		ttl = s.ttl
	}
	err := s.Save(ctx, after, ttl)
	return err == nil, err
}

func TestImageTaskServiceConfiguredResultTTLIsUsedForTerminalRetention(t *testing.T) {
	store := &imageTaskMemoryStore{}
	processingTTL := 2 * time.Hour
	resultTTL := 7 * time.Minute
	svc := NewImageTaskServiceWithResultTTL(store, processingTTL, 10*time.Minute, resultTTL)
	created, err := svc.Create(context.Background(), domain.ImageTaskOwner{UserID: 1, APIKeyID: 2})
	require.NoError(t, err)
	require.Equal(t, processingTTL, store.ttl)

	require.NoError(t, svc.Complete(context.Background(), created.ID, http.StatusOK, json.RawMessage(`{"data":[]}`)))
	require.Equal(t, resultTTL, store.ttl)
	require.InDelta(t, time.Now().Add(resultTTL).Unix(), store.task.ExpiresAt, 2)
}

func TestImageTaskServiceInvalidResultTTLFallsBackWithoutChangingExecutionTimeout(t *testing.T) {
	svc := NewImageTaskServiceWithResultTTL(&imageTaskMemoryStore{}, time.Hour, 10*time.Minute, 0)
	require.Equal(t, defaultImageTaskTTL, svc.resultTTL)
	require.Equal(t, 10*time.Minute, svc.ExecutionTimeout())

	svc = NewImageTaskServiceWithResultTTL(&imageTaskMemoryStore{}, time.Hour, 10*time.Minute, -time.Second)
	require.Equal(t, defaultImageTaskTTL, svc.resultTTL)
}
