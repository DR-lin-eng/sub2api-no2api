package refresh

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/google/wire"
)

// ProvideOAuthRefreshAPI creates OAuthRefreshAPI with the default lock TTL.
func ProvideOAuthRefreshAPI(accountRepo ports.AccountRepository, tokenCache ports.GeminiTokenCache) *OAuthRefreshAPI {
	return NewOAuthRefreshAPI(accountRepo, tokenCache)
}

var ProviderSet = wire.NewSet(ProvideOAuthRefreshAPI)
