package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type ClusterReleaseRepository interface {
	EnsureState(ctx context.Context, initialVersion string) error
	GetState(ctx context.Context) (*domain.ClusterReleaseState, error)
	CreateRollout(ctx context.Context, rollout domain.ClusterRollout, targets []domain.ClusterRolloutTarget) error
	GetRollout(ctx context.Context, rolloutID string) (*domain.ClusterRollout, error)
	GetActiveRollout(ctx context.Context) (*domain.ClusterRollout, error)
	ListRecentRollouts(ctx context.Context, limit int) ([]domain.ClusterRollout, error)
	GetTargetForNode(ctx context.Context, rolloutID, nodeID string) (*domain.ClusterRolloutTarget, error)
	GetRunnerInstance(ctx context.Context, runnerID string) (*domain.ClusterInstance, error)
	ClaimTarget(ctx context.Context, rolloutID, nodeID, runnerID string, leaseUntil time.Time) (bool, error)
	SetTargetStatus(ctx context.Context, rolloutID, nodeID, runnerID, status, errorMessage string, leaseUntil *time.Time) error
	ObserveTargetHeartbeat(ctx context.Context, rolloutID, nodeID, runnerID, version string, heartbeatAt time.Time, required int, leaseUntil time.Time) (*domain.ClusterRolloutTarget, bool, error)
	FailExpiredTargets(ctx context.Context, now time.Time) (int64, error)
	PauseRollout(ctx context.Context, rolloutID, reason string) error
	ResumeRollout(ctx context.Context, rolloutID string) error
	CancelRollout(ctx context.Context, rolloutID string) error
	RetryTarget(ctx context.Context, rolloutID, nodeID string) error
	ConfirmRollout(ctx context.Context, rolloutID string) error
}
