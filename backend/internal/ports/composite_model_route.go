package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type CompositeModelRouteRepository interface {
	ListByGroup(ctx context.Context, groupID int64, includeDisabled bool) ([]domain.CompositeModelRoute, error)
	Create(ctx context.Context, route *domain.CompositeModelRoute) error
	Update(ctx context.Context, route *domain.CompositeModelRoute) error
	Delete(ctx context.Context, id int64) error
	DeleteByGroup(ctx context.Context, groupID int64) error
}
