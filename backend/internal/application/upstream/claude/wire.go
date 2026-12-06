package claude

import (
	tokenrefresh "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/refresh"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/oauth"
	"github.com/google/wire"
	redis "github.com/redis/go-redis/v9"
)

// ProvideOAuthService creates the Claude OAuth service with Redis-backed flow state.
func ProvideOAuthService(proxyRepo ports.ProxyRepository, oauthClient ports.ClaudeOAuthClient, redisClient *redis.Client, cfg *config.Config) *OAuthService {
	return &OAuthService{
		sessionStore: oauth.NewRedisSessionStore(redisClient),
		proxyRepo:    proxyRepo,
		oauthClient:  oauthClient,
		cfg:          cfg,
	}
}

// ProvideClaudeTokenProvider creates ClaudeTokenProvider with OAuthRefreshAPI injection
func ProvideClaudeTokenProvider(
	accountRepo ports.AccountRepository,
	tokenCache ports.GeminiTokenCache,
	oauthService *OAuthService,
	refreshAPI ClaudeRefreshCoordinator,
	cfg *config.Config,
) *ClaudeTokenProvider {
	p := NewClaudeTokenProvider(accountRepo, tokenCache, oauthService)
	p.SetRuntimeConfig(cfg)
	executor := NewClaudeTokenRefresher(oauthService)
	p.SetRefreshAPI(refreshAPI, executor)
	p.SetRefreshPolicy(tokenrefresh.ClaudeProviderRefreshPolicy())
	return p
}

var ProviderSet = wire.NewSet(ProvideOAuthService, ProvideClaudeTokenProvider)
