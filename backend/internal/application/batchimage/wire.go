package batchimage

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/google/wire"
)

func ProvideBatchImageModelPricingResolver(resolver ModelPricingReader) *BatchImageModelPricingResolver {
	return &BatchImageModelPricingResolver{Resolver: resolver}
}

func ProvideBatchImageCleanupService(repo ports.BatchImageRepository, accountRepo ports.AccountRepository, cfg *config.Config) *BatchImageCleanupService {
	svc := NewBatchImageCleanupService(repo, accountRepo, cfg)
	svc.Start()
	return svc
}

var ProviderSet = wire.NewSet(ProvideBatchImageModelPricingResolver, NewBatchImagePublicService, NewBatchImageDownloadService, ProvideBatchImageCleanupService, ProvideBatchImageWorkerRuntime)
