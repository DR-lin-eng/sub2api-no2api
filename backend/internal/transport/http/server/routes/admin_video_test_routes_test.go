package routes

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/auditlog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/idempotency"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler/admin"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type videoProbeHTTP struct {
	ports.HTTPUpstream
	posts, queries, downloads int
}

func (u *videoProbeHTTP) Do(r *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	raw := `{"id":"paid-1"}`
	if r.Method == http.MethodPost {
		u.posts++
	} else if r.URL.Host == "cdn.example" {
		u.downloads++
		const marker = "\x00\x00\x00\x18ftypisom000000000000"
		return &http.Response{StatusCode: 200, ContentLength: int64(len(marker)), Header: http.Header{"Content-Type": {"video/mp4"}}, Body: io.NopCloser(strings.NewReader(marker))}, nil
	} else {
		u.queries++
		raw = `{"id":"paid-1","status":"completed","video_url":"https://cdn.example/video.mp4?private=1"}`
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(raw))}, nil
}

func TestAccountVideoGenerationAdminRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	old := idempotency.DefaultIdempotencyCoordinator()
	t.Cleanup(func() { idempotency.SetDefaultIdempotencyCoordinator(old) })
	idempotency.SetDefaultIdempotencyCoordinator(idempotency.NewIdempotencyCoordinator(testutil.NewInMemoryIdempotencyRepo(), idempotency.DefaultIdempotencyConfig()))
	repo := &modelSyncRouteRepo{accounts: map[int64]*domain.Account{31: {ID: 31, Type: domain.AccountTypeAPIKey, Platform: domain.PlatformMultimodal, Status: domain.StatusActive,
		Credentials: map[string]any{"api_key": "fixture-only", "media_protocol": "third_party_video", "base_url": "https://provider.example", "model_mapping": map[string]any{"movie": "vendor-movie"}}}}}
	provider := &videoProbeHTTP{}
	cfg := &config.Config{}
	svc := accounts.NewAccountTestService(repo, nil, nil, nil, nil, provider, cfg, nil)
	gw := gateway.NewOpenAIGatewayService(repo, nil, nil, nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, provider, nil, nil, nil, nil, nil, nil, nil, nil)
	svc.ConfigureGatewayRuntime(gw, nil, nil)
	h := admin.NewAccountHandler(nil, nil, nil, nil, nil, nil, nil, nil, svc, nil, nil, nil, nil, nil)
	group := router.Group("/api/v1/admin")
	group.Use(func(c *gin.Context) {
		if method := c.GetHeader("Test-Auth"); method != "" {
			c.Set("auth_method", method)
			c.Set(string(middleware.ContextKeyUserRole), domain.RoleAdmin)
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
		}
		c.Next()
	})
	registerAccountRoutes(group, &handler.Handlers{Admin: &handler.AdminHandlers{Account: h}}, func(c *gin.Context) {
		if c.GetHeader("Test-Grant") != "granted" {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Next()
	})
	const root = "/api/v1/admin/accounts/31/video-test"
	const payload = `{"model":"movie","duration":4,"resolution":"720p","prompt":"mountains","confirm_charge":true}`
	id := uuid.NewString()
	request := func(method, path, auth, grant, key, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, root+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Test-Auth", auth)
		req.Header.Set("Test-Grant", grant)
		req.Header.Set("Idempotency-Key", key)
		router.ServeHTTP(rec, req)
		require.NotContains(t, rec.Body.String(), "fixture-only")
		require.NotContains(t, rec.Body.String(), "private=1")
		return rec
	}
	for _, path := range []string{"/options", "", "/" + id, "/" + id + "/content"} {
		method := http.MethodGet
		if path == "" {
			method = http.MethodPost
		}
		require.Equal(t, 401, request(method, path, "", "granted", id, payload).Code)
		for _, auth := range []string{auditlog.AuditAuthMethodAdminAPIKey, auditlog.AuditAuthMethodMCPOAuth} {
			require.Equal(t, 403, request(method, path, auth, "granted", id, payload).Code)
		}
	}
	session := auditlog.AuditAuthMethodJWT
	opt := request("GET", "/options", session, "", "", "")
	require.Equal(t, 200, opt.Code, opt.Body.String())
	require.Equal(t, "movie", gjson.Get(opt.Body.String(), "data.models.0.id").Str)
	require.Equal(t, 403, request("POST", "", session, "", id, payload).Code)
	require.Equal(t, 400, request("POST", "", session, "granted", "", payload).Code)
	for _, bad := range []string{payload + "{}", strings.ReplaceAll(payload, "true", "false"), `{"model":"movie","test_id":"paid-1"}`} {
		require.Equal(t, 400, request("POST", "", session, "granted", id, bad).Code)
	}
	require.Zero(t, provider.posts)
	for range 2 {
		res := request("POST", "", session, "granted", id, payload)
		require.Equal(t, 200, res.Code, res.Body.String())
		require.Equal(t, "queued", gjson.Get(res.Body.String(), "data.status").Str)
	}
	require.Equal(t, 400, request("GET", "/paid-1", session, "", "", "").Code)
	res := request("GET", "/"+id, session, "", "", "")
	require.Equal(t, "completed", gjson.Get(res.Body.String(), "data.status").Str, res.Body.String())
	reply := request("GET", "/"+id+"/content", session, "", "", "")
	require.Equal(t, 200, reply.Code)
	require.Contains(t, reply.Body.String(), "ftypisom")
	require.Contains(t, reply.Header().Get("Cache-Control"), "no-store")
	require.Equal(t, 1, provider.posts)
	require.Equal(t, 2, provider.queries)
	require.Equal(t, 1, provider.downloads)
}
