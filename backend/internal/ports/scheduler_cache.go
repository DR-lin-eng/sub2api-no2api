package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// SchedulerCache 负责调度快照与账号快照的缓存读写。
type SchedulerCache interface {
	// GetSnapshot 读取快照并返回命中与否（ready + active + 数据完整）。
	GetSnapshot(ctx context.Context, bucket domain.SchedulerBucket) ([]*domain.Account, bool, error)
	// CaptureBucketWriteToken captures the current open epoch without changing
	// retirement state. A tombstoned bucket returns ErrSchedulerBucketRetired.
	CaptureBucketWriteToken(ctx context.Context, bucket domain.SchedulerBucket) (domain.SchedulerBucketWriteToken, error)
	// SetSnapshot 写入快照并切换激活版本。token 必须在 DB load/任务排队前取得。
	SetSnapshot(ctx context.Context, bucket domain.SchedulerBucket, token domain.SchedulerBucketWriteToken, accounts []domain.Account) error
	// RetireBucket persistently tombstones a bucket and fences every older writer.
	// Readers that captured the active version before retirement may finish; new
	// readers observe ready/active as absent.
	RetireBucket(ctx context.Context, bucket domain.SchedulerBucket) error
	// ReopenBucket is the only operation allowed to clear a tombstone. It returns
	// the retirement generation established by RetireBucket; repeated calls for
	// the same generation are idempotent. Callers must serialize a fresh authority
	// check through ReopenBucket with RetireBucket under the same group lifecycle
	// lease; ordinary rebuild paths never call ReopenBucket.
	ReopenBucket(ctx context.Context, bucket domain.SchedulerBucket) (domain.SchedulerBucketWriteToken, error)
	// TryAcquireGroupLifecycleLease serializes authoritative retirement/reopen
	// decisions for one non-zero group across instances.
	TryAcquireGroupLifecycleLease(ctx context.Context, groupID int64, ttl time.Duration) (domain.SchedulerGroupLifecycleLease, bool, error)
	// ReleaseGroupLifecycleLease releases the lease only if its owner token still
	// matches, so an expired holder cannot delete a successor's lease. Missing,
	// expired, mismatched, and already released leases return
	// ErrSchedulerGroupLifecycleLeaseLost.
	ReleaseGroupLifecycleLease(ctx context.Context, lease domain.SchedulerGroupLifecycleLease) error
	// GetAccount 获取单账号快照。
	GetAccount(ctx context.Context, accountID int64) (*domain.Account, error)
	// SetAccount 写入单账号快照（包含不可调度状态）。
	SetAccount(ctx context.Context, account *domain.Account) error
	// DeleteAccount 删除单账号快照。
	DeleteAccount(ctx context.Context, accountID int64) error
	// UpdateLastUsed 批量更新账号的最后使用时间。
	UpdateLastUsed(ctx context.Context, updates map[int64]time.Time) error
	// TryLockBucket 尝试获取分桶重建锁。
	TryLockBucket(ctx context.Context, bucket domain.SchedulerBucket, ttl time.Duration) (bool, error)
	// UnlockBucket 释放分桶重建锁。
	UnlockBucket(ctx context.Context, bucket domain.SchedulerBucket) error
	// ListBuckets 返回已注册的分桶集合。
	ListBuckets(ctx context.Context) ([]domain.SchedulerBucket, error)
	// GetOutboxWatermark 读取 outbox 水位。
	GetOutboxWatermark(ctx context.Context) (int64, error)
	// SetOutboxWatermark 保存 outbox 水位。
	SetOutboxWatermark(ctx context.Context, id int64) error
}

// SchedulerV2Cache is optional so legacy test doubles and deployments can keep
// implementing SchedulerCache. Enabling v2 without this capability fails
// closed and never falls back to the legacy snapshot or database path.
type SchedulerV2Cache interface {
	SchedulerCache
	GetSchedulerEngineState(ctx context.Context) (domain.SchedulerEngineState, error)
	SetSchedulerEngineState(ctx context.Context, state domain.SchedulerEngineState) error
	CompareAndSetSchedulerEngineState(ctx context.Context, expectedEngine, expectedStatus string, state domain.SchedulerEngineState) (bool, error)
	SetSchedulerV2Limits(ctx context.Context, candidateLimit, scanLimit int) error
	GetCandidatePage(ctx context.Context, bucket domain.SchedulerBucket, offset int64, limit int) (domain.SchedulerCandidatePage, bool, error)
	SetCandidateIndex(ctx context.Context, bucket domain.SchedulerBucket, token domain.SchedulerBucketWriteToken, accounts []domain.Account) error
	ReplaceAccountCandidates(ctx context.Context, account *domain.Account, buckets []domain.SchedulerBucket) error
	DeleteCandidateAccount(ctx context.Context, accountID int64) error
	UpdateCandidateLastUsed(ctx context.Context, updates map[int64]time.Time) error
	InvalidateLegacySnapshots(ctx context.Context) error
}
