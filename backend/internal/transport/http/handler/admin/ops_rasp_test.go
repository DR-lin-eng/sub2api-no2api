package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/rasp"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpsSettingsSnapshotRASP(t *testing.T) {
	old := rasp.Current()
	t.Cleanup(func() { rasp.Install(old) })
	g := rasp.New(rasp.Audit, false)
	rasp.Install(g)
	require.NoError(t, g.CheckSQL(t.Context(), "SELECT 'not-in-snapshot'; SELECT 1"))
	handler := NewOpsHandler(newRuntimeOpsService(t))
	r := gin.New()
	r.GET("/settings/snapshot", handler.GetSettingsSnapshot)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/settings/snapshot", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotContains(t, rec.Body.String(), "not-in-snapshot")
	var out struct {
		Data opsSettingsSnapshotResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	require.Equal(t, g.Snapshot(), out.Data.RASP)
	require.NotNil(t, out.Data.Runtime)
}
