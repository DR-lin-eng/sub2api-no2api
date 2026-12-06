package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/lenovoattribution"
)

// OpenAILenovoAttributionRepository provides account/credential/state CAS. The
// reservation is durable before any network request, so replicas and restarts
// share the installation UUID, response result, cooldown and in-flight lease.
type OpenAILenovoAttributionRepository interface {
	CompareAndSwapOpenAILenovoAttribution(context.Context, *domain.Account, any, *lenovoattribution.State) (bool, error)
}
