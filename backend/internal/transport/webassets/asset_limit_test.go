//go:build embed

package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestLocalAssetAdmissionIsScopedAndReleasesSlots(t *testing.T) {
	server, _, engine := deliveryHarness(t)
	var key string
	for f := range server.manifest().integrity {
		if strings.Contains(f, "/s2a-app-") {
			key = f
			break
		}
	}
	require.NotEmpty(t, key)
	require.Nil(t, server.localLimit)
	server.ConfigureLocalAssetLimits(1, 1)
	limit := server.localLimit
	require.True(t, limit.acquire(server.distFS, key))
	engine.GET("/api/v1/fixture", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	busy := assetRequest(engine, "/"+key, "", false)
	require.Equal(t, 503, busy.Code)
	require.Equal(t, "no-store", busy.Header().Get("Cache-Control"))
	require.NotEmpty(t, busy.Header().Get("Retry-After"))
	for _, path := range []string{"/login", "/logo.svg", "/api/v1/fixture"} {
		require.Equal(t, 200, assetRequest(engine, path, "", false).Code)
	}
	head := httptest.NewRecorder()
	engine.ServeHTTP(head, httptest.NewRequest(http.MethodHead, "/"+key, nil))
	require.Equal(t, 200, head.Code)
	limit.release()
	require.Equal(t, 200, assetRequest(engine, "/"+key, "", false).Code)
	require.Empty(t, limit.slots)
	for range 50 {
		if assetRequest(engine, "/"+key, "", false).Code == 503 {
			require.Empty(t, limit.slots)
			return
		}
	}
	t.Fatal("byte budget was not enforced")
}
