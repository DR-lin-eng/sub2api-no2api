package testutil

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type BillingCacheWorkerStub struct {
	BalanceUpdates      int64 `json:"-" yaml:"-"`
	SubscriptionUpdates int64 `json:"-" yaml:"-"`
}

func (b *BillingCacheWorkerStub) GetUserBalance(ctx context.Context, userID int64) (float64, error) {
	return 0, errors.New("not implemented")
}

func (b *BillingCacheWorkerStub) SetUserBalance(ctx context.Context, userID int64, balance float64) error {
	atomic.AddInt64(&b.BalanceUpdates, 1)
	return nil
}

func (b *BillingCacheWorkerStub) DeductUserBalance(ctx context.Context, userID int64, amount float64) error {
	atomic.AddInt64(&b.BalanceUpdates, 1)
	return nil
}

func (b *BillingCacheWorkerStub) InvalidateUserBalance(ctx context.Context, userID int64) error {
	return nil
}

func (b *BillingCacheWorkerStub) GetSubscriptionCache(ctx context.Context, userID, groupID int64) (*domain.SubscriptionCacheData, error) {
	return nil, errors.New("not implemented")
}

func (b *BillingCacheWorkerStub) SetSubscriptionCache(ctx context.Context, userID, groupID int64, data *domain.SubscriptionCacheData) error {
	atomic.AddInt64(&b.SubscriptionUpdates, 1)
	return nil
}

func (b *BillingCacheWorkerStub) UpdateSubscriptionUsage(ctx context.Context, userID, groupID int64, cost float64) error {
	atomic.AddInt64(&b.SubscriptionUpdates, 1)
	return nil
}

func (b *BillingCacheWorkerStub) InvalidateSubscriptionCache(ctx context.Context, userID, groupID int64) error {
	return nil
}

func (b *BillingCacheWorkerStub) GetAPIKeyRateLimit(ctx context.Context, keyID int64) (*domain.APIKeyRateLimitCacheData, error) {
	return nil, errors.New("not implemented")
}

func (b *BillingCacheWorkerStub) SetAPIKeyRateLimit(ctx context.Context, keyID int64, data *domain.APIKeyRateLimitCacheData) error {
	return nil
}

func (b *BillingCacheWorkerStub) UpdateAPIKeyRateLimitUsage(ctx context.Context, keyID int64, cost float64) error {
	return nil
}

func (b *BillingCacheWorkerStub) InvalidateAPIKeyRateLimit(ctx context.Context, keyID int64) error {
	return nil
}

func (b *BillingCacheWorkerStub) GetUserPlatformQuotaCache(ctx context.Context, userID int64, platform string) (*domain.UserPlatformQuotaCacheEntry, bool, error) {
	return nil, false, nil
}

func (b *BillingCacheWorkerStub) SetUserPlatformQuotaCache(ctx context.Context, userID int64, platform string, entry *domain.UserPlatformQuotaCacheEntry, ttl time.Duration) error {
	return nil
}

func (b *BillingCacheWorkerStub) DeleteUserPlatformQuotaCache(ctx context.Context, userID int64, platform string) error {
	return nil
}

func (b *BillingCacheWorkerStub) IncrUserPlatformQuotaUsageCache(ctx context.Context, userID int64, platform string, cost float64, ttl time.Duration, markDirty bool) error {
	return nil
}

func (b *BillingCacheWorkerStub) PopDirtyUserPlatformQuotaKeys(ctx context.Context, n int) ([]domain.UserPlatformQuotaKey, error) {
	return nil, nil
}

func (b *BillingCacheWorkerStub) ReaddDirtyUserPlatformQuotaKeys(ctx context.Context, keys []domain.UserPlatformQuotaKey) error {
	return nil
}

func (b *BillingCacheWorkerStub) BatchGetUserPlatformQuotaCache(ctx context.Context, keys []domain.UserPlatformQuotaKey) ([]*domain.UserPlatformQuotaCacheEntry, error) {
	return nil, nil
}
