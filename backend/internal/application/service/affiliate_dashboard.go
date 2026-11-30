package service

import (
	"context"
	"math"
	"strings"
	"time"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
)

const (
	affiliateDashboardDefaultDays     = 30
	affiliateDashboardMaxDays         = 365
	affiliateDashboardDefaultTopLimit = 10
	affiliateDashboardMaxTopLimit     = 50
)

type AffiliateDashboardQuery struct {
	Days     int
	Timezone string
	TopLimit int
}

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

// AdminGetAffiliateSettings returns affiliate policy settings and the current
// feature toggle state.
func (s *AffiliateService) AdminGetAffiliateSettings(ctx context.Context) (*AffiliateSettings, error) {
	if s == nil || s.settingService == nil {
		return nil, infraerrors.ServiceUnavailable("SERVICE_UNAVAILABLE", "setting service unavailable")
	}
	return s.settingService.GetAffiliateSettings(ctx), nil
}

// AdminUpdateAffiliateSettings updates affiliate rebate policy settings without
// mutating unrelated system settings.
func (s *AffiliateService) AdminUpdateAffiliateSettings(ctx context.Context, input UpdateAffiliateSettingsInput) (*AffiliateSettings, error) {
	if s == nil || s.settingService == nil {
		return nil, infraerrors.ServiceUnavailable("SERVICE_UNAVAILABLE", "setting service unavailable")
	}
	if input.AffiliateRebateRate != nil {
		v := *input.AffiliateRebateRate
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, infraerrors.BadRequest("INVALID_RATE", "invalid rebate rate")
		}
	}
	if input.AffiliateRebatePerInviteeCap != nil {
		v := *input.AffiliateRebatePerInviteeCap
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, infraerrors.BadRequest("INVALID_CAP", "invalid per-invitee rebate cap")
		}
	}
	return s.settingService.UpdateAffiliateSettings(ctx, input)
}

// AdminGetDashboard returns aggregated affiliate KPIs, daily trends, and top
// inviter leaderboards for the requested rolling window.
func (s *AffiliateService) AdminGetDashboard(ctx context.Context, query AffiliateDashboardQuery) (*AffiliateDashboard, error) {
	if s == nil || s.repo == nil {
		return nil, infraerrors.ServiceUnavailable("SERVICE_UNAVAILABLE", "affiliate service unavailable")
	}

	days := query.Days
	if days <= 0 {
		days = affiliateDashboardDefaultDays
	}
	if days > affiliateDashboardMaxDays {
		days = affiliateDashboardMaxDays
	}

	topLimit := query.TopLimit
	if topLimit <= 0 {
		topLimit = affiliateDashboardDefaultTopLimit
	}
	if topLimit > affiliateDashboardMaxTopLimit {
		topLimit = affiliateDashboardMaxTopLimit
	}

	tzName, loc := resolveAffiliateDashboardTimezone(query.Timezone)
	now := time.Now().In(loc)
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	windowStart := todayStart.AddDate(0, 0, -(days - 1))

	dashboard, err := s.repo.GetAffiliateDashboard(ctx, AffiliateDashboardRepoRequest{
		Days:        days,
		Timezone:    tzName,
		WindowStart: windowStart,
		TodayStart:  todayStart,
		TopLimit:    topLimit,
	})
	if err != nil {
		return nil, err
	}
	if dashboard == nil {
		dashboard = &AffiliateDashboard{}
	}

	globalRate := s.globalRebateRatePercent(ctx)
	dashboard.Days = days
	dashboard.Timezone = tzName
	dashboard.GlobalRebateRate = globalRate
	finalizeAffiliateDashboard(dashboard, windowStart, days, globalRate)
	return dashboard, nil
}

func resolveAffiliateDashboardTimezone(raw string) (string, *time.Location) {
	candidate := strings.TrimSpace(raw)
	if candidate != "" && !strings.EqualFold(candidate, "Local") {
		if loc, err := time.LoadLocation(candidate); err == nil {
			return candidate, loc
		}
	}
	serverTZ := strings.TrimSpace(timezone.Name())
	if serverTZ != "" && !strings.EqualFold(serverTZ, "Local") {
		if loc, err := time.LoadLocation(serverTZ); err == nil {
			return serverTZ, loc
		}
	}
	return "UTC", time.UTC
}

func finalizeAffiliateDashboard(dashboard *AffiliateDashboard, windowStart time.Time, days int, globalRate float64) {
	summary := &dashboard.Summary
	if summary.TotalInvites > 0 {
		summary.RebateConversionRate = roundTo(float64(summary.TotalRebatedInvitees)*100/float64(summary.TotalInvites), 2)
		if summary.RebateConversionRate > 100 {
			summary.RebateConversionRate = 100
		}
	}
	if summary.TotalHistoryQuota > 0 {
		summary.TransferRate = roundTo(summary.TotalTransferredAmount*100/summary.TotalHistoryQuota, 2)
		if summary.TransferRate > 100 {
			summary.TransferRate = 100
		}
	}

	byDate := make(map[string]AffiliateDashboardDailyPoint, len(dashboard.DailySeries))
	for _, point := range dashboard.DailySeries {
		byDate[point.Date] = point
	}
	filled := make([]AffiliateDashboardDailyPoint, 0, days)
	for i := 0; i < days; i++ {
		dateKey := windowStart.AddDate(0, 0, i).Format("2006-01-02")
		if existing, ok := byDate[dateKey]; ok {
			filled = append(filled, existing)
		} else {
			filled = append(filled, AffiliateDashboardDailyPoint{Date: dateKey})
		}
	}
	dashboard.DailySeries = filled

	normalizeTopInviters := func(list []AffiliateDashboardTopInviter) []AffiliateDashboardTopInviter {
		if list == nil {
			return []AffiliateDashboardTopInviter{}
		}
		for i := range list {
			if list[i].CustomRebateRate != nil {
				list[i].EffectiveRebateRate = clampAffiliateRebateRate(*list[i].CustomRebateRate)
			} else {
				list[i].EffectiveRebateRate = clampAffiliateRebateRate(globalRate)
			}
		}
		return list
	}
	dashboard.TopInvitersByRebate = normalizeTopInviters(dashboard.TopInvitersByRebate)
	dashboard.TopInvitersByInvites = normalizeTopInviters(dashboard.TopInvitersByInvites)
}
