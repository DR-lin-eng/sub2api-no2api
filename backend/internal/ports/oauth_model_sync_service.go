package ports

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// OAuthModelSyncAccountRepository is the deliberately small persistence port
// needed by the background capability synchronizer. Keeping it narrower than
// AccountRepository makes the worker easy to exercise without coupling tests
// to unrelated account CRUD methods.
type OAuthModelSyncAccountRepository interface {
	ListByPlatform(ctx context.Context, platform string) ([]domain.Account, error)
	UpdateExtra(ctx context.Context, id int64, updates map[string]any) error
}
