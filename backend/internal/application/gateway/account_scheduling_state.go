package gateway

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
)

// AccountSchedulingStateReader avoids hydrating groups, proxies, and complete
// credentials when the scheduling cache cannot answer a wait revalidation.
type AccountSchedulingStateReader interface {
	GetAccountSchedulingState(ctx context.Context, accountID int64) (scheduler.AccountSchedulingState, error)
}
