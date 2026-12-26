package gateway

import (
	"bytes"
	"errors"
	"net/http"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// errOpenAICyberPolicyForwarded 表示 cyber_policy 已按当前端点格式透传给客户端
// （error 已写出/下发）。compat 路径 ForwardAsChatCompletions / ForwardAsAnthropic 出口
// 通过该哨兵提示 handler 不重放。已有用量由唯一结算路径按实际 token 处理。
var errOpenAICyberPolicyForwarded = errors.New("openai cyber_policy forwarded to client")

type CyberPolicyMark = gatewayprotocol.CyberPolicyMark

func MarkOpsCyberPolicy(c *gin.Context, mark CyberPolicyMark) {
	gatewayprotocol.MarkOpsCyberPolicy(c, mark)
}

func GetOpsCyberPolicy(c *gin.Context) *CyberPolicyMark { return gatewayprotocol.GetOpsCyberPolicy(c) }
func ClearOpsCyberPolicy(c *gin.Context)                { gatewayprotocol.ClearOpsCyberPolicy(c) }
func detectOpenAICyberPolicy(payload []byte) (bool, string, string) {
	return gatewayprotocol.DetectOpenAICyberPolicy(payload)
}

func markOpenAICyberPolicyEvent(c *gin.Context, payload []byte, upstreamStatus int, usage *domain.OpenAIUsage) bool {
	MarkOpenAIVerificationRecommendation(c, payload, upstreamStatus)
	hit, code, message := detectOpenAICyberPolicy(payload)
	if !hit {
		gatewayprotocol.MarkOpenAIUpstreamSafetyEvent(c, upstreamStatus, payload, "")
		return false
	}
	// Bound the diagnostic copy before converting to a string.
	body := payload
	if len(body) > 4096 {
		body = body[:4096]
	}
	mark := CyberPolicyMark{Code: code, Message: message, Body: string(body), UpstreamStatus: upstreamStatus}
	observedUsage := domain.OpenAIUsage{}
	if usage != nil {
		observedUsage = *usage
	}
	// Bare error events may carry top-level usage even though the normal
	// completion-event fast path intentionally skips them.
	openaiws.ParseOpenAIWSResponseUsageFromCompletedEvent(payload, &observedUsage)
	mark.UpstreamInTok = observedUsage.InputTokens
	mark.UpstreamOutTok = observedUsage.OutputTokens
	mark.ReasoningTokens = observedUsage.ReasoningTokens
	MarkOpsCyberPolicy(c, mark)
	return true
}

// Classify before account-policy handling. Only a scoped Claude hit
// changes the retry decision here.
func markUpstreamSafety(c *gin.Context, a *domain.Account, status int, payload []byte, requestID string, models ...string) bool {
	if status != 400 && status != 403 && status != 200 && status < 500 {
		return false
	}
	if mark := GetOpsCyberPolicy(c); mark != nil {
		return mark.EffectiveAction() == domain.ContentModerationActionClaudeSafeguard
	}
	if hit, _, _ := detectOpenAICyberPolicy(payload); hit {
		markOpenAICyberPolicyEvent(c, payload, status, nil)
		return false
	}
	if gatewayprotocol.MarkClaudeSafeguardErrorForAccount(c, a, status, payload, nil, models...) {
		return true
	}
	gatewayprotocol.MarkOpenAIUpstreamSafetyEvent(c, status, payload, requestID)
	return false
}

// Keep the existing cyber policy and billing path authoritative.
func markClaudeStreamFailure(c *gin.Context, account *domain.Account, eventType string, payload []byte, original, mapped string) {
	if eventType != "error" && eventType != "response.failed" {
		return
	}
	markCompatSafeguard(c, account, payload, nil, original, mapped)
}

// A failed compatibility stream returns no normal result to the handler.
// Preserve reported usage before that handoff, including bare error frames.
func markCompatSafeguard(c *gin.Context, account *domain.Account, payload []byte, usage *domain.OpenAIUsage, models ...string) bool {
	if hit, _, _ := detectOpenAICyberPolicy(payload); hit {
		return false
	}
	if !gatewayprotocol.MarkClaudeSafeguardErrorForAccount(c, account, http.StatusOK, payload, nil, models...) {
		return false
	}
	var observed domain.OpenAIUsage
	if usage != nil {
		observed = *usage
	}
	openaiws.ParseOpenAIWSResponseUsageFromCompletedEvent(payload, &observed)
	gatewayprotocol.UpdateOpsCyberPolicyUsage(c, observed.InputTokens, observed.OutputTokens)
	return true
}

func markOpenAITerminalSafety(c *gin.Context, eventType string, payload []byte, id string) {
	if eventType == "response.incomplete" || eventType == "response.failed" || eventType == "error" ||
		gatewayprotocol.IsOpenAIRefusalStreamEvent(eventType, payload) {
		gatewayprotocol.MarkOpenAIUpstreamSafetyEvent(c, http.StatusOK, payload, id)
	}
}

// Read only completed refusal events on buffered streams, even if a gateway
// sends an empty terminal output. Do not copy or decode the entire stream.
func markBufferedSafety(c *gin.Context, body []byte, id string, looksSSE bool) {
	if !looksSSE {
		gatewayprotocol.MarkOpenAIUpstreamSafetyEvent(c, http.StatusOK, body, id)
		return
	}
	if !bytes.Contains(body, []byte("refusal")) && !bytes.Contains(body, []byte("incomplete")) && !bytes.Contains(body, []byte("error")) {
		return
	}
	for line := range bytes.Lines(body) {
		if data, ok := bytes.CutPrefix(line, []byte("data:")); ok && (bytes.Contains(data, []byte("refusal")) || bytes.Contains(data, []byte("incomplete")) || bytes.Contains(data, []byte("error"))) {
			markOpenAITerminalSafety(c, gjson.GetBytes(data, "type").Str, bytes.TrimSpace(data), id)
		}
	}
}

// The two Anthropic protocol bridges share the same evidence and usage rules.
// A refusal is a valid response. Only an error event terminates conversion.
func observeNativeAnthropicSafety(c *gin.Context, kind, payload, requestID string, usage *domain.ClaudeUsage, originalModel, billingModel, upstreamModel string, writeError compatErrorWriter) *domain.OpenAIForwardResult {
	switch kind {
	case "error":
		data := []byte(payload)
		if gatewayprotocol.MarkClaudeSafeguardErrorForModels(c, "", http.StatusOK, data, usage, originalModel, billingModel, upstreamModel) || gatewayprotocol.MarkOpenAIUpstreamSafetyEvent(c, http.StatusOK, data, requestID) {
			writeError(c, http.StatusBadRequest, "invalid_request_error", extractOpenAISSEErrorMessage(data))
			return &domain.OpenAIForwardResult{RequestID: requestID, Model: originalModel, UpstreamModel: upstreamModel, BillingModel: billingModel, Usage: claudeUsageToOpenAIUsage(usage), Stream: gatewaySSEStarted(c)}
		}
	case "message_start", "message_delta":
		gatewayprotocol.MarkNativeAnthropicRefusalOrSafety(c, "", []byte(payload), usage, originalModel, billingModel, upstreamModel)
	}
	return nil
}
