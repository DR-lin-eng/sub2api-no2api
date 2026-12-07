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

// openAIResponsesCompletedEventIsEmpty classifies reasoning-only terminal output
// as empty. Usage remains a fallback for terminal events omitting their output.
func openAIResponsesCompletedEventIsEmpty(data []byte, usage *domain.OpenAIUsage) bool {
	if len(data) == 0 || !gjson.ValidBytes(data) || openAIResponsesCompletedHasError(data) {
		return false
	}
	if output, ok := openAIResponsesCompletedOutput(data); ok && output.Get("#").Int() > 0 {
		return !openAIResponsesOutputHasVisibleProduct(output)
	}
	if usage != nil && (usage.InputTokens > 0 || usage.OutputTokens > 0 ||
		usage.ImageInputTokens > 0 || usage.ImageOutputTokens > 0 ||
		usage.CacheCreationInputTokens > 0 || usage.CacheReadInputTokens > 0) {
		return false
	}
	return !gjson.GetBytes(data, "usage").Exists() && !gjson.GetBytes(data, "response.usage").Exists()
}

// openAIResponsesCompletedHasError reports whether the terminal event carries a
// real error. The documented completed event can include "error": null; a JSON
// null (or an empty object/string) is not an error and must not hide an empty
// turn from the caller.
func openAIResponsesCompletedHasError(data []byte) bool {
	for _, path := range []string{"error", "response.error"} {
		errValue := gjson.GetBytes(data, path)
		if !errValue.Exists() {
			continue
		}
		switch errValue.Type {
		case gjson.Null:
			continue
		case gjson.JSON:
			if errValue.IsObject() && len(errValue.Map()) == 0 {
				continue
			}
			return true
		case gjson.String:
			if strings.TrimSpace(errValue.String()) == "" {
				continue
			}
			return true
		default:
			return true
		}
	}
	return false
}

// openAIResponsesCompletedOutput locates the terminal output array. OpenAI
// nests it under response.output; some compatible upstreams emit it at the top
// level, mirroring the usage lookup in openAIResponsesCompletedEventIsEmpty.
func openAIResponsesCompletedOutput(data []byte) (gjson.Result, bool) {
	for _, path := range []string{"response.output", "output"} {
		if output := gjson.GetBytes(data, path); output.IsArray() {
			return output, true
		}
	}
	return gjson.Result{}, false
}

// openAIResponsesOutputHasVisibleProduct reports whether the terminal output
// contains an item the downstream client can consume. Reasoning items never
// count, even with encrypted content or a non-empty summary: only a message
// body, a tool call, an image and similar products make a response complete.
// Unknown item types count as visible so payloads this gateway does not model
// are never failed over as empty.
func openAIResponsesOutputHasVisibleProduct(output gjson.Result) bool {
	for _, item := range output.Array() {
		if !item.IsObject() {
			return true
		}
		switch strings.TrimSpace(item.Get("type").String()) {
		case "reasoning":
			continue
		case "message":
			if openAIResponsesMessageItemHasVisibleText(item) {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// openAIResponsesMessageItemHasVisibleText reports whether an assistant message
// item carries text or a refusal the client can render. A message with empty
// content is still an empty turn.
func openAIResponsesMessageItemHasVisibleText(item gjson.Result) bool {
	if text := item.Get("text"); text.Exists() && strings.TrimSpace(text.String()) != "" {
		return true
	}
	content := item.Get("content")
	if !content.Exists() || content.Type == gjson.Null {
		return false
	}
	if content.Type == gjson.String {
		return strings.TrimSpace(content.String()) != ""
	}
	for _, part := range content.Array() {
		switch strings.TrimSpace(part.Get("type").String()) {
		case "output_text", "text":
			if strings.TrimSpace(part.Get("text").String()) != "" {
				return true
			}
		case "refusal":
			if strings.TrimSpace(part.Get("refusal").String()) != "" {
				return true
			}
		default:
			return true
		}
	}
	return false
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
