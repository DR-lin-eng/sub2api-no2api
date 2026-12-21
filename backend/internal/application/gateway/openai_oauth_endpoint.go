package gateway

import (
	"context"
	"fmt"
	"strings"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
)

// resolveOpenAIOAuthCodexBaseURL returns the base URL for OpenAI OAuth model
// traffic and whether that URL is the official ChatGPT endpoint. Global relay
// settings take precedence over the account-level relay override.
func ResolveOpenAIOAuthCodexBaseURL(
	ctx context.Context,
	settingService interface {
		GetOpenAIOAuthForceRelaySettings(context.Context) (bool, string, error)
	},
	cfg *config.Config,
	account *domain.Account,
) (string, bool, error) {
	settingService = nilcontract.Normalize(settingService)
	if account == nil || !account.UsesOpenAICodexProtocol() {
		return "https://chatgpt.com/backend-api/codex", true, nil
	}
	// SIWC direct grants target the public API. The global Codex relay only
	// serves the legacy ChatGPT protocol and cannot receive SIWC credentials.
	if account.IsOpenAISIWC() && !account.IsCustomBaseURLEnabled() {
		return openai.SIWCResource, false, nil
	}
	if settingService != nil && !account.IsOpenAISIWC() {
		enabled, baseURL, err := settingService.GetOpenAIOAuthForceRelaySettings(ctx)
		if err != nil {
			return "", false, fmt.Errorf("openai oauth force relay settings: %w", err)
		}
		if enabled {
			return baseURL, false, nil
		}
	}
	if !account.IsCustomBaseURLEnabled() {
		return "https://chatgpt.com/backend-api/codex", true, nil
	}
	customURL := strings.TrimSpace(account.GetCustomBaseURL())
	if customURL == "" {
		return "", false, fmt.Errorf("custom_base_url is enabled but not configured for account %d", account.ID)
	}
	validatedURL, err := appsettings.ValidateOpenAIOAuthCustomRelayBaseURL(customURL, cfg)
	if err != nil {
		return "", false, err
	}
	return validatedURL, false, nil
}

// openAIOAuthCodexTargetURL resolves the model-request endpoint for an OpenAI
// OAuth account.  A configured custom URL is validated with the same outbound
// URL policy as API-key base URLs, while OAuth authorization and refresh remain
// untouched because they do not call this helper.
//
// The bool result reports whether the official ChatGPT endpoint is being used;
// callers use it to decide whether the ChatGPT-only Host override is valid.
func (s *OpenAIGatewayService) openAIOAuthCodexTargetURL(account *domain.Account) (string, bool, error) {
	return s.openAIOAuthCodexTargetURLWithContext(context.Background(), account)
}

func (s *OpenAIGatewayService) openAIOAuthCodexTargetURLWithContext(ctx context.Context, account *domain.Account, _ ...string) (string, bool, error) {
	var settingService GatewaySettingsReader
	var cfg *config.Config
	if s != nil {
		settingService = s.settingService
		cfg = s.cfg
	}
	baseURL, official, err := ResolveOpenAIOAuthCodexBaseURL(ctx, settingService, cfg, account)
	if err != nil {
		return "", false, err
	}
	return BuildOpenAIOAuthCodexResponsesURL(baseURL), official, nil
}
