package service

import (
	refreshrunner "github.com/DR-lin-eng/sub2api-no2api/internal/application/tokenrefresh"
	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	claudeupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/claude"
	geminiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/gemini"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

// Compatibility names retain the pre-migration application API.
type BackgroundRefreshPolicy = refreshrunner.BackgroundRefreshPolicy

type BackgroundSkipAction = refreshrunner.BackgroundSkipAction

const BackgroundSkipAsSkipped = refreshrunner.BackgroundSkipAsSkipped

const BackgroundSkipAsSuccess = refreshrunner.BackgroundSkipAsSuccess

var DefaultBackgroundRefreshPolicy = refreshrunner.DefaultBackgroundRefreshPolicy

var NewTokenRefreshServiceCore = refreshrunner.NewTokenRefreshServiceCore

type OAuthRefreshCandidatePage = refreshrunner.OAuthRefreshCandidatePage

type OAuthRefreshCandidatePager = refreshrunner.OAuthRefreshCandidatePager

type OAuthRefreshPageOptions = refreshrunner.OAuthRefreshPageOptions

type TokenRefreshCoordinator = refreshrunner.TokenRefreshCoordinator

type TokenRefreshService = refreshrunner.TokenRefreshService

type TokenRefreshSettingsReader = refreshrunner.TokenRefreshSettingsReader

// NewTokenRefreshService 创建token刷新服务
func NewTokenRefreshService(
	accountRepo AccountRepository,
	oauthService *OAuthService,
	openaiOAuthService *OpenAIOAuthService,
	geminiOAuthService *GeminiOAuthService,
	antigravityOAuthService *AntigravityOAuthService,
	cacheInvalidator TokenCacheInvalidator,
	schedulerCache SchedulerCache,
	cfg *config.Config,
	tempUnschedCache TempUnschedCache,
	grokOAuthServices ...*GrokOAuthService,
) *TokenRefreshService {
	return refreshrunner.NewTokenRefreshServiceCore(accountRepo, cacheInvalidator, schedulerCache, cfg, tempUnschedCache, tokenRefreshRegistrations(accountRepo, oauthService, openaiOAuthService, geminiOAuthService, antigravityOAuthService, grokOAuthServices))
}

// ProvideTokenRefreshRegistrations composes provider adapters without starting work.
func ProvideTokenRefreshRegistrations(accountRepo AccountRepository, oauthService *OAuthService, openaiOAuthService *OpenAIOAuthService, geminiOAuthService *GeminiOAuthService, antigravityOAuthService *AntigravityOAuthService, grokOAuthService *GrokOAuthService) refreshrunner.TokenRefreshRegistrations {
	return tokenRefreshRegistrations(accountRepo, oauthService, openaiOAuthService, geminiOAuthService, antigravityOAuthService, []*GrokOAuthService{grokOAuthService})
}

func tokenRefreshRegistrations(accountRepo AccountRepository, oauthService *OAuthService, openaiOAuthService *OpenAIOAuthService, geminiOAuthService *GeminiOAuthService, antigravityOAuthService *AntigravityOAuthService, grokOAuthServices []*GrokOAuthService) refreshrunner.TokenRefreshRegistrations {
	return func() []refreshrunner.TokenRefreshRegistration {

		openAIRefresher := openaiupstream.NewOpenAITokenRefresher(openaiOAuthService, accountRepo)

		claudeRefresher := claudeupstream.NewClaudeTokenRefresher(oauthService)
		geminiRefresher := geminiupstream.NewGeminiTokenRefresher(geminiOAuthService)
		agRefresher := antigravityupstream.NewAntigravityTokenRefresher(antigravityOAuthService)
		var grokOAuthService *GrokOAuthService
		if len(grokOAuthServices) > 0 {
			grokOAuthService = grokOAuthServices[0]
		}
		grokRefresher := grokupstream.NewGrokTokenRefresher(grokOAuthService)

		// Each provider is registered exactly once. The same registry supplies both
		// execution and repository eligibility, preventing future platform drift.
		return []refreshrunner.TokenRefreshRegistration{
			{Platform: PlatformAnthropic, Refresher: claudeRefresher, Executor: claudeRefresher},
			{Platform: PlatformOpenAI, Refresher: openAIRefresher, Executor: openAIRefresher},
			{Platform: PlatformGemini, Refresher: geminiRefresher, Executor: geminiRefresher},
			{Platform: PlatformAntigravity, Refresher: agRefresher, Executor: agRefresher},
			{Platform: PlatformGrok, Refresher: grokRefresher, Executor: grokRefresher},
		}

	}
}

// ProvideTokenRefreshService creates and starts TokenRefreshService
func ProvideTokenRefreshService(
	accountRepo AccountRepository,
	oauthService *OAuthService,
	openaiOAuthService *OpenAIOAuthService,
	geminiOAuthService *GeminiOAuthService,
	antigravityOAuthService *AntigravityOAuthService,
	grokOAuthService *GrokOAuthService,
	cacheInvalidator TokenCacheInvalidator,
	schedulerCache SchedulerCache,
	cfg *config.Config,
	tempUnschedCache TempUnschedCache,
	privacyClientFactory PrivacyClientFactory,
	proxyRepo ProxyRepository,
	refreshAPI *OAuthRefreshAPI,
	runtimeBlocker AccountRuntimeBlocker,
	settingService *SettingService,
) *TokenRefreshService {
	return refreshrunner.ProvideTokenRefreshWorker(accountRepo, cacheInvalidator, schedulerCache, cfg, tempUnschedCache, privacyClientFactory, proxyRepo, refreshAPI, runtimeBlocker, settingService, ProvideTokenRefreshRegistrations(accountRepo, oauthService, openaiOAuthService, geminiOAuthService, antigravityOAuthService, grokOAuthService))
}
