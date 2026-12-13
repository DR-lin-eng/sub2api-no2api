package ops

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
)

type memoryRecentLogs struct {
	logs []*domain.OpsSystemLog
}

func (m *memoryRecentLogs) AppendRecentLogs(_ context.Context, inputs []*domain.OpsInsertSystemLogInput) (int, error) {
	for _, in := range inputs {
		m.logs = append(m.logs, &domain.OpsSystemLog{
			Message: in.Message, RequestID: in.RequestID, Platform: in.Platform, CreatedAt: in.CreatedAt,
		})
	}
	return len(inputs), nil
}

func (m *memoryRecentLogs) RecentLogs(context.Context) ([]*domain.OpsSystemLog, error) {
	return m.logs, nil
}

func (m *memoryRecentLogs) RemoveRecentLogs(_ context.Context, matches func(*domain.OpsSystemLog) bool) (int64, error) {
	before := len(m.logs)
	m.logs = slices.DeleteFunc(m.logs, matches)
	return int64(before - len(m.logs)), nil
}

func TestOpsServiceRedisOnlyListAndCleanupNeverUseDatabase(t *testing.T) {
	dbCalls := 0
	repo := &opsRepoMock{
		BatchInsertSystemLogsFn: func(context.Context, []*domain.OpsInsertSystemLogInput) (int64, error) {
			dbCalls++
			return 0, errors.New("database insert must not be called")
		},
		ListSystemLogsFn: func(context.Context, *domain.OpsSystemLogFilter) (*domain.OpsSystemLogList, error) {
			dbCalls++
			return nil, errors.New("database list must not be called")
		},
		DeleteSystemLogsFn: func(context.Context, *domain.OpsSystemLogCleanupFilter) (int64, error) {
			dbCalls++
			return 0, errors.New("database cleanup must not be called")
		},
		InsertSystemLogCleanupAuditFn: func(context.Context, *domain.OpsSystemLogCleanupAudit) error {
			dbCalls++
			return errors.New("database audit must not be called")
		},
	}
	sink := NewOpsSystemLogSink(repo)
	t.Cleanup(sink.Stop)
	sink.ConfigureRedisOnlyStore(&memoryRecentLogs{}, nil)
	sink.SetRedisOnly(true)
	_, err := sink.flushBatch(context.Background(), []*logger.LogEvent{
		{
			Time: time.Now().UTC(), Level: "warn", Component: "app", Message: "timeout on upstream",
			Fields: map[string]any{"request_id": "req-match", "user_id": int64(12), "platform": "openai", "error": "timeout"},
		},
		{
			Time: time.Now().UTC().Add(-time.Second), Level: "error", Component: "app", Message: "other error",
			Fields: map[string]any{"request_id": "req-other", "platform": "gemini"},
		},
	})
	if err != nil {
		t.Fatalf("seed redis logs: %v", err)
	}

	svc := &OpsService{opsRepo: repo, systemLogSink: sink}
	listed, err := svc.ListSystemLogs(context.Background(), &domain.OpsSystemLogFilter{
		Platform: "openai",
		Query:    "TIMEOUT",
		Page:     1,
		PageSize: 20,
	})
	if err != nil {
		t.Fatalf("ListSystemLogs() error: %v", err)
	}
	if listed.Total != 1 || listed.Logs[0].RequestID != "req-match" {
		t.Fatalf("unexpected filtered logs: %+v", listed)
	}

	deleted, err := svc.CleanupSystemLogs(context.Background(), &domain.OpsSystemLogCleanupFilter{RequestID: "req-match"}, 99)
	if err != nil {
		t.Fatalf("CleanupSystemLogs() error: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted = %d, want 1", deleted)
	}
	remaining, err := svc.ListSystemLogs(context.Background(), &domain.OpsSystemLogFilter{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("ListSystemLogs() after cleanup error: %v", err)
	}
	if remaining.Total != 1 || remaining.Logs[0].RequestID != "req-other" {
		t.Fatalf("unexpected remaining logs: %+v", remaining)
	}
	deleted, err = svc.CleanupSystemLogs(context.Background(), &domain.OpsSystemLogCleanupFilter{ClearAll: true}, 99)
	if err != nil {
		t.Fatalf("CleanupSystemLogs(clear all) error: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("clear-all deleted = %d, want 1", deleted)
	}
	remaining, err = svc.ListSystemLogs(context.Background(), &domain.OpsSystemLogFilter{Page: 1, PageSize: 20})
	if err != nil || remaining.Total != 0 {
		t.Fatalf("unexpected logs after clear all: result=%+v err=%v", remaining, err)
	}
	if dbCalls != 0 {
		t.Fatalf("database calls = %d, want 0", dbCalls)
	}
}

func TestOpsSystemLogSinkRedisOnlySettingRefreshIsStickyOnError(t *testing.T) {
	repo := testutil.NewRuntimeSettingRepoStub()
	repo.Values[domain.SettingKeyOpsRuntimeLogConfig] = `{"redis_only":true}`
	sink := NewOpsSystemLogSink(nil)
	sink.ConfigureRedisOnlyStore(nil, repo)
	if !sink.IsRedisOnly(context.Background()) {
		t.Fatalf("expected redis-only mode from setting")
	}

	repo.GetValueFn = func(string) (string, error) {
		return "", errors.New("settings database unavailable")
	}
	if !sink.IsRedisOnly(context.Background()) {
		t.Fatalf("transient setting read failure should preserve the last known redis-only mode")
	}
}
