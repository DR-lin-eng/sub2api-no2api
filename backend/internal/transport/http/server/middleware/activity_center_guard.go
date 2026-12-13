package middleware

import (
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/response"

	"github.com/gin-gonic/gin"
)

func ActivityCenterFeatureGuard(settingService *appsettings.SettingService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if settingService != nil && settingService.IsActivityCenterEnabled(c.Request.Context()) {
			c.Next()
			return
		}
		response.Forbidden(c, "Activity center is disabled.")
		c.Abort()
	}
}
