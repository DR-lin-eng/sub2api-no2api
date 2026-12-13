package middleware

import (
	"net/http"
	"strings"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/response"
	"github.com/gin-gonic/gin"
)

// AdminPermissionMiddleware enforces the permission group attached to a JWT user.
// The legacy admin role keeps full access; custom roles are evaluated per admin route.
func AdminPermissionMiddleware(_ *appsettings.SettingService) gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := GetUserRoleFromContext(c)
		path := strings.TrimSuffix(c.Request.URL.Path, "/")
		if role == domain.RoleAdmin || path == "/api/v1/admin/compliance" || path == "/api/v1/admin/compliance/accept" {
			c.Next()
			return
		}
		required := requiredAdminPermission(c.Request.Method, c.Request.URL.Path)
		if required != "" && hasAdminPermission(c, required) {
			c.Next()
			return
		}
		if required == "" {
			required = "admin.only"
		}
		response.Error(c, http.StatusForbidden, "Permission required: "+required)
		c.Abort()
	}
}

func SetAdminPermissions(c *gin.Context, permissions []string) {
	if c == nil {
		return
	}
	c.Set(string(ContextKeyAdminPermissions), append([]string(nil), permissions...))
}

func GetAdminPermissionsFromContext(c *gin.Context) []string {
	if c == nil {
		return nil
	}
	value, exists := c.Get(string(ContextKeyAdminPermissions))
	if !exists {
		return nil
	}
	permissions, _ := value.([]string)
	return append([]string(nil), permissions...)
}

func hasAdminPermission(c *gin.Context, required string) bool {
	for _, permission := range GetAdminPermissionsFromContext(c) {
		if permission == "*" || permission == required {
			return true
		}
	}
	return false
}

func requiredAdminPermission(method, path string) string {
	path = strings.Trim(strings.TrimPrefix(path, "/api/v1/admin/"), "/")
	parts := strings.Split(path, "/")
	read := method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
	switch parts[0] {
	case "chat":
		if strings.HasSuffix(path, "/balance-transfers") {
			return appsettings.PermissionSupportTransfer
		}
		if read {
			return appsettings.PermissionSupportRead
		}
		return appsettings.PermissionSupportWrite
	case "users":
		if path == "users/permission-groups" {
			return appsettings.PermissionUsersManage
		}
		if strings.HasSuffix(path, "/api-keys") || strings.HasSuffix(path, "/auth-identities") {
			return appsettings.PermissionUsersCredentials
		}
		if strings.HasSuffix(path, "/basic") {
			return appsettings.PermissionUsersReadBasic
		}
		if strings.Contains(path, "/balance") || strings.Contains(path, "/platform-quotas") || strings.HasSuffix(path, "/rpm-status") || strings.HasSuffix(path, "/batch-limits") || strings.HasSuffix(path, "/batch-concurrency") || strings.HasSuffix(path, "/replace-group") {
			return appsettings.PermissionUsersBilling
		}
		return appsettings.PermissionUsersManage
	case "dashboard":
		return appsettings.PermissionDashboardRead
	case "announcements":
		return appsettings.PermissionAnnouncementsManage
	case "settings":
		// Delegated settings access must not mint global keys or change its own role grants.
		if strings.HasPrefix(path, "settings/admin-api-key") || path == "settings/permission-groups" {
			return ""
		}
		return appsettings.PermissionSettingsManage
	case "oauth2-provider":
		// Creating trust relationships and rotating client credentials remain
		// full-administrator operations even for delegated settings staff.
		return ""
	case "groups":
		return appsettings.PermissionGroupsManage
	case "accounts", "account-inspection", "account-quality", "state-diagnostics", "proxies", "egress":
		return appsettings.PermissionAccountsManage
	case "openai":
		if len(parts) == 5 && parts[1] == "accounts" && parts[3] == "usage" && (parts[4] == "ws" && method == http.MethodGet || parts[4] == "query" && method == http.MethodPost) {
			return appsettings.PermissionAccountsManage
		}
		return ""
	case "payment":
		return appsettings.PermissionPaymentManage
	default:
		return ""
	}
}
