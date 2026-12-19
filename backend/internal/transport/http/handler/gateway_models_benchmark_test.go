package handler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
)

// Measure the unfiltered handler separately from the new composite policy.
func BenchmarkGatewayModelsUnrestricted(b *testing.B) {
	gin.SetMode(gin.TestMode)
	mapping := make(map[string]any, 100)
	for i := range 100 {
		id := fmt.Sprintf("public-%03d", i)
		mapping[id] = id
	}
	g := &service.Group{ID: 57, Platform: service.PlatformDeepseek}
	repo := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{g.ID: {{ID: 1, Platform: g.Platform, Type: service.AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": mapping}}}}}
	h := newGatewayModelsHandlerForTest(repo)
	key := &service.APIKey{Group: g, GroupID: &g.ID}
	b.ReportAllocs()
	for b.Loop() {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
		c.Set(string(middleware.ContextKeyAPIKey), key)
		h.Models(c)
		if rec.Code != 200 || rec.Body.Len() < 1000 {
			b.Fatal(rec.Code)
		}
	}
}
