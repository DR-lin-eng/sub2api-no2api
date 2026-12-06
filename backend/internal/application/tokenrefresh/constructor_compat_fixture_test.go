package tokenrefresh

import (
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"

	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"

	claudeupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/claude"

	geminiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/gemini"

	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"

	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

// NewTokenRefreshService 创建token刷新服务
func NewTokenRefreshService(
	accountRepo ports.AccountRepository,
	oauthService *claudeupstream.OAuthService,
	openaiOAuthService *openaiupstream.OpenAIOAuthService,
	geminiOAuthService *geminiupstream.GeminiOAuthService,
	antigravityOAuthService *antigravityupstream.AntigravityOAuthService,
	cacheInvalidator ports.TokenCacheInvalidator,
	schedulerCache ports.SchedulerCache,
	cfg *config.Config,
	tempUnschedCache ports.TempUnschedCache,
	grokOAuthServices ...*grokupstream.GrokOAuthService,
) *TokenRefreshService {
	return NewTokenRefreshServiceCore(accountRepo, cacheInvalidator, schedulerCache, cfg, tempUnschedCache, func() []TokenRefreshRegistration {

		openAIRefresher := openaiupstream.NewOpenAITokenRefresher(openaiOAuthService, accountRepo)

		claudeRefresher := claudeupstream.NewClaudeTokenRefresher(oauthService)
		geminiRefresher := geminiupstream.NewGeminiTokenRefresher(geminiOAuthService)
		agRefresher := antigravityupstream.NewAntigravityTokenRefresher(antigravityOAuthService)
		var grokOAuthService *grokupstream.GrokOAuthService
		if len(grokOAuthServices) > 0 {
			grokOAuthService = grokOAuthServices[0]
		}
		grokRefresher := grokupstream.NewGrokTokenRefresher(grokOAuthService)

		// Each provider is registered exactly once. The same registry supplies both
		// execution and repository eligibility, preventing future platform drift.
		return []TokenRefreshRegistration{
			{Platform: domain.PlatformAnthropic, Refresher: claudeRefresher, Executor: claudeRefresher},
			{Platform: domain.PlatformOpenAI, Refresher: openAIRefresher, Executor: openAIRefresher},
			{Platform: domain.PlatformGemini, Refresher: geminiRefresher, Executor: geminiRefresher},
			{Platform: domain.PlatformAntigravity, Refresher: agRefresher, Executor: agRefresher},
			{Platform: domain.PlatformGrok, Refresher: grokRefresher, Executor: grokRefresher},
		}

	})
}
