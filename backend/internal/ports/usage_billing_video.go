package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// VideoBalanceHoldRepository owns each hold's funds, terminal state and billing
// effects in a single transaction. It is optional on the ordinary billing port;
// unrelated gateways and test doubles do not need video persistence methods.
type VideoBalanceHoldRepository interface {
	ReserveVideoBalance(context.Context, *domain.BalanceHoldRecord) (*domain.BalanceHoldRecord, error)
	CaptureVideoBalance(context.Context, *domain.VideoBalanceCapture) (*domain.VideoBalanceCaptureResult, error)
	ReleaseVideoBalance(context.Context, *domain.BalanceHoldRecord) (*domain.BalanceHoldRecord, error)
	BindBalanceHoldUpstreamRequest(context.Context, string, string, int64) error
	GetBalanceHoldByUpstreamRequestID(context.Context, string) (*domain.BalanceHoldRecord, error)
	ListExpiredBalanceHolds(context.Context, time.Time, int) ([]*domain.BalanceHoldRecord, error)
}
