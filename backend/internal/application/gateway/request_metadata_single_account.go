package gateway

import (
	"context"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
)

func (s *GatewayService) WithSingleAntigravityAccountGroupProbe(ctx context.Context, groupID *int64) context.Context {
	var probeGroupID *int64
	if groupID != nil {
		id := *groupID
		probeGroupID = &id
	}
	return gatewayprotocol.WithSingleAccountRetryProbe(ctx, func(probeCtx context.Context) bool {
		return s.IsSingleAntigravityAccountGroup(probeCtx, probeGroupID)
	})
}
