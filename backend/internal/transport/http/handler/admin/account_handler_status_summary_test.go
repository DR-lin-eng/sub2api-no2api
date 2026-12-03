package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type stubAccountStatusSummaryService struct {
	service.AdminService
	gotFilter service.AccountStatusSummaryFilter
	summary   *service.AccountStatusSummary
	err       error
}

func (s *stubAccountStatusSummaryService) GetAccountStatusSummary(
	_ context.Context,
	filter service.AccountStatusSummaryFilter,
) (*service.AccountStatusSummary, error) {
	s.gotFilter = filter
	return s.summary, s.err
}

func TestAccountHandlerGetStatusSummary(t *testing.T) {
	gin.SetMode(gin.TestMode)

	stub := &stubAccountStatusSummaryService{
		summary: &service.AccountStatusSummary{
			Total:             42,
			Active:            30,
			RateLimited:       4,
			TempUnschedulable: 2,
			Error:             3,
			Unschedulable:     2,
			Inactive:          1,
		},
	}
	h := &AccountHandler{adminService: stub}

	router := gin.New()
	router.GET("/api/v1/admin/accounts/status-summary", h.GetStatusSummary)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/admin/accounts/status-summary?platform=openai&type=oauth&group=ungrouped&search=%20prod%20&privacy_mode=training_off&oauth_quota=has_quota&excel_bps=enabled&plan_type=plus",
		nil,
	)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, service.AccountStatusSummaryFilter{
		Platform:         "openai",
		AccountType:      "oauth",
		Search:           "prod",
		GroupID:          service.AccountListGroupUngrouped,
		PrivacyMode:      "training_off",
		OAuthQuotaFilter: service.AccountOAuthQuotaFilterHasQuota,
		ExcelBPSFilter:   service.AccountExcelBPSFilterEnabled,
		PlanTypeFilter:   "plus",
	}, stub.gotFilter)

	var body struct {
		Code int                          `json:"code"`
		Data service.AccountStatusSummary `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, 0, body.Code)
	require.Equal(t, int64(42), body.Data.Total)
	require.Equal(t, int64(30), body.Data.Active)
	require.Equal(t, int64(4), body.Data.RateLimited)
	require.Equal(t, int64(2), body.Data.TempUnschedulable)
	require.Equal(t, int64(3), body.Data.Error)
	require.Equal(t, int64(2), body.Data.Unschedulable)
	require.Equal(t, int64(1), body.Data.Inactive)
}

func TestAccountHandlerGetStatusSummaryRejectsInvalidGroup(t *testing.T) {
	gin.SetMode(gin.TestMode)

	stub := &stubAccountStatusSummaryService{summary: &service.AccountStatusSummary{}}
	h := &AccountHandler{adminService: stub}

	router := gin.New()
	router.GET("/api/v1/admin/accounts/status-summary", h.GetStatusSummary)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/accounts/status-summary?group=invalid", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
}
