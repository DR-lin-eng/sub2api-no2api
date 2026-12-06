package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type TokenCacheInvalidator interface {
	InvalidateToken(ctx context.Context, account *domain.Account) error
}
