package grok

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
	"github.com/google/wire"
	redis "github.com/redis/go-redis/v9"
)

func ProvideGrokOAuthService(proxyRepo ports.ProxyRepository, oauthClient ports.GrokOAuthClient, redisClient *redis.Client, cfg *config.Config) *GrokOAuthService {
	return &GrokOAuthService{
		sessionStore: xai.NewRedisSessionStore(redisClient),
		proxyRepo:    proxyRepo,
		oauthClient:  oauthClient,
		cfg:          cfg,
	}
}

func ProvideGrokQuotaService(
	accountRepo ports.AccountRepository,
	proxyRepo ports.ProxyRepository,
	tokenProvider *GrokTokenProvider,
	httpUpstream ports.HTTPUpstream,
	cfg *config.Config,
	usageLogRepo ports.UsageLogRepository,
) *GrokQuotaService {
	return NewGrokQuotaService(accountRepo, proxyRepo, tokenProvider, httpUpstream, cfg, usageLogRepo)
}

// ProvideGrokTokenProvider creates GrokTokenProvider with OAuthRefreshAPI injection.
func ProvideGrokTokenProvider(
	accountRepo ports.AccountRepository,
	tokenCache ports.GeminiTokenCache,
	grokOAuthService *GrokOAuthService,
	refreshAPI GrokRefreshCoordinator,
	tempUnschedCache ports.TempUnschedCache,
) *GrokTokenProvider {
	p := NewGrokTokenProvider(accountRepo, tokenCache)
	executor := NewGrokTokenRefresher(grokOAuthService)
	p.SetRefreshAPI(refreshAPI, executor)
	p.SetRefreshPolicy(domain.GrokProviderRefreshPolicy())
	p.SetTempUnschedCache(tempUnschedCache)
	return p
}

var ProviderSet = wire.NewSet(
	ProvideGrokOAuthService,
	ProvideGrokTokenProvider,
	ProvideGrokQuotaService,
	NewGrokQuotaFetcher,
)
