package gemini

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/geminicli"
	"github.com/google/wire"
)

func ProvideGeminiOAuthService(
	proxyRepo ports.ProxyRepository,
	oauthClient GeminiOAuthClient,
	codeAssist GeminiCliCodeAssistClient,
	driveClient geminicli.DriveClient,
	cfg *config.Config,
	sessionStore *geminicli.SessionStore,
) *GeminiOAuthService {
	return &GeminiOAuthService{
		sessionStore: sessionStore,
		proxyRepo:    proxyRepo,
		oauthClient:  oauthClient,
		codeAssist:   codeAssist,
		driveClient:  driveClient,
		cfg:          cfg,
	}
}

// ProvideGeminiTokenProvider creates GeminiTokenProvider with OAuthRefreshAPI injection
func ProvideGeminiTokenProvider(
	accountRepo ports.AccountRepository,
	tokenCache ports.GeminiTokenCache,
	geminiOAuthService *GeminiOAuthService,
	refreshAPI GeminiRefreshCoordinator,
	cfg *config.Config,
) *GeminiTokenProvider {
	p := NewGeminiTokenProvider(accountRepo, tokenCache, geminiOAuthService)
	p.SetRuntimeConfig(cfg)
	executor := NewGeminiTokenRefresher(geminiOAuthService)
	p.SetRefreshAPI(refreshAPI, executor)
	p.SetRefreshPolicy(domain.GeminiProviderRefreshPolicy())
	return p
}

var ProviderSet = wire.NewSet(
	ProvideGeminiOAuthService,
	NewGeminiQuotaService,
	ProvideGeminiTokenProvider,
	NewGeminiMessagesCompatService,
	NewGeminiCachedContentService,
)
