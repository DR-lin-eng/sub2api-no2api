//go:build unit

package accounts

import (
	http "net/http"
	testing "testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	config "github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	nilcontract "github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	require "github.com/stretchr/testify/require"
	gjson "github.com/tidwall/gjson"
)

func TestChatGPTAppGIFStandardAPIAndAccountProbeShareProtocol(t *testing.T) {
	for _, model := range []string{"gpt-image-2.6-flare", "gpt-image-2.6-sunburst"} {
		t.Run(model, func(t *testing.T) {
			encoded := image26AnimatedGIF(t, 4)
			gateway, upstream := newChatGPTAppImageTestService(t, func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, "/backend-api/f/conversation", r.URL.Path)
				chatGPTAppImageStream(w, "data:image/gif;base64,"+encoded)
			})
			frames, delay := 4, 200
			options := gatewaycore.AccountImageTestOptions{OutputFormat: "gif", FrameCount: &frames, FrameDurationMS: &delay}
			probe := &AccountTestService{settingService: nilcontract.Normalize[AccountTestSettingsReader](&appsettings.SettingService{}), oauthGatewayLimiter: nilcontract.Normalize[AccountOAuthGatewayLimiter](gateway), cfg: &config.Config{}}
			c := newOpenAIImagesContext(t, []byte(`{}`))
			ctx := WithAccountImageTestOptions(t.Context(), options)
			require.NoError(t, probe.testOpenAIImageOAuth(c, ctx, chatGPTAppImageTestAccount(), model, "draw a rotating logo"))
			probePrompt := gjson.GetBytes(upstream.imageCalls()[0].body, "messages.0.content.parts.0").String()

			// Reproduce the reported button: API-key account -> second gateway -> OAuth.
			probe.httpUpstream = imagesChainUpstream{t: t, gateway: gateway}
			account := &domain.Account{ID: 2, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fixture-key", "base_url": "https://pool.example/v1"}}
			c, rec := newOpenAIImagesTestContext(t, nil)
			require.NoError(t, probe.testOpenAIImageAPIKey(c, ctx, account, model, "draw a rotating logo"))
			require.Contains(t, rec.Body.String(), `"success":true`)
			require.Contains(t, rec.Body.String(), "data:image/gif;base64,"+encoded)
			require.Len(t, upstream.imageCalls(), 2)
			require.Equal(t, probePrompt, gjson.GetBytes(upstream.imageCalls()[1].body, "messages.0.content.parts.0").String())
			require.Contains(t, probePrompt, "exactly 4 frames and 200 milliseconds")
			for _, call := range upstream.imageCalls() {
				for _, field := range []string{"output_format", "frame_count", "frame_duration_ms", "animation", "requestedMimeType"} {
					require.False(t, gjson.GetBytes(call.body, field).Exists())
				}
			}
			require.NotContains(t, rec.Body.String(), "legacy")
			require.NotContains(t, rec.Body.String(), "fallback")
		})
	}
}
