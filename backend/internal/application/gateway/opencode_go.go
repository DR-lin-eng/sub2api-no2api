package gateway

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

// IsOpenCodeUnsupportedModel 判断请求的模型是否属于 OpenCode 专有协议端点模型。
// 官方 Zen 上 gemini-* 仅走 Google SDK 专属端点 /zen/v1/models/<id>，
// jev-* 仅走 SystemOne 专属端点 /zen/v1/systemone，
// 在通用 Chat Completions / Anthropic Messages / Responses 网关端点上不可用。
func IsOpenCodeUnsupportedModel(model string) bool {
	normalized := domain.NormalizeOpenCodeGoModelID(model)
	return strings.HasPrefix(normalized, "gemini-") || strings.HasPrefix(normalized, "jev-")
}

func writeOpenCodeUnsupportedModelError(c *gin.Context, isAnthropic bool, model string) error {
	msg := fmt.Sprintf("Model '%s' is not supported on OpenCode standard gateway (gemini models require Google SDK endpoint, jev models require System One endpoint)", model)
	if c != nil {
		if isAnthropic {
			c.JSON(http.StatusBadRequest, gin.H{
				"type": "error",
				"error": gin.H{
					"type":    "invalid_request_error",
					"message": msg,
				},
			})
		} else {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": gin.H{
					"type":    "invalid_request_error",
					"code":    "model_not_supported",
					"message": msg,
				},
			})
		}
	}
	return fmt.Errorf("opencode unsupported model: %s", model)
}

// openCodeGoNativeProtocol 返回 OpenCode Go 实际上游协议。
// 规则未命中、空值或未知协议一律兜底 Chat Completions，避免落入 Responses 转换链。
func OpenCodeGoNativeProtocol(account *domain.Account, model string) string {
	if account == nil {
		return domain.APIProtocolChatCompletions
	}
	switch proto := account.ResolveOpenCodeGoUpstreamProtocol(model); proto {
	case domain.APIProtocolAnthropic, domain.APIProtocolResponses:
		return proto
	default:
		return domain.APIProtocolChatCompletions
	}
}
