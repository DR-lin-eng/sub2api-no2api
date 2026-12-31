package testutil

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
	"github.com/stretchr/testify/require"
)

type ContentModerationTestSettingRepo struct {
	Values map[string]string `json:"-" yaml:"-"`
}

func (r *ContentModerationTestSettingRepo) Get(ctx context.Context, key string) (*domain.Setting, error) {
	if value, ok := r.Values[key]; ok {
		return &domain.Setting{Key: key, Value: value}, nil
	}
	return nil, domain.ErrSettingNotFound
}

func (r *ContentModerationTestSettingRepo) GetValue(ctx context.Context, key string) (string, error) {
	if value, ok := r.Values[key]; ok {
		return value, nil
	}
	return "", domain.ErrSettingNotFound
}

func (r *ContentModerationTestSettingRepo) Set(ctx context.Context, key, value string) error {
	if r.Values == nil {
		r.Values = map[string]string{}
	}
	r.Values[key] = value
	return nil
}

func (r *ContentModerationTestSettingRepo) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	out := map[string]string{}
	for _, key := range keys {
		if value, ok := r.Values[key]; ok {
			out[key] = value
		}
	}
	return out, nil
}

func (r *ContentModerationTestSettingRepo) SetMultiple(ctx context.Context, settings map[string]string) error {
	if r.Values == nil {
		r.Values = map[string]string{}
	}
	for key, value := range settings {
		r.Values[key] = value
	}
	return nil
}

func (r *ContentModerationTestSettingRepo) GetAll(ctx context.Context) (map[string]string, error) {
	out := make(map[string]string, len(r.Values))
	for key, value := range r.Values {
		out[key] = value
	}
	return out, nil
}

func (r *ContentModerationTestSettingRepo) Delete(ctx context.Context, key string) error {
	delete(r.Values, key)
	return nil
}

type ContentModerationTestRepo struct {
	mu   sync.Mutex
	logs []domain.ContentModerationLog
}

func (r *ContentModerationTestRepo) CreateLog(ctx context.Context, log *domain.ContentModerationLog) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if log != nil {
		r.logs = append(r.logs, *log)
	}
	return nil
}

func (r *ContentModerationTestRepo) ListLogs(ctx context.Context, filter domain.ContentModerationLogFilter) ([]domain.ContentModerationLog, *pagination.PaginationResult, error) {
	return nil, nil, nil
}

func (r *ContentModerationTestRepo) CountFlaggedByUserSince(ctx context.Context, userID int64, since time.Time, excludeCyberPolicy bool) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	count := 0
	for _, log := range r.logs {
		if log.UserID == nil || *log.UserID != userID || !log.Flagged || log.Action == domain.ContentModerationActionHashBlock {
			continue
		}
		if log.HighestCategory == domain.ContentModerationInvalidPromptCategory || log.Action == domain.ContentModerationActionImageSafety || log.Mode == domain.ContentModerationModeCyberLogOnly || log.Mode == domain.ContentModerationModeRiskControlLogOnly {
			continue
		}
		if excludeCyberPolicy && (log.Action == domain.ContentModerationActionCyberPolicy || log.Action == domain.ContentModerationActionClaudeSafeguard || log.Action == domain.ContentModerationActionOpenAISafety) {
			continue
		}
		if log.CreatedAt.IsZero() || log.CreatedAt.Before(since) {
			continue
		}
		count++
	}
	return count, nil
}

func (r *ContentModerationTestRepo) CleanupExpiredLogs(ctx context.Context, hitBefore time.Time, nonHitBefore time.Time) (*domain.ContentModerationCleanupResult, error) {
	return &domain.ContentModerationCleanupResult{}, nil
}

func (r *ContentModerationTestRepo) UpdateLogEmailSent(ctx context.Context, id int64, sent bool) error {
	return nil
}

func (r *ContentModerationTestRepo) SnapshotLogs() []domain.ContentModerationLog {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]domain.ContentModerationLog, len(r.logs))
	copy(out, r.logs)
	return out
}

func RequireContentModerationLogCount(t *testing.T, repo *ContentModerationTestRepo, want int) []domain.ContentModerationLog {
	t.Helper()
	var logs []domain.ContentModerationLog
	require.Eventually(t, func() bool {
		logs = repo.SnapshotLogs()
		return len(logs) == want
	}, time.Second, 10*time.Millisecond)
	return logs
}

type ContentModerationTestHashCache struct {
	mu            sync.Mutex
	Hashes        map[string]struct{} `json:"-" yaml:"-"`
	recorded      []string
	checked       []string
	deleted       []string
	hasResult     bool
	hasResultUsed bool
}

func (c *ContentModerationTestHashCache) RecordFlaggedInputHash(ctx context.Context, inputHash string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Hashes == nil {
		c.Hashes = map[string]struct{}{}
	}
	c.Hashes[inputHash] = struct{}{}
	c.recorded = append(c.recorded, inputHash)
	return nil
}

func (c *ContentModerationTestHashCache) HasFlaggedInputHash(ctx context.Context, inputHash string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.checked = append(c.checked, inputHash)
	if c.hasResultUsed {
		return c.hasResult, nil
	}
	_, ok := c.Hashes[inputHash]
	return ok, nil
}

func (c *ContentModerationTestHashCache) DeleteFlaggedInputHash(ctx context.Context, inputHash string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deleted = append(c.deleted, inputHash)
	if c.Hashes == nil {
		return false, nil
	}
	if _, ok := c.Hashes[inputHash]; !ok {
		return false, nil
	}
	delete(c.Hashes, inputHash)
	return true, nil
}

func (c *ContentModerationTestHashCache) ClearFlaggedInputHashes(ctx context.Context) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	deleted := int64(len(c.Hashes))
	c.Hashes = map[string]struct{}{}
	return deleted, nil
}

func (c *ContentModerationTestHashCache) CountFlaggedInputHashes(ctx context.Context) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return int64(len(c.Hashes)), nil
}

func (c *ContentModerationTestHashCache) SnapshotRecorded() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, len(c.recorded))
	copy(out, c.recorded)
	return out
}

func (c *ContentModerationTestHashCache) SnapshotChecked() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, len(c.checked))
	copy(out, c.checked)
	return out
}

func (c *ContentModerationTestHashCache) HasHash(inputHash string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.Hashes[inputHash]
	return ok
}

func (c *ContentModerationTestHashCache) SnapshotDeleted() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, len(c.deleted))
	copy(out, c.deleted)
	return out
}
