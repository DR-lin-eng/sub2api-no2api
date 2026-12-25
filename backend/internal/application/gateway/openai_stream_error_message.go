package gateway

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"strings"
)

// openAIStreamFailedErrorPassthroughMessage 返回命中规则想要写给客户端的自定义文案。
// 流内失败到达时若已向客户端输出过内容，HTTP 状态码与 SSE framing 都已提交，无法再
// 回写 JSON 错误响应；此时只能替换终止帧里的文案，事件类型、错误码与 sequence_number
// 必须保留（严格客户端依赖它们）。显式配置 passthrough_body=true 表示管理员要求透传
// 上游原文，此时不做替换。这里只做规则匹配，不走 applyErrorPassthroughRuleDetailed，
// 以免为已提交的失败重复打 skip_monitoring 标记（ops 上游错误事件已在判定前记录）。
func openAIStreamFailedErrorPassthroughMessage(
	c *gin.Context,
	platform string,
	payload []byte,
	eventType string,
) (string, bool) {
	eventType = strings.TrimSpace(eventType)
	if eventType != "error" && eventType != "response.failed" {
		return "", false
	}
	if c == nil || len(payload) == 0 || !gjson.ValidBytes(payload) {
		return "", false
	}
	if _, policy := openAIUpstreamPolicyErrorDetails(payload); policy {
		return "", false
	}
	svc := errorpolicy.GetBoundErrorPassthroughService(c)
	if svc == nil {
		return "", false
	}
	failedMessage := extractOpenAISSEErrorMessage(payload)
	ruleBody := openAIStreamFailedEventPassthroughBody(payload, failedMessage)
	upstreamStatus := OpenAIStreamFailedEventSemanticStatus(payload, failedMessage)
	rule := svc.MatchRule(platform, upstreamStatus, ruleBody)
	if rule == nil || rule.PassthroughBody || rule.CustomMessage == nil {
		return "", false
	}
	message := strings.TrimSpace(*rule.CustomMessage)
	if message == "" {
		return "", false
	}
	return message, true
}

// openAIStreamFailedErrorMessageObjectParents 是流内 error / response.failed 事件承载
// 客户端可见文案的协议字段：response.failed 用 response.error.message，error 事件用
// error.message。
var openAIStreamFailedErrorMessageObjectParents = []string{"response.error", "error"}

// openAIStreamFailedErrorMessageStringPaths 覆盖 OpenAI 兼容上游/中转的扁平写法：
// error 直接是字符串、{"detail":"..."}，或只写顶层 message。
var openAIStreamFailedErrorMessageStringPaths = []string{"response.error", "error", "detail", "message"}

// rewriteOpenAIStreamFailedErrorMessage 替换事件里的客户端可见文案，事件类型、错误码
// 与其余字段保持原样；所有已知文案字段都会替换（避免同一文案在嵌套与扁平字段中同时
// 出现时留下副本），找不到已知字段时原样返回，避免破坏协议。
func rewriteOpenAIStreamFailedErrorMessage(payload []byte, message string) ([]byte, bool) {
	message = strings.TrimSpace(message)
	if len(payload) == 0 || message == "" || !gjson.ValidBytes(payload) {
		return payload, false
	}
	updated := payload
	changed := false
	for _, parent := range openAIStreamFailedErrorMessageObjectParents {
		result := gjson.GetBytes(updated, parent)
		if !result.Exists() || !result.IsObject() {
			continue
		}
		if strings.TrimSpace(result.Get("message").String()) == message {
			continue
		}
		next, err := sjson.SetBytes(updated, parent+".message", message)
		if err != nil {
			return payload, false
		}
		updated = next
		changed = true
	}
	for _, path := range openAIStreamFailedErrorMessageStringPaths {
		result := gjson.GetBytes(updated, path)
		// 只在字段本来就是字符串时替换，null/对象/数组保持原类型：改写目标只是文案，
		// 不能把客户端依赖的结构字段改成字符串。
		if !result.Exists() || result.Type != gjson.String {
			continue
		}
		if strings.TrimSpace(result.String()) == message {
			continue
		}
		next, err := sjson.SetBytes(updated, path, message)
		if err != nil {
			return payload, false
		}
		updated = next
		changed = true
	}
	return updated, changed
}
