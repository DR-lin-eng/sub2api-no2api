package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	appmedia "github.com/DR-lin-eng/sub2api-no2api/internal/application/media"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/dgraph-io/ristretto"
	"github.com/redis/go-redis/v9"
)

const (
	imageTaskKeyPrefix          = "image_task:"
	imageTaskProcessingCacheTTL = 2 * time.Second
	imageTaskTerminalCacheTTL   = 5 * time.Minute
	imageTaskLocalCacheMaxCost  = 32 << 20
)

type imageTaskStore struct {
	rdb                *redis.Client
	l1                 *ristretto.Cache
	processingCacheTTL time.Duration
	terminalCacheTTL   time.Duration
}

func NewImageTaskStore(rdb *redis.Client) ports.ImageTaskStore {
	store := &imageTaskStore{
		rdb:                rdb,
		processingCacheTTL: imageTaskProcessingCacheTTL,
		terminalCacheTTL:   imageTaskTerminalCacheTTL,
	}
	cache, err := ristretto.NewCache(&ristretto.Config{
		NumCounters: 100_000,
		MaxCost:     imageTaskLocalCacheMaxCost,
		BufferItems: 64,
	})
	if err == nil {
		store.l1 = cache
	}
	return store
}

func (s *imageTaskStore) Save(ctx context.Context, task *domain.ImageTaskRecord, ttl time.Duration) error {
	data, err := json.Marshal(task)
	if err != nil {
		return err
	}
	if len(data) > appmedia.MaxImageTaskRecordBytes {
		return fmt.Errorf("image task record exceeds %d bytes", appmedia.MaxImageTaskRecordBytes)
	}
	if err := s.rdb.Set(ctx, imageTaskKey(task.ID), data, ttl).Err(); err != nil {
		return err
	}
	s.cache(task, len(data))
	return nil
}

// Compare the exact Go JSON bytes, not Lua numbers: user and key IDs are
// int64. Never let an expired key or a stale upload owner publish a result.
var imageTaskCAS = redis.NewScript(`
local current=redis.call('GET',KEYS[1])
if not current then return -1 end
if current~=ARGV[1] then return 0 end
if ARGV[3]=='0' then
    redis.call('SET',KEYS[1],ARGV[2],'KEEPTTL')
else
    redis.call('SET',KEYS[1],ARGV[2],'PX',ARGV[3])
end
return 1`)

func (s *imageTaskStore) CompareAndSwap(ctx context.Context, before, after *domain.ImageTaskRecord, ttl time.Duration) (bool, error) {
	if before.ID != after.ID || before.UserID != after.UserID || before.APIKeyID != after.APIKeyID || before.Status != appmedia.ImageTaskStatusProcessing {
		return false, appmedia.ErrImageTaskUnavailable
	}
	old, err := json.Marshal(before)
	if err != nil {
		return false, err
	}
	next, err := json.Marshal(after)
	if err != nil {
		return false, err
	}
	if len(next) > appmedia.MaxImageTaskRecordBytes || ttl < 0 {
		return false, appmedia.ErrImageTaskUnavailable
	}
	ms := ttl.Milliseconds()
	if ttl > 0 && ms == 0 {
		ms = 1
	}
	changed, err := imageTaskCAS.Run(ctx, s.rdb, []string{imageTaskKey(before.ID)}, old, next, ms).Int()
	if err != nil {
		return false, err
	}
	if s.l1 != nil {
		s.l1.Del(before.ID)
	}
	if changed == 1 {
		s.cache(after, len(next))
	}
	if changed < 0 {
		return false, appmedia.ErrImageTaskNotFound
	}
	return changed == 1, nil
}

func (s *imageTaskStore) Get(ctx context.Context, id string) (*domain.ImageTaskRecord, error) {
	id = strings.TrimSpace(id)
	if s.l1 != nil {
		if value, ok := s.l1.Get(id); ok {
			if task, ok := value.(*domain.ImageTaskRecord); ok && (task.ExpiresAt == 0 || time.Now().Unix() < task.ExpiresAt) {
				return cloneImageTaskRecord(task), nil
			}
		}
	}
	data, err := s.rdb.Get(ctx, imageTaskKey(id)).Bytes()
	if err != nil {
		if err == redis.Nil {
			return nil, appmedia.ErrImageTaskNotFound
		}
		return nil, err
	}
	task, err := decodeImageTask(data)
	if err != nil {
		return nil, err
	}
	s.cache(task, len(data))
	return task, nil
}

func decodeImageTask(data []byte) (*domain.ImageTaskRecord, error) {
	var task domain.ImageTaskRecord
	if err := json.Unmarshal(data, &task); err != nil {
		return nil, err
	}
	return &task, nil
}

func cloneImageTaskRecord(task *domain.ImageTaskRecord) *domain.ImageTaskRecord {
	if task == nil {
		return nil
	}
	cloned := *task
	cloned.Result = append(json.RawMessage(nil), task.Result...)
	cloned.Error = append(json.RawMessage(nil), task.Error...)
	if task.CompletedAt != nil {
		completedAt := *task.CompletedAt
		cloned.CompletedAt = &completedAt
	}
	return &cloned
}

func (s *imageTaskStore) cache(task *domain.ImageTaskRecord, cost int) {
	if s == nil || s.l1 == nil || task == nil || cost <= 0 {
		return
	}
	// A claimed upload can finish on another node at any time. Keep
	// the short processing cache for unclaimed records only.
	if task.UploadClaim != "" || task.ShortResultRetention {
		return
	}
	ttl := s.processingCacheTTL
	if ttl <= 0 {
		ttl = imageTaskProcessingCacheTTL
	}
	if task.Status == appmedia.ImageTaskStatusCompleted || task.Status == appmedia.ImageTaskStatusFailed {
		ttl = s.terminalCacheTTL
		if ttl <= 0 {
			ttl = imageTaskTerminalCacheTTL
		}
	}
	if task.ExecutionUntil > 0 {
		ttl = min(ttl, time.Until(time.UnixMilli(task.ExecutionUntil)))
		if ttl <= 0 {
			return
		}
	}
	if task.ExpiresAt > 0 {
		ttl = min(ttl, time.Until(time.Unix(task.ExpiresAt, 0)))
		if ttl <= 0 {
			return
		}
	}
	s.l1.SetWithTTL(task.ID, cloneImageTaskRecord(task), int64(cost), ttl)
}

func imageTaskKey(id string) string {
	return imageTaskKeyPrefix + strings.TrimSpace(id)
}
