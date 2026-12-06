package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// OAuth2ProviderStore is the distributed, one-time grant store. Implementations
// must make ConsumeAuthorizationCode atomic across application instances.
type OAuth2ProviderStore interface {
	StoreAuthorizationCode(ctx context.Context, hash string, data *domain.OAuth2AuthorizationCodeData, ttl time.Duration) error
	ConsumeAuthorizationCode(ctx context.Context, hash string) (*domain.OAuth2AuthorizationCodeData, error)
	StoreAccessToken(ctx context.Context, hash string, data *domain.OAuth2AccessTokenData, ttl time.Duration) error
	GetAccessToken(ctx context.Context, hash string) (*domain.OAuth2AccessTokenData, error)
	DeleteAccessToken(ctx context.Context, hash string) error
}
