// Package dto provides data transfer objects for HTTP handlers.
package dto

import (
	"strconv"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/subscription"
	appollama "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/ollama"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func UserFromServiceShallow(u *domain.User) *User {
	if u == nil {
		return nil
	}
	return &User{
		ID:                         u.ID,
		Email:                      u.Email,
		Username:                   u.Username,
		Role:                       u.Role,
		Balance:                    u.Balance,
		FrozenBalance:              u.FrozenBalance,
		AvailableBalance:           u.AvailableBalance,
		PendingSettlement:          u.PendingSettlement,
		BalanceSyncStatus:          u.BalanceSyncStatus,
		Concurrency:                u.Concurrency,
		Status:                     u.Status,
		AllowedGroups:              u.AllowedGroups,
		LastActiveAt:               u.LastActiveAt,
		CreatedAt:                  u.CreatedAt,
		UpdatedAt:                  u.UpdatedAt,
		BalanceNotifyEnabled:       u.BalanceNotifyEnabled,
		BalanceNotifyThresholdType: u.BalanceNotifyThresholdType,
		BalanceNotifyThreshold:     u.BalanceNotifyThreshold,
		BalanceNotifyExtraEmails:   NotifyEmailEntriesFromService(u.BalanceNotifyExtraEmails),
		TotalRecharged:             u.TotalRecharged,
		RPMLimit:                   u.RPMLimit,
		DeletedAt:                  u.DeletedAt,
	}
}

func UserFromService(u *domain.User) *User {
	if u == nil {
		return nil
	}
	out := UserFromServiceShallow(u)
	if len(u.APIKeys) > 0 {
		out.APIKeys = make([]APIKey, 0, len(u.APIKeys))
		for i := range u.APIKeys {
			k := u.APIKeys[i]
			out.APIKeys = append(out.APIKeys, *APIKeyFromService(&k))
		}
	}
	if len(u.Subscriptions) > 0 {
		out.Subscriptions = make([]UserSubscription, 0, len(u.Subscriptions))
		for i := range u.Subscriptions {
			s := u.Subscriptions[i]
			out.Subscriptions = append(out.Subscriptions, *UserSubscriptionFromService(&s))
		}
	}
	return out
}

// UserFromServiceAdmin converts a service User to DTO for admin users.
// It includes notes - user-facing endpoints must not use this.
func UserFromServiceAdmin(u *domain.User) *AdminUser {
	if u == nil {
		return nil
	}
	base := UserFromService(u)
	if base == nil {
		return nil
	}
	return &AdminUser{
		User:           *base,
		Notes:          u.Notes,
		LastUsedAt:     u.LastUsedAt,
		SchedulingTier: appscheduler.NormalizeRequestSchedulingTier(u.SchedulingTier),
		GroupRates:     u.GroupRates,

		RestrictPublicGroups: u.RestrictPublicGroups,
	}
}

func APIKeyFromService(k *domain.APIKey) *APIKey {
	if k == nil {
		return nil
	}
	managed := domain.IsMediaStudioAPIKeyName(k.Name)
	keyValue := k.Key
	if managed {
		keyValue = ""
	}
	out := &APIKey{
		ID:                 k.ID,
		UserID:             k.UserID,
		Key:                keyValue,
		IsManaged:          managed,
		Name:               k.Name,
		GroupID:            k.GroupID,
		GroupBindings:      make([]APIKeyGroupBinding, 0, len(k.GroupBindings)),
		Status:             k.Status,
		IPWhitelist:        k.IPWhitelist,
		IPBlacklist:        k.IPBlacklist,
		LastUsedAt:         k.LastUsedAt,
		LastUsedIP:         k.LastUsedIP,
		Quota:              k.Quota,
		QuotaUsed:          k.QuotaUsed,
		ExpiresAt:          k.ExpiresAt,
		CreatedAt:          k.CreatedAt,
		UpdatedAt:          k.UpdatedAt,
		ConcurrencyLimit:   k.ConcurrencyLimit,
		CurrentConcurrency: k.CurrentConcurrency,
		RateLimit5h:        k.RateLimit5h,
		RateLimit1d:        k.RateLimit1d,
		RateLimit7d:        k.RateLimit7d,
		Usage5h:            k.EffectiveUsage5h(),
		Usage1d:            k.EffectiveUsage1d(),
		Usage7d:            k.EffectiveUsage7d(),
		Window5hStart:      k.Window5hStart,
		Window1dStart:      k.Window1dStart,
		Window7dStart:      k.Window7dStart,
		User:               UserFromServiceShallow(k.User),
		Group:              GroupFromServiceShallow(k.Group),
	}
	for i := range k.GroupBindings {
		out.GroupBindings = append(out.GroupBindings, APIKeyGroupBinding{
			GroupID:           k.GroupBindings[i].GroupID,
			MaxRateMultiplier: k.GroupBindings[i].MaxRateMultiplier,
		})
	}
	if k.Window5hStart != nil && !domain.IsWindowExpired(k.Window5hStart, domain.RateLimitWindow5h) {
		t := k.Window5hStart.Add(domain.RateLimitWindow5h)
		out.Reset5hAt = &t
	}
	if k.Window1dStart != nil && !domain.IsWindowExpired(k.Window1dStart, domain.RateLimitWindow1d) {
		t := k.Window1dStart.Add(domain.RateLimitWindow1d)
		out.Reset1dAt = &t
	}
	if k.Window7dStart != nil && !domain.IsWindowExpired(k.Window7dStart, domain.RateLimitWindow7d) {
		t := k.Window7dStart.Add(domain.RateLimitWindow7d)
		out.Reset7dAt = &t
	}
	return out
}

func GroupFromServiceShallow(g *domain.Group) *Group {
	if g == nil {
		return nil
	}
	out := groupFromServiceBase(g)
	return &out
}

func GroupFromService(g *domain.Group) *Group {
	if g == nil {
		return nil
	}
	return GroupFromServiceShallow(g)
}

// GroupFromServiceAdmin converts a service Group to DTO for admin users.
// It includes internal fields like model_routing and account_count.
func GroupFromServiceAdmin(g *domain.Group) *AdminGroup {
	if g == nil {
		return nil
	}
	out := &AdminGroup{
		Group:                       groupFromServiceBase(g),
		ProfitControlEnabled:        g.ProfitControlEnabled,
		ProfitMinMargin:             g.ProfitMinMargin,
		ProfitSafetyBuffer:          g.ProfitSafetyBuffer,
		ModelPricing:                g.ModelPricing,
		ModelRouting:                g.ModelRouting,
		ModelRoutingEnabled:         g.ModelRoutingEnabled,
		MCPXMLInject:                g.MCPXMLInject,
		DefaultMappedModel:          g.DefaultMappedModel,
		MessagesDispatchModelConfig: g.MessagesDispatchModelConfig,
		ModelsListConfig:            domain.GroupModelsListConfig{Enabled: g.ModelsListConfig.Enabled, Models: g.ModelsListConfig.Models, ImageGenerationGroup: g.ModelsListConfig.ImageGenerationGroup},
		CodexModelsManifestConfig:   g.ModelsListConfig.Manifest.Clone(),
		ModelAllowlist:              g.ModelAllowlist,
		SupportedModelScopes:        g.SupportedModelScopes,
		AccountCount:                g.AccountCount,
		ActiveAccountCount:          g.ActiveAccountCount,
		RateLimitedAccountCount:     g.RateLimitedAccountCount,
		SortOrder:                   g.SortOrder,
	}
	if len(g.AccountGroups) > 0 {
		out.AccountGroups = make([]AccountGroup, 0, len(g.AccountGroups))
		for i := range g.AccountGroups {
			ag := g.AccountGroups[i]
			out.AccountGroups = append(out.AccountGroups, *AccountGroupFromService(&ag))
		}
	}
	return out
}

func groupFromServiceBase(g *domain.Group) Group {
	return Group{
		ID:                              g.ID,
		Name:                            g.Name,
		Description:                     g.Description,
		I18n:                            g.I18n,
		Platform:                        g.Platform,
		RateMultiplier:                  g.RateMultiplier,
		IsExclusive:                     g.IsExclusive,
		Status:                          g.Status,
		SubscriptionType:                g.SubscriptionType,
		DailyLimitUSD:                   g.DailyLimitUSD,
		WeeklyLimitUSD:                  g.WeeklyLimitUSD,
		MonthlyLimitUSD:                 g.MonthlyLimitUSD,
		LongContextPricingEnabled:       g.LongContextPricingEnabled,
		DeepSeekPeakPricingEnabled:      g.DeepSeekPeakPricingEnabled,
		AllowImageGeneration:            g.AllowImageGeneration,
		IsImageGenerationGroup:          g.IsImageGenerationGroup(),
		OpenAIForceImageTool:            g.OpenAIForceImageTool,
		AllowBatchImageGeneration:       g.AllowBatchImageGeneration,
		ImageCountBilling:               g.ImageCountBilling,
		ImageRateIndependent:            g.ImageRateIndependent,
		ImageRateMultiplier:             g.ImageRateMultiplier,
		BatchImageDiscountMultiplier:    g.BatchImageDiscountMultiplier,
		BatchImageHoldMultiplier:        g.BatchImageHoldMultiplier,
		VideoRateIndependent:            g.VideoRateIndependent,
		VideoRateMultiplier:             g.VideoRateMultiplier,
		PeakRateEnabled:                 g.PeakRateEnabled,
		PeakStart:                       g.PeakStart,
		PeakEnd:                         g.PeakEnd,
		PeakRateMultiplier:              g.PeakRateMultiplier,
		ImagePrice1K:                    g.ImagePrice1K,
		ImagePrice2K:                    g.ImagePrice2K,
		ImagePrice4K:                    g.ImagePrice4K,
		ImagePrice8K:                    g.ImagePrice8K,
		VideoPrice480P:                  g.VideoPrice480P,
		VideoPrice720P:                  g.VideoPrice720P,
		VideoPrice1080P:                 g.VideoPrice1080P,
		WebSearchPricePerCall:           g.WebSearchPricePerCall,
		SearchPricePer1k:                g.SearchPricePer1k,
		ClaudeCodeOnly:                  g.ClaudeCodeOnly,
		IsDistillationGroup:             g.IsDistillationGroup,
		FallbackGroupID:                 g.FallbackGroupID,
		FallbackGroupIDOnInvalidRequest: g.FallbackGroupIDOnInvalidRequest,
		AllowMessagesDispatch:           g.AllowMessagesDispatch,
		AllowLive:                       g.AllowLive,
		RequireOAuthOnly:                g.RequireOAuthOnly,
		RequirePrivacySet:               g.RequirePrivacySet,
		RPMLimit:                        g.RPMLimit,
		MaxReasoningEffort:              g.MaxReasoningEffort,
		ReasoningEffortMappings:         g.ReasoningEffortMappings,
		MaxReasoningEffortOverLimit:     g.MaxReasoningEffortOverLimit,
		ForceOpenAIFast:                 g.ForceOpenAIFast,
		ForceOpenAIUltrafast:            g.ForceOpenAIUltrafast,
		FreeOpenAIFast:                  g.FreeOpenAIFast,
		CreatedAt:                       g.CreatedAt,
		UpdatedAt:                       g.UpdatedAt,
	}
}

func AccountFromServiceShallow(a *domain.Account) *Account {
	if a == nil {
		return nil
	}
	redactedCreds, credsStatus := RedactCredentials(a.Credentials)
	extra := redactAccountManagedExtra(a.Extra)
	var ollamaCloudUsage *appollama.OllamaCloudUsageState
	if state := appollama.OllamaCloudUsageStateFromAccount(a); state.Eligible {
		ollamaCloudUsage = state
	}
	out := &Account{
		ID:                      a.ID,
		Name:                    a.Name,
		Notes:                   a.Notes,
		Platform:                a.Platform,
		Type:                    a.Type,
		Credentials:             redactedCreds,
		CredentialsStatus:       credsStatus,
		Extra:                   extra,
		OllamaCloudUsage:        ollamaCloudUsage,
		ProxyID:                 a.ProxyID,
		ProxyFallbackOriginID:   a.ProxyFallbackOriginID,
		ProxyFallbackOriginName: a.ProxyFallbackOriginName,
		EgressMode:              string(a.EgressMode),
		EgressBinding:           a.EgressBinding,
		Concurrency:             a.Concurrency,
		LoadFactor:              a.LoadFactor,
		Priority:                a.Priority,
		RateMultiplier:          a.BillingRateMultiplier(),
		Status:                  a.Status,
		ErrorMessage:            a.ErrorMessage,
		LastUsedAt:              a.LastUsedAt,
		ExpiresAt:               timeToUnixSeconds(a.ExpiresAt),
		AutoPauseOnExpired:      a.AutoPauseOnExpired,
		CreatedAt:               a.CreatedAt,
		UpdatedAt:               a.UpdatedAt,
		Schedulable:             a.Schedulable,
		RateLimitedAt:           a.RateLimitedAt,
		RateLimitResetAt:        a.RateLimitResetAt,
		OverloadUntil:           a.OverloadUntil,
		TempUnschedulableUntil:  a.TempUnschedulableUntil,
		TempUnschedulableReason: a.TempUnschedulableReason,
		SessionWindowStart:      a.SessionWindowStart,
		SessionWindowEnd:        a.SessionWindowEnd,
		SessionWindowStatus:     a.SessionWindowStatus,
		GroupIDs:                a.GroupIDs,
		ParentAccountID:         a.ParentAccountID,
		QuotaDimension:          a.QuotaDimension,
	}
	out.SchedulingDisabledReason = a.SchedulingDisabledReason()

	// 提取 5h 窗口费用控制和会话数量控制配置（仅 Anthropic OAuth/SetupToken 账号有效）
	if a.IsAnthropicOAuthOrSetupToken() {
		if limit := a.GetWindowCostLimit(); limit > 0 {
			out.WindowCostLimit = &limit
		}
		if reserve := a.GetWindowCostStickyReserve(); reserve > 0 {
			out.WindowCostStickyReserve = &reserve
		}
		if maxSessions := a.GetMaxSessions(); maxSessions > 0 {
			out.MaxSessions = &maxSessions
		}
		if idleTimeout := a.GetSessionIdleTimeoutMinutes(); idleTimeout > 0 {
			out.SessionIdleTimeoutMin = &idleTimeout
		}
		if rpm := a.GetBaseRPM(); rpm > 0 {
			out.BaseRPM = &rpm
			strategy := a.GetRPMStrategy()
			out.RPMStrategy = &strategy
			buffer := a.GetRPMStickyBuffer()
			out.RPMStickyBuffer = &buffer
		}
		// 用户消息队列模式
		if mode := a.GetUserMsgQueueMode(); mode != "" {
			out.UserMsgQueueMode = &mode
		}
		// 会话ID伪装开关
		if a.IsSessionIDMaskingEnabled() {
			enabled := true
			out.EnableSessionIDMasking = &enabled
		}
		// 缓存 TTL 强制替换
		if a.IsCacheTTLOverrideEnabled() {
			enabled := true
			out.CacheTTLOverrideEnabled = &enabled
			target := a.GetCacheTTLOverrideTarget()
			out.CacheTTLOverrideTarget = &target
		}
	}
	// 自定义 Base URL 中继转发同时支持 Anthropic OAuth/SetupToken 与
	// OpenAI OAuth/Codex。它位于 quota 控制块之外，因为 OpenAI OAuth
	// 不应显示 Anthropic 的窗口/RPM 配额字段。
	if a.IsCustomBaseURLEnabled() {
		enabled := true
		out.CustomBaseURLEnabled = &enabled
		if customURL := a.GetCustomBaseURL(); customURL != "" {
			out.CustomBaseURL = &customURL
		}
	}
	// TLS 指纹同时支持 Anthropic OAuth/SetupToken 与 OpenAI OAuth。
	if a.IsTLSFingerprintEnabled() {
		enabled := true
		out.EnableTLSFingerprint = &enabled
	}
	if profileID := a.GetTLSFingerprintProfileID(); profileID != 0 {
		out.TLSFingerprintProfileID = &profileID
	}

	// 提取账号配额限制（apikey / bedrock 类型有效）
	if a.SupportsAccountQuota() {
		if limit := a.GetQuotaLimit(); limit > 0 {
			out.QuotaLimit = &limit
			used := a.GetQuotaUsed()
			out.QuotaUsed = &used
		}
		if limit := a.GetQuotaDailyLimit(); limit > 0 {
			out.QuotaDailyLimit = &limit
			used := a.GetQuotaDailyUsed()
			if a.IsDailyQuotaPeriodExpired() {
				used = 0
			}
			out.QuotaDailyUsed = &used
		}
		if limit := a.GetQuotaWeeklyLimit(); limit > 0 {
			out.QuotaWeeklyLimit = &limit
			used := a.GetQuotaWeeklyUsed()
			if a.IsWeeklyQuotaPeriodExpired() {
				used = 0
			}
			out.QuotaWeeklyUsed = &used
		}
		// 固定时间重置配置
		if mode := a.GetQuotaDailyResetMode(); mode == "fixed" {
			out.QuotaDailyResetMode = &mode
			hour := a.GetQuotaDailyResetHour()
			out.QuotaDailyResetHour = &hour
		}
		if mode := a.GetQuotaWeeklyResetMode(); mode == "fixed" {
			out.QuotaWeeklyResetMode = &mode
			day := a.GetQuotaWeeklyResetDay()
			out.QuotaWeeklyResetDay = &day
			hour := a.GetQuotaWeeklyResetHour()
			out.QuotaWeeklyResetHour = &hour
		}
		if a.GetQuotaDailyResetMode() == "fixed" || a.GetQuotaWeeklyResetMode() == "fixed" {
			tz := a.GetQuotaResetTimezone()
			out.QuotaResetTimezone = &tz
		}
		if a.Extra != nil {
			if v, ok := a.Extra["quota_daily_reset_at"].(string); ok && v != "" {
				out.QuotaDailyResetAt = &v
			}
			if v, ok := a.Extra["quota_weekly_reset_at"].(string); ok && v != "" {
				out.QuotaWeeklyResetAt = &v
			}
		}

		// 配额通知配置
		if enabled := a.GetQuotaNotifyDailyEnabled(); enabled {
			out.QuotaNotifyDailyEnabled = &enabled
		}
		if threshold := a.GetQuotaNotifyDailyThreshold(); threshold > 0 {
			out.QuotaNotifyDailyThreshold = &threshold
		}
		if enabled := a.GetQuotaNotifyWeeklyEnabled(); enabled {
			out.QuotaNotifyWeeklyEnabled = &enabled
		}
		if threshold := a.GetQuotaNotifyWeeklyThreshold(); threshold > 0 {
			out.QuotaNotifyWeeklyThreshold = &threshold
		}
		if enabled := a.GetQuotaNotifyTotalEnabled(); enabled {
			out.QuotaNotifyTotalEnabled = &enabled
		}
		if threshold := a.GetQuotaNotifyTotalThreshold(); threshold > 0 {
			out.QuotaNotifyTotalThreshold = &threshold
		}
	}

	return out
}

func redactAccountManagedExtra(extra map[string]any) map[string]any {
	if extra == nil {
		return nil
	}
	redacted := make(map[string]any, len(extra))
	for key, value := range extra {
		switch key {
		case appsettings.OllamaCloudUsageSessionExtraKey,
			appsettings.OllamaCloudUsageAutoRefreshExtraKey,
			appsettings.OllamaCloudUsageSnapshotExtraKey,
			domain.AccountSchedulingDisabledReasonExtraKey,
			gatewayprotocol.AccountAutoEnableSourceExtraKey,
			gatewayprotocol.AccountAutoEnableAtExtraKey:
			continue
		default:
			redacted[key] = value
		}
	}
	return redacted
}

func AccountFromService(a *domain.Account) *Account {
	if a == nil {
		return nil
	}
	out := AccountFromServiceShallow(a)
	out.Proxy = ProxyFromService(a.Proxy)
	if len(a.AccountGroups) > 0 {
		out.AccountGroups = make([]AccountGroup, 0, len(a.AccountGroups))
		for i := range a.AccountGroups {
			ag := a.AccountGroups[i]
			out.AccountGroups = append(out.AccountGroups, *AccountGroupFromService(&ag))
		}
	}
	if len(a.Groups) > 0 {
		out.Groups = make([]*Group, 0, len(a.Groups))
		for _, g := range a.Groups {
			out.Groups = append(out.Groups, GroupFromServiceShallow(g))
		}
	}
	return out
}

func timeToUnixSeconds(value *time.Time) *int64 {
	if value == nil {
		return nil
	}
	ts := value.Unix()
	return &ts
}

func AccountGroupFromService(ag *domain.AccountGroup) *AccountGroup {
	if ag == nil {
		return nil
	}
	return &AccountGroup{
		AccountID: ag.AccountID,
		GroupID:   ag.GroupID,
		Priority:  ag.Priority,
		CreatedAt: ag.CreatedAt,
		Account:   AccountFromServiceShallow(ag.Account),
		Group:     GroupFromServiceShallow(ag.Group),
	}
}

func ProxyFromService(p *domain.Proxy) *Proxy {
	if p == nil {
		return nil
	}
	return &Proxy{
		ID:                        p.ID,
		Name:                      p.Name,
		Protocol:                  p.Protocol,
		Host:                      p.Host,
		Port:                      p.Port,
		Username:                  p.Username,
		Status:                    p.Status,
		CreatedAt:                 p.CreatedAt,
		UpdatedAt:                 p.UpdatedAt,
		ExpiresAt:                 p.ExpiresAt,
		FallbackMode:              p.FallbackMode,
		BackupProxyID:             p.BackupProxyID,
		ExpiryWarnDays:            p.ExpiryWarnDays,
		HealthStatus:              p.HealthStatus,
		HealthConsecutiveFailures: p.HealthConsecutiveFailures,
		LastHealthCheckAt:         p.LastHealthCheckAt,
		LastHealthError:           p.LastHealthError,
	}
}

func ProxyWithAccountCountFromService(p *domain.ProxyWithAccountCount) *ProxyWithAccountCount {
	if p == nil {
		return nil
	}
	return &ProxyWithAccountCount{
		Proxy:            *ProxyFromService(&p.Proxy),
		AccountCount:     p.AccountCount,
		LatencyMs:        p.LatencyMs,
		LatencyStatus:    p.LatencyStatus,
		LatencyMessage:   p.LatencyMessage,
		LatencyCheckedAt: p.LatencyCheckedAt,
		IPAddress:        p.IPAddress,
		Country:          p.Country,
		CountryCode:      p.CountryCode,
		Region:           p.Region,
		City:             p.City,
		QualityStatus:    p.QualityStatus,
		QualityScore:     p.QualityScore,
		QualityGrade:     p.QualityGrade,
		QualitySummary:   p.QualitySummary,
		QualityChecked:   p.QualityChecked,
	}
}

// ProxyFromServiceAdmin converts a service Proxy to AdminProxy DTO for admin users.
// It includes the password field - user-facing endpoints must not use this.
func ProxyFromServiceAdmin(p *domain.Proxy) *AdminProxy {
	if p == nil {
		return nil
	}
	base := ProxyFromService(p)
	if base == nil {
		return nil
	}
	return &AdminProxy{
		Proxy:    *base,
		Password: p.Password,
	}
}

// ProxyWithAccountCountFromServiceAdmin converts a service ProxyWithAccountCount to AdminProxyWithAccountCount DTO.
// It includes the password field - user-facing endpoints must not use this.
func ProxyWithAccountCountFromServiceAdmin(p *domain.ProxyWithAccountCount) *AdminProxyWithAccountCount {
	if p == nil {
		return nil
	}
	admin := ProxyFromServiceAdmin(&p.Proxy)
	if admin == nil {
		return nil
	}
	return &AdminProxyWithAccountCount{
		AdminProxy:       *admin,
		AccountCount:     p.AccountCount,
		LatencyMs:        p.LatencyMs,
		LatencyStatus:    p.LatencyStatus,
		LatencyMessage:   p.LatencyMessage,
		LatencyCheckedAt: p.LatencyCheckedAt,
		IPAddress:        p.IPAddress,
		Country:          p.Country,
		CountryCode:      p.CountryCode,
		Region:           p.Region,
		City:             p.City,
		QualityStatus:    p.QualityStatus,
		QualityScore:     p.QualityScore,
		QualityGrade:     p.QualityGrade,
		QualitySummary:   p.QualitySummary,
		QualityChecked:   p.QualityChecked,
	}
}

func ProxyAccountSummaryFromService(a *domain.ProxyAccountSummary) *ProxyAccountSummary {
	if a == nil {
		return nil
	}
	return &ProxyAccountSummary{
		ID:       a.ID,
		Name:     a.Name,
		Platform: a.Platform,
		Type:     a.Type,
		Notes:    a.Notes,
	}
}

func RedeemCodeFromService(rc *domain.RedeemCode) *RedeemCode {
	if rc == nil {
		return nil
	}
	out := redeemCodeFromServiceBase(rc)
	return &out
}

// RedeemCodeFromServiceAdmin converts a service RedeemCode to DTO for admin users.
// It includes notes - user-facing endpoints must not use this.
func RedeemCodeFromServiceAdmin(rc *domain.RedeemCode) *AdminRedeemCode {
	if rc == nil {
		return nil
	}
	return &AdminRedeemCode{
		RedeemCode: redeemCodeFromServiceBase(rc),
		Notes:      rc.Notes,
	}
}

func redeemCodeFromServiceBase(rc *domain.RedeemCode) RedeemCode {
	out := RedeemCode{
		ID:             rc.ID,
		Code:           rc.Code,
		Type:           rc.Type,
		Value:          rc.Value,
		Status:         rc.Status,
		MaxUses:        rc.MaxUses,
		UsedCount:      rc.UsedCount,
		MaxUsesPerUser: rc.MaxUsesPerUser,
		UsedBy:         rc.UsedBy,
		UsedAt:         rc.UsedAt,
		CreatedAt:      rc.CreatedAt,
		ExpiresAt:      rc.ExpiresAt,
		GroupID:        rc.GroupID,
		ValidityDays:   rc.ValidityDays,
		User:           UserFromServiceShallow(rc.User),
		Group:          GroupFromServiceShallow(rc.Group),
	}
	if rc.IsExpired() {
		out.Status = domain.StatusExpired
	} else if rc.MaxUses > 0 && rc.UsedCount >= rc.MaxUses {
		out.Status = domain.StatusUsed
	}

	// For admin_balance/admin_concurrency types, include notes so users can see
	// why they were charged or credited by admin
	if (rc.Type == "admin_balance" || rc.Type == "admin_concurrency") && rc.Notes != "" {
		out.Notes = &rc.Notes
	}

	return out
}

// AccountSummaryFromService returns a minimal AccountSummary for usage log display.
// Only includes ID and Name - no sensitive fields like Credentials, Proxy, etc.
func AccountSummaryFromService(a *domain.Account) *AccountSummary {
	if a == nil {
		return nil
	}
	return &AccountSummary{
		ID:   a.ID,
		Name: a.Name,
	}
}

func usageLogFirstTokenProjection(l *domain.UsageLog) (*int, string) {
	local := l.FirstTokenMs
	if l.ImageCount > 0 || l.VideoCount > 0 {
		return local, "local"
	}
	engine := l.OpenAITiming.FirstTokenMs()
	engineComparableMs := 0.0
	if engine != nil {
		engineComparableMs = float64(*engine)
		if l.OpenAITiming != nil && l.OpenAITiming.EngineServiceTTFTTotalMs != nil {
			engineComparableMs = *l.OpenAITiming.EngineServiceTTFTTotalMs
		}
	}
	switch {
	case local == nil && engine != nil:
		return engine, "openai"
	case local != nil && engine != nil && engineComparableMs < float64(*local):
		return engine, "openai"
	default:
		return local, "local"
	}
}

func usageLogFromServiceUser(l *domain.UsageLog) UsageLog {
	// 普通用户 DTO：严禁包含管理员字段（例如 account_rate_multiplier、account、upstream_model）。
	requestType := l.EffectiveRequestType()
	stream, openAIWSMode := domain.ApplyLegacyRequestFields(requestType, l.Stream, l.OpenAIWSMode)
	requestedModel := l.RequestedModel
	if requestedModel == "" {
		requestedModel = l.Model
	}
	firstTokenMs, _ := usageLogFirstTokenProjection(l)
	durationMs := l.DurationMs
	if upstream := l.OpenAITiming.DurationMs(); upstream != nil {
		durationMs = upstream
	}
	return UsageLog{
		ID:                        l.ID,
		UserID:                    l.UserID,
		APIKeyID:                  l.APIKeyID,
		AccountID:                 l.AccountID,
		RequestID:                 l.RequestID,
		Model:                     requestedModel,
		ServiceTier:               l.ServiceTier,
		ReasoningEffort:           firstNonEmptyStringPtr(l.RequestedReasoningEffort, l.ReasoningEffort),
		InboundEndpoint:           l.InboundEndpoint,
		GroupID:                   l.GroupID,
		SubscriptionID:            l.SubscriptionID,
		InputTokens:               l.InputTokens,
		OutputTokens:              l.OutputTokens,
		CacheCreationTokens:       l.CacheCreationTokens,
		CacheReadTokens:           l.CacheReadTokens,
		CacheCreation5mTokens:     l.CacheCreation5mTokens,
		CacheCreation1hTokens:     l.CacheCreation1hTokens,
		CacheCreation30mTokens:    l.CacheCreation30mTokens,
		CacheCreation12hTokens:    l.CacheCreation12hTokens,
		InputCost:                 l.InputCost,
		OutputCost:                l.OutputCost,
		CacheCreationCost:         l.CacheCreationCost,
		CacheReadCost:             l.CacheReadCost,
		TotalCost:                 l.TotalCost,
		ActualCost:                l.ActualCost,
		RateMultiplier:            l.RateMultiplier,
		LongContextBillingApplied: l.LongContextBillingApplied,
		BillingType:               l.BillingType,
		RequestType:               requestType.String(),
		Stream:                    stream,
		OpenAIWSMode:              openAIWSMode,
		NativeCompactionV2:        l.NativeCompactionV2,
		DurationMs:                durationMs,
		FirstTokenMs:              firstTokenMs,
		ImageCount:                l.ImageCount,
		ImageSize:                 l.ImageSize,
		ImageInputSize:            l.ImageInputSize,
		ImageOutputSize:           l.ImageOutputSize,
		ImageInputTokens:          l.ImageInputTokens,
		ImageInputCost:            l.ImageInputCost,
		ImageOutputTokens:         l.ImageOutputTokens,
		ImageOutputCost:           l.ImageOutputCost,
		ImageSizeSource:           l.ImageSizeSource,
		ImageSizeBreakdown:        l.ImageSizeBreakdown,
		MediaType:                 l.MediaType,
		VideoCount:                l.VideoCount,
		VideoResolution:           l.VideoResolution,
		VideoDurationSeconds:      l.VideoDurationSeconds,
		UserAgent:                 l.UserAgent,
		IPAddress:                 l.IPAddress,
		SessionID:                 l.SessionID,
		CacheTTLOverridden:        l.CacheTTLOverridden,
		BillingMode:               l.BillingMode,
		CreatedAt:                 l.CreatedAt,
		User:                      UserFromServiceShallow(l.User),
		APIKey:                    APIKeyFromService(l.APIKey),
		Group:                     GroupFromServiceShallow(l.Group),
		Subscription:              UserSubscriptionFromService(l.Subscription),
	}
}

// UsageLogFromService converts a service UsageLog to DTO for regular users.
// It excludes admin-only account/upstream internals while keeping user billing and request metadata.
func UsageLogFromService(l *domain.UsageLog) *UsageLog {
	if l == nil {
		return nil
	}
	u := usageLogFromServiceUser(l)
	return &u
}

// ApplyResponseModel populates or clears ResponseModel on a user-facing UsageLog DTO
// according to whether the associated channel explicitly opted in.
func (u *UsageLog) ApplyResponseModel(src *domain.UsageLog, expose bool) {
	if u == nil {
		return
	}
	u.ResponseModel = nil
	if !expose || src == nil || src.UpstreamResponseModel == nil {
		return
	}
	trimmed := strings.TrimSpace(*src.UpstreamResponseModel)
	if trimmed == "" {
		return
	}
	u.ResponseModel = &trimmed
}

// UsageLogFromServiceAdmin converts a service UsageLog to DTO for admin users.
// It includes minimal Account info (ID, Name only) and IP address.
func UsageLogFromServiceAdmin(l *domain.UsageLog) *AdminUsageLog {
	if l == nil {
		return nil
	}
	usageLog := usageLogFromServiceUser(l)
	_, firstTokenSource := usageLogFirstTokenProjection(l)
	durationSource := "local"
	if l.OpenAITiming.DurationMs() != nil {
		durationSource = "openai"
	}
	return &AdminUsageLog{
		UsageLog:                usageLog,
		ReasoningTokens:         l.ReasoningTokens,
		LocalFirstTokenMs:       l.FirstTokenMs,
		LocalDurationMs:         l.DurationMs,
		FirstTokenSource:        firstTokenSource,
		DurationSource:          durationSource,
		OpenAITiming:            l.OpenAITiming,
		UpstreamEndpoint:        l.UpstreamEndpoint,
		UpstreamModel:           l.UpstreamModel,
		UpstreamReasoningEffort: upstreamReasoningEffort(l),
		UpstreamRequestID:       l.UpstreamRequestID,
		UpstreamResponseModel:   l.UpstreamResponseModel,
		UpstreamModelMismatch:   l.UpstreamModelMismatch,
		ChannelID:               l.ChannelID,
		ModelMappingChain:       l.ModelMappingChain,
		BillingTier:             l.BillingTier,
		AccountRateMultiplier:   l.AccountRateMultiplier,
		AccountStatsCost:        l.AccountStatsCost,
		IPAddress:               l.IPAddress,
		Account:                 AccountSummaryFromService(l.Account),
	}
}

func UsageCleanupTaskFromService(task *domain.UsageCleanupTask) *UsageCleanupTask {
	if task == nil {
		return nil
	}
	return &UsageCleanupTask{
		ID:     task.ID,
		Status: task.Status,
		Filters: UsageCleanupFilters{
			StartTime:   task.Filters.StartTime,
			EndTime:     task.Filters.EndTime,
			UserID:      task.Filters.UserID,
			APIKeyID:    task.Filters.APIKeyID,
			AccountID:   task.Filters.AccountID,
			GroupID:     task.Filters.GroupID,
			Model:       task.Filters.Model,
			RequestType: requestTypeStringPtr(task.Filters.RequestType),
			Stream:      task.Filters.Stream,
			BillingType: task.Filters.BillingType,
		},
		CreatedBy:    task.CreatedBy,
		DeletedRows:  task.DeletedRows,
		ErrorMessage: task.ErrorMsg,
		CanceledBy:   task.CanceledBy,
		CanceledAt:   task.CanceledAt,
		StartedAt:    task.StartedAt,
		FinishedAt:   task.FinishedAt,
		CreatedAt:    task.CreatedAt,
		UpdatedAt:    task.UpdatedAt,
	}
}

func requestTypeStringPtr(requestType *int16) *string {
	if requestType == nil {
		return nil
	}
	value := appbilling.RequestTypeFromInt16(*requestType).String()
	return &value
}

func SettingFromService(s *domain.Setting) *Setting {
	if s == nil {
		return nil
	}
	return &Setting{
		ID:        s.ID,
		Key:       s.Key,
		Value:     s.Value,
		UpdatedAt: s.UpdatedAt,
	}
}

func UserSubscriptionFromService(sub *domain.UserSubscription) *UserSubscription {
	if sub == nil {
		return nil
	}
	out := userSubscriptionFromServiceBase(sub)
	return &out
}

// UserSubscriptionFromServiceAdmin converts a service UserSubscription to DTO for admin users.
// It includes assignment metadata and notes.
func UserSubscriptionFromServiceAdmin(sub *domain.UserSubscription) *AdminUserSubscription {
	if sub == nil {
		return nil
	}
	return &AdminUserSubscription{
		UserSubscription: userSubscriptionFromServiceBase(sub),
		AssignedBy:       sub.AssignedBy,
		AssignedAt:       sub.AssignedAt,
		Notes:            sub.Notes,
		AssignedByUser:   UserFromServiceShallow(sub.AssignedByUser),
	}
}

func userSubscriptionFromServiceBase(sub *domain.UserSubscription) UserSubscription {
	return UserSubscription{
		ID:                 sub.ID,
		UserID:             sub.UserID,
		GroupID:            sub.GroupID,
		StartsAt:           sub.StartsAt,
		ExpiresAt:          sub.ExpiresAt,
		Status:             sub.Status,
		DailyWindowStart:   sub.DailyWindowStart,
		WeeklyWindowStart:  sub.WeeklyWindowStart,
		MonthlyWindowStart: sub.MonthlyWindowStart,
		DailyUsageUSD:      sub.DailyUsageUSD,
		WeeklyUsageUSD:     sub.WeeklyUsageUSD,
		MonthlyUsageUSD:    sub.MonthlyUsageUSD,
		CreatedAt:          sub.CreatedAt,
		UpdatedAt:          sub.UpdatedAt,
		RevokedAt:          sub.DeletedAt,
		User:               UserFromServiceShallow(sub.User),
		Group:              GroupFromServiceShallow(sub.Group),
	}
}

func BulkAssignResultFromService(r *subscription.BulkAssignResult) *BulkAssignResult {
	if r == nil {
		return nil
	}
	subs := make([]AdminUserSubscription, 0, len(r.Subscriptions))
	for i := range r.Subscriptions {
		subs = append(subs, *UserSubscriptionFromServiceAdmin(&r.Subscriptions[i]))
	}
	statuses := make(map[string]string, len(r.Statuses))
	for userID, status := range r.Statuses {
		statuses[strconv.FormatInt(userID, 10)] = status
	}
	return &BulkAssignResult{
		SuccessCount:  r.SuccessCount,
		CreatedCount:  r.CreatedCount,
		ReusedCount:   r.ReusedCount,
		FailedCount:   r.FailedCount,
		Subscriptions: subs,
		Errors:        r.Errors,
		Statuses:      statuses,
	}
}

func PromoCodeFromService(pc *domain.PromoCode) *PromoCode {
	if pc == nil {
		return nil
	}
	return &PromoCode{
		ID:          pc.ID,
		Code:        pc.Code,
		BonusAmount: pc.BonusAmount,
		MaxUses:     pc.MaxUses,
		UsedCount:   pc.UsedCount,
		Status:      pc.Status,
		ExpiresAt:   pc.ExpiresAt,
		Notes:       pc.Notes,
		CreatedAt:   pc.CreatedAt,
		UpdatedAt:   pc.UpdatedAt,
	}
}

func PromoCodeUsageFromService(u *domain.PromoCodeUsage) *PromoCodeUsage {
	if u == nil {
		return nil
	}
	return &PromoCodeUsage{
		ID:          u.ID,
		PromoCodeID: u.PromoCodeID,
		UserID:      u.UserID,
		BonusAmount: u.BonusAmount,
		UsedAt:      u.UsedAt,
		User:        UserFromServiceShallow(u.User),
	}
}

func firstNonEmptyStringPtr(values ...*string) *string {
	for _, value := range values {
		if value != nil && strings.TrimSpace(*value) != "" {
			return value
		}
	}
	return nil
}

// upstreamReasoningEffort exposes the forwarded effort to admins only when
// group policy changed the client-requested value.
func upstreamReasoningEffort(l *domain.UsageLog) *string {
	if l.RequestedReasoningEffort == nil || strings.TrimSpace(*l.RequestedReasoningEffort) == "" {
		return nil
	}
	if l.ReasoningEffort != nil && strings.EqualFold(strings.TrimSpace(*l.ReasoningEffort), strings.TrimSpace(*l.RequestedReasoningEffort)) {
		return nil
	}
	if l.ReasoningEffort == nil {
		none := "none"
		return &none
	}
	return l.ReasoningEffort
}
