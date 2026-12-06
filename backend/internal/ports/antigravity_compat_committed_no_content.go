package ports

import (
	"context"
)

// StickySessionCompareAndDeleteCache atomically deletes a sticky binding only
// while it still points at accountID, so a binding rebound by a concurrent
// request is never removed.
type StickySessionCompareAndDeleteCache interface {
	DeleteSessionAccountIDIfBound(ctx context.Context, groupID int64, sessionHash string, accountID int64) (bool, error)
}
