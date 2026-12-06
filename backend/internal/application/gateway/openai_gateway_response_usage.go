package gateway

import (
	"bytes"
	"context"
	"strings"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func (s *OpenAIGatewayService) parseSSEUsage(data string, usage *domain.OpenAIUsage) {
	s.ParseSSEUsageBytes([]byte(data), usage)
}

func (s *OpenAIGatewayService) ParseSSEUsageBytes(data []byte, usage *domain.OpenAIUsage) {
	if usage == nil || len(data) == 0 || bytes.Equal(data, []byte("[DONE]")) {
		return
	}
	// 选择性解析：仅在数据中包含终止事件标识时才进入字段提取。
	if len(data) < 72 {
		return
	}
	eventType := gjson.GetBytes(data, "type").String()
	if eventType != "response.completed" && eventType != "response.done" && eventType != "response.failed" &&
		eventType != "response.incomplete" && eventType != "response.cancelled" && eventType != "response.canceled" {
		return
	}

	if parsedUsage, ok := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(data); ok {
		*usage = parsedUsage
	}
}

// Typed Responses usage contains only token counts; retain the envelope's actual
// service tier separately so compatibility conversions bill the served tier.
func captureOpenAIResponseServiceTier(body []byte, usage *domain.OpenAIUsage) {
	if parsed, ok := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(body); ok && parsed.ServiceTier != nil {
		usage.ServiceTier = parsed.ServiceTier
	}
}

// openAIResponsesCompletedEventIsEmpty reports whether a terminal Responses
// event carries no usage, error, or output. Callers separately verify that no
// semantic output was observed earlier in the stream.
func openAIResponsesCompletedEventIsEmpty(data []byte, usage *domain.OpenAIUsage) bool {
	if len(data) == 0 || !gjson.ValidBytes(data) {
		return false
	}
	if usage != nil && (usage.InputTokens > 0 || usage.OutputTokens > 0 ||
		usage.ImageInputTokens > 0 || usage.ImageOutputTokens > 0 ||
		usage.CacheCreationInputTokens > 0 || usage.CacheReadInputTokens > 0) {
		return false
	}
	if gjson.GetBytes(data, "usage").Exists() || gjson.GetBytes(data, "response.usage").Exists() {
		return false
	}
	if gjson.GetBytes(data, "error").Exists() || gjson.GetBytes(data, "response.error").Exists() {
		return false
	}
	if output := gjson.GetBytes(data, "response.output"); output.Exists() && output.IsArray() && len(output.Array()) > 0 {
		return false
	}
	return true
}

func extractOpenAIResponseIDFromJSONBytes(body []byte) string {
	if len(body) == 0 || !gjson.ValidBytes(body) {
		return ""
	}
	if id := strings.TrimSpace(gjson.GetBytes(body, "id").String()); id != "" {
		return id
	}
	return strings.TrimSpace(gjson.GetBytes(body, "response.id").String())
}

func (s *OpenAIGatewayService) bindHTTPResponseAccount(ctx context.Context, c *gin.Context, account *domain.Account, responseID string) {
	if s == nil || account == nil || account.ID <= 0 {
		return
	}
	responseID = strings.TrimSpace(responseID)
	if responseID != "" {
		store := s.getOpenAIWSStateStore()
		if store != nil {
			// The downstream client can close immediately after the terminal event.
			// Detach the durable affinity write from that cancellation while keeping
			// a bounded Redis budget. Without this, a valid response_id is lost and
			// the next continuation may select a different account.
			bindBaseCtx := context.Background()
			if ctx != nil {
				bindBaseCtx = context.WithoutCancel(ctx)
			}
			bindCtx, cancel := context.WithTimeout(bindBaseCtx, openaiws.OpenAIWSStateStoreRedisTimeout)
			defer cancel()
			groupID := openaiws.GetOpenAIGroupIDFromContext(c)
			ttl := s.openAIWSResponseStickyTTL()
			openaiws.LogOpenAIWSBindResponseAccountWarn(groupID, account.ID, responseID, store.BindResponseAccount(bindCtx, groupID, responseID, account.ID, ttl))
		}
	}
	s.completeCodexSimulationSuccess(ctx, c, account, responseID, "")
}
