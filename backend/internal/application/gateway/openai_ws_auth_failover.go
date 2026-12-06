package gateway

import (
	"context"
	"errors"
	"strings"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// newOpenAIWSDialAuthFailover converts an upstream WS 401/403 handshake into
// the same account-failover contract used by HTTP inference. It deliberately
// does not expose the dialer's transport error, which can otherwise be written
// as JSON before the outer streaming handler emits response.failed.
func (s *OpenAIGatewayService) newOpenAIWSDialAuthFailover(
	ctx context.Context,
	account *domain.Account,
	canonicalModel string,
	wsErr error,
) *domain.UpstreamFailoverError {
	if wsErr == nil {
		return nil
	}
	var fallbackErr *openaiws.OpenAIWSFallbackError
	var dialErr *openaiws.OpenAIWSDialError
	if errors.As(wsErr, &fallbackErr) && fallbackErr != nil {
		if strings.TrimPrefix(strings.TrimSpace(fallbackErr.Reason), "prewarm_") != "auth_failed" {
			return nil
		}
		if !errors.As(fallbackErr.Err, &dialErr) || dialErr == nil {
			return nil
		}
	} else if !errors.As(wsErr, &dialErr) || dialErr == nil {
		return nil
	}
	statusCode := openaiws.OpenAIWSDialAuthStatus(wsErr)
	if statusCode == 0 {
		return nil
	}

	responseBody := append([]byte(nil), dialErr.ResponseBody...)
	if len(responseBody) == 0 {
		responseBody = []byte(`{"error":{"type":"upstream_error","message":"Upstream websocket authentication failed"}}`)
	}
	// Agent Identity owns its own task recovery/disable policy. A generic WS 401
	// must not accidentally run the OAuth token-invalid policy against it.
	if account != nil && !account.IsOpenAIAgentIdentity() {
		s.handleOpenAIAccountUpstreamError(
			ctx,
			account,
			statusCode,
			dialErr.ResponseHeaders,
			responseBody,
			canonicalModel,
		)
	}

	safeBody, marshalErr := gatewayprotocol.MarshalOpenAIUpstreamJSON(map[string]any{
		"error": map[string]any{
			"type":    "upstream_error",
			"message": openaiws.OpenAIWSAuthenticationFailureClientMessage,
		},
	})
	if marshalErr != nil {
		safeBody = []byte(`{"error":{"type":"upstream_error","message":"Upstream websocket authentication failed"}}`)
	}
	return &domain.UpstreamFailoverError{
		StatusCode:        statusCode,
		ResponseBody:      safeBody,
		ResponseHeaders:   openaiws.CloneHeader(dialErr.ResponseHeaders),
		Scope:             domain.GatewayFailureScopeAccount,
		NextAccountAction: domain.NextAccountRetry,
	}
}
