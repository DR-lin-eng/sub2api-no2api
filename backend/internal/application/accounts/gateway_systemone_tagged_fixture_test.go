//go:build unit || benchmark || schedulerfixture

package accounts

import (
	http "net/http"
	httptest "net/http/httptest"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	config "github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	gin "github.com/gin-gonic/gin"
)

func newSystemOneTestService(upstream ports.HTTPUpstream) *gatewaycore.GatewayService {
	return newGatewayForComposition(GatewayCompositionFixture{billingService: appbilling.NewBillingService(&config.Config{}, nil), cfg: &config.Config{Security: config.SecurityConfig{URLAllowlist: config.URLAllowlistConfig{AllowInsecureHTTP: true}}}, httpUpstream: upstream})
}

func newSystemOneTestContext() *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/systemone", nil)
	return c
}
