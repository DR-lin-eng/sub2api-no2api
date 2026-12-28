package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain/adminaccess"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler"
	adminhandler "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler/admin"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type scopeAccounts struct {
	service.AccountRepository
	items map[int64]*service.Account
}

func (r *scopeAccounts) GetByIDs(_ context.Context, ids []int64) ([]*service.Account, error) {
	out := make([]*service.Account, 0, len(ids))
	for _, id := range ids {
		if account, ok := r.items[id]; ok {
			out = append(out, account)
		}
	}
	return out, nil
}

type scopeGroups struct {
	service.GroupRepository
	platforms map[int64]string
}

func (r *scopeGroups) GetByID(_ context.Context, id int64) (*service.Group, error) {
	platform, ok := r.platforms[id]
	if !ok {
		return nil, service.ErrGroupNotFound
	}
	return &service.Group{ID: id, Platform: platform}, nil
}

type scopeFixture struct {
	router   *gin.Engine
	settings *service.SettingService
	seen     *adminaccess.Policy
}

func newScopeFixture(t *testing.T) *scopeFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	f := &scopeFixture{settings: service.NewSettingService(&securitySettings{values: map[string]string{}}, nil)}
	users := service.NewUserService(&securityAdminUsers{}, nil, nil, nil)
	resolver := service.NewAdminResourceScopeService(
		&scopeAccounts{items: map[int64]*service.Account{
			1: {ID: 1, Platform: "openai", Type: "oauth", GroupIDs: []int64{10}},
			2: {ID: 2, Platform: "openai", Type: "oauth", GroupIDs: []int64{20}},
			3: {ID: 3, Platform: "openai", Type: "oauth"},
			4: {ID: 4, Platform: "gemini", Type: "oauth", GroupIDs: []int64{10}},
		}},
		&scopeGroups{platforms: map[int64]string{10: "openai", 20: "openai"}},
	)
	f.router = gin.New()
	f.router.Use(gin.HandlerFunc(middleware.NewAdminAuthMiddleware(nil, users, f.settings, nil, resolver)))
	admin := f.router.Group("/api/v1/admin")
	ok := func(c *gin.Context) {
		f.seen = adminaccess.PolicyFromContext(c.Request.Context())
		body, _ := c.GetRawData()
		c.String(http.StatusOK, string(body))
	}
	for _, route := range []string{
		"GET /accounts", "POST /accounts", "GET /accounts/:id", "PUT /accounts/:id", "DELETE /accounts/:id",
		"POST /accounts/batch-delete", "POST /accounts/bulk-update", "POST /accounts/batch", "GET /accounts/upstream-billing-rates",
		"POST /accounts/:id/shadow", "GET /groups", "GET /groups/:id", "PUT /groups/:id", "GET /groups/usage-summary",
		"GET /dashboard/stats", "GET /users", "GET /ops/errors", "GET /proxies",
	} {
		method, path, _ := strings.Cut(route, " ")
		admin.Handle(method, path, ok)
	}
	return f
}

func (f *scopeFixture) key(t *testing.T, input service.AdminAPIKeyCreateInput) string {
	t.Helper()
	input.Name = "scoped"
	_, secret, err := f.settings.CreateAdminAPIKey(t.Context(), input, 1)
	require.NoError(t, err)
	return secret
}

func (f *scopeFixture) do(key, method, path, body string) *httptest.ResponseRecorder {
	f.seen = nil
	request := httptest.NewRequest(method, "/api/v1/admin"+path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("x-api-key", key)
	request.RemoteAddr = "192.0.2.10:4000"
	response := httptest.NewRecorder()
	f.router.ServeHTTP(response, request)
	return response
}

func TestAdminKeyResourcePolicyLimitsAccountsAndGroups(t *testing.T) {
	f := newScopeFixture(t)
	key := f.key(t, service.AdminAPIKeyCreateInput{
		Scopes: []string{service.AdminAPIKeyScopeRead, service.AdminAPIKeyScopeWrite},
		ResourcePolicy: &adminaccess.Policy{Rules: []adminaccess.Rule{
			{GroupIDs: []int64{10}, Platforms: []string{"openai"}, AccountTypes: []string{"oauth"}},
		}},
	})
	cases := []struct {
		method, path, body string
		want               int
	}{
		{http.MethodGet, "/accounts", "", http.StatusOK},
		{http.MethodGet, "/accounts/1", "", http.StatusOK},
		{http.MethodDelete, "/accounts/1", "", http.StatusOK},
		{http.MethodGet, "/accounts/2", "", http.StatusForbidden},
		{http.MethodGet, "/accounts/3", "", http.StatusForbidden},
		{http.MethodGet, "/accounts/4", "", http.StatusForbidden},
		{http.MethodGet, "/accounts/999", "", http.StatusForbidden},
		{http.MethodGet, "/accounts/abc", "", http.StatusForbidden},
		{http.MethodPost, "/accounts/1/shadow", "{}", http.StatusForbidden},
		{http.MethodPost, "/accounts", `{"platform":"openai","type":"oauth","group_ids":[10]}`, http.StatusOK},
		{http.MethodPost, "/accounts", `{"platform":"openai","type":"oauth","group_ids":[10,20]}`, http.StatusForbidden},
		{http.MethodPost, "/accounts", `{"platform":"openai","type":"oauth"}`, http.StatusForbidden},
		{http.MethodPost, "/accounts", `{"platform":"gemini","type":"oauth","group_ids":[10]}`, http.StatusForbidden},
		{http.MethodPost, "/accounts", `not-json`, http.StatusForbidden},
		{http.MethodPut, "/accounts/1", `{"name":"renamed"}`, http.StatusOK},
		{http.MethodPut, "/accounts/1", `{"group_ids":[20]}`, http.StatusForbidden},
		{http.MethodPut, "/accounts/1", `{"group_ids":[]}`, http.StatusForbidden},
		{http.MethodPut, "/accounts/1", `{"type":"apikey"}`, http.StatusForbidden},
		{http.MethodPut, "/accounts/2", `{"group_ids":[10]}`, http.StatusForbidden},
		{http.MethodPost, "/accounts/batch-delete", `{"account_ids":[1]}`, http.StatusOK},
		{http.MethodPost, "/accounts/batch-delete", `{"account_ids":[1,2]}`, http.StatusForbidden},
		{http.MethodPost, "/accounts/batch-delete", `{"account_ids":[1,999]}`, http.StatusForbidden},
		{http.MethodPost, "/accounts/batch-delete", `{"account_ids":[]}`, http.StatusForbidden},
		{http.MethodPost, "/accounts/bulk-update", `{"account_ids":[1],"priority":2}`, http.StatusOK},
		{http.MethodPost, "/accounts/bulk-update", `{"filters":{"platform":"openai"},"priority":2}`, http.StatusOK},
		{http.MethodPost, "/accounts/bulk-update", `{"account_ids":[1],"group_ids":[10]}`, http.StatusForbidden},
		{http.MethodPost, "/accounts/batch", `{"accounts":[]}`, http.StatusForbidden},
		{http.MethodGet, "/accounts/upstream-billing-rates", "", http.StatusForbidden},
		{http.MethodGet, "/groups", "", http.StatusOK},
		{http.MethodGet, "/groups/10", "", http.StatusOK},
		{http.MethodGet, "/groups/20", "", http.StatusForbidden},
		{http.MethodGet, "/groups/999", "", http.StatusForbidden},
		{http.MethodPut, "/groups/10", "{}", http.StatusForbidden},
		{http.MethodGet, "/groups/usage-summary", "", http.StatusForbidden},
		{http.MethodGet, "/dashboard/stats", "", http.StatusForbidden},
		{http.MethodGet, "/proxies", "", http.StatusForbidden},
		{http.MethodGet, "/ops/errors", "", http.StatusForbidden},
		// The umbrella admin.read scope does not reach other families.
		{http.MethodGet, "/users", "", http.StatusForbidden},
	}
	for _, tc := range cases {
		response := f.do(key, tc.method, tc.path, tc.body)
		require.Equalf(t, tc.want, response.Code, "%s %s %s", tc.method, tc.path, tc.body)
		if tc.want == http.StatusOK {
			require.NotNilf(t, f.seen, "%s %s must carry the policy to the repository", tc.method, tc.path)
			require.Equal(t, tc.body, response.Body.String(), "body must be restored for the handler")
		}
	}
}

func TestAdminKeyResourcePolicyCompatibility(t *testing.T) {
	f := newScopeFixture(t)
	both := []string{service.AdminAPIKeyScopeRead, service.AdminAPIKeyScopeWrite}

	unrestricted := f.key(t, service.AdminAPIKeyCreateInput{Scopes: both})
	for _, path := range []string{"/accounts/2", "/groups/usage-summary", "/dashboard/stats", "/users"} {
		require.Equal(t, http.StatusOK, f.do(unrestricted, http.MethodGet, path, "").Code, path)
		require.Nil(t, f.seen)
	}

	// Full access keeps the policy stored but inactive.
	full := f.key(t, service.AdminAPIKeyCreateInput{
		Scopes: both, FullAccess: true, ConfirmFullAccess: true,
		ResourcePolicy: &adminaccess.Policy{Rules: []adminaccess.Rule{{GroupIDs: []int64{10}}}},
	})
	require.Equal(t, http.StatusOK, f.do(full, http.MethodGet, "/accounts/2", "").Code)
	require.Nil(t, f.seen)

	// A policy without rules matches nothing.
	empty := f.key(t, service.AdminAPIKeyCreateInput{Scopes: both, ResourcePolicy: &adminaccess.Policy{}})
	require.Equal(t, http.StatusForbidden, f.do(empty, http.MethodGet, "/accounts/1", "").Code)
	require.Equal(t, http.StatusOK, f.do(empty, http.MethodGet, "/accounts", "").Code)
	require.Empty(t, f.seen.Rules)

	// Other families need their exact scope.
	withUsers := f.key(t, service.AdminAPIKeyCreateInput{
		Scopes:         []string{service.AdminAPIKeyScopeUsersRead},
		ResourcePolicy: &adminaccess.Policy{Rules: []adminaccess.Rule{{AllGroups: true}}},
	})
	require.Equal(t, http.StatusOK, f.do(withUsers, http.MethodGet, "/users", "").Code)
	require.Equal(t, http.StatusForbidden, f.do(withUsers, http.MethodGet, "/accounts", "").Code)

	ungrouped := f.key(t, service.AdminAPIKeyCreateInput{
		Scopes: both, ResourcePolicy: &adminaccess.Policy{Rules: []adminaccess.Rule{{AllGroups: true}}},
	})
	require.Equal(t, http.StatusOK, f.do(ungrouped, http.MethodGet, "/accounts/2", "").Code)
	require.Equal(t, http.StatusForbidden, f.do(ungrouped, http.MethodGet, "/accounts/3", "").Code)
}

func TestAdminKeyAllowedIPs(t *testing.T) {
	f := newScopeFixture(t)
	scopes := []string{service.AdminAPIKeyScopeRead}
	inside := f.key(t, service.AdminAPIKeyCreateInput{Scopes: scopes, AllowedIPs: []string{"192.0.2.0/24"}})
	outside := f.key(t, service.AdminAPIKeyCreateInput{Scopes: scopes, AllowedIPs: []string{"198.51.100.1"}})
	require.Equal(t, http.StatusOK, f.do(inside, http.MethodGet, "/accounts", "").Code)
	response := f.do(outside, http.MethodGet, "/accounts", "")
	require.Equal(t, http.StatusForbidden, response.Code)
	require.Contains(t, response.Body.String(), "ADMIN_API_KEY_IP_NOT_ALLOWED")
}

// Every account and group route must be either in the resource catalog or in
// this reviewed deny list, so a new route cannot be reached by accident.
func TestAdminKeyResourceCatalogCoversAccountAndGroupRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	admin := router.Group("/api/v1/admin")
	handlers := &handler.Handlers{Admin: &handler.AdminHandlers{
		Account: &adminhandler.AccountHandler{}, Group: &adminhandler.GroupHandler{},
	}}
	registerAccountRoutes(admin, handlers, middleware.StepUpAuthMiddleware(func(c *gin.Context) { c.Next() }))
	registerGroupRoutes(admin, handlers)

	denied := map[string]bool{}
	for _, route := range strings.Split(strings.TrimSpace(adminKeyResourceDeniedRoutes), "\n") {
		denied[strings.TrimSpace(route)] = true
	}
	catalog := middleware.AdminKeyResourceCatalogRoutes()
	registered := map[string]bool{}
	for _, route := range router.Routes() {
		key := route.Method + " " + strings.TrimPrefix(route.Path, "/api/v1/admin")
		registered[key] = true
		require.Truef(t, catalog[key] != denied[key], "%s must be exactly one of catalogued or denied", key)
	}
	for key := range catalog {
		require.Truef(t, registered[key], "catalog entry %s has no route", key)
	}
	for key := range denied {
		require.Truef(t, registered[key], "denied entry %s has no route", key)
	}
}

// Cross-account aggregates, provider-wide settings, imports, exports, OAuth
// bootstrap, paid video tests and group configuration writes are outside resource policies.
const adminKeyResourceDeniedRoutes = `
GET /accounts/upstream-billing-rates
GET /accounts/upstream-billing-probe/settings
PUT /accounts/upstream-billing-probe/settings
POST /accounts/upstream-billing-probe/group-preview
GET /accounts/ollama-cloud-usage/settings
PUT /accounts/ollama-cloud-usage/settings
POST /accounts/:id/duplicate
GET /accounts/:id/video-test/options
POST /accounts/:id/video-test
GET /accounts/:id/video-test/:test_id
GET /accounts/:id/video-test/:test_id/content
POST /accounts/check-mixed-channel
POST /accounts/import/codex-session
POST /accounts/sync/crs
POST /accounts/sync/crs/preview
POST /accounts/models/sync-upstream-preview
POST /accounts/batch
GET /accounts/data
POST /accounts/data
GET /accounts/antigravity/default-model-mapping
POST /accounts/:id/shadow
POST /accounts/generate-auth-url
POST /accounts/generate-setup-token-url
POST /accounts/exchange-code
POST /accounts/exchange-setup-token-code
POST /accounts/cookie-auth
POST /accounts/setup-token-cookie-auth
GET /groups/usage-summary
GET /groups/capacity-summary
GET /groups/live-capability
PUT /groups/sort-order
GET /groups/:id/composite-routes
POST /groups/:id/composite-routes
POST /groups/:id/composite-routes/preview
PUT /groups/:id/composite-routes/:route_id
DELETE /groups/:id/composite-routes/:route_id
POST /groups
POST /groups/:id/duplicate
PUT /groups/:id
DELETE /groups/:id
GET /groups/:id/stats
GET /groups/:id/rate-multipliers
PUT /groups/:id/rate-multipliers
DELETE /groups/:id/rate-multipliers
PUT /groups/:id/rpm-overrides
DELETE /groups/:id/rpm-overrides
GET /groups/:id/api-keys
`
