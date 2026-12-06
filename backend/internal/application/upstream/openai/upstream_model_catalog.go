package openai

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
)

type UpstreamModelCatalogRepository interface {
	UpdateUpstreamModelCatalog(context.Context, *domain.Account, *modelcatalog.Snapshot) error
}

type upstreamModelCatalogFetcher interface {
	FetchUpstreamModelCatalog(context.Context, *domain.Account) (*modelcatalog.Catalog, error)
}
