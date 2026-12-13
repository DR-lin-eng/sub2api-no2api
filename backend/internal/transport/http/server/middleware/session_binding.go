package middleware

import (
	"strings"

	appauditlog "github.com/DR-lin-eng/sub2api-no2api/internal/application/auditlog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ip"

	"github.com/gin-gonic/gin"
)

// SessionBindingContext injects the same request-scoped IP used by every
// limiter, ACL and audit consumer. The argument remains for source compatibility.
func SessionBindingContext(_ any) gin.HandlerFunc {
	return func(c *gin.Context) {
		if isCredentialKeyRequestPath(c.Request.URL.Path) {
			c.Next()
			return
		}
		binding := newSessionBinding(c)
		c.Request = c.Request.WithContext(domain.WithSessionBinding(c.Request.Context(), binding))
		c.Next()
	}
}

// requestSessionBinding 返回当前请求的会话指纹，优先取 SessionBindingContext
// 注入的解析结果；注入缺失时回退到统一解析器的安全直连结果。
func requestSessionBinding(c *gin.Context) *domain.SessionBinding {
	if binding := domain.SessionBindingFromContext(c.Request.Context()); binding != nil {
		return binding
	}
	return &domain.SessionBinding{
		IP:        ip.GetClientIP(c),
		UserAgent: normalizePersistentText(c.Request.UserAgent(), maxPersistentUserAgentBytes),
	}
}

// SecurityClientIP 返回当前请求用于安全敏感记录（审计日志等）的客户端 IP。
// 与会话绑定、API Key IP 限制共用请求级统一解析结果。
func SecurityClientIP(c *gin.Context) string {
	if binding := domain.SessionBindingFromContext(c.Request.Context()); binding != nil &&
		strings.TrimSpace(binding.IP) != "" {
		return binding.IP
	}
	return ip.GetClientIP(c)
}

func newSessionBinding(c *gin.Context) *domain.SessionBinding {
	userAgent := normalizePersistentText(c.Request.UserAgent(), maxPersistentUserAgentBytes)
	c.Request.Header.Set("User-Agent", userAgent)
	return &domain.SessionBinding{IP: ip.GetClientIP(c), UserAgent: userAgent}
}

// enforceSessionBinding 校验 access token 的会话指纹（始终绑定 UA，按可信代理配置可选绑定 IP）。
// 指纹不匹配时：撤销该会话家族的所有 refresh token、写入审计安全事件、返回 401。
// 返回 false 表示请求已被中断。
//
// 兼容性：claims.BindingHash 为空（功能上线前签发的旧 token）时放行，
// 该会话在下一次 refresh 轮转时会自动获得绑定。
func enforceSessionBinding(
	c *gin.Context,
	authService *identity.AuthService,
	settingService *appsettings.SettingService,
	auditService *appauditlog.AuditLogService,
	claims *domain.JWTClaims,
) bool {
	if settingService == nil || !settingService.IsSessionBindingEnabled(c.Request.Context()) {
		return true
	}
	if claims == nil || claims.BindingHash == "" {
		return true
	}
	binding := requestSessionBinding(c)
	current := binding.Hash()
	if current == "" || current == claims.BindingHash {
		return true
	}

	if authService != nil {
		_ = authService.RevokeSessionFamily(c.Request.Context(), claims.SessionID)
	}
	if auditService != nil {
		uid := claims.UserID
		path := c.FullPath()
		if path == "" {
			path = c.Request.URL.Path
		}
		auditService.Record(&domain.AuditLog{
			ActorUserID: &uid,
			ActorEmail:  claims.Email,
			ActorRole:   claims.Role,
			AuthMethod:  appauditlog.AuditAuthMethodJWT,
			Action:      appauditlog.AuditActionSessionBindingMismatch,
			Method:      c.Request.Method,
			Path:        path,
			ClientIP:    binding.IP,
			UserAgent:   normalizePersistentText(c.Request.UserAgent(), maxPersistentUserAgentBytes),
			StatusCode:  401,
		})
	}
	AbortWithError(c, 401, "SESSION_BINDING_MISMATCH", "Session network fingerprint changed, please login again")
	return false
}
