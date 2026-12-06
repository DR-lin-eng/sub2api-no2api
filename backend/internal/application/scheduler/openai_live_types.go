package scheduler

import (
	"context"
	"errors"
)

var (
	ErrLiveUnavailable       = errors.New("live is unavailable")
	ErrLiveConcurrencyFull   = errors.New("live concurrency is full")
	ErrLiveCallNotFound      = errors.New("live call not found")
	ErrLiveIdentityMismatch  = errors.New("live call identity mismatch")
	ErrLiveControllerChanged = errors.New("live controller changed")
)

// LiveConcurrencyReplacements identifies the short-lived request slots held
// while a Live lease is installed. Each allowance is scoped independently so
// standalone user/API-key slots are never mistaken for Redis-backed slots.
type LiveConcurrencyReplacements struct {
	Account bool
	User    bool
	APIKey  bool
}

type LiveConcurrencyCache interface {
	AcquireLiveLease(
		ctx context.Context,
		accountID int64,
		accountMax int,
		userID int64,
		userMax int,
		apiKeyID int64,
		apiKeyMax int,
		leaseID string,
		replacements LiveConcurrencyReplacements,
	) (bool, error)
	RefreshLiveLease(ctx context.Context, accountID, userID, apiKeyID int64, leaseID string) (bool, error)
	ReleaseLiveLease(ctx context.Context, accountID, userID, apiKeyID int64, leaseID string) error
}
