package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/stretchr/testify/require"
)

func TestArkNativeVideoTaskRoutesAreRegistered(t *testing.T) {
	router := newGatewayRoutesTestRouter(service.PlatformMultimodal)
	registered := map[string]bool{}
	for _, route := range router.Routes() {
		if strings.Contains(route.Path, "/contents/generations/tasks") {
			registered[route.Method+" "+route.Path] = true
		}
	}
	require.Equal(t, map[string]bool{
		"POST /api/v3/contents/generations/tasks":               true,
		"GET /api/v3/contents/generations/tasks/:request_id":    true,
		"DELETE /api/v3/contents/generations/tasks/:request_id": true,
		"POST /v1/contents/generations/tasks":                   true,
		"GET /v1/contents/generations/tasks/:request_id":        true,
		"DELETE /v1/contents/generations/tasks/:request_id":     true,
	}, registered)
}

func TestArkNativeVideoTaskRoutesRejectNonMultimodalGroups(t *testing.T) {
	for _, platform := range []string{service.PlatformOpenAI, service.PlatformComposite, service.PlatformGrok} {
		router := newGatewayRoutesTestRouter(platform)
		for _, tc := range []struct{ method, path, body string }{
			{http.MethodPost, "/api/v3/contents/generations/tasks", `{"model":"m","content":[{"type":"text","text":"x"}]}`},
			{http.MethodGet, "/v1/contents/generations/tasks/cgt-1", ""},
			{http.MethodDelete, "/api/v3/contents/generations/tasks/cgt-1", ""},
		} {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			require.Equal(t, http.StatusNotFound, w.Code, platform+" "+tc.path)
			require.Contains(t, w.Body.String(), "only supported for multimodal groups")
		}
	}
}
