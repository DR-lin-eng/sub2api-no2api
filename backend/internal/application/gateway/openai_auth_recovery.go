package gateway

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/gin-gonic/gin"
)

// A transport retry or WS -> HTTP fallback must not replenish the same
// credential owner's refresh budget. Only a recoverable 401 enters here.
// Record the attempt before calling the provider, even if refresh then fails.
func (s *OpenAIGatewayService) refreshOpenAIAfter401(ctx context.Context, c *gin.Context, account *domain.Account, stage string) (bool, error) {
	if err := checkOpenAIDispatch(ctx); err != nil {
		return false, err
	}
	if c != nil {
		key := "openai_oauth_401_attempt:" + strconv.FormatInt(OpenAIOAuthGatewayRateLimitAccountID(account), 10)
		if c.GetBool(key) {
			return false, nil
		}
		c.Set(key, true)
		ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
			Platform: account.Platform, AccountID: account.ID, UpstreamStatusCode: http.StatusUnauthorized,
			Kind: "auth_retry", Stage: stage, Passthrough: stage == "http_passthrough",
			Message: "Attempting OpenAI OAuth refresh after unauthorized response",
		})
	}
	err := gatewayOptionalOpenAITokenProvider(s.openAITokenProvider).RefreshAfterUnauthorized(ctx, account)
	if ctxErr := checkOpenAIDispatch(ctx); ctxErr != nil {
		return false, ctxErr
	}
	if isOpenAIOAuthPrincipalChangedError(err) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false, err
	}
	if err != nil {
		if failure := openAIRefreshFailure(err); failure != nil {
			return false, failure
		}
	}
	return err == nil, nil
}

// An unavailable issuer, a failed local credential check or a policy denial
// cannot confirm that the original model 401 was a revoked credential.
func openAIRefreshFailure(err error) *domain.UpstreamFailoverError {
	var app *infraerrors.ApplicationError
	status := http.StatusBadGateway
	delay := gatewayprotocol.OpenAIAuthRetryAfter(err)
	headers := make(http.Header)
	if delay > 0 {
		headers.Set("Retry-After", strconv.Itoa(int(delay/time.Second)))
	}
	switch {
	case errors.Is(err, domain.ErrOAuthRefreshAccountStateChanged), errors.Is(err, domain.ErrOAuthRefreshAccountRereadFailed),
		errors.Is(err, domain.ErrOAuthRefreshCredentialPersist):
		// No upstream confirmation is available for the current credential.
	case errors.As(err, &app) && app != nil:
		switch app.Reason {
		case "OPENAI_OAUTH_TOKEN_REFRESH_FAILED", "OPENAI_SIWC_TOKEN_FAILED":
			upstream, code := gatewayprotocol.OpenAIRefreshRejection(err)
			if upstream == http.StatusUnauthorized && code == "ip_not_authorized" {
				return newOpenAIWorkspaceIPFailure(headers)
			}
			if gatewayprotocol.IsOpenAIRefreshTemporary(err) {
				status = upstream
			} else if upstream >= 400 && upstream < 500 {
				return nil
			}
		case "OPENAI_OAUTH_REQUEST_FAILED", "OPENAI_OAUTH_PROXY_REQUIRED", "OPENAI_OAUTH_CLIENT_INIT_FAILED", "OPENAI_SIWC_GRANT_INVALID":
		default:
			return nil
		}
	default:
		return nil
	}
	return &domain.UpstreamFailoverError{
		StatusCode: status, ResponseHeaders: headers, UpstreamRetryAfter: delay,
		Scope: domain.GatewayFailureScopeRequest, Reason: "openai_oauth_refresh_unavailable",
		NextAccountAction: domain.NextAccountStop,
		ResponseBody:      []byte(`{"error":{"type":"upstream_error","message":"OpenAI OAuth refresh is temporarily unavailable"}}`),
	}
}

// An empty token leaves an unsuccessful refresh to the original upstream-error
// policy. A changed principal is different: stop the current attempt before it
// can replay a turn prepared for the previous account/user.
func (s *OpenAIGatewayService) tryRefreshOpenAIRequestToken(ctx context.Context, c *gin.Context, account *domain.Account, stage string) (string, error) {
	if refreshed, err := s.refreshOpenAIAfter401(ctx, c, account, stage); !refreshed {
		return "", err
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
		!account.IsOpenAIOAuth() || account.IsOpenAIPersonalAccessToken() || account.IsOpenAIAgentIdentity() ||
		strings.TrimSpace(account.GetOpenAIRefreshToken()) == "" ||
		gatewayprotocol.IsOpenAIWorkspaceIPDenied(account, statusCode, responseBody) {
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
	if status := openAIWSEventStatus(payload); status > 0 && status != http.StatusUnauthorized {
		return false
	}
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
