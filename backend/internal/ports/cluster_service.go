package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type ClusterTaskCoordinator interface {
	RunTask(ctx context.Context, taskKey string, metadata map[string]any, fn func(context.Context) (map[string]any, error)) (bool, error)
	WorkerEnabled() bool
}

type ClusterRepository interface {
	UpsertInstance(ctx context.Context, instance domain.ClusterInstance) error
	RenameNode(ctx context.Context, nodeID, displayName string) error
	MarkInstanceStopped(ctx context.Context, runnerID string, stoppedAt time.Time) error
	ListInstances(ctx context.Context) ([]domain.ClusterInstance, error)
	ExpireStaleTasks(ctx context.Context, now time.Time) error
	PruneRuntime(ctx context.Context, stoppedBefore, taskBefore time.Time, maxTaskHistory int) error
	TryAcquireTask(ctx context.Context, task domain.ClusterTaskRun) (bool, error)
	RenewTaskLease(ctx context.Context, runID, runnerID string, leaseUntil time.Time) error
	FinishTask(ctx context.Context, runID, runnerID, status string, result map[string]any, errorMessage string) error
	ListTaskRuns(ctx context.Context, limit int) ([]domain.ClusterTaskRun, error)
}
