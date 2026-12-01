package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAccountHandlerListLiteReturnsCompactRows(t *testing.T) {
	gin.SetMode(gin.TestMode)
	adminSvc := newStubAdminService()
	now := time.Now().UTC()
	adminSvc.accounts = []service.Account{{
		ID: 11, Name: "lite", Platform: service.PlatformAnthropic, Type: service.AccountTypeOAuth,
		Status: service.StatusActive, Schedulable: true, Concurrency: 3, Priority: 7,
		TempUnschedulableReason: "cooldown", GroupIDs: []int64{5},
		Credentials:        map[string]any{"access_token": "secret"},
		Extra:              map[string]any{"window_cost_limit": 10.0},
		SessionWindowStart: &now, SessionWindowEnd: &now, CreatedAt: now, UpdatedAt: now,
	}}
	repo := &accountListWindowStatsRepoStub{}
	usageService := service.NewAccountUsageService(nil, repo, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	handler := NewAccountHandler(adminSvc, nil, nil, nil, nil, nil, nil, usageService, nil, nil, nil, nil, nil, nil)
	router := gin.New()
	router.GET("/api/v1/admin/accounts", handler.List)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/accounts?page=1&page_size=20&lite=1&include_hourly_usage=1", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Zero(t, repo.batchCalls, "lite rows skip window-cost enrichment")
	require.Zero(t, repo.hourlyUsageCalls, "lite rows skip hourly usage enrichment")

	var payload struct {
		Data struct {
			Items []map[string]any `json:"items"`
			Total int64            `json:"total"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	require.Len(t, payload.Data.Items, 1)
	item := payload.Data.Items[0]
	require.EqualValues(t, 11, item["id"])
	require.Equal(t, "lite", item["name"])
	require.Equal(t, true, item["schedulable"])
	require.Equal(t, "cooldown", item["temp_unschedulable_reason"])
	require.EqualValues(t, 3, item["concurrency"])
	require.EqualValues(t, 0, item["current_concurrency"])
	require.Equal(t, []any{float64(5)}, item["group_ids"])
	require.NotContains(t, item, "credentials")
	require.NotContains(t, item, "extra")
	require.NotContains(t, item, "current_window_cost")

	etag := rec.Header().Get("ETag")
	require.NotEmpty(t, etag)
	again := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/accounts?page=1&page_size=20&lite=1", nil)
	req.Header.Set("If-None-Match", etag)
	router.ServeHTTP(again, req)
	require.Equal(t, http.StatusNotModified, again.Code)

	full := httptest.NewRecorder()
	router.ServeHTTP(full, httptest.NewRequest(http.MethodGet, "/api/v1/admin/accounts?page=1&page_size=20", nil))
	require.Equal(t, http.StatusOK, full.Code)
	require.NotEqual(t, etag, full.Header().Get("ETag"))
	require.Contains(t, full.Body.String(), "\"extra\"")
}
