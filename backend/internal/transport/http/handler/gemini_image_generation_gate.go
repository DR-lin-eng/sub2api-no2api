package handler

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

// geminiImageGenerationRejected 在选号之前按客户端请求名、渠道映射名与请求体
// 执行 Gemini 系分组的生图门禁。命中时把请求标记为本地功能门禁并返回 true，
// 调用方按入口协议写出 400；账号级模型映射之后的判定由转发层负责。
func geminiImageGenerationRejected(c *gin.Context, apiKey *domain.APIKey, body []byte, models ...string) bool {
	if apiKey == nil || gatewayprotocol.GroupAllowsMediaStudioGeneration(apiKey, "image") || !gatewayprotocol.GeminiImageGenerationDenied(apiKey.Group, body, models...) {
		return false
	}
	ops.MarkOpsClientBusinessLimited(c, ops.OpsClientBusinessLimitedReasonLocalFeatureGate)
	return true
}
