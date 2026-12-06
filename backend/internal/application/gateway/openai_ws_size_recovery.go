package gateway

import (
	"context"
	"errors"
	"net/http"
	"strings"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// HTTP recovery uses the immutable body, not the WS payload. The prewarm
// path rewrites nested roles and adds a connection-local previous_response_id.
func (s *OpenAIGatewayService) openAIWSHTTPTransportAllowed(ctx context.Context, c *gin.Context, account *domain.Account) bool {
	if !s.openAIWSHTTPBridgeEnabled() || account == nil || !account.IsOpenAI() || account.IsOpenAIAgentIdentity() ||
		(ctx != nil && ctx.Err() != nil) || c == nil || c.Request == nil || c.Request.Context().Err() != nil ||
		GetOpenAIClientTransport(c) == OpenAIClientTransportWS ||
		s.IsDistillationGroupRequest(c, account) || codexContinuationRecoveryForbidden(c) || codexContinuationRequiresExactConnection(c) ||
		ops.IsResponseCommitted(c) || openAIStreamClientOutputStarted(c, false) {
		return false
	}
	return true
}

func (s *OpenAIGatewayService) openAIWSHTTPRoutingAllowed(ctx context.Context, c *gin.Context, account *domain.Account, body, canonicalBody []byte) bool {
	return s.openAIWSHTTPTransportAllowed(ctx, c, account) &&
		openaiws.OpenAIWSHTTPFullInputBody(body) && openaiws.OpenAIWSHTTPFullInputBody(canonicalBody)
}

func (s *OpenAIGatewayService) openAIWSHTTPRecoveryAllowed(ctx context.Context, c *gin.Context, account *domain.Account, body, canonicalBody []byte) bool {
	return s.openAIWSHTTPTransportAllowed(ctx, c, account) &&
		openAIOriginalRequestReplaySafe(c) &&
		openaiws.OpenAIWSHTTPReplaySafeBody(body) && openaiws.OpenAIWSHTTPReplaySafeBody(canonicalBody)
}

func (s *OpenAIGatewayService) shouldBypassOpenAIWSForSize(ctx context.Context, c *gin.Context, account *domain.Account, body, canonicalBody []byte) bool {
	requestAlreadyFellBack := false
	if c != nil && account != nil {
		value, _ := c.Get(openaiws.OpenAIWSHTTPRecoveryAccountKey)
		id, _ := value.(int64)
		requestAlreadyFellBack = id == account.ID
	}
	if requestAlreadyFellBack {
		return s.openAIWSHTTPRecoveryAllowed(ctx, c, account, body, canonicalBody)
	}
	return s.shouldRouteOpenAIWSHTTPPayloadForAccount(account, body) && s.openAIWSHTTPRoutingAllowed(ctx, c, account, body, canonicalBody)
}

func (s *OpenAIGatewayService) shouldRouteOpenAIWSHTTPPayloadForAccount(account *domain.Account, payload []byte) bool {
	return s.openAIWSHTTPBridgeEnabled() &&
		int64(len(payload)) >= s.openAIWSHTTPBridgeThresholdBytesForAccount(account)
}

func (s *OpenAIGatewayService) prepareOpenAIWSHTTPFallback(ctx context.Context, c *gin.Context, account *domain.Account, wsErr error, body, canonicalBody []byte) bool {
	if s.prepareOpenAIWSNonStreamingHTTPFallback(ctx, c, account, wsErr, body, canonicalBody) {
		return true
	}
	var fallback *openaiws.OpenAIWSFallbackError
	if errors.As(wsErr, &fallback) && fallback != nil {
		reason := strings.TrimPrefix(strings.TrimSpace(fallback.Reason), "prewarm_")
		recoverable := reason == "message_too_big" || reason == "read_event" || reason == "continuation_closed" || reason == "write_request" ||
			reason == "write" || reason == "missing_final_response"
		if recoverable {
			if !s.openAIWSHTTPRecoveryAllowed(ctx, c, account, body, canonicalBody) {
				return false
			}
			transportReason := "ws_transport_retry_http"
			message := "Upstream WebSocket disconnected before output; recovering through HTTP"
			if reason == "message_too_big" {
				transportReason = "ws_message_too_big_http"
				message = "Upstream WebSocket closed with code 1009; recovering through HTTP"
			}
			s.markOpenAIWSHTTPRecovery(c, account, body, transportReason)
			ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
				Platform: account.Platform, AccountID: account.ID, AccountName: account.Name,
				UpstreamStatusCode: http.StatusBadGateway, Kind: "ws_http_fallback", Stage: "websocket",
				Reason: reason, Message: message,
			})
			return true
		}
	}
	if !shouldFallbackOpenAIWSToHTTP(wsErr) && !shouldFallbackCodexPrewarmWSForbiddenToHTTP(account, wsErr) {
		return false
	}
	s.markOpenAIWSFallbackCooling(account.ID, "websocket_unavailable")
	if c != nil {
		c.Set("openai_ws_transport_decision", string(domain.OpenAIUpstreamTransportHTTPSSE))
		c.Set("openai_ws_transport_reason", "ws_fallback_http_sse")
	}
	openaiws.LogOpenAIWSModeInfo("fallback_http_sse account_id=%d reason=upstream_websocket_unavailable cooldown=%s", account.ID, s.openAIWSFallbackCooldown())
	return true
}

func (s *OpenAIGatewayService) markOpenAIWSHTTPRecovery(c *gin.Context, account *domain.Account, body []byte, reason string) {
	c.Set(openaiws.OpenAIWSHTTPRecoveryAccountKey, account.ID)
	c.Set("openai_ws_transport_decision", string(domain.OpenAIUpstreamTransportHTTPSSE))
	c.Set("openai_ws_transport_reason", reason)
	openaiws.LogOpenAIWSModeInfo("fallback_http_sse account_id=%d reason=%s request_bytes=%d input_bytes=%d tools_bytes=%d threshold_bytes=%d",
		account.ID, reason, len(body), len(gjson.GetBytes(body, "input").Raw), len(gjson.GetBytes(body, "tools").Raw), s.openAIWSHTTPBridgeThresholdBytesForAccount(account))
}
