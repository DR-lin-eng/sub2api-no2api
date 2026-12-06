//go:build unit

package service

import (
	"fmt"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	appcnprovider "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/cnprovider"
	geminiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/gemini"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestConfiguredHTTPBaseURLAcrossServices(t *testing.T) {
	for _, allowlistEnabled := range []bool{false, true} {
		for _, legacyHTTPFlag := range []bool{false, true} {
			cfg := &config.Config{Security: config.SecurityConfig{URLAllowlist: config.URLAllowlistConfig{
				Enabled: allowlistEnabled, AllowInsecureHTTP: legacyHTTPFlag,
				UpstreamHosts: []string{"upstream.example.com"},
			}}}
			validators := []struct {
				name     string
				validate func(string) (string, error)
			}{
				{"Anthropic gateway", (newGatewayForComposition(GatewayCompositionFixture{cfg: cfg})).ValidateUpstreamBaseURL},
				{"OpenAI gateway", (newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{cfg: cfg})).ValidateUpstreamBaseURL},
				{"Gemini messages", (geminiupstream.NewGeminiMessagesCompatServiceWithHeaderFilter(nil, nil, nil, nil, nil, nil, nil, nil, cfg, nil)).ValidateUpstreamBaseURL},
				{"OAuth relay", func(raw string) (string, error) { return appsettings.ValidateOpenAIOAuthCustomRelayBaseURL(raw, cfg) }},
				{"CN quota probe", func(raw string) (string, error) { return appcnprovider.CnValidateProbeURL(cfg, raw) }},
			}
			for _, validator := range validators {
				t.Run(fmt.Sprintf("%s/allowlist=%t/legacyHTTP=%t", validator.name, allowlistEnabled, legacyHTTPFlag), func(t *testing.T) {
					baseURL, err := validator.validate("http://upstream.example.com/v1/")
					require.NoError(t, err)
					require.Equal(t, "http://upstream.example.com/v1", baseURL)
				})
			}
		}
	}
}
