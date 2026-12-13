package admin

import (
	"encoding/json"
	"strings"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/response"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"
	"github.com/gin-gonic/gin"
)

func rejectDelegatedSMTPEndpointChange(
	c *gin.Context,
	previous *appsettings.SystemSettings,
	request *UpdateSettingsRequest,
	sentFields map[string]json.RawMessage,
) bool {
	role, ok := middleware.GetUserRoleFromContext(c)
	if !ok || role == domain.RoleAdmin || previous == nil || request == nil {
		return false
	}
	if fieldSent(sentFields, "smtp_host") && strings.TrimSpace(request.SMTPHost) != strings.TrimSpace(previous.SMTPHost) {
		response.Forbidden(c, "Full administrator session required to change the SMTP server")
		return true
	}
	if fieldSent(sentFields, "smtp_port") && request.SMTPPort != previous.SMTPPort {
		response.Forbidden(c, "Full administrator session required to change the SMTP server")
		return true
	}
	if fieldSent(sentFields, "smtp_username") && strings.TrimSpace(request.SMTPUsername) != strings.TrimSpace(previous.SMTPUsername) {
		response.Forbidden(c, "Full administrator session required to change the SMTP credentials")
		return true
	}
	if fieldSent(sentFields, "smtp_password") && strings.TrimSpace(request.SMTPPassword) != "" {
		response.Forbidden(c, "Full administrator session required to change the SMTP credentials")
		return true
	}
	if fieldSent(sentFields, "smtp_use_tls") && request.SMTPUseTLS != previous.SMTPUseTLS {
		response.Forbidden(c, "Full administrator session required to change SMTP transport security")
		return true
	}
	return false
}

func fieldSent(fields map[string]json.RawMessage, name string) bool {
	_, ok := fields[name]
	return ok
}
