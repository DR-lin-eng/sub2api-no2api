package accounts

import (
	"context"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

func SetAccountSchedulableWithReason(
	ctx context.Context,
	repo ports.AccountRepository,
	id int64,
	schedulable bool,
	reason string,
) error {
	return gatewayprotocol.SetAccountSchedulableWithReasonAndAutoEnable(ctx, repo, id, schedulable, reason, "", nil)
}
