//go:build unit || benchmark || schedulerfixture

package service

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

func newOpenAIImagesService(upstream HTTPUpstream) *OpenAIGatewayService {
	return newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{httpUpstream: upstream, settingService: &SettingService{}, cfg: &config.Config{Security: config.SecurityConfig{
		URLAllowlist: config.URLAllowlistConfig{Enabled: false},
	}}})
}
