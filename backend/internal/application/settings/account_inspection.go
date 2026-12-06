package settings

import (
	"time"
)

const (
	AccountInspectionStatusIdle      = "idle"
	AccountInspectionStatusRunning   = "running"
	AccountInspectionStatusSucceeded = "succeeded"
	AccountInspectionStatusFailed    = "failed"

	AccountInspectionActionNone            = "none"
	AccountInspectionActionReported        = "reported"
	AccountInspectionActionDisabled        = "disabled"
	AccountInspectionActionAlreadyDisabled = "already_disabled"
	AccountInspectionActionError           = "error"

	AccountInspectionTypeOAuth   = "oauth"
	AccountInspectionTypeAPIKey  = "apikey"
	AccountInspectionTypeBedrock = "bedrock"

	AccountInspectionDefaultIntervalMinutes = 60
	AccountInspectionMinIntervalMinutes     = 5
	AccountInspectionMaxIntervalMinutes     = 24 * 60
	AccountInspectionDefaultLookbackMinutes = 60
	AccountInspectionMinLookbackMinutes     = 15
	AccountInspectionMaxLookbackMinutes     = 24 * 60
	AccountInspectionDefaultTTFTMs          = 30_000
	AccountInspectionDefaultSuccessRate     = 0.60
	AccountInspectionDefaultMinRequests     = 1
	AccountInspectionMaxStoredResults       = 5000
	AccountInspectionRunTimeout             = 5 * time.Minute
	AccountInspectionLeaderLockKey          = "account-inspection:run:leader"
	AccountInspectionLeaderLockTTL          = 6 * time.Minute
	AccountInspectionTickInterval           = time.Minute
)

type AccountInspectionAccountResult struct {
	AccountID                  int64                    `json:"account_id"`
	Name                       string                   `json:"name"`
	Platform                   string                   `json:"platform"`
	Type                       string                   `json:"type"`
	Status                     string                   `json:"status"`
	Schedulable                bool                     `json:"schedulable"`
	Action                     string                   `json:"action"`
	Reasons                    []string                 `json:"reasons"`
	TotalRequests              int64                    `json:"total_requests"`
	SuccessfulRequests         int64                    `json:"successful_requests"`
	SuccessRate                *float64                 `json:"success_rate,omitempty"`
	AvgFirstTokenMs            *float64                 `json:"avg_first_token_ms,omitempty"`
	CacheHitRate               *float64                 `json:"cache_hit_rate,omitempty"`
	CacheReadTokens            int64                    `json:"cache_read_tokens,omitempty"`
	CacheCreationTokens        int64                    `json:"cache_creation_tokens,omitempty"`
	RateMultiplier             *float64                 `json:"rate_multiplier,omitempty"`
	RemainingQuota             *float64                 `json:"remaining_quota,omitempty"`
	RemainingQuotaDimension    string                   `json:"remaining_quota_dimension,omitempty"`
	QuotaUnlimited             bool                     `json:"quota_unlimited,omitempty"`
	QuotaUsedPercent           *float64                 `json:"quota_used_percent,omitempty"`
	QuotaUsageDimension        string                   `json:"quota_usage_dimension,omitempty"`
	ObservedAt                 time.Time                `json:"observed_at"`
	QualityStatus              string                   `json:"quality_status,omitempty"`
	QualityConsecutiveFailures int                      `json:"quality_consecutive_failures,omitempty"`
	QualityConsecutivePasses   int                      `json:"quality_consecutive_passes,omitempty"`
	QualityAction              string                   `json:"quality_action,omitempty"`
	QualityError               string                   `json:"quality_error,omitempty"`
	QualityLatencyMs           int64                    `json:"quality_latency_ms,omitempty"`
	QualityRunID               string                   `json:"quality_run_id,omitempty"`
	QualityLabel               string                   `json:"quality_label,omitempty"`
	QualityCodeMatch           *AccountQualityCodeMatch `json:"quality_code_match,omitempty"`
	QualityConfidence          float64                  `json:"quality_confidence,omitempty"`
	QualityPhase               string                   `json:"quality_phase,omitempty"`
	QualityStartedAt           *time.Time               `json:"quality_started_at,omitempty"`
	QualityCompletedAt         *time.Time               `json:"quality_completed_at,omitempty"`
	QualityStage1Status        string                   `json:"quality_stage1_status,omitempty"`
	QualityStage2Status        string                   `json:"quality_stage2_status,omitempty"`
	QualityReasoningTokens     *int64                   `json:"quality_reasoning_tokens,omitempty"`
	QualityTurnStates          []string                 `json:"quality_turn_states,omitempty"`
	QualityInjectedTurnStates  []string                 `json:"quality_injected_turn_states,omitempty"`
}
