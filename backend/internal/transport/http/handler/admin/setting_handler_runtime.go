package admin

import (
	"context"
	"strings"
	"time"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/response"
	"github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler/dto"

	"github.com/gin-gonic/gin"
)

// GetAdminAPIKey 获取管理员 API Key 状态
// GET /api/v1/admin/settings/admin-api-key
func (h *SettingHandler) GetAdminAPIKey(c *gin.Context) {
	maskedKey, exists, err := h.settingService.GetAdminAPIKeyStatus(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, gin.H{
		"exists":     exists,
		"masked_key": maskedKey,
	})
}

// RegenerateAdminAPIKey 生成/重新生成管理员 API Key
// POST /api/v1/admin/settings/admin-api-key/regenerate
func (h *SettingHandler) RegenerateAdminAPIKey(c *gin.Context) {
	key, err := h.settingService.GenerateAdminAPIKey(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, gin.H{
		"key": key, // 完整 key 只在生成时返回一次
	})
}

// DeleteAdminAPIKey 删除管理员 API Key
// DELETE /api/v1/admin/settings/admin-api-key
func (h *SettingHandler) DeleteAdminAPIKey(c *gin.Context) {
	if err := h.settingService.DeleteAdminAPIKey(c.Request.Context()); err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, gin.H{"message": "Admin API key deleted"})
}

// GetOverloadCooldownSettings 获取529过载冷却配置
// GET /api/v1/admin/settings/overload-cooldown
func (h *SettingHandler) GetOverloadCooldownSettings(c *gin.Context) {
	settings, err := h.settingService.GetOverloadCooldownSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, dto.OverloadCooldownSettings{
		Enabled:         settings.Enabled,
		CooldownMinutes: settings.CooldownMinutes,
	})
}

// UpdateOverloadCooldownSettingsRequest 更新529过载冷却配置请求
type UpdateOverloadCooldownSettingsRequest struct {
	Enabled         bool `json:"enabled"`
	CooldownMinutes int  `json:"cooldown_minutes"`
}

// UpdateOverloadCooldownSettings 更新529过载冷却配置
// PUT /api/v1/admin/settings/overload-cooldown
func (h *SettingHandler) UpdateOverloadCooldownSettings(c *gin.Context) {
	var req UpdateOverloadCooldownSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	settings := &domain.OverloadCooldownSettings{
		Enabled:         req.Enabled,
		CooldownMinutes: req.CooldownMinutes,
	}

	if err := h.settingService.SetOverloadCooldownSettings(c.Request.Context(), settings); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	updatedSettings, err := h.settingService.GetOverloadCooldownSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, dto.OverloadCooldownSettings{
		Enabled:         updatedSettings.Enabled,
		CooldownMinutes: updatedSettings.CooldownMinutes,
	})
}

// GetRateLimit429CooldownSettings 获取429默认回避配置
// GET /api/v1/admin/settings/rate-limit-429-cooldown
func (h *SettingHandler) GetRateLimit429CooldownSettings(c *gin.Context) {
	settings, err := h.settingService.GetRateLimit429CooldownSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, dto.RateLimit429CooldownSettings{
		Enabled:                             settings.Enabled,
		CooldownSeconds:                     settings.CooldownSeconds,
		AutoDisableEnabled:                  settings.AutoDisableEnabled,
		AutoDisableThreshold:                settings.AutoDisableThreshold,
		AutoDisableQuotaCheckEnabled:        settings.AutoDisableQuotaCheckEnabled,
		AutoEnableAfterQuotaResetEnabled:    settings.AutoEnableAfterQuotaResetEnabled,
		AutoEnableWhenQuotaAvailableEnabled: settings.AutoEnableWhenQuotaAvailableEnabled,
	})
}

// UpdateRateLimit429CooldownSettingsRequest 更新429默认回避配置请求
type UpdateRateLimit429CooldownSettingsRequest struct {
	Enabled                             bool  `json:"enabled"`
	CooldownSeconds                     int   `json:"cooldown_seconds"`
	AutoDisableEnabled                  bool  `json:"auto_disable_enabled"`
	AutoDisableThreshold                int   `json:"auto_disable_threshold"`
	AutoDisableQuotaCheckEnabled        *bool `json:"auto_disable_quota_check_enabled"`
	AutoEnableAfterQuotaResetEnabled    *bool `json:"auto_enable_after_quota_reset_enabled"`
	AutoEnableWhenQuotaAvailableEnabled *bool `json:"auto_enable_when_quota_available_enabled"`
}

// UpdateRateLimit429CooldownSettings 更新429默认回避配置
// PUT /api/v1/admin/settings/rate-limit-429-cooldown
func (h *SettingHandler) UpdateRateLimit429CooldownSettings(c *gin.Context) {
	var req UpdateRateLimit429CooldownSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	current, err := h.settingService.GetRateLimit429CooldownSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	quotaCheckEnabled := current.AutoDisableQuotaCheckEnabled
	if req.AutoDisableQuotaCheckEnabled != nil {
		quotaCheckEnabled = *req.AutoDisableQuotaCheckEnabled
	}
	autoEnableAfterReset := current.AutoEnableAfterQuotaResetEnabled
	if req.AutoEnableAfterQuotaResetEnabled != nil {
		autoEnableAfterReset = *req.AutoEnableAfterQuotaResetEnabled
	}
	autoEnableWhenAvailable := current.AutoEnableWhenQuotaAvailableEnabled
	if req.AutoEnableWhenQuotaAvailableEnabled != nil {
		autoEnableWhenAvailable = *req.AutoEnableWhenQuotaAvailableEnabled
	}

	settings := &domain.RateLimit429CooldownSettings{
		Enabled:                             req.Enabled,
		CooldownSeconds:                     req.CooldownSeconds,
		AutoDisableEnabled:                  req.AutoDisableEnabled,
		AutoDisableThreshold:                req.AutoDisableThreshold,
		AutoDisableQuotaCheckEnabled:        quotaCheckEnabled,
		AutoEnableAfterQuotaResetEnabled:    autoEnableAfterReset,
		AutoEnableWhenQuotaAvailableEnabled: autoEnableWhenAvailable,
	}

	if err := h.settingService.SetRateLimit429CooldownSettings(c.Request.Context(), settings); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	updatedSettings, err := h.settingService.GetRateLimit429CooldownSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, dto.RateLimit429CooldownSettings{
		Enabled:                             updatedSettings.Enabled,
		CooldownSeconds:                     updatedSettings.CooldownSeconds,
		AutoDisableEnabled:                  updatedSettings.AutoDisableEnabled,
		AutoDisableThreshold:                updatedSettings.AutoDisableThreshold,
		AutoDisableQuotaCheckEnabled:        updatedSettings.AutoDisableQuotaCheckEnabled,
		AutoEnableAfterQuotaResetEnabled:    updatedSettings.AutoEnableAfterQuotaResetEnabled,
		AutoEnableWhenQuotaAvailableEnabled: updatedSettings.AutoEnableWhenQuotaAvailableEnabled,
	})
}

// GetOpenAIImagesOAuthUnavailableCooldownSettings 获取 OAuth 图片工具不可用冷却配置
// GET /api/v1/admin/settings/openai-images-oauth-unavailable-cooldown
func (h *SettingHandler) GetOpenAIImagesOAuthUnavailableCooldownSettings(c *gin.Context) {
	settings, err := h.settingService.GetOpenAIImagesOAuthUnavailableCooldownSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, dto.OpenAIImagesOAuthUnavailableCooldownSettings{CooldownMinutes: settings.CooldownMinutes})
}

// UpdateOpenAIImagesOAuthUnavailableCooldownSettingsRequest 更新 OAuth 图片工具不可用冷却配置请求
type UpdateOpenAIImagesOAuthUnavailableCooldownSettingsRequest struct {
	CooldownMinutes int `json:"cooldown_minutes"`
}

// UpdateOpenAIImagesOAuthUnavailableCooldownSettings 更新 OAuth 图片工具不可用冷却配置
// PUT /api/v1/admin/settings/openai-images-oauth-unavailable-cooldown
func (h *SettingHandler) UpdateOpenAIImagesOAuthUnavailableCooldownSettings(c *gin.Context) {
	var req UpdateOpenAIImagesOAuthUnavailableCooldownSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	settings := &appsettings.OpenAIImagesOAuthUnavailableCooldownSettings{CooldownMinutes: req.CooldownMinutes}
	if err := h.settingService.SetOpenAIImagesOAuthUnavailableCooldownSettings(c.Request.Context(), settings); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, dto.OpenAIImagesOAuthUnavailableCooldownSettings{CooldownMinutes: settings.CooldownMinutes})
}

func (h *SettingHandler) GetOAuth401CleanupSettings(c *gin.Context) {
	settings, err := h.settingService.GetOAuth401CleanupSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, dto.OAuth401CleanupSettings{Enabled: settings.Enabled, RevokeSameWorkspace: settings.RevokeSameWorkspace})
}

func (h *SettingHandler) UpdateOAuth401CleanupSettings(c *gin.Context) {
	var req dto.UpdateOAuth401CleanupSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	settings, err := h.settingService.GetOAuth401CleanupSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if req.Enabled != nil {
		settings.Enabled = *req.Enabled
	}
	if req.RevokeSameWorkspace != nil {
		settings.RevokeSameWorkspace = *req.RevokeSameWorkspace
	}
	if err := h.settingService.SetOAuth401CleanupSettings(c.Request.Context(), settings); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, dto.OAuth401CleanupSettings{Enabled: settings.Enabled, RevokeSameWorkspace: settings.RevokeSameWorkspace})
}

// GetGlobalTempUnschedulableSettings 获取全局临时不可调度配置
// GET /api/v1/admin/settings/temp-unschedulable
func (h *SettingHandler) GetGlobalTempUnschedulableSettings(c *gin.Context) {
	settings, err := h.settingService.GetGlobalTempUnschedulableSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, dto.GlobalTempUnschedulableSettings{Enabled: settings.Enabled})
}

type UpdateGlobalTempUnschedulableSettingsRequest struct {
	Enabled bool `json:"enabled"`
}

// UpdateGlobalTempUnschedulableSettings 更新全局临时不可调度配置
// PUT /api/v1/admin/settings/temp-unschedulable
func (h *SettingHandler) UpdateGlobalTempUnschedulableSettings(c *gin.Context) {
	var req UpdateGlobalTempUnschedulableSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	settings := &appsettings.GlobalTempUnschedulableSettings{Enabled: req.Enabled}
	if err := h.settingService.SetGlobalTempUnschedulableSettings(c.Request.Context(), settings); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if !req.Enabled && h.tempUnschedulableCleaner != nil {
		if _, err := h.tempUnschedulableCleaner.Clear(c.Request.Context()); err != nil {
			response.ErrorFrom(c, err)
			return
		}
	}

	response.Success(c, dto.GlobalTempUnschedulableSettings{Enabled: req.Enabled})
}

// GetCodexSimulationSettings returns the admin-managed A/B/C switches without
// exposing the persisted identity secret.
// GET /api/v1/admin/settings/codex-simulation
func (h *SettingHandler) GetCodexSimulationSettings(c *gin.Context) {
	settings, err := h.settingService.GetCodexSimulationSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, h.codexSimulationSettingsDTO(c, settings))
}

// GetStateDiagnostics returns redacted runtime state diagnostics for the
// dedicated admin page. It never returns Turn State or encrypted_content
// values.
// GET /api/v1/admin/state-diagnostics
func (h *SettingHandler) GetStateDiagnostics(c *gin.Context) {
	if h.openAIGatewayService == nil {
		response.Success(c, dto.CodexTurnStateObservability{GeneratedAt: time.Now().UTC(), Scope: "current_node", Items: []dto.CodexTurnStateObservation{}})
		return
	}
	response.Success(c, codexTurnStateObservabilityDTO(h.openAIGatewayService.CodexTurnStateObservability(c.Request.Context())))
}

// GetCodexTurnStateObservability keeps the settings endpoint as a compatibility
// alias for older admin clients.
// GET /api/v1/admin/settings/codex-simulation/observability
func (h *SettingHandler) GetCodexTurnStateObservability(c *gin.Context) {
	h.GetStateDiagnostics(c)
}

// UpdateCodexSimulationSettings persists an explicit DB override. The service
// preserves or generates the hidden identity secret as needed.
// PUT /api/v1/admin/settings/codex-simulation
func (h *SettingHandler) UpdateCodexSimulationSettings(c *gin.Context) {
	var req dto.UpdateCodexSimulationSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if req.FullSimulationEnabled == nil || req.ContinuationMode == nil || req.StateTTLSeconds == nil {
		response.BadRequest(c, "full_simulation_enabled, continuation_mode, and state_ttl_seconds are required")
		return
	}

	mode := strings.ToLower(strings.TrimSpace(*req.ContinuationMode))
	switch mode {
	case "off", "shadow", "enforce":
	default:
		response.BadRequest(c, "continuation_mode must be one of off|shadow|enforce")
		return
	}
	if *req.StateTTLSeconds <= 0 {
		response.BadRequest(c, "state_ttl_seconds must be positive")
		return
	}

	current, err := h.settingService.GetCodexSimulationSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	cLevelEnabled := current.CLevelSimulationEnabled
	if req.CLevelSimulationEnabled != nil {
		cLevelEnabled = *req.CLevelSimulationEnabled
	}
	prewarmForceEnabled := current.CodexPrewarmContinuationForceEnabled
	if req.CodexPrewarmContinuationForceEnabled != nil {
		prewarmForceEnabled = *req.CodexPrewarmContinuationForceEnabled
	}
	prewarmRoleRewriteDisabled := current.CodexPrewarmRoleRewriteDisabled
	if req.CodexPrewarmRoleRewriteDisabled != nil {
		prewarmRoleRewriteDisabled = *req.CodexPrewarmRoleRewriteDisabled
	}
	experimentalTransportEnabled := current.ExperimentalTransportEnabled
	if req.ExperimentalTransportEnabled != nil {
		experimentalTransportEnabled = *req.ExperimentalTransportEnabled
	}
	turnStateReplayEnabled := current.TurnStateReplayEnabled
	if req.TurnStateReplayEnabled != nil {
		turnStateReplayEnabled = *req.TurnStateReplayEnabled
	}
	turnStateAutoReplayEnabled := current.TurnStateAutoReplayEnabled
	if req.TurnStateAutoReplayEnabled != nil {
		turnStateAutoReplayEnabled = *req.TurnStateAutoReplayEnabled
	}
	turnStateProxyProbeEnabled := current.TurnStateProxyProbeEnabled
	if req.TurnStateProxyProbeEnabled != nil {
		turnStateProxyProbeEnabled = *req.TurnStateProxyProbeEnabled
	}
	turnStateProbeProxyID := current.TurnStateProbeProxyID
	if req.TurnStateProbeProxyID != nil {
		value := *req.TurnStateProbeProxyID
		if value <= 0 {
			turnStateProbeProxyID = nil
		} else {
			turnStateProbeProxyID = &value
		}
	}
	turnStateTargetLength := current.TurnStateTargetLength
	if req.TurnStateTargetLength != nil {
		if *req.TurnStateTargetLength < 1 || *req.TurnStateTargetLength > 8192 {
			response.BadRequest(c, "turn_state_target_length must be between 1 and 8192")
			return
		}
		turnStateTargetLength = *req.TurnStateTargetLength
	}
	turnStateWatchModels := current.TurnStateWatchModels
	if req.TurnStateWatchModels != nil {
		turnStateWatchModels = *req.TurnStateWatchModels
	}
	turnStates := current.TurnStates
	if req.TurnStates != nil {
		turnStates = *req.TurnStates
	}
	settings, err := h.settingService.SetCodexSimulationSettings(c.Request.Context(), &appsettings.CodexSimulationSettings{
		FullSimulationEnabled:                *req.FullSimulationEnabled,
		CLevelSimulationEnabled:              cLevelEnabled,
		ExperimentalTransportEnabled:         experimentalTransportEnabled,
		CodexPrewarmContinuationForceEnabled: prewarmForceEnabled,
		CodexPrewarmRoleRewriteDisabled:      prewarmRoleRewriteDisabled,
		TurnStateReplayEnabled:               turnStateReplayEnabled,
		TurnStateAutoReplayEnabled:           turnStateAutoReplayEnabled,
		TurnStateProxyProbeEnabled:           turnStateProxyProbeEnabled,
		TurnStateProbeProxyID:                turnStateProbeProxyID,
		TurnStateTargetLength:                turnStateTargetLength,
		TurnStateWatchModels:                 turnStateWatchModels,
		TurnStates:                           turnStates,
		TurnStateAccountIDs:                  current.TurnStateAccountIDs,
		ContinuationMode:                     mode,
		StateTTLSeconds:                      *req.StateTTLSeconds,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, h.codexSimulationSettingsDTO(c, settings))
}

// SyncCodexTurnStates copies states captured by healthy account-quality probes
// into the replay pool while retaining manual, globally applicable entries.
// POST /api/v1/admin/settings/codex-simulation/sync-turn-states
func (h *SettingHandler) SyncCodexTurnStates(c *gin.Context) {
	settings, err := h.settingService.SyncCodexTurnStatesFromAccountQuality(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, h.codexSimulationSettingsDTO(c, settings))
}

// RestoreOriginalCodexBehavior is the fail-safe control-plane action. It does
// not consume form values and can overwrite a malformed persisted document.
// POST /api/v1/admin/settings/codex-simulation/restore-original
func (h *SettingHandler) RestoreOriginalCodexBehavior(c *gin.Context) {
	settings, err := h.settingService.ForceDisableCodexSimulationSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, h.codexSimulationSettingsDTO(c, settings))
}

func (h *SettingHandler) codexSimulationSettingsDTO(c *gin.Context, settings *appsettings.CodexSimulationSettings) dto.CodexSimulationSettings {
	if settings == nil {
		return dto.CodexSimulationSettings{}
	}
	var observability *dto.CodexTurnStateObservability
	if h != nil && h.openAIGatewayService != nil {
		ctx := context.Background()
		if c != nil && c.Request != nil {
			ctx = c.Request.Context()
		}
		value := codexTurnStateObservabilityDTO(h.openAIGatewayService.CodexTurnStateObservability(ctx))
		observability = &value
	}
	return dto.CodexSimulationSettings{
		FullSimulationEnabled:                settings.FullSimulationEnabled,
		CLevelSimulationEnabled:              settings.CLevelSimulationEnabled,
		ExperimentalTransportEnabled:         settings.ExperimentalTransportEnabled,
		CodexPrewarmContinuationForceEnabled: settings.CodexPrewarmContinuationForceEnabled,
		CodexPrewarmRoleRewriteDisabled:      settings.CodexPrewarmRoleRewriteDisabled,
		TurnStateReplayEnabled:               settings.TurnStateReplayEnabled,
		TurnStateAutoReplayEnabled:           settings.TurnStateAutoReplayEnabled,
		TurnStateProxyProbeEnabled:           settings.TurnStateProxyProbeEnabled,
		TurnStateProbeProxyID:                settings.TurnStateProbeProxyID,
		TurnStateTargetLength:                settings.TurnStateTargetLength,
		TurnStateWatchModels:                 append([]string{}, settings.TurnStateWatchModels...),
		TurnStates:                           append([]string{}, settings.TurnStates...),
		ContinuationMode:                     settings.ContinuationMode,
		StateTTLSeconds:                      settings.StateTTLSeconds,
		IdentitySecretConfigured:             settings.IdentitySecretConfigured(),
		TurnStateObservability:               observability,
	}
}

func codexTurnStateObservabilityDTO(snapshot gatewaycore.CodexTurnStateObservabilitySnapshot) dto.CodexTurnStateObservability {
	items := make([]dto.CodexTurnStateObservation, 0, len(snapshot.Items))
	for _, item := range snapshot.Items {
		items = append(items, dto.CodexTurnStateObservation{
			AccountID: item.AccountID, Model: item.Model, Source: item.Source, ProxyEnabled: item.ProxyEnabled,
			LastSeenAt: item.LastSeenAt, LastResponseAt: item.LastResponseAt, LastResponseHadState: item.LastResponseHadState, LastAcceptedAt: item.LastAcceptedAt, StateDigest: item.StateDigest, LengthMatch: item.LengthMatch,
			State:            dto.CodexTurnStateTokenMetadata{Valid: item.State.Valid, Expired: item.State.Expired, Version: item.State.Version, VersionHex: item.State.VersionHex, TokenCharacters: item.State.TokenCharacters, TokenBytes: item.State.TokenBytes, TokenBytesKnown: item.State.TokenBytesKnown, IssuedAt: item.State.IssuedAt, EstimatedExpiresAt: item.State.EstimatedExpiresAt, ParseError: item.State.ParseError},
			EncryptedContent: dto.CodexEncryptedContentObservation{LastBytes: item.EncryptedContent.LastBytes, LastBytesKnown: item.EncryptedContent.LastBytesKnown, BaselineBytes: item.EncryptedContent.BaselineBytes, DeltaBytes: item.EncryptedContent.DeltaBytes, Classification: item.EncryptedContent.Classification, LastObservedAt: item.EncryptedContent.LastObservedAt},
			Rotation:         dto.CodexTurnStateRotationObservation{Count: item.Rotation.Count, LastAt: item.Rotation.LastAt, LastReason: item.Rotation.LastReason},
			Probe:            dto.CodexTurnStateProbeObservation{MissingSince: item.Probe.MissingSince, LastHealthyAt: item.Probe.LastHealthyAt, NextProbeAt: item.Probe.NextProbeAt, InFlight: item.Probe.InFlight, Recovering: item.Probe.Recovering},
		})
	}
	return dto.CodexTurnStateObservability{GeneratedAt: snapshot.GeneratedAt, Scope: snapshot.Scope, Enabled: snapshot.Enabled, TargetLength: snapshot.TargetLength, TokenTTLSeconds: snapshot.TokenTTLSeconds, Items: items}
}

// GetStreamTimeoutSettings 获取流超时处理配置
// GET /api/v1/admin/settings/stream-timeout
func (h *SettingHandler) GetStreamTimeoutSettings(c *gin.Context) {
	settings, err := h.settingService.GetStreamTimeoutSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, dto.StreamTimeoutSettings{
		ResponseHeaderTimeoutDegradationEnabled:   settings.ResponseHeaderTimeoutDegradationEnabled,
		ResponseHeaderTimeoutSeconds:              settings.ResponseHeaderTimeoutSeconds,
		Enabled:                                   settings.Enabled,
		Action:                                    settings.Action,
		TempUnschedMinutes:                        settings.TempUnschedMinutes,
		ThresholdCount:                            settings.ThresholdCount,
		ThresholdWindowMinutes:                    settings.ThresholdWindowMinutes,
		OpenAIFirstOutputTimeoutSeconds:           settings.OpenAIFirstOutputTimeoutSeconds,
		OpenAIHighEffortFirstOutputTimeoutSeconds: settings.OpenAIHighEffortFirstOutputTimeoutSeconds,
		StreamKeepaliveIntervalSeconds:            settings.StreamKeepaliveIntervalSeconds,
	})
}

// GetRectifierSettings 获取请求整流器配置
// GET /api/v1/admin/settings/rectifier
func (h *SettingHandler) GetRectifierSettings(c *gin.Context) {
	settings, err := h.settingService.GetRectifierSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	patterns := settings.APIKeySignaturePatterns
	if patterns == nil {
		patterns = []string{}
	}
	response.Success(c, dto.RectifierSettings{
		Enabled:                  settings.Enabled,
		ThinkingSignatureEnabled: settings.ThinkingSignatureEnabled,
		ThinkingBudgetEnabled:    settings.ThinkingBudgetEnabled,
		ThinkingDisplayMode:      settings.ThinkingDisplayMode,
		APIKeySignatureEnabled:   settings.APIKeySignatureEnabled,
		APIKeySignaturePatterns:  patterns,
	})
}

// UpdateRectifierSettingsRequest 更新整流器配置请求
type UpdateRectifierSettingsRequest struct {
	Enabled                  bool     `json:"enabled"`
	ThinkingSignatureEnabled bool     `json:"thinking_signature_enabled"`
	ThinkingBudgetEnabled    bool     `json:"thinking_budget_enabled"`
	ThinkingDisplayMode      string   `json:"thinking_display_mode"`
	APIKeySignatureEnabled   bool     `json:"apikey_signature_enabled"`
	APIKeySignaturePatterns  []string `json:"apikey_signature_patterns"`
}

// UpdateRectifierSettings 更新请求整流器配置
// PUT /api/v1/admin/settings/rectifier
func (h *SettingHandler) UpdateRectifierSettings(c *gin.Context) {
	var req UpdateRectifierSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	// 校验并清理自定义匹配关键词
	const maxPatterns = 50
	const maxPatternLen = 500
	if len(req.APIKeySignaturePatterns) > maxPatterns {
		response.BadRequest(c, "Too many signature patterns (max 50)")
		return
	}
	var cleanedPatterns []string
	for _, p := range req.APIKeySignaturePatterns {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if len(p) > maxPatternLen {
			response.BadRequest(c, "Signature pattern too long (max 500 characters)")
			return
		}
		cleanedPatterns = append(cleanedPatterns, p)
	}

	displayMode := strings.TrimSpace(req.ThinkingDisplayMode)
	if displayMode == "" {
		displayMode = appsettings.ThinkingDisplayModeDisplayOnly
	}
	switch displayMode {
	case appsettings.ThinkingDisplayModeOff, appsettings.ThinkingDisplayModeDisplayOnly, appsettings.ThinkingDisplayModeForce:
	default:
		response.BadRequest(c, "Invalid thinking_display_mode (expected off, display_only or force)")
		return
	}

	settings := &appsettings.RectifierSettings{
		Enabled:                  req.Enabled,
		ThinkingSignatureEnabled: req.ThinkingSignatureEnabled,
		ThinkingBudgetEnabled:    req.ThinkingBudgetEnabled,
		ThinkingDisplayMode:      displayMode,
		APIKeySignatureEnabled:   req.APIKeySignatureEnabled,
		APIKeySignaturePatterns:  cleanedPatterns,
	}

	if err := h.settingService.SetRectifierSettings(c.Request.Context(), settings); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	// 重新获取设置返回
	updatedSettings, err := h.settingService.GetRectifierSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	updatedPatterns := updatedSettings.APIKeySignaturePatterns
	if updatedPatterns == nil {
		updatedPatterns = []string{}
	}
	response.Success(c, dto.RectifierSettings{
		Enabled:                  updatedSettings.Enabled,
		ThinkingSignatureEnabled: updatedSettings.ThinkingSignatureEnabled,
		ThinkingBudgetEnabled:    updatedSettings.ThinkingBudgetEnabled,
		ThinkingDisplayMode:      updatedSettings.ThinkingDisplayMode,
		APIKeySignatureEnabled:   updatedSettings.APIKeySignatureEnabled,
		APIKeySignaturePatterns:  updatedPatterns,
	})
}

// GetBetaPolicySettings 获取 Beta 策略配置
// GET /api/v1/admin/settings/beta-policy
func (h *SettingHandler) GetBetaPolicySettings(c *gin.Context) {
	settings, err := h.settingService.GetBetaPolicySettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	rules := make([]dto.BetaPolicyRule, len(settings.Rules))
	for i, r := range settings.Rules {
		rules[i] = dto.BetaPolicyRule(r)
	}
	response.Success(c, dto.BetaPolicySettings{Rules: rules})
}

// UpdateBetaPolicySettingsRequest 更新 Beta 策略配置请求
type UpdateBetaPolicySettingsRequest struct {
	Rules []dto.BetaPolicyRule `json:"rules"`
}

// UpdateBetaPolicySettings 更新 Beta 策略配置
// PUT /api/v1/admin/settings/beta-policy
func (h *SettingHandler) UpdateBetaPolicySettings(c *gin.Context) {
	var req UpdateBetaPolicySettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	rules := make([]appsettings.BetaPolicyRule, len(req.Rules))
	for i, r := range req.Rules {
		rules[i] = appsettings.BetaPolicyRule(r)
	}

	settings := &appsettings.BetaPolicySettings{Rules: rules}
	if err := h.settingService.SetBetaPolicySettings(c.Request.Context(), settings); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	// Re-fetch to return updated settings
	updated, err := h.settingService.GetBetaPolicySettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	outRules := make([]dto.BetaPolicyRule, len(updated.Rules))
	for i, r := range updated.Rules {
		outRules[i] = dto.BetaPolicyRule(r)
	}
	response.Success(c, dto.BetaPolicySettings{Rules: outRules})
}

// UpdateStreamTimeoutSettingsRequest 更新流超时配置请求
type UpdateStreamTimeoutSettingsRequest struct {
	ResponseHeaderTimeoutDegradationEnabled   *bool  `json:"response_header_timeout_degradation_enabled"`
	ResponseHeaderTimeoutSeconds              int    `json:"response_header_timeout_seconds"`
	Enabled                                   bool   `json:"enabled"`
	Action                                    string `json:"action"`
	TempUnschedMinutes                        int    `json:"temp_unsched_minutes"`
	ThresholdCount                            int    `json:"threshold_count"`
	ThresholdWindowMinutes                    int    `json:"threshold_window_minutes"`
	OpenAIFirstOutputTimeoutSeconds           *int   `json:"openai_first_output_timeout_seconds"`
	OpenAIHighEffortFirstOutputTimeoutSeconds *int   `json:"openai_high_effort_first_output_timeout_seconds"`
	StreamKeepaliveIntervalSeconds            *int   `json:"stream_keepalive_interval_seconds"`
}

// UpdateStreamTimeoutSettings 更新流超时处理配置
// PUT /api/v1/admin/settings/stream-timeout
func (h *SettingHandler) UpdateStreamTimeoutSettings(c *gin.Context) {
	var req UpdateStreamTimeoutSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	current, err := h.settingService.GetStreamTimeoutSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	var degradationEnabled bool
	if req.ResponseHeaderTimeoutDegradationEnabled != nil {
		degradationEnabled = *req.ResponseHeaderTimeoutDegradationEnabled
	} else {
		degradationEnabled = current.ResponseHeaderTimeoutDegradationEnabled
	}
	firstOutputTimeout := current.OpenAIFirstOutputTimeoutSeconds
	if req.OpenAIFirstOutputTimeoutSeconds != nil {
		firstOutputTimeout = *req.OpenAIFirstOutputTimeoutSeconds
	}
	highEffortTimeout := current.OpenAIHighEffortFirstOutputTimeoutSeconds
	if req.OpenAIHighEffortFirstOutputTimeoutSeconds != nil {
		highEffortTimeout = *req.OpenAIHighEffortFirstOutputTimeoutSeconds
	}
	keepaliveInterval := current.StreamKeepaliveIntervalSeconds
	if req.StreamKeepaliveIntervalSeconds != nil {
		keepaliveInterval = *req.StreamKeepaliveIntervalSeconds
	}

	settings := &domain.StreamTimeoutSettings{
		ResponseHeaderTimeoutDegradationEnabled:   degradationEnabled,
		ResponseHeaderTimeoutSeconds:              req.ResponseHeaderTimeoutSeconds,
		Enabled:                                   req.Enabled,
		Action:                                    req.Action,
		TempUnschedMinutes:                        req.TempUnschedMinutes,
		ThresholdCount:                            req.ThresholdCount,
		ThresholdWindowMinutes:                    req.ThresholdWindowMinutes,
		OpenAIFirstOutputTimeoutSeconds:           firstOutputTimeout,
		OpenAIHighEffortFirstOutputTimeoutSeconds: highEffortTimeout,
		StreamKeepaliveIntervalSeconds:            keepaliveInterval,
	}

	if err := h.settingService.SetStreamTimeoutSettings(c.Request.Context(), settings); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	// 重新获取设置返回
	updatedSettings, err := h.settingService.GetStreamTimeoutSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, dto.StreamTimeoutSettings{
		ResponseHeaderTimeoutDegradationEnabled:   updatedSettings.ResponseHeaderTimeoutDegradationEnabled,
		ResponseHeaderTimeoutSeconds:              updatedSettings.ResponseHeaderTimeoutSeconds,
		Enabled:                                   updatedSettings.Enabled,
		Action:                                    updatedSettings.Action,
		TempUnschedMinutes:                        updatedSettings.TempUnschedMinutes,
		ThresholdCount:                            updatedSettings.ThresholdCount,
		ThresholdWindowMinutes:                    updatedSettings.ThresholdWindowMinutes,
		OpenAIFirstOutputTimeoutSeconds:           updatedSettings.OpenAIFirstOutputTimeoutSeconds,
		OpenAIHighEffortFirstOutputTimeoutSeconds: updatedSettings.OpenAIHighEffortFirstOutputTimeoutSeconds,
		StreamKeepaliveIntervalSeconds:            updatedSettings.StreamKeepaliveIntervalSeconds,
	})
}

// GetWebSearchEmulationConfig 获取 Web Search 模拟配置
// GET /api/v1/admin/settings/web-search-emulation
func (h *SettingHandler) GetWebSearchEmulationConfig(c *gin.Context) {
	cfg, err := h.settingService.GetWebSearchEmulationConfig(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gatewaycore.PopulateWebSearchUsage(c.Request.Context(), cfg))
}

// UpdateWebSearchEmulationConfig 更新 Web Search 模拟配置
// PUT /api/v1/admin/settings/web-search-emulation
func (h *SettingHandler) UpdateWebSearchEmulationConfig(c *gin.Context) {
	var cfg appsettings.WebSearchEmulationConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	if err := h.settingService.SaveWebSearchEmulationConfig(c.Request.Context(), &cfg); err != nil {
		response.ErrorFrom(c, err)
		return
	}

	// Re-read (with sanitized api keys) to return current state
	updated, err := h.settingService.GetWebSearchEmulationConfig(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gatewaycore.PopulateWebSearchUsage(c.Request.Context(), updated))
}

// ResetWebSearchUsage 重置指定 provider 的配额用量
// POST /api/v1/admin/settings/web-search-emulation/reset-usage
func (h *SettingHandler) ResetWebSearchUsage(c *gin.Context) {
	var req struct {
		ProviderType string `json:"provider_type"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if req.ProviderType == "" {
		response.BadRequest(c, "provider_type is required")
		return
	}
	if err := gatewaycore.ResetWebSearchUsage(c.Request.Context(), req.ProviderType); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, nil)
}

// TestWebSearchEmulation 测试 Web Search 搜索
// POST /api/v1/admin/settings/web-search-emulation/test
func (h *SettingHandler) TestWebSearchEmulation(c *gin.Context) {
	var req struct {
		Query string `json:"query"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Query) == "" {
		req.Query = "搜索今年世界大事件"
	}

	result, err := gatewaycore.TestWebSearch(c.Request.Context(), req.Query)
	if err != nil {
		response.BadRequest(c, "Web search test failed: "+err.Error())
		return
	}
	response.Success(c, result)
}
