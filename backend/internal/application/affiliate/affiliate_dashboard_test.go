//go:build unit

package affiliate

import (
	"context"
	"testing"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

type affiliateDashboardRepoStub struct {
	lastReq   domain.AffiliateDashboardRepoRequest
	dashboard *domain.AffiliateDashboard
	err       error
}

func (s *affiliateDashboardRepoStub) EnsureUserAffiliate(context.Context, int64) (*domain.AffiliateSummary, error) {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) GetAffiliateByCode(context.Context, string) (*domain.AffiliateSummary, error) {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) BindInviter(context.Context, int64, int64) (bool, error) {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) AccrueQuota(context.Context, int64, int64, float64, int, *int64) (bool, error) {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) GetAccruedRebateFromInvitee(context.Context, int64, int64) (float64, error) {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) ThawFrozenQuota(context.Context, int64) (float64, error) {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) WithdrawQuota(context.Context, int64, float64, string) (*domain.AffiliateWithdrawResult, error) {
	return nil, nil
}

func (s *affiliateDashboardRepoStub) TransferQuotaToBalance(context.Context, int64) (float64, float64, error) {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) ListInvitees(context.Context, int64, int) ([]domain.AffiliateInvitee, error) {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) UpdateUserAffCode(context.Context, int64, string) error {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) ResetUserAffCode(context.Context, int64) (string, error) {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) SetUserRebateRate(context.Context, int64, *float64) error {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) BatchSetUserRebateRate(context.Context, []int64, *float64) error {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) ListUsersWithCustomSettings(context.Context, domain.AffiliateAdminFilter) ([]domain.AffiliateAdminEntry, int64, error) {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) ListAffiliateInviteRecords(context.Context, domain.AffiliateRecordFilter) ([]domain.AffiliateInviteRecord, int64, error) {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) ListAffiliateRebateRecords(context.Context, domain.AffiliateRecordFilter) ([]domain.AffiliateRebateRecord, int64, error) {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) ListAffiliateTransferRecords(context.Context, domain.AffiliateRecordFilter) ([]domain.AffiliateTransferRecord, int64, error) {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) GetAffiliateUserOverview(context.Context, int64) (*domain.AffiliateUserOverview, error) {
	panic("unexpected call")
}

func (s *affiliateDashboardRepoStub) GetAffiliateDashboard(_ context.Context, req domain.AffiliateDashboardRepoRequest) (*domain.AffiliateDashboard, error) {
	s.lastReq = req
	if s.err != nil {
		return nil, s.err
	}
	return s.dashboard, nil
}

type affiliateSettingRepoStub struct {
	values map[string]string
}

func (s *affiliateSettingRepoStub) Get(context.Context, string) (*domain.Setting, error) {
	return nil, domain.ErrSettingNotFound
}

func (s *affiliateSettingRepoStub) GetValue(_ context.Context, key string) (string, error) {
	v, ok := s.values[key]
	if !ok {
		return "", domain.ErrSettingNotFound
	}
	return v, nil
}

func (s *affiliateSettingRepoStub) Set(_ context.Context, key, value string) error {
	s.values[key] = value
	return nil
}

func (s *affiliateSettingRepoStub) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		if v, ok := s.values[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}

func (s *affiliateSettingRepoStub) SetMultiple(_ context.Context, settings map[string]string) error {
	for k, v := range settings {
		s.values[k] = v
	}
	return nil
}

func (s *affiliateSettingRepoStub) GetAll(context.Context) (map[string]string, error) {
	out := make(map[string]string, len(s.values))
	for k, v := range s.values {
		out[k] = v
	}
	return out, nil
}

func (s *affiliateSettingRepoStub) Delete(_ context.Context, key string) error {
	delete(s.values, key)
	return nil
}

func TestAffiliateService_AdminSettingsReadAndUpdate(t *testing.T) {
	t.Parallel()

	settingRepo := &affiliateSettingRepoStub{
		values: map[string]string{
			domain.SettingKeyAffiliateEnabled:              "true",
			domain.SettingKeyAffiliateRebateRate:           "15",
			domain.SettingKeyAffiliateRebateFreezeHours:    "24",
			domain.SettingKeyAffiliateRebateDurationDays:   "90",
			domain.SettingKeyAffiliateRebatePerInviteeCap:  "100",
			domain.SettingKeyAffiliateAdminRechargeEnabled: "false",
		},
	}
	settingSvc := appsettings.NewSettingService(settingRepo, nil)
	svc := NewAffiliateService(nil, settingSvc, nil, nil)

	got, err := svc.AdminGetAffiliateSettings(context.Background())
	require.NoError(t, err)
	require.True(t, got.AffiliateEnabled)
	require.False(t, got.AdminRechargeRebateEnabled)
	require.InDelta(t, 15.0, got.AffiliateRebateRate, 1e-9)
	require.Equal(t, 24, got.AffiliateRebateFreezeHours)
	require.Equal(t, 90, got.AffiliateRebateDurationDays)
	require.InDelta(t, 100.0, got.AffiliateRebatePerInviteeCap, 1e-9)

	// Partial update + boundary clamping
	adminRecharge := true
	rate := 125.0 // clamped to 100
	freeze := 999 // clamped to 720
	days := -5    // reset to default 0
	capVal := 250.5

	updated, err := svc.AdminUpdateAffiliateSettings(context.Background(), appsettings.UpdateAffiliateSettingsInput{
		AdminRechargeRebateEnabled:   &adminRecharge,
		AffiliateRebateRate:          &rate,
		AffiliateRebateFreezeHours:   &freeze,
		AffiliateRebateDurationDays:  &days,
		AffiliateRebatePerInviteeCap: &capVal,
	})
	require.NoError(t, err)
	require.True(t, updated.AffiliateEnabled)
	require.True(t, updated.AdminRechargeRebateEnabled)
	require.InDelta(t, 100.0, updated.AffiliateRebateRate, 1e-9)
	require.Equal(t, appsettings.AffiliateRebateFreezeHoursMax, updated.AffiliateRebateFreezeHours)
	require.Equal(t, appsettings.AffiliateRebateDurationDaysDefault, updated.AffiliateRebateDurationDays)
	require.InDelta(t, 250.5, updated.AffiliateRebatePerInviteeCap, 1e-9)
}

func TestAffiliateService_AdminGetDashboardFillsDailySeriesAndRates(t *testing.T) {
	t.Parallel()

	customRate := 35.0
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	now := time.Now().In(loc)
	todayKey := now.Format("2006-01-02")

	repo := &affiliateDashboardRepoStub{
		dashboard: &domain.AffiliateDashboard{
			Summary: domain.AffiliateDashboardSummary{
				TotalInvites:           10,
				TotalActiveInviters:    3,
				TotalRebatedInvitees:   4,
				TotalHistoryQuota:      200,
				TotalAvailableQuota:    60,
				TotalFrozenQuota:       20,
				TotalTransferredAmount: 110,
				TotalRefundedAmount:    10,
				TotalDebt:              5,
				CustomUsersCount:       2,
				PeriodInvites:          4,
				TodayInvites:           1,
				PeriodRebateAmount:     80,
				TodayRebateAmount:      20,
				PeriodRebateCount:      5,
				PeriodTransferAmount:   50,
				PeriodTransferCount:    2,
			},
			DailySeries: []domain.AffiliateDashboardDailyPoint{
				{
					Date:           todayKey,
					InviteCount:    1,
					RebateAmount:   20,
					RebateCount:    2,
					TransferAmount: 10,
					TransferCount:  1,
				},
			},
			TopInvitersByRebate: []domain.AffiliateDashboardTopInviter{
				{UserID: 1, Email: "vip@example.com", CustomRebateRate: &customRate, HistoryQuota: 120},
				{UserID: 2, Email: "normal@example.com", HistoryQuota: 80},
			},
		},
	}

	settingRepo := &affiliateSettingRepoStub{
		values: map[string]string{
			domain.SettingKeyAffiliateRebateRate: "25",
		},
	}
	settingSvc := appsettings.NewSettingService(settingRepo, nil)
	svc := NewAffiliateService(repo, settingSvc, nil, nil)

	out, err := svc.AdminGetDashboard(context.Background(), AffiliateDashboardQuery{
		Days:     7,
		Timezone: "Asia/Shanghai",
		TopLimit: 5,
	})
	require.NoError(t, err)
	require.Equal(t, 7, out.Days)
	require.Equal(t, "Asia/Shanghai", out.Timezone)
	require.InDelta(t, 25.0, out.GlobalRebateRate, 1e-9)
	require.InDelta(t, 40.0, out.Summary.RebateConversionRate, 1e-9)
	require.InDelta(t, 55.0, out.Summary.TransferRate, 1e-9)
	require.Len(t, out.DailySeries, 7)
	require.Equal(t, todayKey, out.DailySeries[6].Date)
	require.Equal(t, int64(1), out.DailySeries[6].InviteCount)
	require.InDelta(t, 20.0, out.DailySeries[6].RebateAmount, 1e-9)

	require.Len(t, out.TopInvitersByRebate, 2)
	require.InDelta(t, 35.0, out.TopInvitersByRebate[0].EffectiveRebateRate, 1e-9)
	require.InDelta(t, 25.0, out.TopInvitersByRebate[1].EffectiveRebateRate, 1e-9)
	require.NotNil(t, out.TopInvitersByInvites)
}
