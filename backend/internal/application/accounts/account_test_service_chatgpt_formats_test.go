//go:build unit

package accounts

import (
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
	nilcontract "github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	testutil "github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	gin "github.com/gin-gonic/gin"
	require "github.com/stretchr/testify/require"
)

func TestAccountTestService_ChatGPTAppGIFProbeUsesConversationFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	encoded := "data:image/gif;base64," + image26AnimatedGIF(t, 4)
	gateway, upstream := newChatGPTAppImageTestService(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/backend-api/f/conversation", r.URL.Path)
		chatGPTAppImageStream(w, encoded)
	})
	probe := &AccountTestService{
		oauthGatewayLimiter: nilcontract.Normalize[AccountOAuthGatewayLimiter](gateway),
		settingService:      nilcontract.Normalize[AccountTestSettingsReader](&appsettings.SettingService{}),
		cfg:                 &config.Config{},
		httpUpstream:        upstream,
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	frames := 4
	ctx := WithAccountImageTestOptions(t.Context(), gatewaycore.AccountImageTestOptions{OutputFormat: "gif", FrameCount: &frames})
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/1/test", nil).WithContext(ctx)

	err := probe.testOpenAIImageOAuth(c, ctx, chatGPTAppImageTestAccount(), "gpt-image-2.6-flare", "draw a looping orange logo")
	require.NoError(t, err)
	require.Contains(t, rec.Body.String(), "data:image/gif;base64,")
	require.Contains(t, rec.Body.String(), `"success":true`)
	require.Contains(t, string(upstream.imageCalls()[0].body), "animated GIF")
}

func TestAccountTestService_ChatGPTAppSVGProbeFallsBackToCodexLegacyImages(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svg := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0L1 1"/></svg>`))
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(fmt.Sprintf(`{"data":[{"b64_json":%q,"output_format":"svg"}]}`, svg))),
	}}
	settings := &appsettings.SettingService{}
	probe := &AccountTestService{settingService: nilcontract.Normalize[AccountTestSettingsReader](settings), cfg: &config.Config{}, httpUpstream: upstream}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	ctx := WithAccountImageTestOptions(t.Context(), gatewaycore.AccountImageTestOptions{
		OutputFormat: "svg",
		SVG:          &gatewaycore.OpenAIImagesSVGOptions{Model: "gpt-6-astra"},
	})
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/1/test", nil).WithContext(ctx)

	err := probe.testOpenAIImageOAuth(c, ctx, &domain.Account{ID: 56, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"access_token": "token-123"}}, "gpt-image-2.6-flare", "draw a vector logo")
	require.NoError(t, err)
	require.NotContains(t, rec.Body.String(), "falling back to the Codex legacy Images chain")
	require.NotContains(t, rec.Body.String(), "SVG is not exposed")
	require.Contains(t, rec.Body.String(), "data:image/svg+xml;base64,")
	require.Contains(t, rec.Body.String(), `"success":true`)
	require.NotNil(t, upstream.LastReq)
	require.Contains(t, upstream.LastReq.URL.Path, "/images/generations")
	requestBody, readErr := io.ReadAll(upstream.LastReq.Body)
	require.NoError(t, readErr)
	require.NotContains(t, string(requestBody), "falling back")
	require.NotContains(t, string(requestBody), "SVG is not exposed")
}
