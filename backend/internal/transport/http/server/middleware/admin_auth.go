// Package middleware provides HTTP middleware for authentication, authorization, and request processing.
package middleware

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	appadmin "github.com/DR-lin-eng/sub2api-no2api/internal/application/admin"
	appauditlog "github.com/DR-lin-eng/sub2api-no2api/internal/application/auditlog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain/adminaccess"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/migrationhttp"

	"github.com/gin-gonic/gin"
)

// NewAdminAuthMiddleware 创建管理员认证中间件
func NewAdminAuthMiddleware(
	authService *identity.AuthService,
	userService *identity.UserService,
	settingService *appsettings.SettingService,
	auditService *appauditlog.AuditLogService,
	resourceScopes *appadmin.AdminResourceScopeService,
) AdminAuthMiddleware {
	var resolver AdminResourceScopeResolver
	if resourceScopes != nil {
		resolver = resourceScopes
	}
	return AdminAuthMiddleware(adminAuth(authService, userService, settingService, auditService, resolver))
}

// adminAuth 管理员认证中间件实现
// 支持两种认证方式（通过不同的 header 区分）：
// 1. Admin API Key: x-api-key: <admin-api-key>
// 2. JWT Token: Authorization: Bearer <jwt-token> (需要管理员角色)
func adminAuth(
	authService *identity.AuthService,
	userService *identity.UserService,
	settingService *appsettings.SettingService,
	auditService *appauditlog.AuditLogService,
	resourceScopes AdminResourceScopeResolver,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader(migrationhttp.Header) != "" {
			serveMigrationHTTP(c, settingService, userService)
			return
		}
		// WebSocket upgrade requests cannot set Authorization headers in browsers.
		// For admin WebSocket endpoints (e.g. Ops realtime), allow passing the JWT via
		// Sec-WebSocket-Protocol (subprotocol list) using a prefixed token item:
		//   Sec-WebSocket-Protocol: sub2api-admin, jwt.<token>
		if isWebSocketUpgradeRequest(c) {
			if token := extractJWTFromWebSocketSubprotocol(c); token != "" {
				if !validateJWTForAdmin(c, token, authService, userService, settingService, auditService) {
					return
				}
				c.Next()
				return
			}
		}

		// 检查 x-api-key header（Admin API Key 认证）
		apiKey := c.GetHeader("x-api-key")
		if apiKey != "" {
			if !validateAdminAPIKey(c, apiKey, settingService, userService, resourceScopes) {
				return
			}
			c.Next()
			return
		}

		// 检查 Authorization header（JWT 认证）
		authHeader := c.GetHeader("Authorization")
		if authHeader != "" {
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
				token := strings.TrimSpace(parts[1])
				if token == "" {
					AbortWithError(c, 401, "UNAUTHORIZED", "Authorization required")
					return
				}
				if !validateJWTForAdmin(c, token, authService, userService, settingService, auditService) {
					return
				}
				c.Next()
				return
			}
		}

		// 无有效认证信息
		AbortWithError(c, 401, "UNAUTHORIZED", "Authorization required")
	}
}

func isWebSocketUpgradeRequest(c *gin.Context) bool {
	if c == nil || c.Request == nil {
		return false
	}
	// RFC6455 handshake uses:
	//   Connection: Upgrade
	//   Upgrade: websocket
	upgrade := strings.ToLower(strings.TrimSpace(c.GetHeader("Upgrade")))
	if upgrade != "websocket" {
		return false
	}
	connection := strings.ToLower(c.GetHeader("Connection"))
	return strings.Contains(connection, "upgrade")
}

func extractJWTFromWebSocketSubprotocol(c *gin.Context) string {
	if c == nil {
		return ""
	}
	raw := strings.TrimSpace(c.GetHeader("Sec-WebSocket-Protocol"))
	if raw == "" {
		return ""
	}

	// The header is a comma-separated list of tokens. We reserve the prefix "jwt."
	// for carrying the admin JWT.
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if strings.HasPrefix(p, "jwt.") {
			token := strings.TrimSpace(strings.TrimPrefix(p, "jwt."))
			if token != "" {
				return token
			}
		}
	}
	return ""
}

// validateAdminAPIKey 验证管理员 API Key
func validateAdminAPIKey(
	c *gin.Context,
	key string,
	settingService *appsettings.SettingService,
	userService *identity.UserService,
	resourceScopes AdminResourceScopeResolver,
) bool {
	if settingService == nil {
		AbortWithError(c, 500, "INTERNAL_ERROR", "Internal server error")
		return false
	}
	keyInfo, err := settingService.AuthenticateAdminAPIKey(c.Request.Context(), key)
	if err != nil || keyInfo == nil {
		AbortWithError(c, 401, "INVALID_ADMIN_KEY", "Invalid admin API key")
		return false
	}
	if !adminAPIKeyRequestAllowed(c, keyInfo.Scopes, keyInfo.FullAccess) {
		AbortWithError(c, 403, "ADMIN_API_KEY_SCOPE_REQUIRED", "Admin API key does not have permission for this operation")
		return false
	}
	if !adminaccess.IPAllowed(keyInfo.AllowedIPs, SecurityClientIP(c)) {
		AbortWithError(c, 403, "ADMIN_API_KEY_IP_NOT_ALLOWED", "Admin API key is not allowed from this address")
		return false
	}
	if !enforceAdminKeyResourceScope(c, keyInfo, resourceScopes) {
		return false
	}

	// 获取真实的管理员用户
	admin, err := userService.GetFirstAdmin(c.Request.Context())
	if err != nil {
		AbortWithError(c, 500, "INTERNAL_ERROR", "No admin user found")
		return false
	}

	setAuthSubject(c, admin.ID, admin.Concurrency, admin.SchedulingTier)
	c.Set(string(ContextKeyUserRole), admin.Role)
	SetAdminPermissions(c, []string{"*"})
	c.Set(ContextKeyAuthEmail, admin.Email)
	c.Set("auth_method", "admin_api_key")
	c.Set("admin_api_key_id", keyInfo.ID)
	c.Set("admin_api_key_scopes", append([]string(nil), keyInfo.Scopes...))
	return true
}

func adminAPIKeyRequestAllowed(c *gin.Context, scopes []string, fullAccess bool) bool {
	if c == nil || c.Request == nil {
		return false
	}

	path := strings.TrimSpace(c.Request.URL.Path)
	// These endpoints return credentials, account exports, or database backup
	// access even though they use GET; a machine key must never reach them.
	if path == "/api/v1/admin/chat" || strings.HasPrefix(path, "/api/v1/admin/chat/") {
		return false
	}
	for _, denied := range []string{
		"/api/v1/admin/accounts/data",
		"/api/v1/admin/proxies/data",
	} {
		if path == denied {
			return false
		}
	}
	if strings.HasPrefix(path, "/api/v1/admin/backups/") && strings.HasSuffix(path, "/download-url") {
		return false
	}
	if strings.HasPrefix(path, "/api/v1/admin/site-migration/") {
		mode, _, _ := strings.Cut(strings.TrimPrefix(path, "/api/v1/admin/site-migration/"), "/")
		return c.Request.Method == http.MethodPost && (mode == "export" || mode == "import") && (slices.Contains(scopes, "admin.migration."+mode) || slices.Contains(scopes, "admin.migration.users."+mode) || slices.Contains(scopes, "admin.migration.userkeys."+mode))
	}
	// A dedicated read-only grant adds no other account access. Existing
	// account readers continue through the ordinary scope checks below.
	if c.Request.Method == http.MethodGet && slices.Contains(scopes, appsettings.AdminAPIKeyScopeClaudeResetsRead) &&
		strings.HasPrefix(path, "/api/v1/admin/accounts/") {
		id, tail, ok := strings.Cut(strings.TrimPrefix(path, "/api/v1/admin/accounts/"), "/")
		if ok && id != "" && tail == "claude/reset-credits" {
			return true
		}
	}
	required := adminAPIKeyRequiredScope(c.Request.Method, path)
	// Confirmed full-access keys cover ordinary read/write families; secret
	// material still requires its explicit scope.
	if fullAccess && required != appsettings.AdminAPIKeyScopeRedeemSecrets {
		return true
	}
	for _, scope := range scopes {
		// This endpoint exposes provider email addresses and local account IDs,
		// so the broad admin.read scope is intentionally insufficient.
		if path == "/api/v1/admin/account-quality/degraded-accounts" && scope == appsettings.AdminAPIKeyScopeRead {
			continue
		}
		if scope == required || scope == appsettings.AdminAPIKeyScopeRead && strings.HasSuffix(required, ".read") || scope == appsettings.AdminAPIKeyScopeWrite && strings.HasSuffix(required, ".write") {
			return true
		}
	}
	return false
}

func adminAPIKeyRequiredScope(method, path string) string {
	if strings.EqualFold(method, http.MethodGet) && path == "/api/v1/admin/redeem-codes/export" ||
		strings.EqualFold(method, http.MethodPost) && path == "/api/v1/admin/redeem-codes/export-generated" {
		return appsettings.AdminAPIKeyScopeRedeemSecrets
	}
	read := strings.EqualFold(method, http.MethodGet) ||
		strings.EqualFold(method, http.MethodHead) ||
		strings.EqualFold(method, http.MethodOptions)
	verb := ".write"
	if read {
		verb = ".read"
	}
	switch {
	case strings.HasPrefix(path, "/api/v1/admin/users"):
		return appsettings.AdminAPIKeyScopeUsersRead[:len(appsettings.AdminAPIKeyScopeUsersRead)-len(".read")] + verb
	case strings.HasPrefix(path, "/api/v1/admin/accounts"):
		return appsettings.AdminAPIKeyScopeAccountsRead[:len(appsettings.AdminAPIKeyScopeAccountsRead)-len(".read")] + verb
	case strings.HasPrefix(path, "/api/v1/admin/account-inspection"):
		return appsettings.AdminAPIKeyScopeAccountsRead[:len(appsettings.AdminAPIKeyScopeAccountsRead)-len(".read")] + verb
	case strings.HasPrefix(path, "/api/v1/admin/account-quality"):
		return appsettings.AdminAPIKeyScopeAccountsRead[:len(appsettings.AdminAPIKeyScopeAccountsRead)-len(".read")] + verb
	case strings.HasPrefix(path, "/api/v1/admin/settings"):
		return appsettings.AdminAPIKeyScopeSettingsRead[:len(appsettings.AdminAPIKeyScopeSettingsRead)-len(".read")] + verb
	case strings.HasPrefix(path, "/api/v1/admin/backups"):
		return appsettings.AdminAPIKeyScopeBackupsRead[:len(appsettings.AdminAPIKeyScopeBackupsRead)-len(".read")] + verb
	case strings.HasPrefix(path, "/api/v1/admin/system"):
		return appsettings.AdminAPIKeyScopeSystemRead[:len(appsettings.AdminAPIKeyScopeSystemRead)-len(".read")] + verb
	case strings.HasPrefix(path, "/api/v1/admin/audit"):
		return appsettings.AdminAPIKeyScopeAuditRead[:len(appsettings.AdminAPIKeyScopeAuditRead)-len(".read")] + verb
	case strings.HasPrefix(path, "/api/v1/admin/ops"):
		return appsettings.AdminAPIKeyScopeOpsRead[:len(appsettings.AdminAPIKeyScopeOpsRead)-len(".read")] + verb
	default:
		if read {
			return appsettings.AdminAPIKeyScopeRead
		}
		return appsettings.AdminAPIKeyScopeWrite
	}
}

// validateJWTForAdmin 验证 JWT 并检查管理员权限
func validateJWTForAdmin(
	c *gin.Context,
	token string,
	authService *identity.AuthService,
	userService *identity.UserService,
	settingService *appsettings.SettingService,
	auditService *appauditlog.AuditLogService,
) bool {
	// 验证 JWT token
	claims, err := authService.ValidateToken(token)
	if err != nil {
		if errors.Is(err, identity.ErrTokenExpired) {
			AbortWithError(c, 401, "TOKEN_EXPIRED", "Token has expired")
			return false
		}
		AbortWithError(c, 401, "INVALID_TOKEN", "Invalid token")
		return false
	}

	// 从数据库获取用户
	user, err := userService.GetByID(c.Request.Context(), claims.UserID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			AbortWithError(c, 401, "USER_NOT_FOUND", "User not found")
		} else {
			// Keep temporary storage failures retryable; returning 401 would
			// make the browser clear an otherwise valid session.
			AbortWithError(c, 500, "INTERNAL_ERROR", "Failed to load user")
		}
		return false
	}

	// 检查用户状态
	if !user.IsActive() {
		AbortWithError(c, 401, "USER_INACTIVE", "User account is not active")
		return false
	}

	// 校验 TokenVersion，确保管理员改密后旧 token 失效
	if claims.TokenVersion != user.TokenVersion {
		AbortWithError(c, 401, "TOKEN_REVOKED", "Token has been revoked (password changed)")
		return false
	}

	// 会话绑定校验：始终绑定 UA，按可信代理配置可选绑定 IP（功能可在系统设置中关闭）
	if !enforceSessionBinding(c, authService, settingService, auditService, claims) {
		return false
	}

	// 管理员角色保持全量权限；自定义权限组至少需要一个已配置权限。
	permissions, permissionErr := settingService.PermissionsForRole(c.Request.Context(), user.Role)
	if permissionErr != nil {
		AbortWithError(c, 500, "INTERNAL_ERROR", "Unable to load permission group")
		return false
	}
	if !user.IsAdmin() && len(permissions) == 0 {
		AbortWithError(c, 403, "FORBIDDEN", "Admin access required")
		return false
	}

	setAuthSubject(c, user.ID, user.Concurrency, user.SchedulingTier)
	c.Set(string(ContextKeyUserRole), user.Role)
	SetAdminPermissions(c, permissions)
	c.Set(ContextKeyAuthEmail, user.Email)
	c.Set(ContextKeySessionID, claims.SessionID)
	if claims.ExpiresAt != nil {
		c.Set(string(ContextKeyJWTExpiresAt), claims.ExpiresAt.Time)
	}
	c.Set("auth_method", "jwt")

	return true
}
