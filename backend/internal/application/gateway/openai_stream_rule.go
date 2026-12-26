package gateway

import (
	"context"
	"net/http"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// Use the original failure frame for account policy. The HTTP 200 headers
// describe a successful stream and cannot establish an in-band 429 reset.
func (s *OpenAIGatewayService) applyCompatStreamTerminalAccountError(c *gin.Context, account *domain.Account, payload []byte, model string) bool {
	var state openAIStreamRuleState
	return state.apply(s, c, account, payload, model)
}

func (r *openAIStreamRuleState) apply(s *OpenAIGatewayService, c *gin.Context, account *domain.Account, payload []byte, model string) bool {
	if GetOpsCyberPolicy(c) != nil {
		return false
	}
	if r != nil && r.handled {
		return r.blocked
	}
	if s == nil || s.rateLimitService == nil || account == nil || len(payload) == 0 || !gjson.ValidBytes(payload) ||
		gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(payload) || isOpenAIWorkspaceIPEvent(account, payload) {
		return false
	}
	if _, policy := openAIUpstreamPolicyErrorDetails(payload); policy || isOpenAIStreamDeterministicClientError(payload, extractOpenAISSEErrorMessage(payload)) {
		return false
	}
	status := openAIStreamUpstreamErrorStatus(payload)
	code := gatewayprotocol.OpenAIStreamFailedEventErrorCode(payload)
	if code == "" && gjson.GetBytes(payload, "type").Str == "error" {
		code = strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "code").Str))
	}
	if status == 0 {
		if gatewayprotocol.IsOpenAIUsageLimitReachedError(payload) {
			status = http.StatusTooManyRequests
		}
		switch code {
		case "invalid_api_key", "token_invalidated", "token_revoked", "invalid_token", "authentication_error":
			status = http.StatusUnauthorized
		case "rate_limit_exceeded", "usage_limit_reached":
			status = http.StatusTooManyRequests
		}
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = gatewayprotocol.FirstNonEmptyString(gjson.GetBytes(payload, "model").Str, gjson.GetBytes(payload, "response.model").Str)
	}
	// Ordinary permission denials are request-scoped. Only structured account
	// or credential failures may reach the built-in account policy.
	builtin := status == http.StatusUnauthorized || status == http.StatusTooManyRequests || status == 529 ||
		(status == http.StatusForbidden && (isOpenAIUpstreamAccessStateCode(code) || code == "invalid_api_key" || code == "token_revoked"))
	if !builtin && !account.IsTempUnschedulableEnabled() {
		return false
	}
	if status == 0 {
		status = OpenAIStreamFailedEventSemanticStatus(payload, extractOpenAISSEErrorMessage(payload))
	}
	if !account.ShouldHandleErrorCode(status) {
		return false
	}
	body := openAICapacityShedRuleBody(payload)
	if len(body) == 0 {
		return false
	}
	ctx := context.Background()
	if c != nil && c.Request != nil {
		ctx = c.Request.Context()
	}
	var blocked bool
	if account.IsTempUnschedulableEnabled() && scheduler.TempUnschedRulesApply(account, status, body, model) {
		stateCtx, cancel := gatewayprotocol.OpenAIAccountStateContext(ctx)
		blocked = s.rateLimitService.TryTempUnschedulable(stateCtx, account, status, body, model)
		cancel()
	}
	if !blocked && builtin && s.rateLimitService.HasAccountRepository() {
		blocked = s.handleOpenAIAccountUpstreamError(ctx, account, status, nil, body, model)
	}
	if r != nil {
		r.handled, r.blocked = blocked || builtin, blocked
	}
	return blocked
}

func openAIStreamUpstreamErrorStatus(payload []byte) int {
	for _, path := range [...]string{"response.error.status_code", "response.error.status", "error.status_code", "error.status", "status_code", "status"} {
		if status := int(gjson.GetBytes(payload, path).Int()); status >= 400 && status <= 599 {
			return status
		}
	}
	return 0
}

// An upstream may send error followed by response.failed for one failure.
// Keep the result on this attempt, never on the reused Gin context.
type openAIStreamRuleState struct {
	handled bool
	blocked bool
}
