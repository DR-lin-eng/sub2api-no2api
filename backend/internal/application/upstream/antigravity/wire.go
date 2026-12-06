package antigravity

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
	"github.com/google/wire"
	redis "github.com/redis/go-redis/v9"
)

func ProvideAntigravityOAuthService(proxyRepo ports.ProxyRepository, redisClient *redis.Client, cfg *config.Config) *AntigravityOAuthService {
	return &AntigravityOAuthService{
		sessionStore: antigravity.NewRedisSessionStore(redisClient),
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
