package gateway

import (
	"net/http"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const AnthropicMessagesForeignOAuthReason domain.GatewayFailureReason = "anthropic_messages_foreign_oauth"

// OAuth credentials are valid only for their issuer's native protocol.
// API keys retain their existing multi-protocol compatibility contract.
func AnthropicMessagesCredentialAllowed(account *domain.Account) bool {
	return account == nil || !account.IsOAuth() || account.Platform == domain.PlatformAnthropic
}

func checkAnthropicMessagesCredential(account *domain.Account) error {
	if AnthropicMessagesCredentialAllowed(account) {
		return nil
	}
	return &domain.UpstreamFailoverError{StatusCode: http.StatusBadGateway, Reason: AnthropicMessagesForeignOAuthReason}
}
