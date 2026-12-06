package domain

// StreamTimeoutSettings 流请求响应头超时及超时后的账户处理配置。
type StreamTimeoutSettings struct {
	// ResponseHeaderTimeoutDegradationEnabled 是否启用 LLM 流响应头超时降级。
	ResponseHeaderTimeoutDegradationEnabled bool `json:"response_header_timeout_degradation_enabled"`
	// ResponseHeaderTimeoutSeconds 流请求等待上游响应头的时间（秒）。
	ResponseHeaderTimeoutSeconds int `json:"response_header_timeout_seconds"`
	// Enabled 是否启用流超时处理
	Enabled bool `json:"enabled"`
	// Action 超时后的处理方式: "temp_unsched" | "error" | "none"
	Action string `json:"action"`
	// TempUnschedMinutes 临时不可调度持续时间（分钟）
	TempUnschedMinutes int `json:"temp_unsched_minutes"`
	// ThresholdCount 触发阈值次数（累计多少次超时才触发）
	ThresholdCount int `json:"threshold_count"`
	// ThresholdWindowMinutes 阈值窗口时间（分钟）
	ThresholdWindowMinutes int `json:"threshold_window_minutes"`
	// OpenAIFirstOutputTimeoutSeconds OpenAI Responses 首个语义输出截止时间（秒），0 表示关闭。
	OpenAIFirstOutputTimeoutSeconds int `json:"openai_first_output_timeout_seconds"`
	// OpenAIHighEffortFirstOutputTimeoutSeconds high/xhigh/max 推理的首个语义输出截止时间（秒），0 表示沿用标准值。
	OpenAIHighEffortFirstOutputTimeoutSeconds int `json:"openai_high_effort_first_output_timeout_seconds"`
	// StreamKeepaliveIntervalSeconds 下游 SSE 注释心跳间隔（秒），0 表示关闭。
	StreamKeepaliveIntervalSeconds int `json:"stream_keepalive_interval_seconds"`
}

// OverloadCooldownSettings 529过载冷却配置
type OverloadCooldownSettings struct {
	// Enabled 是否在收到529时暂停账号调度
	Enabled bool `json:"enabled"`
	// CooldownMinutes 冷却时长（分钟）
	CooldownMinutes int `json:"cooldown_minutes"`
}

// RateLimit429CooldownSettings 429默认回避配置
type RateLimit429CooldownSettings struct {
	// Enabled 是否在无法解析上游重置时间时应用默认429回避
	Enabled bool `json:"enabled"`
	// CooldownSeconds 默认回避时长（秒）
	CooldownSeconds int `json:"cooldown_seconds"`
	// AutoDisableEnabled 是否在连续 429/502 达到阈值后关闭 OpenAI OAuth 账号调度
	AutoDisableEnabled bool `json:"auto_disable_enabled"`
	// AutoDisableThreshold 连续失败阈值
	AutoDisableThreshold int `json:"auto_disable_threshold"`
	// AutoDisableQuotaCheckEnabled 是否要求实时额度查询确认主 Codex 额度已限额后再关闭调度
	AutoDisableQuotaCheckEnabled bool `json:"auto_disable_quota_check_enabled"`
	// AutoEnableAfterQuotaResetEnabled 是否在已确认的主 Codex 额度倒计时结束后自动恢复账号调度
	AutoEnableAfterQuotaResetEnabled bool `json:"auto_enable_after_quota_reset_enabled"`
	// AutoEnableWhenQuotaAvailableEnabled 是否在主动额度查询确认仍有主 Codex 额度时自动恢复账号调度
	AutoEnableWhenQuotaAvailableEnabled bool `json:"auto_enable_when_quota_available_enabled"`
}

// OAuth401CleanupSettings controls deletion of direct OAuth credential
// accounts after an upstream 401 or OpenAI 402 workspace deactivation observed
// by the model gateway.
type OAuth401CleanupSettings struct {
	Enabled             bool `json:"enabled"`
	RevokeSameWorkspace bool `json:"revoke_same_workspace"`
}
