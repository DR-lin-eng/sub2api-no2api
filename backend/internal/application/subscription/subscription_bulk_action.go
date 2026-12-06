package subscription

import (
	"context"
	"errors"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

// MaxBulkSubscriptionActions bounds one bulk request so it fits the handler's execution window.
const MaxBulkSubscriptionActions = 100

const (
	BulkSubscriptionActionExtend     = "extend"
	BulkSubscriptionActionResetQuota = "reset_quota"
	BulkSubscriptionActionRevoke     = "revoke"
	BulkSubscriptionActionRestore    = "restore"
)

// BulkSubscriptionActionInput applies one operation to a bounded set of subscriptions.
type BulkSubscriptionActionInput struct {
	SubscriptionIDs []int64 `json:"subscription_ids"`
	Action          string  `json:"action"`
	Days            int     `json:"days,omitempty"`
	Daily           bool    `json:"daily,omitempty"`
	Weekly          bool    `json:"weekly,omitempty"`
	Monthly         bool    `json:"monthly,omitempty"`
	OperationID     string  `json:"-"`
}

// Validate checks the whole request before any subscription changes.
func (input *BulkSubscriptionActionInput) Validate() error {
	if input == nil {
		return domain.ErrSubscriptionNilInput
	}
	if len(input.SubscriptionIDs) == 0 || len(input.SubscriptionIDs) > MaxBulkSubscriptionActions {
		return infraerrors.BadRequest("INVALID_BULK_SUBSCRIPTIONS", "subscription_ids must contain between 1 and 100 IDs")
	}
	for _, id := range input.SubscriptionIDs {
		if id <= 0 {
			return infraerrors.BadRequest("INVALID_SUBSCRIPTION_ID", "subscription IDs must be positive")
		}
	}
	switch input.Action {
	case BulkSubscriptionActionExtend:
		if input.Days == 0 || input.Days < -domain.MaxValidityDays || input.Days > domain.MaxValidityDays {
			return infraerrors.BadRequest("INVALID_ADJUSTMENT_DAYS", "days must be nonzero and between -36500 and 36500")
		}
	case BulkSubscriptionActionResetQuota:
		if !input.Daily && !input.Weekly && !input.Monthly {
			return domain.ErrInvalidInput
		}
	case BulkSubscriptionActionRevoke, BulkSubscriptionActionRestore:
	default:
		return infraerrors.BadRequest("INVALID_SUBSCRIPTION_ACTION", "action must be extend, reset_quota, revoke, or restore")
	}
	return nil
}

type BulkSubscriptionActionItemResult struct {
	SubscriptionID int64  `json:"subscription_id"`
	Success        bool   `json:"success"`
	Error          string `json:"error,omitempty"`
}

type BulkSubscriptionActionResult struct {
	SuccessCount int                                `json:"success_count"`
	FailedCount  int                                `json:"failed_count"`
	Results      []BulkSubscriptionActionItemResult `json:"results"`
}

type bulkSubscriptionActionReceiptRepository interface {
	// ClaimBulkActionItem records an item in the transaction that applies it.
	// A duplicate means that the same item's change was already committed.
	ClaimBulkActionItem(ctx context.Context, operationID string, subscriptionID int64) (bool, error)
}

// BulkSubscriptionAction runs each subscription in its own transaction, keeps input
// order, and executes duplicate IDs once. Item failures stay in the result so the
// committed part of a partially successful batch is reported, not rolled back.
func (s *SubscriptionService) BulkSubscriptionAction(ctx context.Context, input *BulkSubscriptionActionInput) (*BulkSubscriptionActionResult, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}
	var receipts bulkSubscriptionActionReceiptRepository
	if input.OperationID != "" {
		var ok bool
		receipts, ok = s.userSubRepo.(bulkSubscriptionActionReceiptRepository)
		if !ok {
			return nil, domain.ErrIdempotencyStoreUnavail
		}
	}
	result := &BulkSubscriptionActionResult{
		Results: make([]BulkSubscriptionActionItemResult, 0, len(input.SubscriptionIDs)),
	}
	seen := make(map[int64]struct{}, len(input.SubscriptionIDs))
	for _, id := range input.SubscriptionIDs {
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		err := ctx.Err()
		if err == nil {
			var changed *domain.UserSubscription
			err = s.withSubscriptionUpdateTx(ctx, func(txCtx context.Context) error {
				if receipts != nil {
					claimed, err := receipts.ClaimBulkActionItem(txCtx, input.OperationID, id)
					if err != nil || !claimed {
						return err
					}
				}
				var mutationErr error
				changed, mutationErr = s.applyBulkSubscriptionAction(txCtx, id, input)
				return mutationErr
			})
			if err == nil && changed != nil {
				// Readers may have refilled caches with the old row while the
				// transaction was open; invalidate again after commit.
				_ = s.InvalidateSubscriptionCaches(changed.UserID, changed.GroupID)
			}
		}
		item := BulkSubscriptionActionItemResult{SubscriptionID: id, Success: err == nil}
		if err != nil {
			result.FailedCount++
			switch {
			case errors.Is(err, context.Canceled):
				item.Error = context.Canceled.Error()
			case errors.Is(err, context.DeadlineExceeded):
				item.Error = context.DeadlineExceeded.Error()
			default:
				item.Error = infraerrors.Message(err)
			}
		} else {
			result.SuccessCount++
		}
		result.Results = append(result.Results, item)
	}
	return result, nil
}

func (s *SubscriptionService) applyBulkSubscriptionAction(ctx context.Context, id int64, input *BulkSubscriptionActionInput) (*domain.UserSubscription, error) {
	switch input.Action {
	case BulkSubscriptionActionExtend:
		return s.ExtendSubscription(ctx, id, input.Days)
	case BulkSubscriptionActionResetQuota:
		return s.AdminResetQuota(ctx, id, input.Daily, input.Weekly, input.Monthly)
	case BulkSubscriptionActionRevoke:
		sub, err := s.userSubRepo.GetByID(ctx, id)
		if err != nil {
			return nil, err
		}
		return sub, s.RevokeSubscription(ctx, id)
	case BulkSubscriptionActionRestore:
		return s.RestoreSubscription(ctx, id)
	}
	return nil, domain.ErrInvalidInput
}
