package middleware

import (
	"net/http"
	"strings"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"

	"github.com/gin-gonic/gin"
)

func AdminComplianceGuard(settingService *appsettings.SettingService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if settingService == nil || isAdminComplianceBypassPath(c.Request.URL.Path) {
			c.Next()
			return
		}

		subject, ok := GetAuthSubjectFromContext(c)
		if !ok {
			AbortWithError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authorization required")
			return
		}

		acknowledged, err := settingService.IsAdminComplianceAcknowledged(c.Request.Context(), subject.UserID)
		if err != nil {
			AbortWithError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error")
			return
		}
		if acknowledged {
			c.Next()
			return
		}

		c.JSON(http.StatusLocked, gin.H{
			"code":    "ADMIN_COMPLIANCE_ACK_REQUIRED",
			"message": "administrator compliance acknowledgement is required",
			"metadata": gin.H{
				"version":          appsettings.AdminComplianceVersion,
				"document_path_zh": appsettings.AdminComplianceDocumentPathZH,
				"document_path_en": appsettings.AdminComplianceDocumentPathEN,
				"document_url_zh":  appsettings.AdminComplianceDocumentURLZH,
				"document_url_en":  appsettings.AdminComplianceDocumentURLEN,
			},
		})
		c.Abort()
	}
}

func isAdminComplianceBypassPath(path string) bool {
	path = strings.TrimSpace(path)
	return path == "/api/v1/admin/compliance" || strings.HasPrefix(path, "/api/v1/admin/compliance/")
}
