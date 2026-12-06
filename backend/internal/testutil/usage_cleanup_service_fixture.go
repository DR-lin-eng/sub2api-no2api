package testutil

import (
	"context"
	"database/sql"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

type CleanupDeleteResponse struct {
	Deleted int64 `json:"-" yaml:"-"`
	Err     error `json:"-" yaml:"-"`
}

type cleanupDeleteCall struct {
	Filters domain.UsageCleanupFilters `json:"-" yaml:"-"`
	Limit   int                        `json:"-" yaml:"-"`
}

type cleanupMarkCall struct {
	TaskID      int64  `json:"-" yaml:"-"`
	DeletedRows int64  `json:"-" yaml:"-"`
	ErrMsg      string `json:"-" yaml:"-"`
}

type CleanupRepoStub struct {
	Mu                sync.Mutex `json:"-" yaml:"-"`
	created           []*domain.UsageCleanupTask
	CreateErr         error                        `json:"-" yaml:"-"`
	InternalListTasks []domain.UsageCleanupTask    `json:"-" yaml:"-"`
	ListResult        *pagination.PaginationResult `json:"-" yaml:"-"`
	listErr           error
	ClaimQueue        []*domain.UsageCleanupTask `json:"-" yaml:"-"`
	ClaimErr          error                      `json:"-" yaml:"-"`
	DeleteQueue       []CleanupDeleteResponse    `json:"-" yaml:"-"`
	DeleteCalls       []cleanupDeleteCall        `json:"-" yaml:"-"`
	MarkSucceeded     []cleanupMarkCall          `json:"-" yaml:"-"`
	MarkFailed        []cleanupMarkCall          `json:"-" yaml:"-"`
	StatusByID        map[int64]string           `json:"-" yaml:"-"`
	StatusErr         error                      `json:"-" yaml:"-"`
	ProgressCalls     []cleanupMarkCall          `json:"-" yaml:"-"`
	UpdateErr         error                      `json:"-" yaml:"-"`
	CancelCalls       []int64                    `json:"-" yaml:"-"`
	CancelErr         error                      `json:"-" yaml:"-"`
	CancelResult      *bool                      `json:"-" yaml:"-"`
	MarkFailedErr     error                      `json:"-" yaml:"-"`
}

func (s *CleanupRepoStub) CreateTask(ctx context.Context, task *domain.UsageCleanupTask) error {
	if task == nil {
		return nil
	}
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if s.CreateErr != nil {
		return s.CreateErr
	}
	if task.ID == 0 {
		task.ID = int64(len(s.created) + 1)
	}
	if task.CreatedAt.IsZero() {
		task.CreatedAt = time.Now().UTC()
	}
	if task.UpdatedAt.IsZero() {
		task.UpdatedAt = task.CreatedAt
	}
	clone := *task
	s.created = append(s.created, &clone)
	return nil
}

func (s *CleanupRepoStub) ListTasks(ctx context.Context, params pagination.PaginationParams) ([]domain.UsageCleanupTask, *pagination.PaginationResult, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return s.InternalListTasks, s.ListResult, s.listErr
}

func (s *CleanupRepoStub) ClaimNextPendingTask(ctx context.Context, staleRunningAfterSeconds int64) (*domain.UsageCleanupTask, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if s.ClaimErr != nil {
		return nil, s.ClaimErr
	}
	if len(s.ClaimQueue) == 0 {
		return nil, nil
	}
	task := s.ClaimQueue[0]
	s.ClaimQueue = s.ClaimQueue[1:]
	if s.StatusByID == nil {
		s.StatusByID = map[int64]string{}
	}
	s.StatusByID[task.ID] = domain.UsageCleanupStatusRunning
	return task, nil
}

func (s *CleanupRepoStub) GetTaskStatus(ctx context.Context, taskID int64) (string, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if s.StatusErr != nil {
		return "", s.StatusErr
	}
	if s.StatusByID == nil {
		return "", sql.ErrNoRows
	}
	status, ok := s.StatusByID[taskID]
	if !ok {
		return "", sql.ErrNoRows
	}
	return status, nil
}

func (s *CleanupRepoStub) UpdateTaskProgress(ctx context.Context, taskID int64, deletedRows int64) error {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.ProgressCalls = append(s.ProgressCalls, cleanupMarkCall{TaskID: taskID, DeletedRows: deletedRows})
	if s.UpdateErr != nil {
		return s.UpdateErr
	}
	return nil
}

func (s *CleanupRepoStub) CancelTask(ctx context.Context, taskID int64, canceledBy int64) (bool, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.CancelCalls = append(s.CancelCalls, taskID)
	if s.CancelErr != nil {
		return false, s.CancelErr
	}
	if s.CancelResult != nil {
		ok := *s.CancelResult
		if ok {
			if s.StatusByID == nil {
				s.StatusByID = map[int64]string{}
			}
			s.StatusByID[taskID] = domain.UsageCleanupStatusCanceled
		}
		return ok, nil
	}
	if s.StatusByID == nil {
		s.StatusByID = map[int64]string{}
	}
	status := s.StatusByID[taskID]
	if status != domain.UsageCleanupStatusPending && status != domain.UsageCleanupStatusRunning {
		return false, nil
	}
	s.StatusByID[taskID] = domain.UsageCleanupStatusCanceled
	return true, nil
}

func (s *CleanupRepoStub) MarkTaskSucceeded(ctx context.Context, taskID int64, deletedRows int64) error {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.MarkSucceeded = append(s.MarkSucceeded, cleanupMarkCall{TaskID: taskID, DeletedRows: deletedRows})
	if s.StatusByID == nil {
		s.StatusByID = map[int64]string{}
	}
	s.StatusByID[taskID] = domain.UsageCleanupStatusSucceeded
	return nil
}

func (s *CleanupRepoStub) MarkTaskFailed(ctx context.Context, taskID int64, deletedRows int64, errorMsg string) error {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.MarkFailed = append(s.MarkFailed, cleanupMarkCall{TaskID: taskID, DeletedRows: deletedRows, ErrMsg: errorMsg})
	if s.StatusByID == nil {
		s.StatusByID = map[int64]string{}
	}
	s.StatusByID[taskID] = domain.UsageCleanupStatusFailed
	if s.MarkFailedErr != nil {
		return s.MarkFailedErr
	}
	return nil
}

func (s *CleanupRepoStub) DeleteUsageLogsBatch(ctx context.Context, filters domain.UsageCleanupFilters, limit int) (int64, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.DeleteCalls = append(s.DeleteCalls, cleanupDeleteCall{Filters: filters, Limit: limit})
	if len(s.DeleteQueue) == 0 {
		return 0, nil
	}
	resp := s.DeleteQueue[0]
	s.DeleteQueue = s.DeleteQueue[1:]
	return resp.Deleted, resp.Err
}
