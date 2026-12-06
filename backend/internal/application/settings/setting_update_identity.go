package settings

import (
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func writeIdentitySystemSettingUpdates(updates map[string]string, settings *SystemSettings) {
	updates[domain.SettingKeyLinuxDoConnectEnabled] = strconv.FormatBool(settings.LinuxDoConnectEnabled)
	updates[domain.SettingKeyLinuxDoConnectClientID] = settings.LinuxDoConnectClientID
	updates[domain.SettingKeyLinuxDoConnectRedirectURL] = settings.LinuxDoConnectRedirectURL
	if settings.LinuxDoConnectClientSecret != "" {
		updates[domain.SettingKeyLinuxDoConnectClientSecret] = settings.LinuxDoConnectClientSecret
	}

	updates[domain.SettingKeyDingTalkConnectEnabled] = strconv.FormatBool(settings.DingTalkConnectEnabled)
	updates[domain.SettingKeyDingTalkConnectClientID] = settings.DingTalkConnectClientID
	updates[domain.SettingKeyDingTalkConnectRedirectURL] = settings.DingTalkConnectRedirectURL
	if settings.DingTalkConnectClientSecret != "" {
		updates[domain.SettingKeyDingTalkConnectClientSecret] = settings.DingTalkConnectClientSecret
	}
	updates[domain.SettingKeyDingTalkConnectCorpRestrictionPolicy] = settings.DingTalkConnectCorpRestrictionPolicy
	updates[domain.SettingKeyDingTalkConnectInternalCorpID] = settings.DingTalkConnectInternalCorpID
	updates[domain.SettingKeyDingTalkConnectBypassRegistration] = strconv.FormatBool(settings.DingTalkConnectBypassRegistration)
	updates[domain.SettingKeyDingTalkConnectSyncCorpEmail] = strconv.FormatBool(settings.DingTalkConnectSyncCorpEmail)
	updates[domain.SettingKeyDingTalkConnectSyncDisplayName] = strconv.FormatBool(settings.DingTalkConnectSyncDisplayName)
	updates[domain.SettingKeyDingTalkConnectSyncDept] = strconv.FormatBool(settings.DingTalkConnectSyncDept)
	updates[domain.SettingKeyDingTalkConnectSyncCorpEmailAttrKey] = settings.DingTalkConnectSyncCorpEmailAttrKey
	updates[domain.SettingKeyDingTalkConnectSyncDisplayNameAttrKey] = settings.DingTalkConnectSyncDisplayNameAttrKey
	updates[domain.SettingKeyDingTalkConnectSyncDeptAttrKey] = settings.DingTalkConnectSyncDeptAttrKey
	updates[domain.SettingKeyDingTalkConnectSyncCorpEmailAttrName] = settings.DingTalkConnectSyncCorpEmailAttrName
	updates[domain.SettingKeyDingTalkConnectSyncDisplayNameAttrName] = settings.DingTalkConnectSyncDisplayNameAttrName
	updates[domain.SettingKeyDingTalkConnectSyncDeptAttrName] = settings.DingTalkConnectSyncDeptAttrName

	updates[domain.SettingKeyOIDCConnectEnabled] = strconv.FormatBool(settings.OIDCConnectEnabled)
	updates[domain.SettingKeyOIDCConnectProviderName] = settings.OIDCConnectProviderName
	updates[domain.SettingKeyOIDCConnectClientID] = settings.OIDCConnectClientID
	updates[domain.SettingKeyOIDCConnectIssuerURL] = settings.OIDCConnectIssuerURL
	updates[domain.SettingKeyOIDCConnectDiscoveryURL] = settings.OIDCConnectDiscoveryURL
	updates[domain.SettingKeyOIDCConnectAuthorizeURL] = settings.OIDCConnectAuthorizeURL
	updates[domain.SettingKeyOIDCConnectTokenURL] = settings.OIDCConnectTokenURL
	updates[domain.SettingKeyOIDCConnectUserInfoURL] = settings.OIDCConnectUserInfoURL
	updates[domain.SettingKeyOIDCConnectJWKSURL] = settings.OIDCConnectJWKSURL
	updates[domain.SettingKeyOIDCConnectScopes] = settings.OIDCConnectScopes
	updates[domain.SettingKeyOIDCConnectRedirectURL] = settings.OIDCConnectRedirectURL
	updates[domain.SettingKeyOIDCConnectFrontendRedirectURL] = settings.OIDCConnectFrontendRedirectURL
	updates[domain.SettingKeyOIDCConnectTokenAuthMethod] = settings.OIDCConnectTokenAuthMethod
	updates[domain.SettingKeyOIDCConnectUsePKCE] = strconv.FormatBool(settings.OIDCConnectUsePKCE)
	updates[domain.SettingKeyOIDCConnectValidateIDToken] = strconv.FormatBool(settings.OIDCConnectValidateIDToken)
	updates[domain.SettingKeyOIDCConnectAllowedSigningAlgs] = settings.OIDCConnectAllowedSigningAlgs
	updates[domain.SettingKeyOIDCConnectClockSkewSeconds] = strconv.Itoa(settings.OIDCConnectClockSkewSeconds)
	updates[domain.SettingKeyOIDCConnectRequireEmailVerified] = strconv.FormatBool(settings.OIDCConnectRequireEmailVerified)
	updates[domain.SettingKeyOIDCConnectUserInfoEmailPath] = settings.OIDCConnectUserInfoEmailPath
	updates[domain.SettingKeyOIDCConnectUserInfoIDPath] = settings.OIDCConnectUserInfoIDPath
	updates[domain.SettingKeyOIDCConnectUserInfoUsernamePath] = settings.OIDCConnectUserInfoUsernamePath
	if settings.OIDCConnectClientSecret != "" {
		updates[domain.SettingKeyOIDCConnectClientSecret] = settings.OIDCConnectClientSecret
	}

	updates[domain.SettingKeyGitHubOAuthEnabled] = strconv.FormatBool(settings.GitHubOAuthEnabled)
	updates[domain.SettingKeyGitHubOAuthClientID] = strings.TrimSpace(settings.GitHubOAuthClientID)
	updates[domain.SettingKeyGitHubOAuthRedirectURL] = settings.GitHubOAuthRedirectURL
	updates[domain.SettingKeyGitHubOAuthFrontendRedirectURL] = settings.GitHubOAuthFrontendRedirectURL
	if settings.GitHubOAuthClientSecret != "" {
		updates[domain.SettingKeyGitHubOAuthClientSecret] = strings.TrimSpace(settings.GitHubOAuthClientSecret)
	}
	updates[domain.SettingKeyGoogleOAuthEnabled] = strconv.FormatBool(settings.GoogleOAuthEnabled)
	updates[domain.SettingKeyGoogleOAuthClientID] = strings.TrimSpace(settings.GoogleOAuthClientID)
	updates[domain.SettingKeyGoogleOAuthRedirectURL] = settings.GoogleOAuthRedirectURL
	updates[domain.SettingKeyGoogleOAuthFrontendRedirectURL] = settings.GoogleOAuthFrontendRedirectURL
	if settings.GoogleOAuthClientSecret != "" {
		updates[domain.SettingKeyGoogleOAuthClientSecret] = strings.TrimSpace(settings.GoogleOAuthClientSecret)
	}

	updates[domain.SettingKeyWeChatConnectEnabled] = strconv.FormatBool(settings.WeChatConnectEnabled)
	updates[domain.SettingKeyWeChatConnectAppID] = settings.WeChatConnectAppID
	updates[domain.SettingKeyWeChatConnectOpenAppID] = settings.WeChatConnectOpenAppID
	updates[domain.SettingKeyWeChatConnectMPAppID] = settings.WeChatConnectMPAppID
	updates[domain.SettingKeyWeChatConnectMobileAppID] = settings.WeChatConnectMobileAppID
	updates[domain.SettingKeyWeChatConnectOpenEnabled] = strconv.FormatBool(settings.WeChatConnectOpenEnabled)
	updates[domain.SettingKeyWeChatConnectMPEnabled] = strconv.FormatBool(settings.WeChatConnectMPEnabled)
	updates[domain.SettingKeyWeChatConnectMobileEnabled] = strconv.FormatBool(settings.WeChatConnectMobileEnabled)
	updates[domain.SettingKeyWeChatConnectMode] = settings.WeChatConnectMode
	updates[domain.SettingKeyWeChatConnectScopes] = settings.WeChatConnectScopes
	updates[domain.SettingKeyWeChatConnectRedirectURL] = settings.WeChatConnectRedirectURL
	updates[domain.SettingKeyWeChatConnectFrontendRedirectURL] = settings.WeChatConnectFrontendRedirectURL
	if settings.WeChatConnectAppSecret != "" {
		updates[domain.SettingKeyWeChatConnectAppSecret] = settings.WeChatConnectAppSecret
	}
	if settings.WeChatConnectOpenAppSecret != "" {
		updates[domain.SettingKeyWeChatConnectOpenAppSecret] = settings.WeChatConnectOpenAppSecret
	}
	if settings.WeChatConnectMPAppSecret != "" {
		updates[domain.SettingKeyWeChatConnectMPAppSecret] = settings.WeChatConnectMPAppSecret
	}
	if settings.WeChatConnectMobileAppSecret != "" {
		updates[domain.SettingKeyWeChatConnectMobileAppSecret] = settings.WeChatConnectMobileAppSecret
	}
}
