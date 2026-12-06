package antigravity

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// resolveAntigravityModelKey 根据请求的模型名解析限流 key
// 返回空字符串表示无法解析
func resolveAntigravityModelKey(requestedModel string) string {
	return domain.NormalizeAntigravityModelName(requestedModel)
}
