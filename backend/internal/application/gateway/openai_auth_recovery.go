package gateway

import (
	"context"
	"errors"
	"net/http"
	"strings"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// An empty token leaves an unsuccessful refresh to the original upstream-error
// policy. A changed principal is different: stop the current attempt before it
// can replay a turn prepared for the previous account/user.
func (s *OpenAIGatewayService) tryRefreshOpenAIRequestToken(ctx context.Context, account *domain.Account) (string, error) {
	if err := gatewayOptionalOpenAITokenProvider(s.openAITokenProvider).RefreshAfterUnauthorized(ctx, account); err != nil {
		if isOpenAIOAuthPrincipalChangedError(err) {
			return "", err
		}
		return "", nil
	}
	token, _, err := s.GetAccessToken(ctx, account)
	return token, err
}

// shouldRefreshOpenAIOAuth401 identifies an authentication response that may
// be caused by an early access-token expiry. A generic 401/Unauthorized body
// does not prove permanent revocation; give the refresh token one bounded
// attempt before applying the existing account failure policy.
//
// Explicit revocation, disabled-account and API-key-style codes remain
// terminal. A missing refresh token also remains terminal because the account
// cannot recover without user interaction.
func shouldRefreshOpenAIOAuth401(account *domain.Account, statusCode int, responseBody []byte) bool {
	if statusCode != http.StatusUnauthorized || account == nil ||
		!account.IsOpenAIOAuth() || account.IsOpenAIPersonalAccessToken() ||
		strings.TrimSpace(account.GetOpenAIRefreshToken()) == "" {
		return false
	}

	switch strings.ToLower(strings.TrimSpace(gatewayprotocol.ExtractUpstreamErrorCode(responseBody))) {
	case "token_revoked", "token_invalidated", "invalid_api_key", "account_deactivated", "account_disabled", "organization_deactivated", "invalid_grant", "invalid_refresh_token", "refresh_token_reused", "refresh_token_invalidated":
		return false
	default:
		return true
	}
}

func isOpenAIWSDialAuthRecoveryCandidate(err error, account *domain.Account) bool {
	var dialErr *openaiws.OpenAIWSDialError
	if !errors.As(err, &dialErr) || dialErr == nil {
		return false
	}
	return shouldRefreshOpenAIOAuth401(account, dialErr.StatusCode, dialErr.ResponseBody)
}

func isOpenAIWSTokenAuthRecoveryCandidate(payload []byte, account *domain.Account) bool {
	codeRaw, typeRaw, messageRaw := openaiws.ParseOpenAIWSErrorEventFields(payload)
	code := strings.ToLower(strings.TrimSpace(codeRaw))
	typeName := strings.ToLower(strings.TrimSpace(typeRaw))
	message := strings.ToLower(strings.TrimSpace(messageRaw))
	statusCode := openaiws.OpenAIWSErrorHTTPStatusFromRaw(codeRaw, typeRaw)
	if code == "token_expired" {
		statusCode = http.StatusUnauthorized
	} else if statusCode != http.StatusUnauthorized &&
		!strings.Contains(typeName, "authentication") &&
		!strings.Contains(code, "unauthorized") &&
		!strings.Contains(message, "unauthorized") &&
		!strings.Contains(message, "authentication") {
		return false
	} else if statusCode != http.StatusUnauthorized {
		statusCode = http.StatusUnauthorized
	}
	return shouldRefreshOpenAIOAuth401(account, statusCode, payload)
}
