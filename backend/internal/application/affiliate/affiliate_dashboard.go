package affiliate

import (
	"context"
	"math"
	"strings"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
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

// AdminGetAffiliateSettings returns affiliate policy settings and the current
// feature toggle state.
func (s *AffiliateService) AdminGetAffiliateSettings(ctx context.Context) (*appsettings.AffiliateSettings, error) {
	if s == nil || s.settingService == nil {
		return nil, infraerrors.ServiceUnavailable("SERVICE_UNAVAILABLE", "setting service unavailable")
	}
	return s.settingService.GetAffiliateSettings(ctx), nil
}

// AdminUpdateAffiliateSettings updates affiliate rebate policy settings without
// mutating unrelated system settings.
func (s *AffiliateService) AdminUpdateAffiliateSettings(ctx context.Context, input appsettings.UpdateAffiliateSettingsInput) (*appsettings.AffiliateSettings, error) {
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
func (s *AffiliateService) AdminGetDashboard(ctx context.Context, query AffiliateDashboardQuery) (*domain.AffiliateDashboard, error) {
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

	dashboard, err := s.repo.GetAffiliateDashboard(ctx, domain.AffiliateDashboardRepoRequest{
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
		dashboard = &domain.AffiliateDashboard{}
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

func finalizeAffiliateDashboard(dashboard *domain.AffiliateDashboard, windowStart time.Time, days int, globalRate float64) {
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

	byDate := make(map[string]domain.AffiliateDashboardDailyPoint, len(dashboard.DailySeries))
	for _, point := range dashboard.DailySeries {
		byDate[point.Date] = point
	}
	filled := make([]domain.AffiliateDashboardDailyPoint, 0, days)
	for i := 0; i < days; i++ {
		dateKey := windowStart.AddDate(0, 0, i).Format("2006-01-02")
		if existing, ok := byDate[dateKey]; ok {
			filled = append(filled, existing)
		} else {
			filled = append(filled, domain.AffiliateDashboardDailyPoint{Date: dateKey})
		}
	}
	dashboard.DailySeries = filled

	normalizeTopInviters := func(list []domain.AffiliateDashboardTopInviter) []domain.AffiliateDashboardTopInviter {
		if list == nil {
			return []domain.AffiliateDashboardTopInviter{}
		}
		for i := range list {
			if list[i].CustomRebateRate != nil {
				list[i].EffectiveRebateRate = appsettings.ClampAffiliateRebateRate(*list[i].CustomRebateRate)
			} else {
				list[i].EffectiveRebateRate = appsettings.ClampAffiliateRebateRate(globalRate)
			}
		}
		return list
	}
	dashboard.TopInvitersByRebate = normalizeTopInviters(dashboard.TopInvitersByRebate)
	dashboard.TopInvitersByInvites = normalizeTopInviters(dashboard.TopInvitersByInvites)
}
