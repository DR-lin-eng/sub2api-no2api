package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

// PromoCodeRepository 优惠码仓储接口
type PromoCodeRepository interface {
	// 基础 CRUD
	Create(ctx context.Context, code *domain.PromoCode) error
	GetByID(ctx context.Context, id int64) (*domain.PromoCode, error)
	GetByCode(ctx context.Context, code string) (*domain.PromoCode, error)
	GetByCodeForUpdate(ctx context.Context, code string) (*domain.PromoCode, error) // 带行锁的查询，用于并发控制
	Update(ctx context.Context, code *domain.PromoCode) error
	Delete(ctx context.Context, id int64) error

	// 列表查询
	List(ctx context.Context, params pagination.PaginationParams) ([]domain.PromoCode, *pagination.PaginationResult, error)
	ListWithFilters(ctx context.Context, params pagination.PaginationParams, status, search string) ([]domain.PromoCode, *pagination.PaginationResult, error)

	// 使用记录
	CreateUsage(ctx context.Context, usage *domain.PromoCodeUsage) error
	GetUsageByPromoCodeAndUser(ctx context.Context, promoCodeID, userID int64) (*domain.PromoCodeUsage, error)
	ListUsagesByPromoCode(ctx context.Context, promoCodeID int64, params pagination.PaginationParams) ([]domain.PromoCodeUsage, *pagination.PaginationResult, error)

	// 计数操作
	IncrementUsedCount(ctx context.Context, id int64) error
}
