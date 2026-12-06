package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type OpsIngressRejectRepository interface {
	BatchUpsertIngressRejects(ctx context.Context, items []*domain.OpsIngressRejectAggregate) error
	ListIngressRejects(ctx context.Context, filter *domain.OpsIngressRejectFilter) (*domain.OpsIngressRejectList, error)
}
