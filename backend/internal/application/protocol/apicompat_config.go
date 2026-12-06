package protocol

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

func ConfiguredMinOutputTokens(cfg *config.Config) int {
	if cfg != nil && cfg.Gateway.MinOutputTokens >= 16 {
		return cfg.Gateway.MinOutputTokens
	}
	return apicompat.DefaultMinMaxOutputTokens
}

func ChatCompletionsToResponses(cfg *config.Config, req *apicompat.ChatCompletionsRequest) (*apicompat.ResponsesRequest, error) {
	return apicompat.ChatCompletionsToResponsesWithMinOutputTokens(req, ConfiguredMinOutputTokens(cfg))
}

func SettingServiceConfig(settingService interface{ RuntimeConfig() *config.Config }) *config.Config {
	settingService = nilcontract.Normalize(settingService)
	if settingService == nil {
		return nil
	}
	return settingService.RuntimeConfig()
}
