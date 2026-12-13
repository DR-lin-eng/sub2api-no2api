package antigravity

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
	"github.com/google/wire"
)

func ProvideAntigravityOAuthService(proxyRepo ports.ProxyRepository, sessionStore *antigravity.SessionStore, cfg *config.Config) *AntigravityOAuthService {
	return &AntigravityOAuthService{
		sessionStore: sessionStore,
		proxyRepo:    proxyRepo,
		cfg:          cfg,
	}
}

// ProvideAntigravityTokenProvider creates AntigravityTokenProvider with OAuthRefreshAPI injection
func ProvideAntigravityTokenProvider(
	accountRepo ports.AccountRepository,
	tokenCache ports.GeminiTokenCache,
	antigravityOAuthService *AntigravityOAuthService,
	refreshAPI AntigravityRefreshCoordinator,
	tempUnschedCache ports.TempUnschedCache,
	settingService AntigravityTempUnschedulableReader,
) *AntigravityTokenProvider {
	p := NewAntigravityTokenProvider(accountRepo, tokenCache, antigravityOAuthService)
	executor := NewAntigravityTokenRefresher(antigravityOAuthService)
	p.SetRefreshAPI(refreshAPI, executor)
	p.SetRefreshPolicy(domain.AntigravityProviderRefreshPolicy())
	p.SetTempUnschedCache(tempUnschedCache)
	p.SetSettingService(settingService)
	return p
}

var ProviderSet = wire.NewSet(
	ProvideAntigravityOAuthService,
	ProvideAntigravityTokenProvider,
	NewAntigravityGatewayService,
	NewAntigravityQuotaFetcher,
)
