package gateway

import (
	"bytes"
	"context"
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// A request can contain many historical tool results. Only a new tool
// result at the end of the input makes this a tool continuation.
func openAIToolResultTurn(body []byte) bool {
	if !bytes.Contains(body, []byte("_output")) {
		return false
	}
	input := gjson.Get(gatewayprotocol.RequestJSONReadOnlyString(body), "input")
	last := input
	if input.IsArray() {
		input.ForEach(func(_, item gjson.Result) bool {
			last = item
			return true
		})
	}
	return gatewayprotocol.IsCodexToolCallOutputItemType(last.Get("type").Str) &&
		strings.TrimSpace(last.Get("call_id").Str) != ""
}

// Check the entire result set, including parallel calls. An item_reference
// alone cannot act as the call on a new upstream connection.
func openAICompleteToolResultRequest(body []byte) bool {
	if !openAIToolResultTurn(body) || !openaiws.OpenAIWSHTTPReplaySafeBody(body) {
		return false
	}
	pending := make(map[string]string)
	done := make(map[string]bool)
	valid := true
	gjson.Get(gatewayprotocol.RequestJSONReadOnlyString(body), "input").ForEach(func(_, item gjson.Result) bool {
		kind := item.Get("type").Str
		id := strings.TrimSpace(item.Get("call_id").Str)
		switch {
		case gatewayprotocol.IsCodexToolCallContextItemType(kind):
			valid = id != "" && !done[id] && pending[id] == ""
			pending[id] = kind
		case gatewayprotocol.IsCodexToolCallOutputItemType(kind):
			call := pending[id]
			valid = id != "" && call != "" && !done[id] && item.Get("output").Exists()
			switch kind {
			case "function_call_output":
				valid = valid && (call == "function_call" || call == "local_shell_call" || call == "tool_call")
			case "tool_search_output":
				valid = valid && call == "tool_search_call"
			default:
				valid = valid && kind == call+"_output"
			}
			delete(pending, id)
			done[id] = true
		}
		return valid
	})
	return valid && len(done) > 0 && len(pending) == 0
}

// A chained gateway can already have projected the provider error into
// server_error/upstream_unavailable. Do not match prompt or tool output text.
func openAIToolResultTransientFailure(payload []byte) bool {
	if !gjson.ValidBytes(payload) || !gjson.ParseBytes(payload).IsObject() {
		return false
	}
	switch gjson.GetBytes(payload, "type").Str {
	case "", "error", "response.failed":
	default:
		return false
	}
	if !gjson.GetBytes(payload, "error").IsObject() && !gjson.GetBytes(payload, "response.error").IsObject() &&
		gjson.GetBytes(payload, "type").Str != "error" {
		return false
	}
	code, kind, message := openaiws.ParseOpenAIWSErrorEventFields(payload)
	switch strings.ToLower(code) {
	case "", "server_error", "upstream_error", "upstream_unavailable", "server_is_overloaded", "slow_down", "internal_error":
	default:
		return false
	}
	if !gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(payload) {
		switch strings.ToLower(kind) {
		case "", "server_error", "upstream_error", "api_error", "service_unavailable_error":
		default:
			return false
		}
		if !strings.EqualFold(message, openAIReplayUnsafeTransientFailureMessage) {
			return false
		}
	}
	if _, policy := openAIUpstreamPolicyErrorDetails(payload); policy ||
		gatewayprotocol.IsOpenAIContextWindowError(message, payload) || openAIResponseFailureReportsUsage(payload) ||
		openAIJSONFailureHasSemanticOutput(payload) {
		return false
	}
	switch openAIWSEventStatus(payload) {
	case 0, 200, 400, 429, 500, 502, 503, 504, 529:
		return true
	}
	return false
}

func openAIToolResultRetryAllowed(c *gin.Context, account *domain.Account) bool {
	return account != nil && account.IsOpenAI() && c != nil && c.Request != nil && c.Request.Context().Err() == nil &&
		!isDistillationGroupRequest(c, account) && !codexContinuationRecoveryForbidden(c) && !codexContinuationRequiresExactConnection(c)
}

// Use the existing handler's bounded backoff, slot release and account
// selection. The original error remains available for monitoring.
func (s *OpenAIGatewayService) toolResultFailover(ctx context.Context, c *gin.Context, account *domain.Account, headers http.Header, payload []byte, model string) *domain.UpstreamFailoverError {
	message := extractOpenAISSEErrorMessage(payload)
	failure := openaiws.NewOpenAIWSOverloadFailoverError(headers, payload, message)
	failure.Reason = domain.OpenAICapacityShedReason
	if s.applyOpenAICapacityModelCooldown(ctx, account, http.StatusServiceUnavailable, payload, model) {
		failure.RetryableOnSameAccount = false
	}
	s.recordOpenAIStreamUpstreamError(c, account, c.GetBool("openai_passthrough"), headers.Get("x-request-id"), "failover", payload, message)
	return failure
}

const openAIToolResultRetryKey = "openai_tool_result_retry"

func setOpenAIHTTPToolResultRetry(c *gin.Context, account *domain.Account, body []byte) {
	if c != nil && account != nil && account.IsOpenAI() {
		// Forward releases the reference when this account attempt returns.
		// Only inspect the input on failure, without changing transport retries.
		c.Set(openAIToolResultRetryKey, body)
	}
}

func openAIHTTPToolResultRetry(c *gin.Context, account *domain.Account, payload []byte) bool {
	if !openAIToolResultRetryAllowed(c, account) || isOpenAIWorkspaceIPEvent(account, payload) || !openAIToolResultTransientFailure(payload) {
		return false
	}
	return openAIHTTPToolResultRequest(c)
}

func openAIHTTPToolResultRequest(c *gin.Context) bool {
	if c == nil || !openAIOriginalRequestReplaySafe(c) {
		return false
	}
	value, _ := c.Get(openAIToolResultRetryKey)
	body, _ := value.([]byte)
	return openAICompleteToolResultRequest(body)
}
