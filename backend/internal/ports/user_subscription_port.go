package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
)

type UserSubscriptionRepository interface {
	Create(ctx context.Context, sub *domain.UserSubscription) error
	GetByID(ctx context.Context, id int64) (*domain.UserSubscription, error)
	GetByIDForUpdate(ctx context.Context, id int64) (*domain.UserSubscription, error)
	GetByIDIncludeDeleted(ctx context.Context, id int64) (*domain.UserSubscription, error)
	GetByUserIDAndGroupID(ctx context.Context, userID, groupID int64) (*domain.UserSubscription, error)
	GetActiveByUserIDAndGroupID(ctx context.Context, userID, groupID int64) (*domain.UserSubscription, error)
	Update(ctx context.Context, sub *domain.UserSubscription) error
	Delete(ctx context.Context, id int64) error
	Restore(ctx context.Context, subscriptionID int64, restoredStatus string) (*domain.UserSubscription, error)

	ListByUserID(ctx context.Context, userID int64) ([]domain.UserSubscription, error)
	ListActiveByUserID(ctx context.Context, userID int64) ([]domain.UserSubscription, error)
	ListByGroupID(ctx context.Context, groupID int64, params pagination.PaginationParams) ([]domain.UserSubscription, *pagination.PaginationResult, error)
	List(ctx context.Context, params pagination.PaginationParams, filter domain.UserSubscriptionListFilter) ([]domain.UserSubscription, *pagination.PaginationResult, error)

	ExistsByUserIDAndGroupID(ctx context.Context, userID, groupID int64) (bool, error)
	ExistsActiveByUserIDAndGroupID(ctx context.Context, userID, groupID int64) (bool, error)
	ExtendExpiry(ctx context.Context, subscriptionID int64, newExpiresAt time.Time) error
	UpdateStatus(ctx context.Context, subscriptionID int64, status string) error
	UpdateNotes(ctx context.Context, subscriptionID int64, notes string) error

	ActivateWindows(ctx context.Context, id int64, dailyStart, periodicStart time.Time) error
	ResetUsageWindows(ctx context.Context, id int64, resetDaily, resetWeekly, resetMonthly bool, dailyStart, periodicStart time.Time) error
	ResetDailyUsage(ctx context.Context, id int64, expectedWindowStart *time.Time, newWindowStart time.Time) error
	ResetWeeklyUsage(ctx context.Context, id int64, expectedWindowStart *time.Time, newWindowStart time.Time) error
	ResetMonthlyUsage(ctx context.Context, id int64, expectedWindowStart *time.Time, newWindowStart time.Time) error
	IncrementUsage(ctx context.Context, id int64, costUSD float64) error

	BatchUpdateExpiredStatus(ctx context.Context) (int64, error)
}

// OwnedUserSubscriptionRepository supports ownership checks in the query
// itself for user-facing, ID-addressed subscription endpoints.
type OwnedUserSubscriptionRepository interface {
	GetByIDAndUserID(ctx context.Context, id, userID int64) (*domain.UserSubscription, error)
}
