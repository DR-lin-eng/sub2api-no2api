package openai

import (
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	tokenrefresh "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/refresh"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/google/wire"
	redis "github.com/redis/go-redis/v9"
)

// ProvideOpenAIOAuthService creates OpenAIOAuthService with shared flow state and privacy support.
func ProvideOpenAIOAuthService(
	proxyRepo ports.ProxyRepository,
	oauthClient ports.OpenAIOAuthClient,
	privacyClientFactory gatewayprotocol.PrivacyClientFactory,
	redisClient *redis.Client,
	cfg *config.Config,
) *OpenAIOAuthService {
	svc := &OpenAIOAuthService{
		sessionStore: openai.NewRedisSessionStore(redisClient),
		proxyRepo:    proxyRepo,
		oauthClient:  oauthClient,
		cfg:          cfg,
	}
	svc.SetPrivacyClientFactory(privacyClientFactory)
	return svc
}

// ProvideOpenAITokenProvider creates OpenAITokenProvider with OAuthRefreshAPI injection
func ProvideOpenAITokenProvider(
	accountRepo ports.AccountRepository,
	tokenCache ports.GeminiTokenCache,
	openaiOAuthService *OpenAIOAuthService,
	refreshAPI OpenAIRefreshCoordinator,
) *OpenAITokenProvider {
	p := NewOpenAITokenProvider(accountRepo, tokenCache, openaiOAuthService)
	executor := NewOpenAITokenRefresher(openaiOAuthService, accountRepo)
	p.SetRefreshAPI(refreshAPI, executor)
	p.SetRefreshPolicy(tokenrefresh.OpenAIProviderRefreshPolicy())
	return p
}

var ProviderSet = wire.NewSet(ProvideOpenAIOAuthService, ProvideOpenAITokenProvider)
