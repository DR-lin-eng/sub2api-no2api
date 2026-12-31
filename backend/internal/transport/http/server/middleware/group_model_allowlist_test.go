package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGroupModelAllowlistRejectsAndRestoresBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	apiKey := &service.APIKey{Group: &service.Group{
		ID: 1, Platform: service.PlatformOpenAI,
		ModelAllowlist: service.GroupModelAllowlist{Enabled: true, Models: []string{"gpt-5.4"}},
	}}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(string(ContextKeyAPIKey), apiKey)
		c.Next()
	})
	router.Use(GroupModelAllowlist())
	router.POST("/v1/responses", func(c *gin.Context) {
		body, _ := io.ReadAll(c.Request.Body)
		require.Contains(t, string(body), "gpt-5.4")
		c.Status(http.StatusOK)
	})

	allowed := httptest.NewRecorder()
	router.ServeHTTP(allowed, httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4"}`)))
	require.Equal(t, http.StatusOK, allowed.Code)

	blocked := httptest.NewRecorder()
	router.ServeHTTP(blocked, httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-4.1"}`)))
	require.Equal(t, http.StatusNotFound, blocked.Code)
	require.Contains(t, blocked.Body.String(), "gpt-4.1")
}

func TestGroupModelAllowlistChecksGeminiPathAndQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	apiKey := &service.APIKey{Group: &service.Group{
		ID: 1, Platform: service.PlatformGemini,
		ModelAllowlist: service.GroupModelAllowlist{Enabled: true, Models: []string{"gemini-2.5-*"}},
	}}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(string(ContextKeyAPIKey), apiKey)
		c.Next()
	})
	router.Use(GroupModelAllowlist())
	router.GET("/v1beta/models/:model", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/v1/realtime", func(c *gin.Context) { c.Status(http.StatusOK) })

	allowed := httptest.NewRecorder()
	router.ServeHTTP(allowed, httptest.NewRequest(http.MethodGet, "/v1beta/models/gemini-2.5-pro", nil))
	require.Equal(t, http.StatusOK, allowed.Code)
	blocked := httptest.NewRecorder()
	router.ServeHTTP(blocked, httptest.NewRequest(http.MethodGet, "/v1/realtime?model=grok-4.1", nil))
	require.Equal(t, http.StatusNotFound, blocked.Code)
}

func TestOpenAIMessagesLongContextAllowlist(t *testing.T) {
	key := &service.APIKey{Group: &service.Group{ID: 1, Platform: service.PlatformOpenAI, ModelAllowlist: service.GroupModelAllowlist{Enabled: true, Models: []string{"gpt-5.4"}}}}
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set(string(ContextKeyAPIKey), key); c.Next() }, GroupModelAllowlist())
	for _, path := range []string{"/v1/messages", "/v1/responses"} {
		router.POST(path, func(c *gin.Context) { c.Status(http.StatusOK) })
	}
	for _, tc := range []struct {
		platform, path, model string
		want                  int
	}{
		{"openai", "/v1/messages", "gpt-5.4[1M][1m]", 200},
		{"openai", "/v1/messages", "gpt-5.4[1m]-preview", 404},
		{"openai", "/v1/responses", "gpt-5.4[1m]", 404},
		{"composite", "/v1/messages", "gpt-5.4[1m]", 404},
	} {
		key.Group.Platform = tc.platform
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(`{"model":"`+tc.model+`"}`)))
		require.Equal(t, tc.want, w.Code)
	}
}
