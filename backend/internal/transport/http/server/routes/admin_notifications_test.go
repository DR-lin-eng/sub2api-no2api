package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAdminNotificationsRequireSessionAndStepUp(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, identity := range []struct {
		role, method string
		admin        bool
	}{
		{service.RoleAdmin, service.AuditAuthMethodAdminAPIKey, false},
		{"settings_staff", service.AuditAuthMethodJWT, false},
		{service.RoleAdmin, service.AuditAuthMethodJWT, true},
	} {
		router := gin.New()
		router.Use(func(c *gin.Context) {
			c.Set(string(middleware.ContextKeyUserRole), identity.role)
			c.Set("auth_method", identity.method)
			c.Next()
		})
		registerSettingsRoutes(router.Group("/api/v1/admin"), &handler.Handlers{Admin: &handler.AdminHandlers{}}, func(c *gin.Context) {
			c.AbortWithStatus(http.StatusPreconditionRequired)
		})
		for _, req := range []struct{ method, path string }{
			{"GET", "/notifications"}, {"PUT", "/notifications"}, {"POST", "/notifications/test"},
		} {
			if identity.admin && req.method == "GET" {
				continue
			}
			res := httptest.NewRecorder()
			router.ServeHTTP(res, httptest.NewRequest(req.method, "/api/v1/admin/settings"+req.path, nil))
			if identity.admin {
				require.Equal(t, http.StatusPreconditionRequired, res.Code)
			} else {
				require.Equal(t, http.StatusForbidden, res.Code)
			}
		}
	}
}
