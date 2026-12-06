package protocol

import (
	"time"
)

// 国产供应商 Coding Plan 滚动窗口额度探测服务（Kimi For Coding / 智谱 GLM Coding Plan）。
//
// 与 grok_quota_service 不同：CN 供应商走数据面 API Key（无 OAuth token provider），
// 额度端点为只读 GET，解析 5h + weekly 两档滚动窗口并落 account.Extra 快照，
// 供账号调度阈值评估（account_scheduling_threshold_eval.go）做主动停调。
//
// 解析逻辑对齐 cc-switch（farion1231/cc-switch）services/coding_plan.rs 的
// query_kimi / query_zhipu，包括智谱 unit 字段优先分类与 reset 兜底启发式。
const (
	CnQuotaUpstreamTimeout = 15 * time.Second
	CnQuotaMaxBodyBytes    = 256 * 1024

	// Extra 快照键后缀（加 provider 前缀，如 kimi_5h_used_percent）。
	CnExtraSuffix5hUsed       = "5h_used_percent"
	CnExtraSuffix5hReset      = "5h_reset_at"
	CnExtraSuffixWeeklyUsed   = "weekly_used_percent"
	CnExtraSuffixWeeklyReset  = "weekly_reset_at"
	CnExtraSuffixMonthlyUsed  = "monthly_used_percent"
	CnExtraSuffixMonthlyReset = "monthly_reset_at"
	CnExtraSuffixUsageUpdated = "usage_updated_at"
)

// cnExtraKey 拼接 provider 维度的 extra 键。
func CnExtraKey(provider, suffix string) string { return provider + "_" + suffix }
