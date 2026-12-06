package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// quotaDirtyCache 是 flusher 依赖的窄接口（来自 BillingCache）。
type QuotaDirtyCache interface {
	PopDirtyUserPlatformQuotaKeys(ctx context.Context, n int) ([]domain.UserPlatformQuotaKey, error)
	ReaddDirtyUserPlatformQuotaKeys(ctx context.Context, keys []domain.UserPlatformQuotaKey) error
	BatchGetUserPlatformQuotaCache(ctx context.Context, keys []domain.UserPlatformQuotaKey) ([]*domain.UserPlatformQuotaCacheEntry, error)
}
