package domain

// OpsAdvancedSettings stores advanced ops configuration (data retention, aggregation).
type OpsAdvancedSettings struct {
	DataRetention               OpsDataRetentionSettings               `json:"data_retention"`
	Aggregation                 OpsAggregationSettings                 `json:"aggregation"`
	OpenAIAccountQuotaAutoPause OpsOpenAIAccountQuotaAutoPauseSettings `json:"openai_account_quota_auto_pause"`
	IgnoreCountTokensErrors     bool                                   `json:"ignore_count_tokens_errors"`
	IgnoreContextCanceled       bool                                   `json:"ignore_context_canceled"`
	IgnoreNoAvailableAccounts   bool                                   `json:"ignore_no_available_accounts"`
	// Deprecated compatibility field. Admission rejects are always excluded.
	IgnoreInvalidApiKeyErrors          bool `json:"ignore_invalid_api_key_errors"`
	IgnoreInsufficientBalanceErrors    bool `json:"ignore_insufficient_balance_errors"`
	RecordBusinessLimited429           bool `json:"record_business_limited_429"`
	DisplayConcurrency                 bool `json:"display_concurrency"`
	DisplaySwitchRateTrend             bool `json:"display_switch_rate_trend"`
	DisplayThroughputTrend             bool `json:"display_throughput_trend"`
	DisplayNetworkBandwidth            bool `json:"display_network_bandwidth"`
	DisplayLatencyHistogram            bool `json:"display_latency_histogram"`
	DisplayErrorDistribution           bool `json:"display_error_distribution"`
	DisplayErrorTrend                  bool `json:"display_error_trend"`
	DisplayImageGenerationStats        bool `json:"display_image_generation_stats"`
	DisplayOpenAITokenStats            bool `json:"display_openai_token_stats"`
	DisplayUserUsageStats              bool `json:"display_user_usage_stats"`
	DisplayOAuthPlanExpiryDistribution bool `json:"display_oauth_plan_expiry_distribution"`
	DisplayAlertEvents                 bool `json:"display_alert_events"`
	DisplaySystemLogs                  bool `json:"display_system_logs"`
	AutoRefreshEnabled                 bool `json:"auto_refresh_enabled"`
	AutoRefreshIntervalSec             int  `json:"auto_refresh_interval_seconds"`
}

type OpsOpenAIAccountQuotaAutoPauseSettings struct {
	DefaultThreshold5h float64 `json:"default_threshold_5h"`
	DefaultThreshold7d float64 `json:"default_threshold_7d"`
}

type OpsDataRetentionSettings struct {
	// UserRequestLogRetentionDays controls raw usage_logs retention. Cleanup is
	// performed by DashboardAggregationService after request data is aggregated.
	UserRequestLogRetentionDays int `json:"user_request_log_retention_days"`

	// The remaining fields control ops-only datasets and the ops cleanup cron.
	CleanupEnabled             bool   `json:"cleanup_enabled"`
	CleanupSchedule            string `json:"cleanup_schedule"`
	ErrorLogRetentionDays      int    `json:"error_log_retention_days"`
	MinuteMetricsRetentionDays int    `json:"minute_metrics_retention_days"`
	HourlyMetricsRetentionDays int    `json:"hourly_metrics_retention_days"`
}

type OpsAggregationSettings struct {
	AggregationEnabled bool `json:"aggregation_enabled"`
}
