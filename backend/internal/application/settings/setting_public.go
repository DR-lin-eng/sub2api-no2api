package settings

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/channelmonitor"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
)

func normalizeLoginAgreementMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "checkbox":
		return "checkbox"
	default:
		return defaultLoginAgreementMode
	}
}

func defaultLoginAgreementDocuments() []LoginAgreementDocument {
	return []LoginAgreementDocument{
		{
			ID:        "terms",
			Title:     "服务条款",
			ContentMD: "",
		},
		{
			ID:        "usage-policy",
			Title:     "使用政策",
			ContentMD: "",
		},
		{
			ID:        "supported-regions",
			Title:     "支持的国家和地区",
			ContentMD: "",
		},
		{
			ID:        "service-specific-terms",
			Title:     "服务特定条款",
			ContentMD: "",
		},
	}
}

func normalizeLoginAgreementDocumentID(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	lastSeparator := false
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			_, _ = b.WriteRune(r)
			lastSeparator = false
			continue
		}
		if r == '-' || r == '_' || r == ' ' || r == '.' || r == '/' {
			if !lastSeparator && b.Len() > 0 {
				if r == '_' {
					_, _ = b.WriteRune('_')
				} else {
					_, _ = b.WriteRune('-')
				}
				lastSeparator = true
			}
		}
	}
	return strings.Trim(b.String(), "-_")
}

func normalizeLoginAgreementDocuments(docs []LoginAgreementDocument) []LoginAgreementDocument {
	normalized := make([]LoginAgreementDocument, 0, len(docs))
	seen := make(map[string]int, len(docs))
	for i, doc := range docs {
		title := strings.TrimSpace(doc.Title)
		content := strings.TrimSpace(doc.ContentMD)
		if title == "" && content == "" {
			continue
		}
		id := normalizeLoginAgreementDocumentID(doc.ID)
		if id == "" {
			sum := sha256.Sum256([]byte(fmt.Sprintf("%d:%s:%s", i, title, content)))
			id = hex.EncodeToString(sum[:])[:12]
		}
		baseID := id
		for suffix := 2; seen[id] > 0; suffix++ {
			id = fmt.Sprintf("%s-%d", baseID, suffix)
		}
		seen[id]++
		normalized = append(normalized, LoginAgreementDocument{
			ID:        id,
			Title:     title,
			ContentMD: content,
		})
	}
	return normalized
}

func parseLoginAgreementDocuments(raw string) []LoginAgreementDocument {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultLoginAgreementDocuments()
	}
	var docs []LoginAgreementDocument
	if err := json.Unmarshal([]byte(raw), &docs); err != nil {
		return defaultLoginAgreementDocuments()
	}
	docs = normalizeLoginAgreementDocuments(docs)
	if len(docs) == 0 {
		return defaultLoginAgreementDocuments()
	}
	return docs
}

func marshalLoginAgreementDocuments(docs []LoginAgreementDocument) (string, error) {
	normalized := normalizeLoginAgreementDocuments(docs)
	if len(normalized) == 0 {
		normalized = defaultLoginAgreementDocuments()
	}
	b, err := json.Marshal(normalized)
	if err != nil {
		return "", fmt.Errorf("marshal login agreement documents: %w", err)
	}
	return string(b), nil
}

func buildLoginAgreementRevision(updatedAt string, docs []LoginAgreementDocument) string {
	normalized := normalizeLoginAgreementDocuments(docs)
	payload, err := json.Marshal(struct {
		UpdatedAt string                   `json:"updated_at"`
		Documents []LoginAgreementDocument `json:"documents"`
	}{
		UpdatedAt: strings.TrimSpace(updatedAt),
		Documents: normalized,
	})
	if err != nil {
		payload = []byte(strings.TrimSpace(updatedAt))
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])[:16]
}

// GetFrontendURL is the single default used by callers outside password reset.
func (s *SettingService) GetFrontendURL(ctx context.Context) string {
	if s == nil {
		return ""
	}
	if s.settingRepo != nil {
		if val, err := s.settingRepo.GetValue(ctx, domain.SettingKeyFrontendURL); err == nil && strings.TrimSpace(val) != "" {
			return strings.TrimSpace(val)
		}
	}
	if s.cfg != nil {
		return strings.TrimSpace(s.cfg.Server.FrontendURL)
	}
	return ""
}

// Read both settings in one snapshot. A read failure must not re-enable
// deployment mirrors that a stored empty array may have revoked.
func (s *SettingService) ResolvePasswordResetFrontendURL(ctx context.Context, origin string) string {
	if s == nil {
		return ""
	}
	var values map[string]string
	if s.settingRepo != nil {
		var err error
		values, err = s.settingRepo.GetMultiple(ctx, []string{domain.SettingKeyFrontendURL, domain.SettingKeyFrontendURLAllowlist})
		if err != nil {
			if s.cfg == nil {
				return ""
			}
			return strings.TrimRight(strings.TrimSpace(s.cfg.Server.FrontendURL), "/")
		}
	}
	fallback := strings.TrimSpace(values[domain.SettingKeyFrontendURL])
	if fallback == "" && s.cfg != nil {
		fallback = s.cfg.Server.FrontendURL
	}
	if origin == "" {
		return strings.TrimRight(strings.TrimSpace(fallback), "/")
	}
	return ResolveFrontendBaseURL(origin, fallback, parseFrontendURLAllowlist(values, s.cfg))
}

// ResolveFrontendBaseURL never interpolates client headers into an email.
func ResolveFrontendBaseURL(origin, defaultURL string, allowed []string) string {
	if len(allowed) > 0 {
		if target := config.NormalizeFrontendOrigin(origin, true); target != "" {
			for _, base := range allowed {
				if config.NormalizeFrontendOrigin(base, false) == target {
					return strings.TrimRight(strings.TrimSpace(base), "/")
				}
			}
		}
	}
	return strings.TrimRight(strings.TrimSpace(defaultURL), "/")
}

// GetPublicSettings 获取公开设置（无需登录）
func (s *SettingService) GetPublicSettings(ctx context.Context) (*PublicSettings, error) {
	keys := []string{
		domain.SettingKeyFrontendAssets,
		domain.SettingKeyRegistrationEnabled,
		domain.SettingKeyEmailVerifyEnabled,
		domain.SettingKeyForceEmailOnThirdPartySignup,
		domain.SettingKeyRegistrationEmailSuffixWhitelist,
		domain.SettingKeyPromoCodeEnabled,
		domain.SettingKeyPasswordResetEnabled,
		domain.SettingKeyInvitationCodeEnabled,
		domain.SettingKeyTotpEnabled,
		domain.SettingKeyPasskeyEnabled,
		domain.SettingKeyLoginAgreementEnabled,
		domain.SettingKeyLoginAgreementMode,
		domain.SettingKeyLoginAgreementUpdatedAt,
		domain.SettingKeyLoginAgreementDocuments,
		domain.SettingKeyTurnstileEnabled,
		domain.SettingKeyTurnstileSiteKey,
		domain.SettingKeyRecaptchaEnabled,
		domain.SettingKeyRecaptchaSiteKey,
		domain.SettingKeyCapEnabled,
		domain.SettingKeyCapAPIEndpoint,
		domain.SettingKeyTencentCaptchaEnabled,
		domain.SettingKeyTencentCaptchaAppID,
		domain.SettingKeyTencentCaptchaRegion,
		domain.SettingKeyAliyunCaptchaEnabled,
		domain.SettingKeyAliyunCaptchaSceneID,
		domain.SettingKeyAliyunCaptchaPrefix,
		domain.SettingKeyAliyunCaptchaRegion,
		domain.SettingKeyLocalCaptchaEnabled,
		domain.SettingKeySiteName,
		domain.SettingKeySiteLogo,
		domain.SettingKeySiteSubtitle,
		domain.SettingKeyAPIBaseURL,
		domain.SettingKeyContactInfo,
		domain.SettingKeyDocURL,
		domain.SettingKeyHomeContent,
		domain.SettingKeyCompactHomeEnabled,
		domain.SettingKeyHideCcsImportButton,
		domain.SettingKeyPurchaseSubscriptionEnabled,
		domain.SettingKeyPurchaseSubscriptionURL,
		domain.SettingKeyTableDefaultPageSize,
		domain.SettingKeyTablePageSizeOptions,
		domain.SettingKeyCustomMenuItems,
		domain.SettingKeyCustomEndpoints,
		domain.SettingKeyLinuxDoConnectEnabled,
		domain.SettingKeyDingTalkConnectEnabled,
		domain.SettingKeyWeChatConnectEnabled,
		domain.SettingKeyWeChatConnectAppID,
		domain.SettingKeyWeChatConnectAppSecret,
		domain.SettingKeyWeChatConnectOpenAppID,
		domain.SettingKeyWeChatConnectOpenAppSecret,
		domain.SettingKeyWeChatConnectMPAppID,
		domain.SettingKeyWeChatConnectMPAppSecret,
		domain.SettingKeyWeChatConnectMobileAppID,
		domain.SettingKeyWeChatConnectMobileAppSecret,
		domain.SettingKeyWeChatConnectOpenEnabled,
		domain.SettingKeyWeChatConnectMPEnabled,
		domain.SettingKeyWeChatConnectMobileEnabled,
		domain.SettingKeyWeChatConnectMode,
		domain.SettingKeyWeChatConnectScopes,
		domain.SettingKeyWeChatConnectRedirectURL,
		domain.SettingKeyWeChatConnectFrontendRedirectURL,
		domain.SettingKeyBackendModeEnabled,
		SettingPaymentEnabled,
		domain.SettingKeyOIDCConnectEnabled,
		domain.SettingKeyOIDCConnectProviderName,
		domain.SettingKeyGitHubOAuthEnabled,
		domain.SettingKeyGitHubOAuthClientID,
		domain.SettingKeyGitHubOAuthClientSecret,
		domain.SettingKeyGoogleOAuthEnabled,
		domain.SettingKeyGoogleOAuthClientID,
		domain.SettingKeyGoogleOAuthClientSecret,
		domain.SettingKeyBalanceLowNotifyEnabled,
		domain.SettingKeyBalanceLowNotifyThreshold,
		domain.SettingKeyBalanceLowNotifyRechargeURL,
		domain.SettingKeyAccountQuotaNotifyEnabled,
		domain.SettingKeyChannelMonitorEnabled,
		domain.SettingKeyChannelMonitorDefaultIntervalSeconds,
		domain.SettingKeyChannelMonitorTimelinePoints,
		domain.SettingKeyChannelMonitorLatencyUnit,
		domain.SettingKeyChannelMonitorPublicShareEnabled,
		domain.SettingKeyChannelMonitorPublicShareRequireAuth,
		domain.SettingKeyAvailableChannelsEnabled,
		domain.SettingKeySupportChatEnabled,
		domain.SettingKeyModelPlazaEnabled,
		domain.SettingKeyModelPlazaRequireAuth,
		domain.SettingKeyMediaStudioEnabled,
		domain.SettingKeyActivityCenterEnabled,
		domain.SettingKeySubscriptionsEnabled,
		domain.SettingKeyCustomModelConfigEnabled,
		domain.SettingKeyIPv6EgressUIEnabled,
		domain.SettingKeyAffiliateEnabled,
		domain.SettingKeyRiskControlEnabled,
		SettingKeyAllowUserViewErrorRequests,
		SettingKeyAllowUserViewUsageDetails,
	}

	settings, err := s.settingRepo.GetMultiple(ctx, keys)
	if err != nil {
		return nil, fmt.Errorf("get public settings: %w", err)
	}
	ipv6EgressEnabled, configured := settings[domain.SettingKeyIPv6EgressUIEnabled]
	if !configured && s.cfg != nil {
		ipv6EgressEnabled = strconv.FormatBool(s.cfg.IPv6Egress.IsEnabled())
	}
	s.syncIPv6EgressRuntime(ipv6EgressEnabled == "true", false)

	linuxDoEnabled := false
	if raw, ok := settings[domain.SettingKeyLinuxDoConnectEnabled]; ok {
		linuxDoEnabled = raw == "true"
	} else {
		linuxDoEnabled = s.cfg != nil && s.cfg.LinuxDo.Enabled
	}
	dingTalkEnabled := false
	if raw, ok := settings[domain.SettingKeyDingTalkConnectEnabled]; ok {
		dingTalkEnabled = raw == "true"
	} else {
		dingTalkEnabled = s.cfg != nil && s.cfg.DingTalk.Enabled
	}
	oidcEnabled := false
	if raw, ok := settings[domain.SettingKeyOIDCConnectEnabled]; ok {
		oidcEnabled = raw == "true"
	} else {
		oidcEnabled = s.cfg != nil && s.cfg.OIDC.Enabled
	}
	oidcProviderName := strings.TrimSpace(settings[domain.SettingKeyOIDCConnectProviderName])
	if oidcProviderName == "" && s.cfg != nil {
		oidcProviderName = strings.TrimSpace(s.cfg.OIDC.ProviderName)
	}
	if oidcProviderName == "" {
		oidcProviderName = "OIDC"
	}
	gitHubEnabled := s.emailOAuthPublicEnabled(settings, "github")
	googleEnabled := s.emailOAuthPublicEnabled(settings, "google")
	weChatEnabled, weChatOpenEnabled, weChatMPEnabled, weChatMobileEnabled := s.weChatOAuthCapabilitiesFromSettings(settings)

	// Password reset requires email verification to be enabled
	emailVerifyEnabled := settings[domain.SettingKeyEmailVerifyEnabled] == "true"
	passwordResetEnabled := emailVerifyEnabled && settings[domain.SettingKeyPasswordResetEnabled] == "true"
	registrationEmailSuffixWhitelist := ParseRegistrationEmailSuffixWhitelist(
		settings[domain.SettingKeyRegistrationEmailSuffixWhitelist],
	)
	tableDefaultPageSize, tablePageSizeOptions := parseTablePreferences(
		settings[domain.SettingKeyTableDefaultPageSize],
		settings[domain.SettingKeyTablePageSizeOptions],
	)
	loginAgreementDocuments := parseLoginAgreementDocuments(settings[domain.SettingKeyLoginAgreementDocuments])
	loginAgreementUpdatedAt := strings.TrimSpace(settings[domain.SettingKeyLoginAgreementUpdatedAt])
	if loginAgreementUpdatedAt == "" {
		loginAgreementUpdatedAt = defaultLoginAgreementDate
	}

	var balanceLowNotifyThreshold float64
	if v, err := strconv.ParseFloat(settings[domain.SettingKeyBalanceLowNotifyThreshold], 64); err == nil && v >= 0 {
		balanceLowNotifyThreshold = v
	}

	return &PublicSettings{
		frontendAssets:                   s.parseFrontendAssets(settings),
		RegistrationEnabled:              settings[domain.SettingKeyRegistrationEnabled] == "true",
		EmailVerifyEnabled:               emailVerifyEnabled,
		ForceEmailOnThirdPartySignup:     settings[domain.SettingKeyForceEmailOnThirdPartySignup] == "true",
		RegistrationEmailSuffixWhitelist: registrationEmailSuffixWhitelist,
		PromoCodeEnabled:                 settings[domain.SettingKeyPromoCodeEnabled] != "false", // 默认启用
		PasswordResetEnabled:             passwordResetEnabled,
		InvitationCodeEnabled:            settings[domain.SettingKeyInvitationCodeEnabled] == "true",
		TotpEnabled:                      settings[domain.SettingKeyTotpEnabled] == "true",
		PasskeyEnabled:                   s.passkeyConfigured() && s.passkeySettingEnabled(settings),
		LoginAgreementEnabled:            settings[domain.SettingKeyLoginAgreementEnabled] == "true" && len(loginAgreementDocuments) > 0,
		LoginAgreementMode:               normalizeLoginAgreementMode(settings[domain.SettingKeyLoginAgreementMode]),
		LoginAgreementUpdatedAt:          loginAgreementUpdatedAt,
		LoginAgreementRevision:           buildLoginAgreementRevision(loginAgreementUpdatedAt, loginAgreementDocuments),
		LoginAgreementDocuments:          loginAgreementDocuments,
		TurnstileEnabled:                 settings[domain.SettingKeyTurnstileEnabled] == "true",
		TurnstileSiteKey:                 settings[domain.SettingKeyTurnstileSiteKey],
		RecaptchaEnabled:                 settings[domain.SettingKeyRecaptchaEnabled] == "true",
		RecaptchaSiteKey:                 settings[domain.SettingKeyRecaptchaSiteKey],
		CapEnabled:                       settings[domain.SettingKeyCapEnabled] == "true",
		CapAPIEndpoint:                   settings[domain.SettingKeyCapAPIEndpoint],
		TencentCaptchaEnabled:            settings[domain.SettingKeyTencentCaptchaEnabled] == "true",
		TencentCaptchaAppID:              settings[domain.SettingKeyTencentCaptchaAppID],
		TencentCaptchaRegion:             NormalizeTencentCaptchaRegion(settings[domain.SettingKeyTencentCaptchaRegion]),
		AliyunCaptchaEnabled:             settings[domain.SettingKeyAliyunCaptchaEnabled] == "true",
		AliyunCaptchaSceneID:             strings.TrimSpace(settings[domain.SettingKeyAliyunCaptchaSceneID]),
		AliyunCaptchaPrefix:              strings.TrimSpace(settings[domain.SettingKeyAliyunCaptchaPrefix]),
		AliyunCaptchaRegion:              NormalizeAliyunCaptchaRegion(settings[domain.SettingKeyAliyunCaptchaRegion]),
		LocalCaptchaEnabled:              settings[domain.SettingKeyLocalCaptchaEnabled] == "true",
		SiteName:                         s.getStringOrDefault(settings, domain.SettingKeySiteName, "Sub2API"),
		SiteLogo:                         settings[domain.SettingKeySiteLogo],
		SiteSubtitle:                     s.getStringOrDefault(settings, domain.SettingKeySiteSubtitle, "Subscription to API Conversion Platform"),
		APIBaseURL:                       settings[domain.SettingKeyAPIBaseURL],
		ContactInfo:                      settings[domain.SettingKeyContactInfo],
		DocURL:                           settings[domain.SettingKeyDocURL],
		HomeContent:                      settings[domain.SettingKeyHomeContent],
		CompactHomeEnabled:               settings[domain.SettingKeyCompactHomeEnabled] == "true",
		HideCcsImportButton:              settings[domain.SettingKeyHideCcsImportButton] == "true",
		PurchaseSubscriptionEnabled:      settings[domain.SettingKeyPurchaseSubscriptionEnabled] == "true",
		PurchaseSubscriptionURL:          strings.TrimSpace(settings[domain.SettingKeyPurchaseSubscriptionURL]),
		TableDefaultPageSize:             tableDefaultPageSize,
		TablePageSizeOptions:             tablePageSizeOptions,
		CustomMenuItems:                  settings[domain.SettingKeyCustomMenuItems],
		CustomEndpoints:                  settings[domain.SettingKeyCustomEndpoints],
		LinuxDoOAuthEnabled:              linuxDoEnabled,
		DingTalkOAuthEnabled:             dingTalkEnabled,
		WeChatOAuthEnabled:               weChatEnabled,
		WeChatOAuthOpenEnabled:           weChatOpenEnabled,
		WeChatOAuthMPEnabled:             weChatMPEnabled,
		WeChatOAuthMobileEnabled:         weChatMobileEnabled,
		MCPEnabled:                       s.cfg != nil && s.cfg.MCP.Enabled(),
		BackendModeEnabled:               settings[domain.SettingKeyBackendModeEnabled] == "true",
		PaymentEnabled:                   settings[SettingPaymentEnabled] == "true",
		OIDCOAuthEnabled:                 oidcEnabled,
		OIDCOAuthProviderName:            oidcProviderName,
		GitHubOAuthEnabled:               gitHubEnabled,
		GoogleOAuthEnabled:               googleEnabled,
		BalanceLowNotifyEnabled:          settings[domain.SettingKeyBalanceLowNotifyEnabled] == "true",
		AccountQuotaNotifyEnabled:        settings[domain.SettingKeyAccountQuotaNotifyEnabled] == "true",
		BalanceLowNotifyThreshold:        balanceLowNotifyThreshold,
		BalanceLowNotifyRechargeURL:      settings[domain.SettingKeyBalanceLowNotifyRechargeURL],

		ChannelMonitorEnabled:                !IsFalseSettingValue(settings[domain.SettingKeyChannelMonitorEnabled]),
		ChannelMonitorDefaultIntervalSeconds: parseChannelMonitorInterval(settings[domain.SettingKeyChannelMonitorDefaultIntervalSeconds]),
		ChannelMonitorTimelinePoints:         parseChannelMonitorTimelinePoints(settings[domain.SettingKeyChannelMonitorTimelinePoints]),
		ChannelMonitorLatencyUnit:            normalizeChannelMonitorLatencyUnit(settings[domain.SettingKeyChannelMonitorLatencyUnit]),
		ChannelMonitorPublicShareEnabled:     settings[domain.SettingKeyChannelMonitorPublicShareEnabled] == "true",
		ChannelMonitorPublicShareRequireAuth: settings[domain.SettingKeyChannelMonitorPublicShareRequireAuth] == "true",

		AvailableChannelsEnabled: settings[domain.SettingKeyAvailableChannelsEnabled] == "true",
		SupportChatEnabled:       settings[domain.SettingKeySupportChatEnabled] == "true",

		ModelPlazaEnabled:     settings[domain.SettingKeyModelPlazaEnabled] == "true",
		ModelPlazaRequireAuth: settings[domain.SettingKeyModelPlazaRequireAuth] == "true",

		MediaStudioEnabled:       settings[domain.SettingKeyMediaStudioEnabled] == "true",
		ActivityCenterEnabled:    settings[domain.SettingKeyActivityCenterEnabled] == "true",
		SubscriptionsEnabled:     !IsFalseSettingValue(settings[domain.SettingKeySubscriptionsEnabled]),
		CustomModelConfigEnabled: settings[domain.SettingKeyCustomModelConfigEnabled] == "true",
		IPv6EgressUIEnabled:      ipv6EgressEnabled == "true",

		AffiliateEnabled: settings[domain.SettingKeyAffiliateEnabled] == "true",

		RiskControlEnabled: settings[domain.SettingKeyRiskControlEnabled] == "true",

		AllowUserViewErrorRequests: settings[SettingKeyAllowUserViewErrorRequests] == "true",
		AllowUserViewUsageDetails:  settings[SettingKeyAllowUserViewUsageDetails] == "true",
	}, nil
}

// channelMonitorIntervalMin / channelMonitorIntervalMax bound the default interval
// (mirrors the monitor-level constraint but lives here so setting_service stays decoupled).
const (
	channelMonitorIntervalMin      = 15
	channelMonitorIntervalMax      = 3600
	channelMonitorIntervalFallback = 60
)

const (
	channelMonitorTimelinePointsMin      = 1
	channelMonitorTimelinePointsMax      = 60
	channelMonitorTimelinePointsFallback = 20
)

func parseChannelMonitorTimelinePoints(raw string) int {
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return channelMonitorTimelinePointsFallback
	}
	return clampChannelMonitorTimelinePoints(v)
}

func clampChannelMonitorTimelinePoints(v int) int {
	if v < channelMonitorTimelinePointsMin {
		return channelMonitorTimelinePointsMin
	}
	if v > channelMonitorTimelinePointsMax {
		return channelMonitorTimelinePointsMax
	}
	return v
}

// parseChannelMonitorInterval parses the stored string and clamps to [15, 3600].
// Empty / invalid input falls back to channelMonitorIntervalFallback.
func parseChannelMonitorInterval(raw string) int {
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return channelMonitorIntervalFallback
	}
	return clampChannelMonitorInterval(v)
}

// clampChannelMonitorInterval clamps v to the allowed range. 0 means "not provided".
func clampChannelMonitorInterval(v int) int {
	if v <= 0 {
		return 0
	}
	if v < channelMonitorIntervalMin {
		return channelMonitorIntervalMin
	}
	if v > channelMonitorIntervalMax {
		return channelMonitorIntervalMax
	}
	return v
}

func normalizeChannelMonitorLatencyUnit(raw string) string {
	switch strings.TrimSpace(strings.ToLower(raw)) {
	case "s":
		return "s"
	case "ms":
		return "ms"
	default:
		return "ms"
	}
}

// GetChannelMonitorRuntime reads the channel monitor feature flags directly from
// the settings store. Fail-open: on error returns Enabled=true with the default interval.
func (s *SettingService) GetChannelMonitorRuntime(ctx context.Context) channelmonitor.ChannelMonitorRuntime {
	vals, err := s.settingRepo.GetMultiple(ctx, []string{
		domain.SettingKeyChannelMonitorEnabled,
		domain.SettingKeyChannelMonitorDefaultIntervalSeconds,
	})
	if err != nil {
		return channelmonitor.ChannelMonitorRuntime{Enabled: true, DefaultIntervalSeconds: channelMonitorIntervalFallback}
	}
	return channelmonitor.ChannelMonitorRuntime{
		Enabled:                !IsFalseSettingValue(vals[domain.SettingKeyChannelMonitorEnabled]),
		DefaultIntervalSeconds: parseChannelMonitorInterval(vals[domain.SettingKeyChannelMonitorDefaultIntervalSeconds]),
	}
}

// ChannelMonitorPublicShareRuntime is the lightweight view consumed by the
// copy-link/share endpoints for the channel monitor read-only status page.
type ChannelMonitorPublicShareRuntime struct {
	Enabled     bool
	RequireAuth bool
}

const (
	channelMonitorPublicShareCacheTTL   = 60 * time.Second
	channelMonitorPublicShareErrorTTL   = 5 * time.Second
	channelMonitorPublicShareDBTimeout  = 5 * time.Second
	channelMonitorPublicShareRefreshKey = "channel_monitor_public_share_runtime"
)

type cachedChannelMonitorPublicShareRuntime struct {
	value     ChannelMonitorPublicShareRuntime
	expiresAt int64
}

// GetChannelMonitorPublicShareRuntime returns cached channel status share
// switches. Fail-closed: on error the share surface is disabled because it is
// an opt-in public endpoint.
func (s *SettingService) GetChannelMonitorPublicShareRuntime(ctx context.Context) ChannelMonitorPublicShareRuntime {
	if s == nil || s.settingRepo == nil {
		return ChannelMonitorPublicShareRuntime{}
	}
	if cached, ok := s.channelMonitorPublicShareCache.Load().(*cachedChannelMonitorPublicShareRuntime); ok && cached != nil {
		if time.Now().UnixNano() < cached.expiresAt {
			return cached.value
		}
	}

	if ctx == nil {
		ctx = context.Background()
	}
	result, _, _ := s.channelMonitorPublicShareSF.Do(channelMonitorPublicShareRefreshKey, func() (any, error) {
		s.channelMonitorPublicShareCacheMu.Lock()
		defer s.channelMonitorPublicShareCacheMu.Unlock()

		if cached, ok := s.channelMonitorPublicShareCache.Load().(*cachedChannelMonitorPublicShareRuntime); ok && cached != nil {
			if time.Now().UnixNano() < cached.expiresAt {
				return cached, nil
			}
		}

		dbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), channelMonitorPublicShareDBTimeout)
		defer cancel()
		vals, err := s.settingRepo.GetMultiple(dbCtx, []string{
			domain.SettingKeyChannelMonitorEnabled,
			domain.SettingKeyChannelMonitorPublicShareEnabled,
			domain.SettingKeyChannelMonitorPublicShareRequireAuth,
		})
		if err != nil {
			ttl := channelMonitorPublicShareErrorTTL
			if errors.Is(err, domain.ErrSettingNotFound) {
				ttl = channelMonitorPublicShareCacheTTL
			} else {
				slog.Warn("failed to read channel monitor public share settings", "error", err)
			}
			entry := &cachedChannelMonitorPublicShareRuntime{
				value:     ChannelMonitorPublicShareRuntime{},
				expiresAt: time.Now().Add(ttl).UnixNano(),
			}
			s.channelMonitorPublicShareCache.Store(entry)
			return entry, nil
		}

		entry := &cachedChannelMonitorPublicShareRuntime{
			value: ChannelMonitorPublicShareRuntime{
				Enabled:     !IsFalseSettingValue(vals[domain.SettingKeyChannelMonitorEnabled]) && vals[domain.SettingKeyChannelMonitorPublicShareEnabled] == "true",
				RequireAuth: vals[domain.SettingKeyChannelMonitorPublicShareRequireAuth] == "true",
			},
			expiresAt: time.Now().Add(channelMonitorPublicShareCacheTTL).UnixNano(),
		}
		s.channelMonitorPublicShareCache.Store(entry)
		return entry, nil
	})
	if cached, ok := result.(*cachedChannelMonitorPublicShareRuntime); ok && cached != nil {
		return cached.value
	}
	return ChannelMonitorPublicShareRuntime{}
}

// AvailableChannelsRuntime is the lightweight view of the available-channels feature
// switch consumed by the user-facing handler.
type AvailableChannelsRuntime struct {
	Enabled bool
}

// GetAvailableChannelsRuntime reads the available-channels feature switch directly
// from the settings store. Fail-closed: on error returns Enabled=false, matching
// the opt-in default (unknown ↔ disabled).
func (s *SettingService) GetAvailableChannelsRuntime(ctx context.Context) AvailableChannelsRuntime {
	vals, err := s.settingRepo.GetMultiple(ctx, []string{domain.SettingKeyAvailableChannelsEnabled})
	if err != nil {
		return AvailableChannelsRuntime{Enabled: false}
	}
	return AvailableChannelsRuntime{
		Enabled: vals[domain.SettingKeyAvailableChannelsEnabled] == "true",
	}
}

// ModelPlazaRuntime is the lightweight view of the model-plaza feature consumed
// by the public plaza handler.
type ModelPlazaRuntime struct {
	Enabled          bool
	RequireAuth      bool
	AutoPublicModels bool
	Description      string
}

// GetModelPlazaRuntime reads the model-plaza feature switches directly from the
// settings store. Fail-closed: on error returns Enabled=false, matching the
// opt-in default (unknown ↔ disabled).
func (s *SettingService) GetModelPlazaRuntime(ctx context.Context) ModelPlazaRuntime {
	vals, err := s.settingRepo.GetMultiple(ctx, []string{
		domain.SettingKeyModelPlazaEnabled,
		domain.SettingKeyModelPlazaRequireAuth,
		domain.SettingKeyModelPlazaAutoPublicModels,
		domain.SettingKeyModelPlazaDescription,
	})
	if err != nil {
		return ModelPlazaRuntime{Enabled: false}
	}
	return ModelPlazaRuntime{
		Enabled:          vals[domain.SettingKeyModelPlazaEnabled] == "true",
		RequireAuth:      vals[domain.SettingKeyModelPlazaRequireAuth] == "true",
		AutoPublicModels: vals[domain.SettingKeyModelPlazaAutoPublicModels] == "true",
		Description:      vals[domain.SettingKeyModelPlazaDescription],
	}
}

// IsUserErrorViewAllowed reads the user-facing error-requests visibility switch
// directly from the settings store. Fail-closed: on error returns false (opt-in default).
func (s *SettingService) IsUserErrorViewAllowed(ctx context.Context) bool {
	vals, err := s.settingRepo.GetMultiple(ctx, []string{SettingKeyAllowUserViewErrorRequests})
	if err != nil {
		slog.Warn("failed to get allow_user_view_error_requests setting, defaulting to false", "error", err)
		return false
	}
	return vals[SettingKeyAllowUserViewErrorRequests] == "true"
}

// IsUserUsageDetailViewAllowed reads the user-facing usage-detail visibility switch
// directly from the settings store. Fail-closed: on error returns false (opt-in default).
func (s *SettingService) IsUserUsageDetailViewAllowed(ctx context.Context) bool {
	vals, err := s.settingRepo.GetMultiple(ctx, []string{SettingKeyAllowUserViewUsageDetails})
	if err != nil {
		slog.Warn("failed to get allow_user_view_usage_details setting, defaulting to false", "error", err)
		return false
	}
	return vals[SettingKeyAllowUserViewUsageDetails] == "true"
}

// PublicSettingsInjectionPayload is the JSON shape embedded into HTML as
// `window.__APP_CONFIG__` so the frontend can hydrate feature flags & site
// config before the first XHR finishes.
//
// INVARIANT: every `json` tag here MUST also exist on handler/dto.PublicSettings.
// If you forget a feature-flag field here, the frontend's
// `cachedPublicSettings.xxx_enabled` will be `undefined` on refresh until the
// async `/api/v1/settings/public` call returns — which causes opt-in menus
// (strict `=== true`) to flicker off/on. See
// frontend/src/utils/featureFlags.ts for the matching registry.
//
// A unit test diffs this struct's JSON keys against dto.PublicSettings to catch
// drift automatically (see setting_service_injection_test.go).
type PublicSettingsInjectionPayload struct {
	frontendAssets                   domain.FrontendAssets
	RegistrationEnabled              bool                     `json:"registration_enabled"`
	EmailVerifyEnabled               bool                     `json:"email_verify_enabled"`
	RegistrationEmailSuffixWhitelist []string                 `json:"registration_email_suffix_whitelist"`
	PromoCodeEnabled                 bool                     `json:"promo_code_enabled"`
	PasswordResetEnabled             bool                     `json:"password_reset_enabled"`
	InvitationCodeEnabled            bool                     `json:"invitation_code_enabled"`
	TotpEnabled                      bool                     `json:"totp_enabled"`
	PasskeyEnabled                   bool                     `json:"passkey_enabled"`
	LoginAgreementEnabled            bool                     `json:"login_agreement_enabled"`
	LoginAgreementMode               string                   `json:"login_agreement_mode"`
	LoginAgreementUpdatedAt          string                   `json:"login_agreement_updated_at"`
	LoginAgreementRevision           string                   `json:"login_agreement_revision"`
	LoginAgreementDocuments          []LoginAgreementDocument `json:"login_agreement_documents"`
	TurnstileEnabled                 bool                     `json:"turnstile_enabled"`
	TurnstileSiteKey                 string                   `json:"turnstile_site_key"`
	RecaptchaEnabled                 bool                     `json:"recaptcha_enabled"`
	RecaptchaSiteKey                 string                   `json:"recaptcha_site_key"`
	CapEnabled                       bool                     `json:"cap_enabled"`
	CapAPIEndpoint                   string                   `json:"cap_api_endpoint"`
	TencentCaptchaEnabled            bool                     `json:"tencent_captcha_enabled"`
	TencentCaptchaAppID              string                   `json:"tencent_captcha_app_id"`
	TencentCaptchaRegion             string                   `json:"tencent_captcha_region"`
	AliyunCaptchaEnabled             bool                     `json:"aliyun_captcha_enabled"`
	AliyunCaptchaSceneID             string                   `json:"aliyun_captcha_scene_id"`
	AliyunCaptchaPrefix              string                   `json:"aliyun_captcha_prefix"`
	AliyunCaptchaRegion              string                   `json:"aliyun_captcha_region"`
	LocalCaptchaEnabled              bool                     `json:"local_captcha_enabled"`
	SiteName                         string                   `json:"site_name"`
	SiteLogo                         string                   `json:"site_logo"`
	SiteSubtitle                     string                   `json:"site_subtitle"`
	APIBaseURL                       string                   `json:"api_base_url"`
	ContactInfo                      string                   `json:"contact_info"`
	DocURL                           string                   `json:"doc_url"`
	HomeContent                      string                   `json:"home_content"`
	CompactHomeEnabled               bool                     `json:"compact_home_enabled"`
	HideCcsImportButton              bool                     `json:"hide_ccs_import_button"`
	PurchaseSubscriptionEnabled      bool                     `json:"purchase_subscription_enabled"`
	PurchaseSubscriptionURL          string                   `json:"purchase_subscription_url"`
	TableDefaultPageSize             int                      `json:"table_default_page_size"`
	TablePageSizeOptions             []int                    `json:"table_page_size_options"`
	CustomMenuItems                  json.RawMessage          `json:"custom_menu_items"`
	CustomEndpoints                  json.RawMessage          `json:"custom_endpoints"`
	LinuxDoOAuthEnabled              bool                     `json:"linuxdo_oauth_enabled"`
	DingTalkOAuthEnabled             bool                     `json:"dingtalk_oauth_enabled"`
	WeChatOAuthEnabled               bool                     `json:"wechat_oauth_enabled"`
	WeChatOAuthOpenEnabled           bool                     `json:"wechat_oauth_open_enabled"`
	WeChatOAuthMPEnabled             bool                     `json:"wechat_oauth_mp_enabled"`
	WeChatOAuthMobileEnabled         bool                     `json:"wechat_oauth_mobile_enabled"`
	OIDCOAuthEnabled                 bool                     `json:"oidc_oauth_enabled"`
	OIDCOAuthProviderName            string                   `json:"oidc_oauth_provider_name"`
	GitHubOAuthEnabled               bool                     `json:"github_oauth_enabled"`
	GoogleOAuthEnabled               bool                     `json:"google_oauth_enabled"`
	MCPEnabled                       bool                     `json:"mcp_enabled"`
	BackendModeEnabled               bool                     `json:"backend_mode_enabled"`
	PaymentEnabled                   bool                     `json:"payment_enabled"`
	// Version is retained as an optional legacy field, but anonymous bootstrap
	// payloads leave it empty. Version diagnostics use authenticated admin APIs.
	Version string `json:"version,omitempty"`
	// 服务器全局时区（IANA 名称与当前 UTC 偏移），高峰时段等服务端本地时间窗口的展示标注用
	ServerTimezone              string  `json:"server_timezone"`
	ServerUTCOffset             string  `json:"server_utc_offset"`
	BalanceLowNotifyEnabled     bool    `json:"balance_low_notify_enabled"`
	AccountQuotaNotifyEnabled   bool    `json:"account_quota_notify_enabled"`
	BalanceLowNotifyThreshold   float64 `json:"balance_low_notify_threshold"`
	BalanceLowNotifyRechargeURL string  `json:"balance_low_notify_recharge_url"`

	// Feature flags — MUST match the opt-in/opt-out registry in
	// frontend/src/utils/featureFlags.ts. Missing a field here is the bug
	// that hid the "可用渠道" menu on page refresh.
	ChannelMonitorEnabled                bool   `json:"channel_monitor_enabled"`
	ChannelMonitorDefaultIntervalSeconds int    `json:"channel_monitor_default_interval_seconds"`
	ChannelMonitorTimelinePoints         int    `json:"channel_monitor_timeline_points"`
	ChannelMonitorLatencyUnit            string `json:"channel_monitor_latency_unit"`
	ChannelMonitorPublicShareEnabled     bool   `json:"channel_monitor_public_share_enabled"`
	ChannelMonitorPublicShareRequireAuth bool   `json:"channel_monitor_public_share_require_auth"`
	AvailableChannelsEnabled             bool   `json:"available_channels_enabled"`
	SupportChatEnabled                   bool   `json:"support_chat_enabled"`
	ModelPlazaEnabled                    bool   `json:"model_plaza_enabled"`
	ModelPlazaRequireAuth                bool   `json:"model_plaza_require_auth"`
	MediaStudioEnabled                   bool   `json:"media_studio_enabled"`
	ActivityCenterEnabled                bool   `json:"activity_center_enabled"`
	SubscriptionsEnabled                 bool   `json:"subscriptions_enabled"`
	CustomModelConfigEnabled             bool   `json:"custom_model_config_enabled"`
	IPv6EgressUIEnabled                  bool   `json:"ipv6_egress_ui_enabled"`
	AffiliateEnabled                     bool   `json:"affiliate_enabled"`
	RiskControlEnabled                   bool   `json:"risk_control_enabled"`
	AllowUserViewErrorRequests           bool   `json:"allow_user_view_error_requests"`
	AllowUserViewUsageDetails            bool   `json:"allow_user_view_usage_details"`
}

// GetPublicSettingsForInjection returns public settings in a format suitable for HTML injection.
// This implements the web.PublicSettingsProvider interface.
func (s *SettingService) GetPublicSettingsForInjection(ctx context.Context) (any, error) {
	settings, err := s.GetPublicSettings(ctx)
	if err != nil {
		return nil, err
	}

	return &PublicSettingsInjectionPayload{
		frontendAssets:                   settings.frontendAssets,
		RegistrationEnabled:              settings.RegistrationEnabled,
		EmailVerifyEnabled:               settings.EmailVerifyEnabled,
		RegistrationEmailSuffixWhitelist: settings.RegistrationEmailSuffixWhitelist,
		PromoCodeEnabled:                 settings.PromoCodeEnabled,
		PasswordResetEnabled:             settings.PasswordResetEnabled,
		InvitationCodeEnabled:            settings.InvitationCodeEnabled,
		TotpEnabled:                      settings.TotpEnabled,
		PasskeyEnabled:                   settings.PasskeyEnabled,
		LoginAgreementEnabled:            settings.LoginAgreementEnabled,
		LoginAgreementMode:               settings.LoginAgreementMode,
		LoginAgreementUpdatedAt:          settings.LoginAgreementUpdatedAt,
		LoginAgreementRevision:           settings.LoginAgreementRevision,
		LoginAgreementDocuments:          settings.LoginAgreementDocuments,
		TurnstileEnabled:                 settings.TurnstileEnabled,
		TurnstileSiteKey:                 settings.TurnstileSiteKey,
		RecaptchaEnabled:                 settings.RecaptchaEnabled,
		RecaptchaSiteKey:                 settings.RecaptchaSiteKey,
		CapEnabled:                       settings.CapEnabled,
		CapAPIEndpoint:                   settings.CapAPIEndpoint,
		TencentCaptchaEnabled:            settings.TencentCaptchaEnabled,
		TencentCaptchaAppID:              settings.TencentCaptchaAppID,
		TencentCaptchaRegion:             settings.TencentCaptchaRegion,
		AliyunCaptchaEnabled:             settings.AliyunCaptchaEnabled,
		AliyunCaptchaSceneID:             settings.AliyunCaptchaSceneID,
		AliyunCaptchaPrefix:              settings.AliyunCaptchaPrefix,
		AliyunCaptchaRegion:              settings.AliyunCaptchaRegion,
		LocalCaptchaEnabled:              settings.LocalCaptchaEnabled,
		SiteName:                         settings.SiteName,
		SiteLogo:                         settings.SiteLogo,
		SiteSubtitle:                     settings.SiteSubtitle,
		APIBaseURL:                       settings.APIBaseURL,
		ContactInfo:                      settings.ContactInfo,
		DocURL:                           settings.DocURL,
		HomeContent:                      settings.HomeContent,
		CompactHomeEnabled:               settings.CompactHomeEnabled,
		HideCcsImportButton:              settings.HideCcsImportButton,
		PurchaseSubscriptionEnabled:      settings.PurchaseSubscriptionEnabled,
		PurchaseSubscriptionURL:          settings.PurchaseSubscriptionURL,
		TableDefaultPageSize:             settings.TableDefaultPageSize,
		TablePageSizeOptions:             settings.TablePageSizeOptions,
		CustomMenuItems:                  filterUserVisibleMenuItems(settings.CustomMenuItems),
		CustomEndpoints:                  safeRawJSONArray(settings.CustomEndpoints),
		LinuxDoOAuthEnabled:              settings.LinuxDoOAuthEnabled,
		DingTalkOAuthEnabled:             settings.DingTalkOAuthEnabled,
		WeChatOAuthEnabled:               settings.WeChatOAuthEnabled,
		WeChatOAuthOpenEnabled:           settings.WeChatOAuthOpenEnabled,
		WeChatOAuthMPEnabled:             settings.WeChatOAuthMPEnabled,
		WeChatOAuthMobileEnabled:         settings.WeChatOAuthMobileEnabled,
		OIDCOAuthEnabled:                 settings.OIDCOAuthEnabled,
		OIDCOAuthProviderName:            settings.OIDCOAuthProviderName,
		GitHubOAuthEnabled:               settings.GitHubOAuthEnabled,
		GoogleOAuthEnabled:               settings.GoogleOAuthEnabled,
		MCPEnabled:                       settings.MCPEnabled,
		BackendModeEnabled:               settings.BackendModeEnabled,
		PaymentEnabled:                   settings.PaymentEnabled,
		Version:                          "",
		ServerTimezone:                   timezone.Name(),
		ServerUTCOffset:                  timezone.UTCOffset(),
		BalanceLowNotifyEnabled:          settings.BalanceLowNotifyEnabled,
		AccountQuotaNotifyEnabled:        settings.AccountQuotaNotifyEnabled,
		BalanceLowNotifyThreshold:        settings.BalanceLowNotifyThreshold,
		BalanceLowNotifyRechargeURL:      settings.BalanceLowNotifyRechargeURL,

		ChannelMonitorEnabled:                settings.ChannelMonitorEnabled,
		ChannelMonitorDefaultIntervalSeconds: settings.ChannelMonitorDefaultIntervalSeconds,
		ChannelMonitorTimelinePoints:         settings.ChannelMonitorTimelinePoints,
		ChannelMonitorLatencyUnit:            settings.ChannelMonitorLatencyUnit,
		ChannelMonitorPublicShareEnabled:     settings.ChannelMonitorPublicShareEnabled,
		ChannelMonitorPublicShareRequireAuth: settings.ChannelMonitorPublicShareRequireAuth,
		AvailableChannelsEnabled:             settings.AvailableChannelsEnabled,
		SupportChatEnabled:                   settings.SupportChatEnabled,
		ModelPlazaEnabled:                    settings.ModelPlazaEnabled,
		ModelPlazaRequireAuth:                settings.ModelPlazaRequireAuth,
		MediaStudioEnabled:                   settings.MediaStudioEnabled,
		ActivityCenterEnabled:                settings.ActivityCenterEnabled,
		SubscriptionsEnabled:                 settings.SubscriptionsEnabled,
		CustomModelConfigEnabled:             settings.CustomModelConfigEnabled,
		IPv6EgressUIEnabled:                  settings.IPv6EgressUIEnabled,
		AffiliateEnabled:                     settings.AffiliateEnabled,
		RiskControlEnabled:                   settings.RiskControlEnabled,
		AllowUserViewErrorRequests:           settings.AllowUserViewErrorRequests,
		AllowUserViewUsageDetails:            settings.AllowUserViewUsageDetails,
	}, nil
}

// filterUserVisibleMenuItems filters out admin-only menu items from a raw JSON
// array string, returning only items with visibility != "admin".
func filterUserVisibleMenuItems(raw string) json.RawMessage {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" {
		return json.RawMessage("[]")
	}
	var items []struct {
		Visibility string `json:"visibility"`
	}
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return json.RawMessage("[]")
	}

	// Parse full items to preserve all fields
	var fullItems []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fullItems); err != nil {
		return json.RawMessage("[]")
	}

	var filtered []json.RawMessage
	for i, item := range items {
		if item.Visibility != "admin" {
			filtered = append(filtered, fullItems[i])
		}
	}
	if len(filtered) == 0 {
		return json.RawMessage("[]")
	}
	result, err := json.Marshal(filtered)
	if err != nil {
		return json.RawMessage("[]")
	}
	return result
}

// safeRawJSONArray returns raw as json.RawMessage if it's valid JSON, otherwise "[]".
func safeRawJSONArray(raw string) json.RawMessage {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return json.RawMessage("[]")
	}
	if json.Valid([]byte(raw)) {
		return json.RawMessage(raw)
	}
	return json.RawMessage("[]")
}

// GetFrameSrcOrigins returns deduplicated http(s) origins from home_content URL,
// purchase_subscription_url, and all custom_menu_items URLs. Used by the router layer for CSP frame-src injection.
func (s *SettingService) GetFrameSrcOrigins(ctx context.Context) ([]string, error) {
	settings, err := s.GetPublicSettings(ctx)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]struct{})
	var origins []string

	addOrigin := func(rawURL string) {
		if origin := extractOriginFromURL(rawURL); origin != "" {
			if _, ok := seen[origin]; !ok {
				seen[origin] = struct{}{}
				origins = append(origins, origin)
			}
		}
	}

	// home content URL (when home_content is set to a URL for iframe embedding)
	addOrigin(settings.HomeContent)

	// purchase subscription URL
	if settings.PurchaseSubscriptionEnabled {
		addOrigin(settings.PurchaseSubscriptionURL)
	}

	// all custom menu items (including admin-only, since CSP must allow all iframes)
	for _, item := range parseCustomMenuItemURLs(settings.CustomMenuItems) {
		addOrigin(item)
	}

	return origins, nil
}

// GetConnectSrcOrigins returns origins needed by browser-side API clients.
// CAP uses its configured origin. Alibaba Cloud Captcha derives API hosts from
// the configured prefix and region; fixed device/upload endpoints are included
// alongside those exact hosts so custom CSP policies survive upgrades.
func (s *SettingService) GetConnectSrcOrigins(ctx context.Context) ([]string, error) {
	settings, err := s.GetPublicSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !settings.CapEnabled && !settings.AliyunCaptchaEnabled {
		return nil, nil
	}

	seen := make(map[string]struct{})
	origins := make([]string, 0, 7)
	addOrigin := func(rawURL string) {
		origin := extractOriginFromURL(rawURL)
		if origin == "" {
			return
		}
		if _, exists := seen[origin]; exists {
			return
		}
		seen[origin] = struct{}{}
		origins = append(origins, origin)
	}

	if settings.CapEnabled {
		addOrigin(settings.CapAPIEndpoint)
	}
	if settings.AliyunCaptchaEnabled {
		for _, origin := range aliyunCaptchaBrowserConnectOrigins(
			settings.AliyunCaptchaPrefix,
			settings.AliyunCaptchaRegion,
		) {
			addOrigin(origin)
		}
	}
	return origins, nil
}

func aliyunCaptchaBrowserConnectOrigins(prefix, region string) []string {
	prefix = strings.TrimSpace(prefix)
	if ValidateAliyunCaptchaPrefix(prefix) != nil {
		return nil
	}
	if NormalizeAliyunCaptchaRegion(region) == AliyunCaptchaRegionSGP {
		return []string{
			fmt.Sprintf("https://%s.captcha-open-southeast.aliyuncs.com", prefix),
			fmt.Sprintf("https://%s.captcha-open-southeast-b.aliyuncs.com", prefix),
			"https://upload.captcha-open-southeast.aliyuncs.com",
			"https://cloudauth-device.ap-southeast-1.aliyuncs.com",
			"https://cloudauth-device-dualstack.ap-southeast-1.aliyuncs.com",
			"https://ap-southeast-1.device.saf.aliyuncs.com",
		}
	}
	return []string{
		fmt.Sprintf("https://%s.captcha-open.aliyuncs.com", prefix),
		fmt.Sprintf("https://%s.captcha-open-b.aliyuncs.com", prefix),
		"https://upload.captcha-open.aliyuncs.com",
		"https://cloudauth-device.aliyuncs.com",
		"https://cloudauth-device-dualstack.cn-shanghai.aliyuncs.com",
		"https://cn-shanghai.device.saf.aliyuncs.com",
	}
}

// extractOriginFromURL returns the scheme+host origin from rawURL.
// Only http and https schemes are accepted.
func extractOriginFromURL(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return ""
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// parseCustomMenuItemURLs extracts URLs from a raw JSON array of custom menu items.
func parseCustomMenuItemURLs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" {
		return nil
	}
	var items []struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil
	}
	urls := make([]string, 0, len(items))
	for _, item := range items {
		if item.URL != "" {
			urls = append(urls, item.URL)
		}
	}
	return urls
}
