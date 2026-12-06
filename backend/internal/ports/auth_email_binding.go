package ports

import (
	"context"
)

// emailIdentityAliasGuardRepository is implemented by the transactional user
// repository. It is optional so lightweight service test doubles retain the
// existing contract while production wiring gets the atomic guard.
type EmailIdentityAliasGuardRepository interface {
	UpdateEmailWithAliasGuard(ctx context.Context, userID int64, email string, passwordHash string) error
}
