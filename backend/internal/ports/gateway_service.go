package ports

import (
	"context"
	"time"
)

// StickySessionCASCache is implemented by Redis-backed GatewayCache backends
// to atomically bind or refresh sticky sessions without clobbering concurrent rebinds.
type StickySessionCASCache interface {
	CompareAndSetSessionAccountID(ctx context.Context, groupID int64, sessionHash string, accountID int64, failedOverAccountIDs []int64, ttl time.Duration) (bool, error)
}

type GatewayBillingCache interface {
	BalanceBelowEligibilityThreshold(float64) bool
	GetUserBalance(context.Context, int64) (float64, error)
	HasUserPlatformQuotaLimit(ctx context.Context, userID int64, platform string) bool
	IncrementDurableUserPlatformQuotaUsage(userID int64, platform string, cost float64)
	IncrementUserPlatformQuotaUsage(int64, string, float64)
	InvalidateAPIKeyRateLimit(ctx context.Context, keyID int64) error
	InvalidateUserBalance(ctx context.Context, userID int64) error
	QueueDeductBalance(int64, float64)
	QueueUpdateAPIKeyRateLimitUsage(int64, float64)
	QueueUpdateSubscriptionUsage(int64, int64, float64)
}

// StickySessionReservationCache only claims absent keys. An active binding
// stays untouched until its replacement has actually served a request.
type StickySessionReservationCache interface {
	ReserveSessionAccountID(ctx context.Context, groupID int64, sessionHash string, accountID int64, ttl time.Duration) (bool, error)
	ReleaseReservedSessionAccountID(ctx context.Context, groupID int64, sessionHash string, accountID int64, ttl time.Duration) error
}
