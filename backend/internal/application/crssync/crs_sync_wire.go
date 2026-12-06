package crssync

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

func ProvideCRSSyncService(
	accountRepo ports.AccountRepository,
	proxyRepo ports.ProxyRepository,
	oauthService CRSClaudeOAuth,
	openaiOAuthService CRSOpenAIOAuth,
	geminiOAuthService CRSGeminiOAuth,
	cfg *config.Config,
	settingService CRSProxySettings,
) *CRSSyncService {
	svc := NewCRSSyncService(accountRepo, proxyRepo, oauthService, openaiOAuthService, geminiOAuthService, cfg)
	svc.SetSettingService(settingService)
	return svc
}
