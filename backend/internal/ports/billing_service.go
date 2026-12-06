package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// BillingCache defines cache operations for billing service
type BillingCache interface {
	// Balance operations
	GetUserBalance(ctx context.Context, userID int64) (float64, error)
	SetUserBalance(ctx context.Context, userID int64, balance float64) error
	DeductUserBalance(ctx context.Context, userID int64, amount float64) error
	InvalidateUserBalance(ctx context.Context, userID int64) error

	// Subscription operations
	GetSubscriptionCache(ctx context.Context, userID, groupID int64) (*domain.SubscriptionCacheData, error)
	SetSubscriptionCache(ctx context.Context, userID, groupID int64, data *domain.SubscriptionCacheData) error
	UpdateSubscriptionUsage(ctx context.Context, userID, groupID int64, cost float64) error
	InvalidateSubscriptionCache(ctx context.Context, userID, groupID int64) error

	// API Key rate limit operations
	GetAPIKeyRateLimit(ctx context.Context, keyID int64) (*domain.APIKeyRateLimitCacheData, error)
	SetAPIKeyRateLimit(ctx context.Context, keyID int64, data *domain.APIKeyRateLimitCacheData) error
	UpdateAPIKeyRateLimitUsage(ctx context.Context, keyID int64, cost float64) error
	InvalidateAPIKeyRateLimit(ctx context.Context, keyID int64) error

	// user × platform quota 缓存
	GetUserPlatformQuotaCache(ctx context.Context, userID int64, platform string) (*domain.UserPlatformQuotaCacheEntry, bool, error)
	SetUserPlatformQuotaCache(ctx context.Context, userID int64, platform string, entry *domain.UserPlatformQuotaCacheEntry, ttl time.Duration) error
	DeleteUserPlatformQuotaCache(ctx context.Context, userID int64, platform string) error
	// IncrUserPlatformQuotaUsageCache 在缓存命中时累加用量；缓存未命中（key 不存在）静默返回 nil。
	// markDirty=true 时将该 key 的 member 写入 Redis 脏集，供 flusher 批量回写 DB。
	IncrUserPlatformQuotaUsageCache(ctx context.Context, userID int64, platform string, cost float64, ttl time.Duration, markDirty bool) error

	// 脏集读写，供 flusher 使用。
	PopDirtyUserPlatformQuotaKeys(ctx context.Context, n int) ([]domain.UserPlatformQuotaKey, error)
	ReaddDirtyUserPlatformQuotaKeys(ctx context.Context, keys []domain.UserPlatformQuotaKey) error
	BatchGetUserPlatformQuotaCache(ctx context.Context, keys []domain.UserPlatformQuotaKey) ([]*domain.UserPlatformQuotaCacheEntry, error)
}

// BillingPendingUsageReader exposes Redis-backed charges that have been
// accepted by the shared billing stream but are not persisted to PostgreSQL yet.
// BillingCacheService uses this optional interface on cache-miss paths.
type BillingPendingUsageReader interface {
	GetPendingUserBalanceCost(ctx context.Context, userID int64) (float64, error)
	GetPendingSubscriptionCost(ctx context.Context, userID, groupID int64) (float64, error)
	GetPendingAPIKeyQuotaCost(ctx context.Context, apiKeyID int64) (float64, error)
	GetPendingAPIKeyRateLimitCost(ctx context.Context, apiKeyID int64) (float64, error)
}

// BillingPendingAPIKeyUsageReader exposes a batched view of not-yet-settled
// actual cost for every API key, including keys without a configured quota.
type BillingPendingAPIKeyUsageReader interface {
	GetPendingAPIKeyUsageCosts(ctx context.Context, apiKeyIDs []int64) (map[int64]float64, error)
}

// BillingMutationVersionCache prevents a DB snapshot loaded before a queued
// billing transition from repopulating Redis after that transition completed.
// Implementations compare and write atomically in Redis.
type BillingMutationVersionCache interface {
	GetUserBalanceMutationVersion(ctx context.Context, userID int64) (int64, error)
	SetUserBalanceIfMutationVersion(ctx context.Context, userID int64, balance float64, expectedVersion int64) (bool, error)
	GetSubscriptionMutationVersion(ctx context.Context, userID, groupID int64) (int64, error)
	SetSubscriptionCacheIfMutationVersion(ctx context.Context, userID, groupID int64, data *domain.SubscriptionCacheData, expectedVersion int64) (bool, error)
	GetAPIKeyRateLimitMutationVersion(ctx context.Context, apiKeyID int64) (int64, error)
	SetAPIKeyRateLimitIfMutationVersion(ctx context.Context, apiKeyID int64, data *domain.APIKeyRateLimitCacheData, expectedVersion int64) (bool, error)
}
