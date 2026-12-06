package billing

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestUsageCleanupServiceCreateTaskSanitizeFilters(t *testing.T) {
	repo := &testutil.CleanupRepoStub{}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true, MaxRangeDays: 31}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	userID := int64(-1)
	apiKeyID := int64(10)
	model := "  gpt-4  "
	billingType := int8(-2)
	filters := domain.UsageCleanupFilters{
		StartTime:   start,
		EndTime:     end,
		UserID:      &userID,
		APIKeyID:    &apiKeyID,
		Model:       &model,
		BillingType: &billingType,
	}

	task, err := svc.CreateTask(context.Background(), filters, 9)
	require.NoError(t, err)
	require.Equal(t, domain.UsageCleanupStatusPending, task.Status)
	require.Nil(t, task.Filters.UserID)
	require.NotNil(t, task.Filters.APIKeyID)
	require.Equal(t, apiKeyID, *task.Filters.APIKeyID)
	require.NotNil(t, task.Filters.Model)
	require.Equal(t, "gpt-4", *task.Filters.Model)
	require.Nil(t, task.Filters.BillingType)
	require.Equal(t, int64(9), task.CreatedBy)
}

func TestSanitizeUsageCleanupFiltersRequestTypePriority(t *testing.T) {
	requestType := int16(domain.RequestTypeWSV2)
	stream := false
	model := "  gpt-5  "
	filters := domain.UsageCleanupFilters{
		Model:       &model,
		RequestType: &requestType,
		Stream:      &stream,
	}

	sanitizeUsageCleanupFilters(&filters)

	require.NotNil(t, filters.RequestType)
	require.Equal(t, int16(domain.RequestTypeWSV2), *filters.RequestType)
	require.Nil(t, filters.Stream)
	require.NotNil(t, filters.Model)
	require.Equal(t, "gpt-5", *filters.Model)
}

func TestSanitizeUsageCleanupFiltersInvalidRequestType(t *testing.T) {
	requestType := int16(99)
	stream := true
	filters := domain.UsageCleanupFilters{
		RequestType: &requestType,
		Stream:      &stream,
	}

	sanitizeUsageCleanupFilters(&filters)

	require.Nil(t, filters.RequestType)
	require.NotNil(t, filters.Stream)
	require.True(t, *filters.Stream)
}

func TestDescribeUsageCleanupFiltersIncludesRequestType(t *testing.T) {
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	requestType := int16(domain.RequestTypeWSV2)
	desc := describeUsageCleanupFilters(domain.UsageCleanupFilters{
		StartTime:   start,
		EndTime:     end,
		RequestType: &requestType,
	})

	require.Contains(t, desc, "request_type=ws_v2")
}

func TestUsageCleanupServiceCreateTaskInvalidCreator(t *testing.T) {
	repo := &testutil.CleanupRepoStub{}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	filters := domain.UsageCleanupFilters{
		StartTime: time.Now(),
		EndTime:   time.Now().Add(24 * time.Hour),
	}
	_, err := svc.CreateTask(context.Background(), filters, 0)
	require.Error(t, err)
	require.Equal(t, "USAGE_CLEANUP_INVALID_CREATOR", infraerrors.Reason(err))
}

func TestUsageCleanupServiceCreateTaskDisabled(t *testing.T) {
	repo := &testutil.CleanupRepoStub{}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: false}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	filters := domain.UsageCleanupFilters{
		StartTime: time.Now(),
		EndTime:   time.Now().Add(24 * time.Hour),
	}
	_, err := svc.CreateTask(context.Background(), filters, 1)
	require.Error(t, err)
	require.Equal(t, http.StatusServiceUnavailable, infraerrors.Code(err))
	require.Equal(t, "USAGE_CLEANUP_DISABLED", infraerrors.Reason(err))
}

func TestUsageCleanupServiceCreateTaskRangeTooLarge(t *testing.T) {
	repo := &testutil.CleanupRepoStub{}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true, MaxRangeDays: 1}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(48 * time.Hour)
	filters := domain.UsageCleanupFilters{StartTime: start, EndTime: end}

	_, err := svc.CreateTask(context.Background(), filters, 1)
	require.Error(t, err)
	require.Equal(t, "USAGE_CLEANUP_RANGE_TOO_LARGE", infraerrors.Reason(err))
}

func TestUsageCleanupServiceCreateTaskMissingRange(t *testing.T) {
	repo := &testutil.CleanupRepoStub{}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	_, err := svc.CreateTask(context.Background(), domain.UsageCleanupFilters{}, 1)
	require.Error(t, err)
	require.Equal(t, "USAGE_CLEANUP_MISSING_RANGE", infraerrors.Reason(err))
}

func TestUsageCleanupServiceCreateTaskRepoError(t *testing.T) {
	repo := &testutil.CleanupRepoStub{CreateErr: errors.New("db down")}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	filters := domain.UsageCleanupFilters{
		StartTime: time.Now(),
		EndTime:   time.Now().Add(24 * time.Hour),
	}
	_, err := svc.CreateTask(context.Background(), filters, 1)
	require.Error(t, err)
	require.Contains(t, err.Error(), "create cleanup task")
}

func TestUsageCleanupServiceRunOnceSuccess(t *testing.T) {
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Hour)
	repo := &testutil.CleanupRepoStub{
		ClaimQueue: []*domain.UsageCleanupTask{
			{ID: 5, Filters: domain.UsageCleanupFilters{StartTime: start, EndTime: end}},
		},
		DeleteQueue: []testutil.CleanupDeleteResponse{
			{Deleted: 2},
			{Deleted: 2},
			{Deleted: 1},
		},
	}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true, BatchSize: 2, TaskTimeoutSeconds: 30}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	svc.runOnce()

	repo.Mu.Lock()
	defer repo.Mu.Unlock()
	require.Len(t, repo.DeleteCalls, 3)
	require.Equal(t, 2, repo.DeleteCalls[0].Limit)
	require.True(t, repo.DeleteCalls[0].Filters.StartTime.Equal(start))
	require.True(t, repo.DeleteCalls[0].Filters.EndTime.Equal(end))
	require.Len(t, repo.MarkSucceeded, 1)
	require.Empty(t, repo.MarkFailed)
	require.Equal(t, int64(5), repo.MarkSucceeded[0].TaskID)
	require.Equal(t, int64(5), repo.MarkSucceeded[0].DeletedRows)
	require.Equal(t, 2, repo.DeleteCalls[0].Limit)
	require.Equal(t, start, repo.DeleteCalls[0].Filters.StartTime)
	require.Equal(t, end, repo.DeleteCalls[0].Filters.EndTime)
}

func TestUsageCleanupServiceRunOnceClaimError(t *testing.T) {
	repo := &testutil.CleanupRepoStub{ClaimErr: errors.New("claim failed")}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)
	svc.runOnce()

	repo.Mu.Lock()
	defer repo.Mu.Unlock()
	require.Empty(t, repo.MarkSucceeded)
	require.Empty(t, repo.MarkFailed)
}

func TestUsageCleanupServiceRunOnceAlreadyRunning(t *testing.T) {
	repo := &testutil.CleanupRepoStub{}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)
	svc.running = 1
	svc.runOnce()
}

func TestUsageCleanupServiceExecuteTaskFailed(t *testing.T) {
	longMsg := strings.Repeat("x", 600)
	repo := &testutil.CleanupRepoStub{
		DeleteQueue: []testutil.CleanupDeleteResponse{
			{Err: errors.New(longMsg)},
		},
	}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true, BatchSize: 3}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)
	task := &domain.UsageCleanupTask{
		ID: 11,
		Filters: domain.UsageCleanupFilters{
			StartTime: time.Now(),
			EndTime:   time.Now().Add(24 * time.Hour),
		},
	}

	svc.ExecuteTask(context.Background(), task)

	repo.Mu.Lock()
	defer repo.Mu.Unlock()
	require.Len(t, repo.MarkFailed, 1)
	require.Equal(t, int64(11), repo.MarkFailed[0].TaskID)
	require.Equal(t, 500, len(repo.MarkFailed[0].ErrMsg))
}

func TestUsageCleanupServiceExecuteTaskProgressError(t *testing.T) {
	repo := &testutil.CleanupRepoStub{
		DeleteQueue: []testutil.CleanupDeleteResponse{
			{Deleted: 2},
			{Deleted: 0},
		},
		UpdateErr: errors.New("update failed"),
	}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true, BatchSize: 2}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)
	task := &domain.UsageCleanupTask{
		ID: 8,
		Filters: domain.UsageCleanupFilters{
			StartTime: time.Now().UTC(),
			EndTime:   time.Now().UTC().Add(time.Hour),
		},
	}

	svc.ExecuteTask(context.Background(), task)

	repo.Mu.Lock()
	defer repo.Mu.Unlock()
	require.Len(t, repo.MarkSucceeded, 1)
	require.Empty(t, repo.MarkFailed)
	require.Len(t, repo.ProgressCalls, 1)
}

func TestUsageCleanupServiceExecuteTaskDeleteCanceled(t *testing.T) {
	repo := &testutil.CleanupRepoStub{
		DeleteQueue: []testutil.CleanupDeleteResponse{
			{Err: context.Canceled},
		},
	}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true, BatchSize: 2}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)
	task := &domain.UsageCleanupTask{
		ID: 12,
		Filters: domain.UsageCleanupFilters{
			StartTime: time.Now().UTC(),
			EndTime:   time.Now().UTC().Add(time.Hour),
		},
	}

	svc.ExecuteTask(context.Background(), task)

	repo.Mu.Lock()
	defer repo.Mu.Unlock()
	require.Empty(t, repo.MarkSucceeded)
	require.Empty(t, repo.MarkFailed)
}

func TestUsageCleanupServiceExecuteTaskContextCanceled(t *testing.T) {
	repo := &testutil.CleanupRepoStub{}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true, BatchSize: 2}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)
	task := &domain.UsageCleanupTask{
		ID: 9,
		Filters: domain.UsageCleanupFilters{
			StartTime: time.Now().UTC(),
			EndTime:   time.Now().UTC().Add(time.Hour),
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	svc.ExecuteTask(ctx, task)

	repo.Mu.Lock()
	defer repo.Mu.Unlock()
	require.Empty(t, repo.MarkSucceeded)
	require.Empty(t, repo.MarkFailed)
	require.Empty(t, repo.DeleteCalls)
}

func TestUsageCleanupServiceExecuteTaskMarkFailedUpdateError(t *testing.T) {
	repo := &testutil.CleanupRepoStub{
		DeleteQueue: []testutil.CleanupDeleteResponse{
			{Err: errors.New("boom")},
		},
		MarkFailedErr: errors.New("update failed"),
	}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true, BatchSize: 2}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)
	task := &domain.UsageCleanupTask{
		ID: 13,
		Filters: domain.UsageCleanupFilters{
			StartTime: time.Now().UTC(),
			EndTime:   time.Now().UTC().Add(time.Hour),
		},
	}

	svc.ExecuteTask(context.Background(), task)

	repo.Mu.Lock()
	defer repo.Mu.Unlock()
	require.Len(t, repo.MarkFailed, 1)
	require.Equal(t, int64(13), repo.MarkFailed[0].TaskID)
}

func TestUsageCleanupServiceExecuteTaskCanceled(t *testing.T) {
	repo := &testutil.CleanupRepoStub{
		StatusByID: map[int64]string{
			3: domain.UsageCleanupStatusCanceled,
		},
	}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true, BatchSize: 2}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)
	task := &domain.UsageCleanupTask{
		ID: 3,
		Filters: domain.UsageCleanupFilters{
			StartTime: time.Now().UTC(),
			EndTime:   time.Now().UTC().Add(time.Hour),
		},
	}

	svc.ExecuteTask(context.Background(), task)

	repo.Mu.Lock()
	defer repo.Mu.Unlock()
	require.Empty(t, repo.DeleteCalls)
	require.Empty(t, repo.MarkSucceeded)
	require.Empty(t, repo.MarkFailed)
}

func TestUsageCleanupServiceCancelTaskSuccess(t *testing.T) {
	repo := &testutil.CleanupRepoStub{
		StatusByID: map[int64]string{
			5: domain.UsageCleanupStatusPending,
		},
	}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	err := svc.CancelTask(context.Background(), 5, 9)
	require.NoError(t, err)

	repo.Mu.Lock()
	defer repo.Mu.Unlock()
	require.Equal(t, domain.UsageCleanupStatusCanceled, repo.StatusByID[5])
	require.Len(t, repo.CancelCalls, 1)
}

func TestUsageCleanupServiceCancelTaskDisabled(t *testing.T) {
	repo := &testutil.CleanupRepoStub{}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: false}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	err := svc.CancelTask(context.Background(), 1, 2)
	require.Error(t, err)
	require.Equal(t, http.StatusServiceUnavailable, infraerrors.Code(err))
	require.Equal(t, "USAGE_CLEANUP_DISABLED", infraerrors.Reason(err))
}

func TestUsageCleanupServiceCancelTaskNotFound(t *testing.T) {
	repo := &testutil.CleanupRepoStub{}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	err := svc.CancelTask(context.Background(), 999, 1)
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, infraerrors.Code(err))
	require.Equal(t, "USAGE_CLEANUP_TASK_NOT_FOUND", infraerrors.Reason(err))
}

func TestUsageCleanupServiceCancelTaskStatusError(t *testing.T) {
	repo := &testutil.CleanupRepoStub{StatusErr: errors.New("status broken")}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	err := svc.CancelTask(context.Background(), 7, 1)
	require.Error(t, err)
	require.Contains(t, err.Error(), "status broken")
}

func TestUsageCleanupServiceCancelTaskConflict(t *testing.T) {
	repo := &testutil.CleanupRepoStub{
		StatusByID: map[int64]string{
			7: domain.UsageCleanupStatusSucceeded,
		},
	}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	err := svc.CancelTask(context.Background(), 7, 1)
	require.Error(t, err)
	require.Equal(t, http.StatusConflict, infraerrors.Code(err))
	require.Equal(t, "USAGE_CLEANUP_CANCEL_CONFLICT", infraerrors.Reason(err))
}

func TestUsageCleanupServiceCancelTaskAlreadyCanceledIsIdempotent(t *testing.T) {
	repo := &testutil.CleanupRepoStub{
		StatusByID: map[int64]string{
			7: domain.UsageCleanupStatusCanceled,
		},
	}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	err := svc.CancelTask(context.Background(), 7, 1)
	require.NoError(t, err)

	repo.Mu.Lock()
	defer repo.Mu.Unlock()
	require.Empty(t, repo.CancelCalls, "already canceled should return success without extra cancel write")
}

func TestUsageCleanupServiceCancelTaskRepoConflict(t *testing.T) {
	shouldCancel := false
	repo := &testutil.CleanupRepoStub{
		StatusByID: map[int64]string{
			7: domain.UsageCleanupStatusPending,
		},
		CancelResult: &shouldCancel,
	}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	err := svc.CancelTask(context.Background(), 7, 1)
	require.Error(t, err)
	require.Equal(t, http.StatusConflict, infraerrors.Code(err))
	require.Equal(t, "USAGE_CLEANUP_CANCEL_CONFLICT", infraerrors.Reason(err))
}

func TestUsageCleanupServiceCancelTaskRepoError(t *testing.T) {
	repo := &testutil.CleanupRepoStub{
		StatusByID: map[int64]string{
			7: domain.UsageCleanupStatusPending,
		},
		CancelErr: errors.New("cancel failed"),
	}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	err := svc.CancelTask(context.Background(), 7, 1)
	require.Error(t, err)
	require.Contains(t, err.Error(), "cancel failed")
}

func TestUsageCleanupServiceCancelTaskInvalidCanceller(t *testing.T) {
	repo := &testutil.CleanupRepoStub{
		StatusByID: map[int64]string{
			7: domain.UsageCleanupStatusRunning,
		},
	}
	cfg := &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}}
	svc := NewUsageCleanupService(repo, nil, nil, cfg)

	err := svc.CancelTask(context.Background(), 7, 0)
	require.Error(t, err)
	require.Equal(t, "USAGE_CLEANUP_INVALID_CANCELLER", infraerrors.Reason(err))
}

func TestUsageCleanupServiceListTasks(t *testing.T) {
	repo := &testutil.CleanupRepoStub{
		InternalListTasks: []domain.UsageCleanupTask{{ID: 1}, {ID: 2}},
		ListResult: &pagination.PaginationResult{
			Total:    2,
			Page:     1,
			PageSize: 20,
			Pages:    1,
		},
	}
	svc := NewUsageCleanupService(repo, nil, nil, &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}})

	tasks, result, err := svc.ListTasks(context.Background(), pagination.PaginationParams{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Len(t, tasks, 2)
	require.Equal(t, int64(2), result.Total)
}

func TestUsageCleanupServiceListTasksNotReady(t *testing.T) {
	var nilSvc *UsageCleanupService
	_, _, err := nilSvc.ListTasks(context.Background(), pagination.PaginationParams{Page: 1, PageSize: 20})
	require.Error(t, err)

	svc := NewUsageCleanupService(nil, nil, nil, &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}})
	_, _, err = svc.ListTasks(context.Background(), pagination.PaginationParams{Page: 1, PageSize: 20})
	require.Error(t, err)
}

func TestSanitizeUsageCleanupFiltersModelEmpty(t *testing.T) {
	model := "   "
	apiKeyID := int64(-5)
	accountID := int64(-1)
	groupID := int64(-2)
	filters := domain.UsageCleanupFilters{
		UserID:    &apiKeyID,
		APIKeyID:  &apiKeyID,
		AccountID: &accountID,
		GroupID:   &groupID,
		Model:     &model,
	}

	sanitizeUsageCleanupFilters(&filters)
	require.Nil(t, filters.UserID)
	require.Nil(t, filters.APIKeyID)
	require.Nil(t, filters.AccountID)
	require.Nil(t, filters.GroupID)
	require.Nil(t, filters.Model)
}

func TestDescribeUsageCleanupFiltersAllFields(t *testing.T) {
	start := time.Date(2024, 2, 1, 10, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Hour)
	userID := int64(1)
	apiKeyID := int64(2)
	accountID := int64(3)
	groupID := int64(4)
	model := " gpt-4 "
	stream := true
	billingType := int8(2)
	filters := domain.UsageCleanupFilters{
		StartTime:   start,
		EndTime:     end,
		UserID:      &userID,
		APIKeyID:    &apiKeyID,
		AccountID:   &accountID,
		GroupID:     &groupID,
		Model:       &model,
		Stream:      &stream,
		BillingType: &billingType,
	}

	desc := describeUsageCleanupFilters(filters)
	require.Equal(t, "start=2024-02-01T10:00:00Z end=2024-02-01T12:00:00Z user_id=1 api_key_id=2 account_id=3 group_id=4 model=gpt-4 stream=true billing_type=2", desc)
}

func TestUsageCleanupServiceIsTaskCanceledNotFound(t *testing.T) {
	repo := &testutil.CleanupRepoStub{}
	svc := NewUsageCleanupService(repo, nil, nil, &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}})

	canceled, err := svc.isTaskCanceled(context.Background(), 9)
	require.NoError(t, err)
	require.False(t, canceled)
}

func TestUsageCleanupServiceIsTaskCanceledError(t *testing.T) {
	repo := &testutil.CleanupRepoStub{StatusErr: errors.New("status err")}
	svc := NewUsageCleanupService(repo, nil, nil, &config.Config{UsageCleanup: config.UsageCleanupConfig{Enabled: true}})

	_, err := svc.isTaskCanceled(context.Background(), 9)
	require.Error(t, err)
	require.Contains(t, err.Error(), "status err")
}
