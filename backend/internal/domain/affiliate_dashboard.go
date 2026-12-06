package domain

import (
	"time"
)

type AffiliateDashboardRepoRequest struct {
	Days        int
	Timezone    string
	WindowStart time.Time
	TodayStart  time.Time
	TopLimit    int
}

type AffiliateDashboardSummary struct {
	TotalInvites           int64   `json:"total_invites"`
	TotalActiveInviters    int64   `json:"total_active_inviters"`
	TotalRebatedInvitees   int64   `json:"total_rebated_invitees"`
	RebateConversionRate   float64 `json:"rebate_conversion_rate"`
	TotalHistoryQuota      float64 `json:"total_history_quota"`
	TotalAvailableQuota    float64 `json:"total_available_quota"`
	TotalFrozenQuota       float64 `json:"total_frozen_quota"`
	TotalTransferredAmount float64 `json:"total_transferred_amount"`
	TotalRefundedAmount    float64 `json:"total_refunded_amount"`
	TotalDebt              float64 `json:"total_debt"`
	TransferRate           float64 `json:"transfer_rate"`
	CustomUsersCount       int64   `json:"custom_users_count"`

	PeriodInvites        int64   `json:"period_invites"`
	TodayInvites         int64   `json:"today_invites"`
	PeriodRebateAmount   float64 `json:"period_rebate_amount"`
	TodayRebateAmount    float64 `json:"today_rebate_amount"`
	PeriodRebateCount    int64   `json:"period_rebate_count"`
	PeriodTransferAmount float64 `json:"period_transfer_amount"`
	PeriodTransferCount  int64   `json:"period_transfer_count"`
	PeriodRefundedAmount float64 `json:"period_refunded_amount"`
	PeriodRefundedCount  int64   `json:"period_refunded_count"`
	PeriodOrderAmount    float64 `json:"period_order_amount"`
}

type AffiliateDashboardDailyPoint struct {
	Date           string  `json:"date"`
	InviteCount    int64   `json:"invite_count"`
	RebateAmount   float64 `json:"rebate_amount"`
	RebateCount    int64   `json:"rebate_count"`
	TransferAmount float64 `json:"transfer_amount"`
	TransferCount  int64   `json:"transfer_count"`
	RefundAmount   float64 `json:"refund_amount"`
}

type AffiliateDashboardTopInviter struct {
	UserID              int64    `json:"user_id"`
	Email               string   `json:"email"`
	Username            string   `json:"username"`
	AffCode             string   `json:"aff_code"`
	AffCodeCustom       bool     `json:"aff_code_custom"`
	EffectiveRebateRate float64  `json:"effective_rebate_rate"`
	CustomRebateRate    *float64 `json:"custom_rebate_rate,omitempty"`
	InvitedCount        int      `json:"invited_count"`
	RebatedInviteeCount int      `json:"rebated_invitee_count"`
	PeriodInvites       int64    `json:"period_invites"`
	PeriodRebateAmount  float64  `json:"period_rebate_amount"`
	HistoryQuota        float64  `json:"history_quota"`
	AvailableQuota      float64  `json:"available_quota"`
	FrozenQuota         float64  `json:"frozen_quota"`
	Debt                float64  `json:"debt"`
}

type AffiliateDashboard struct {
	Days                 int                            `json:"days"`
	Timezone             string                         `json:"timezone"`
	GlobalRebateRate     float64                        `json:"global_rebate_rate"`
	Summary              AffiliateDashboardSummary      `json:"summary"`
	DailySeries          []AffiliateDashboardDailyPoint `json:"daily_series"`
	TopInvitersByRebate  []AffiliateDashboardTopInviter `json:"top_inviters_by_rebate"`
	TopInvitersByInvites []AffiliateDashboardTopInviter `json:"top_inviters_by_invites"`
}
