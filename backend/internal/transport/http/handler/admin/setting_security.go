package admin

import (
	"encoding/json"
	"slices"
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
	if (fieldSent(sentFields, "frontend_url_allowlist") && request.FrontendURLAllowlist != nil && !slices.Equal(request.FrontendURLAllowlist, previous.FrontendURLAllowlist)) ||
		(fieldSent(sentFields, "frontend_url") && strings.TrimSpace(request.FrontendURL) != strings.TrimSpace(previous.FrontendURL)) {
		response.Forbidden(c, "Full administrator required to change password reset destinations")
		return true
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

// Changing a script source is reserved for an interactive full administrator.
// Preserve the previous document on partial changes and unrelated/stale saves.
func (h *SettingHandler) prepareFrontendAssetChange(c *gin.Context, previous *appsettings.SystemSettings, req *UpdateSettingsRequest, fields map[string]json.RawMessage, omitted appsettings.OmittedSettingKeys) bool {
	const key = domain.SettingKeyFrontendAssets
	raw, present := fields[key]
	req.FrontendAssets = previous.FrontendAssets
	if !present || strings.TrimSpace(string(raw)) == "null" {
		omitted[key] = struct{}{}
		return true
	}
	if err := json.Unmarshal(raw, &req.FrontendAssets); err != nil {
		response.BadRequest(c, "Invalid frontend asset settings")
		return false
	}
	next, err := h.settingService.NormalizeFrontendAssets(req.FrontendAssets)
	if err != nil {
		response.BadRequest(c, err.Error())
		return false
	}
	req.FrontendAssets = next
	if next == previous.FrontendAssets {
		omitted[key] = struct{}{}
		return true
	}
	role, _ := middleware.GetUserRoleFromContext(c)
	subject, authenticated := middleware.GetAuthSubjectFromContext(c)
	if _, machine := middleware.MachineCredentialReason(c); machine || !authenticated || subject.UserID <= 0 || role != domain.RoleAdmin {
		response.Forbidden(c, "Full administrator session required to change frontend asset delivery")
		return false
	}
	if !previous.StepUpEnabled {
		return true
	}
	if h.totpService == nil || h.userService == nil {
		middleware.AbortWithError(c, 503, "STEP_UP_UNAVAILABLE", "Step-up verification service unavailable")
		return false
	}
	return middleware.EnforceStepUpAlways(c, h.totpService, h.userService)
}

func fieldSent(fields map[string]json.RawMessage, name string) bool {
	_, ok := fields[name]
	return ok
}
