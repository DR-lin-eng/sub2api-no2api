package settings

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

func DefaultOpsAdvancedSettings() *OpsAdvancedSettings {
	return DefaultOpsAdvancedSettingsForConfig(nil)
}

func DefaultOpsAdvancedSettingsForConfig(cfg *config.Config) *OpsAdvancedSettings {
	userRequestLogRetentionDays := 90
	if cfg != nil && cfg.DashboardAgg.Retention.UsageLogsDays > 0 {
		userRequestLogRetentionDays = cfg.DashboardAgg.Retention.UsageLogsDays
	}
	return &OpsAdvancedSettings{
		DataRetention: OpsDataRetentionSettings{
			UserRequestLogRetentionDays: userRequestLogRetentionDays,
			CleanupEnabled:              false,
			CleanupSchedule:             OpsCleanupDefaultSchedule,
			ErrorLogRetentionDays:       30,
			MinuteMetricsRetentionDays:  30,
			HourlyMetricsRetentionDays:  30,
		},
		Aggregation: OpsAggregationSettings{
			AggregationEnabled: false,
		},
		OpenAIAccountQuotaAutoPause:        OpsOpenAIAccountQuotaAutoPauseSettings{},
		IgnoreCountTokensErrors:            true,  // count_tokens 404 是预期行为，默认忽略
		IgnoreContextCanceled:              true,  // Default to true - client disconnects are not errors
		IgnoreNoAvailableAccounts:          false, // Default to false - this is a real routing issue
		IgnoreInvalidApiKeyErrors:          true,  // Legacy compatibility field; admission rejects are always excluded.
		IgnoreInsufficientBalanceErrors:    false, // 默认不忽略，余额不足可能需要关注
		RecordBusinessLimited429:           true,
		DisplayConcurrency:                 true,
		DisplaySwitchRateTrend:             true,
		DisplayThroughputTrend:             true,
		DisplayNetworkBandwidth:            true,
		DisplayLatencyHistogram:            true,
		DisplayErrorDistribution:           true,
		DisplayErrorTrend:                  true,
		DisplayImageGenerationStats:        true,
		DisplayOpenAITokenStats:            false,
		DisplayUserUsageStats:              false,
		DisplayOAuthPlanExpiryDistribution: true,
		DisplayAlertEvents:                 true,
		DisplaySystemLogs:                  true,
		AutoRefreshEnabled:                 false,
		AutoRefreshIntervalSec:             30,
	}
}

func NormalizeOpsAdvancedSettings(cfg *OpsAdvancedSettings) {
	if cfg == nil {
		return
	}
	// Admission rejects are a security/traffic concern, not an operational
	// request-error category. Keep the legacy field true for old clients but do
	// not allow it to re-enable those rows.
	cfg.IgnoreInvalidApiKeyErrors = true
	cfg.OpenAIAccountQuotaAutoPause.DefaultThreshold5h = clampOpsQuotaAutoPauseThreshold(cfg.OpenAIAccountQuotaAutoPause.DefaultThreshold5h)
	cfg.OpenAIAccountQuotaAutoPause.DefaultThreshold7d = clampOpsQuotaAutoPauseThreshold(cfg.OpenAIAccountQuotaAutoPause.DefaultThreshold7d)
	cfg.DataRetention.CleanupSchedule = strings.TrimSpace(cfg.DataRetention.CleanupSchedule)
	if cfg.DataRetention.CleanupSchedule == "" {
		cfg.DataRetention.CleanupSchedule = OpsCleanupDefaultSchedule
	}
	if cfg.DataRetention.UserRequestLogRetentionDays == 0 {
		cfg.DataRetention.UserRequestLogRetentionDays = 90
	}
	// 保留天数：0 表示每次定时清理全部（清空所有），> 0 表示按天数保留；
	// 仅在拿到非法的负数时回填默认值，避免覆盖用户主动设的 0。
	if cfg.DataRetention.ErrorLogRetentionDays < 0 {
		cfg.DataRetention.ErrorLogRetentionDays = 30
	}
	if cfg.DataRetention.MinuteMetricsRetentionDays < 0 {
		cfg.DataRetention.MinuteMetricsRetentionDays = 30
	}
	if cfg.DataRetention.HourlyMetricsRetentionDays < 0 {
		cfg.DataRetention.HourlyMetricsRetentionDays = 30
	}
	// Normalize auto refresh interval (default 30 seconds)
	if cfg.AutoRefreshIntervalSec <= 0 {
		cfg.AutoRefreshIntervalSec = 30
	}
}

func clampOpsQuotaAutoPauseThreshold(value float64) float64 {
	if value <= 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}
