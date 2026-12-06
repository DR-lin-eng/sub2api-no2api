package ports

import (
	"context"
)

type Oauth401AccountDeletionRepository interface {
	DeleteOAuthAccountIfCredentialsUnchanged(context.Context, int64, map[string]any) ([]int64, bool, error)
}
