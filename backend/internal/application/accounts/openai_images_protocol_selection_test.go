//go:build unit

package accounts

import (
	bytes "bytes"
	context "context"
	base64 "encoding/base64"
	fmt "fmt"
	io "io"
	http "net/http"
	httptest "net/http/httptest"
	strings "strings"
	testing "testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	config "github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	nilcontract "github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	tlsfingerprint "github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	testutil "github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	gin "github.com/gin-gonic/gin"
	require "github.com/stretchr/testify/require"
	gjson "github.com/tidwall/gjson"
)

func TestImagesSIWCAccountProbeUsesPublicImagesEndpoint(t *testing.T) {
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"data":[{"b64_json":"aGVsbG8="}]}`))}}
	svc := &AccountTestService{cfg: &config.Config{}, httpUpstream: upstream, settingService: nilcontract.Normalize[AccountTestSettingsReader](&appsettings.SettingService{})}
	account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"auth_mode": "siwc", "access_token": "fixture-token"}}
	c := newOpenAIImagesContext(t, []byte(`{}`))
	require.NoError(t, svc.testOpenAIImageOAuth(c, t.Context(), account, "gpt-image-2", "draw"))
	require.Equal(t, "https://api.openai.com/v1/images/generations", upstream.LastReq.URL.String())
	require.Empty(t, upstream.LastReq.Header.Get("originator"))
	require.Empty(t, upstream.LastReq.Header.Get("chatgpt-account-id"))
	for _, key := range []string{"system_hints", "messages", "supported_encodings"} {
		require.False(t, gjson.GetBytes(upstream.LastBody, key).Exists())
	}
}

type imagesChainUpstream struct {
	ports.HTTPUpstream
	t           *testing.T
	gateway     *gatewaycore.OpenAIGatewayService
	forceLegacy bool
}

func (u imagesChainUpstream) DoWithTLS(req *http.Request, proxy string, accountID int64, concurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, proxy, accountID, concurrency)
}

func (u imagesChainUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	require.NoError(u.t, err)
	require.Equal(u.t, "/v1/images/generations", req.URL.Path)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, req.URL.Path, bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	parsed, err := u.gateway.ParseOpenAIImagesRequest(c, body)
	require.NoError(u.t, err)
	if u.forceLegacy {
		enableLegacyOpenAIImagesForTest(u.gateway)
	}
	_, err = u.gateway.ForwardImages(context.Background(), c, chatGPTAppImageTestAccount(), body, parsed, "")
	require.NoError(u.t, err)
	return rec.Result(), nil
}

func TestImagesAPIKeyProbeAcrossDownstreamGateway(t *testing.T) {
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"data":[{"b64_json":"aGVsbG8="}]}`))}}
	gateway := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{cfg: &config.Config{}, httpUpstream: upstream, settingService: nilcontract.Normalize[gatewaycore.GatewaySettingsReader](&appsettings.SettingService{})})
	probe := &AccountTestService{cfg: &config.Config{}, httpUpstream: imagesChainUpstream{t: t, gateway: gateway, forceLegacy: true}}
	account := &domain.Account{ID: 2, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test-key", "base_url": "https://downstream.example/v1"}}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("POST", "/test", nil)
	require.NoError(t, probe.testOpenAIImageAPIKey(c, t.Context(), account, "gpt-image-2.6-sunburst", "draw"))
	require.Contains(t, rec.Body.String(), `"success":true`)
	require.NotContains(t, rec.Body.String(), "requires legacy")
	require.Len(t, upstream.Requests, 1)
	require.Equal(t, "/backend-api/codex/images/generations", upstream.LastReq.URL.Path)
	require.Equal(t, "1024x1024", gjson.GetBytes(upstream.LastBody, "size").String())
}

func TestImagesSVGEncodingAcrossAccountProbeAndAPI(t *testing.T) {
	raw := `<svg xmlns="http://www.w3.org/2000/svg"><text>图像</text></svg>`
	for _, value := range []string{raw, "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(raw)), base64.RawURLEncoding.EncodeToString([]byte(raw))} {
		for _, kind := range []string{"probe", "oauth-api", "apikey-api"} {
			t.Run(kind+"/"+value[:8], func(t *testing.T) {
				body := []byte(`{"model":"gpt-image-2.6-flare","prompt":"a logo","output_format":"svg","svg":{"model":"gpt-6-astra"}}`)
				response := fmt.Sprintf(`{"data":[{"b64_json":%q}],"provider_metadata":{"keep":true},"svg_usage":{"model":"gpt-6-astra","input_tokens":50,"output_tokens":20}}`, value)
				upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(response))}}
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewReader(body))
				c.Request.Header.Set("Content-Type", "application/json")
				account := chatGPTAppImageTestAccount()
				if kind == "probe" {
					ctx := WithAccountImageTestOptions(t.Context(), gatewaycore.AccountImageTestOptions{OutputFormat: "svg"})
					c.Request = c.Request.WithContext(ctx)
					probe := &AccountTestService{cfg: &config.Config{}, httpUpstream: upstream, settingService: nilcontract.Normalize[AccountTestSettingsReader](&appsettings.SettingService{})}
					require.NoError(t, probe.testOpenAIImageOAuth(c, ctx, account, "gpt-image-2.6-flare", "a logo"))
					require.Contains(t, rec.Body.String(), "data:image/svg+xml;base64,"+base64.StdEncoding.EncodeToString([]byte(raw)))
					require.Contains(t, rec.Body.String(), `"success":true`)
				} else {
					if kind == "apikey-api" {
						account = newOpenAIImagesAPIKeyAccount()
					}
					svc := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{cfg: &config.Config{}, httpUpstream: upstream, settingService: nilcontract.Normalize[gatewaycore.GatewaySettingsReader](&appsettings.SettingService{})})
					parsed, err := svc.ParseOpenAIImagesRequest(c, body)
					require.NoError(t, err)
					result, err := svc.ForwardImages(t.Context(), c, account, body, parsed, "")
					require.NoError(t, err)
					require.Equal(t, base64.StdEncoding.EncodeToString([]byte(raw)), gjson.GetBytes(rec.Body.Bytes(), "data.0.b64_json").String())
					require.True(t, gjson.GetBytes(rec.Body.Bytes(), "provider_metadata.keep").Bool())
					require.Equal(t, 50, result.Usage.SVGUsage.InputTokens)
				}
				require.NotContains(t, rec.Body.String(), "fallback")
				require.NotContains(t, string(upstream.LastBody), "fallback")
			})
		}
	}
}
