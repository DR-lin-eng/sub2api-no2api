//go:build unit

package gateway

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestImagesProtocolStandardAccountsNeverUseApp(t *testing.T) {
	for _, kind := range []string{"apikey", "siwc"} {
		for _, model := range []string{"gpt-image-2", "gpt-image-2.6-sunburst"} {
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/stream=%t", kind, model, stream), func(t *testing.T) {
					body := fmt.Appendf(nil, `{"model":%q,"prompt":"draw","size":"1024x1024","quality":"high","output_format":"png","stream":%t}`, model, stream)
					response := `{"data":[{"b64_json":"aGVsbG8="}],"usage":{"input_tokens":10,"output_tokens":20}}`
					contentType := "application/json"
					if stream {
						contentType = "text/event-stream"
						response = "data: {\"type\":\"image_generation.completed\",\"b64_json\":\"aGVsbG8=\"}\n\ndata: [DONE]\n\n"
					}
					upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(response))}}
					svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream, settingService: nilcontract.Normalize[GatewaySettingsReader](&appsettings.SettingService{})}
					account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fixture-key", "base_url": "https://native.example/v1"}}
					wantURL := "https://native.example/v1/images/generations"
					if kind == "siwc" {
						account.Type = domain.AccountTypeOAuth
						account.Credentials = map[string]any{"access_token": "fixture-token", "auth_mode": "siwc", "chatgpt_account_id": "must-not-be-forwarded"}
						wantURL = "https://api.openai.com/v1/images/generations"
					}
					c := newOpenAIImagesContext(t, body)
					parsed, err := svc.ParseOpenAIImagesRequest(c, body)
					require.NoError(t, err)
					result, err := svc.ForwardImages(t.Context(), c, account, body, parsed, "")
					require.NoError(t, err)
					require.Equal(t, wantURL, upstream.LastReq.URL.String())
					require.Len(t, upstream.Requests, 1)
					require.JSONEq(t, string(body), string(upstream.LastBody), "native parameters must not be stripped or converted into conversation text")
					require.Equal(t, stream, result.Stream)
					require.Empty(t, upstream.LastReq.Header.Get("originator"))
					require.Empty(t, upstream.LastReq.Header.Get("chatgpt-account-id"))
					require.Empty(t, upstream.LastReq.Header.Get("OpenAI-Sentinel-Chat-Requirements-Token"))
				})
			}
		}
	}
}

func TestImagesProtocolOAuthHardNativeSVGKeepsOpenAIContract(t *testing.T) {
	for _, fields := range []string{`"output_format":"svg","svg":{"model":"gpt-6-astra","reasoning":{"effort":"high"}}`} {
		t.Run(fields, func(t *testing.T) {
			body := []byte(`{"model":"gpt-image-2.6-sunburst","prompt":"a logo",` + fields + `}`)
			encoded := encodeOpenAIImageTestPNG(t, 3, 3)
			if strings.Contains(fields, `"svg"`) {
				encoded = base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0L1 1"/></svg>`))
			}
			if strings.Contains(fields, `"gif"`) {
				encoded = image26AnimatedGIF(t, 4)
			}
			upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"data":[{"b64_json":%q}]}`, encoded)))}}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream, settingService: nilcontract.Normalize[GatewaySettingsReader](&appsettings.SettingService{})}
			c := newOpenAIImagesContext(t, body)
			parsed, err := svc.ParseOpenAIImagesRequest(c, body)
			require.NoError(t, err)
			_, err = svc.ForwardImages(t.Context(), c, chatGPTAppImageTestAccount(), body, parsed, "")
			require.NoError(t, err)
			require.Len(t, upstream.Requests, 1, "no conversation request or failed first generation")
			require.Equal(t, "/backend-api/codex/images/generations", upstream.LastReq.URL.Path)
			gjson.ParseBytes([]byte(`{` + fields + `}`)).ForEach(func(k, v gjson.Result) bool {
				require.JSONEq(t, v.Raw, gjson.GetBytes(upstream.LastBody, k.Str).Raw)
				return true
			})
			require.NotContains(t, c.Writer.Header().Get("Content-Type"), "text/event-stream")
			require.NotContains(t, string(upstream.LastBody), "fallback")
		})
	}
}

func TestImagesProtocolAPIKeyNativeStreaming(t *testing.T) {
	body := []byte(`{"model":"gpt-image-2.6-sunburst","prompt":"draw","stream":true,"size":"1024x1024","quality":"high","output_format":"png"}`)
	encoded := encodeOpenAIImageTestPNG(t, 3, 3)
	response := fmt.Sprintf("data: {\"type\":\"image_generation.completed\",\"b64_json\":%q,\"output_format\":\"png\"}\n\ndata: [DONE]\n\n", encoded)
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(response))}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream, settingService: nilcontract.Normalize[GatewaySettingsReader](&appsettings.SettingService{})}
	c, rec := newOpenAIImagesTestContext(t, body)
	parsed, err := svc.ParseOpenAIImagesRequest(c, body)
	require.NoError(t, err)
	result, err := svc.ForwardImages(t.Context(), c, newOpenAIImagesAPIKeyAccount(), body, parsed, "")
	require.NoError(t, err)
	require.True(t, result.Stream)
	require.Equal(t, 1, result.ImageCount)
	require.Len(t, upstream.Requests, 1)
	require.Equal(t, "/v1/images/generations", upstream.LastReq.URL.Path)
	require.Equal(t, "png", gjson.GetBytes(upstream.LastBody, "output_format").String())
	require.Equal(t, "1024x1024", gjson.GetBytes(upstream.LastBody, "size").String())
	require.Contains(t, rec.Body.String(), encoded)
	require.NotContains(t, rec.Body.String(), "legacy")
	require.NotContains(t, rec.Body.String(), "fallback")
}
