package admin

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// sparkModelVariants 返回所有归一到 spark 的模型 ID（当前仅 base：spark 无 effort 变体）。
// 从 codexModelMap 派生，使集合与别名表单一来源、不漂移；若上游将来新增 spark 变体，
// 在 codexModelMap 注册后此处自动跟随。
func SparkModelVariants() []string {
	out := make([]string, 0, 1)
	for alias, target := range domain.CodexModelMap {
		if target == "gpt-5.3-codex-spark" {
			out = append(out, alias)
		}
	}
	return out
}

// defaultSparkShadowModelMapping 返回 spark 影子账号的默认 model_mapping。
//
// 恒等映射（key 映射到自身）把「只接 spark」限制落在 key 白名单上，模型零改写、
// 与空 mapping 透传行为一致。当前 spark 仅 base 一个模型（无 effort 变体）。
func DefaultSparkShadowModelMapping() map[string]any {
	variants := SparkModelVariants()
	mapping := make(map[string]any, len(variants))
	for _, m := range variants {
		mapping[m] = m
	}
	return mapping
}
