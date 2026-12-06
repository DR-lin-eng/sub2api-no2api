package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type PriorityAdmissionCache interface {
	AcquirePriorityAccountSlot(ctx context.Context, request domain.PriorityAccountAdmissionRequest) (domain.PriorityAccountAdmissionStatus, error)
	CancelPriorityAccountWait(ctx context.Context, accountID int64, requestID string) error
	AcquirePriorityUserSlot(ctx context.Context, request domain.PriorityUserAdmissionRequest) (domain.PriorityAccountAdmissionStatus, error)
	CancelPriorityUserWait(ctx context.Context, userID int64, requestID string) error
}
