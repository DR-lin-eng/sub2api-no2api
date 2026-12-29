package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/auditlog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler/admin"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type pricingRouteChannels struct{ ports.ChannelRepository }

func (pricingRouteChannels) GetGroupsInOtherChannels(context.Context, int64, []int64) ([]int64, error) {
	return nil, nil
}

type pricingRouteGroups struct{ ports.GroupRepository }

func (pricingRouteGroups) GetByIDLite(_ context.Context, id int64) (*domain.Group, error) {
	return &domain.Group{ID: id, Status: domain.StatusActive, Platform: "multimodal"}, nil
}

type pricingRouteAccounts struct{ ports.AccountRepository }

func (pricingRouteAccounts) ListModelAvailabilityCandidates(context.Context, *int64, []string, bool) ([]domain.Account, error) {
	return []domain.Account{{Platform: "multimodal", Type: "apikey", Credentials: map[string]any{"api_key": "private-key", "base_url": "https://private-provider.invalid", "model_mapping": map[string]any{"movie": "private-target"}}}}, nil
}

func TestChannelPricingCandidatesAdminRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	ch := routing.NewChannelService(pricingRouteChannels{}, pricingRouteGroups{}, nil, nil)
	h := admin.NewChannelHandler(ch, nil, nil, routing.NewChannelPricingCatalog(ch, pricingRouteAccounts{}, nil))
	group := router.Group("/api/v1/admin")
	group.Use(func(c *gin.Context) {
		if role := c.GetHeader("Test-Role"); role != "" {
			c.Set(string(middleware.ContextKeyUserRole), role)
			c.Set("auth_method", c.GetHeader("Test-Auth"))
		}
		c.Next()
	})
	registerChannelRoutes(group, &handler.Handlers{Admin: &handler.AdminHandlers{Channel: h}})
	post := func(role, auth, payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/channels/pricing/candidates", strings.NewReader(payload))
		req.Header.Set("Test-Role", role)
		req.Header.Set("Test-Auth", auth)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.NotContains(t, rec.Body.String(), "private-")
		return rec
	}
	const body = `{"billing_model_source":"channel_mapped","sections":[{"platform":"multimodal","group_ids":[1],"model_mapping":{"demo":"movie"}}]}`
	require.Equal(t, 401, post("", "", body).Code)
	require.Equal(t, 403, post("user", auditlog.AuditAuthMethodJWT, body).Code)
	require.Equal(t, 403, post(domain.RoleAdmin, auditlog.AuditAuthMethodAdminAPIKey, body).Code)
	require.Equal(t, 403, post(domain.RoleAdmin, auditlog.AuditAuthMethodMCPOAuth, body).Code)
	for _, bad := range []string{"{}", strings.Replace(body, "[1]", "[]", 1), strings.Replace(body, "[1]", "[0]", 1), strings.Replace(body, "multimodal", "composite", 1)} {
		require.Equal(t, 400, post(domain.RoleAdmin, auditlog.AuditAuthMethodJWT, bad).Code)
	}
	rec := post(domain.RoleAdmin, auditlog.AuditAuthMethodJWT, body)
	require.Equal(t, 200, rec.Code)
	require.Equal(t, "private, no-store", rec.Header().Get("Cache-Control"))
	require.JSONEq(t, `[{"platform":"multimodal","model":"movie","aliases":["demo"],"group_ids":[1]}]`, gjson.Get(rec.Body.String(), "data.models").Raw)
}
