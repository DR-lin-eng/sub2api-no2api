package gateway

import (
	"net/http"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func SetAnthropicAPIKeyAuthHeader(header http.Header, account *domain.Account, token string) {
	if account.GetAnthropicAPIKeyAuthScheme() == domain.AnthropicAPIKeyAuthSchemeAuthorizationBearer {
		header.Set("Authorization", "Bearer "+token)
		return
	}
	header.Set("x-api-key", token)
}
