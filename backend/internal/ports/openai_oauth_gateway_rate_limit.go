package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// OpenAIOAuthGatewayRateLimitCache stores one cluster-wide bucket per account.
// Every account uses the same global RPM/burst settings, while the state must
// not be partitioned by model or application instance.
type OpenAIOAuthGatewayRateLimitCache interface {
	AdmitOpenAIOAuthGatewayRequest(ctx context.Context, accountID int64, requestKey string, rpm, burst int) (domain.OpenAIOAuthGatewayRateLimitDecision, error)
}
