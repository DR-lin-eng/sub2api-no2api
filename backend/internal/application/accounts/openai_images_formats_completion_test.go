//go:build unit

package accounts

import (
	bytes "bytes"
	base64 "encoding/base64"
	json "encoding/json"
	image "image"
	color "image/color"
	gif "image/gif"
	io "io"
	http "net/http"
	httptest "net/http/httptest"
	testing "testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	config "github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	testutil "github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	gin "github.com/gin-gonic/gin"
	require "github.com/stretchr/testify/require"
	gjson "github.com/tidwall/gjson"
)

func image26AnimatedGIF(t *testing.T, frames int) string {
	t.Helper()
	animation := &gif.GIF{}
	for i := 0; i < frames; i++ {
		frame := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black, color.White})
		frame.SetColorIndex(i%2, 0, 1)
		animation.Image = append(animation.Image, frame)
		animation.Delay = append(animation.Delay, 20)
	}
	var body bytes.Buffer
	require.NoError(t, gif.EncodeAll(&body, animation))
	return base64.StdEncoding.EncodeToString(body.Bytes())
}

func TestAccountGPTImage26FormatsVerifyActualFiles(t *testing.T) {
	for _, accountType := range []string{domain.AccountTypeAPIKey, domain.AccountTypeOAuth} {
		for _, format := range []string{"svg", "gif"} {
			t.Run(accountType+"/"+format, func(t *testing.T) {
				encoded := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0L1 1"/></svg>`))
				if format == "gif" {
					encoded = image26AnimatedGIF(t, 4)
				}
				response, _ := json.Marshal(map[string]any{"data": []any{map[string]any{"b64_json": encoded}}})
				upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewReader(response))}}
				svc := &AccountTestService{httpUpstream: upstream, cfg: &config.Config{}}
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				frames := 4
				ctx := WithAccountImageTestOptions(t.Context(), gatewaycore.AccountImageTestOptions{OutputFormat: format})
				if format == "gif" {
					ctx = WithAccountImageTestOptions(t.Context(), gatewaycore.AccountImageTestOptions{OutputFormat: format, FrameCount: &frames})
				}
				c.Request = httptest.NewRequest("POST", "/test", nil).WithContext(ctx)
				a := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: accountType, Credentials: map[string]any{"api_key": "fixture", "access_token": "fixture", "base_url": "https://example.test/v1"}}
				var err error
				if accountType == domain.AccountTypeAPIKey {
					err = svc.testOpenAIImageAPIKey(c, ctx, a, "gpt-image-2.6-flare", "draw")
				} else {
					err = svc.testOpenAIImageOAuth(c, ctx, a, "gpt-image-2.6-flare", "draw")
				}
				require.NoError(t, err)
				payload, _ := io.ReadAll(upstream.LastReq.Body)
				require.Equal(t, format, gjson.GetBytes(payload, "output_format").String())
				require.Contains(t, rec.Body.String(), "data:"+gatewaycore.OpenAIImageOutputMIMEType(format)+";base64,")
				require.Contains(t, rec.Body.String(), `"success":true`)
			})
		}
	}
	require.Error(t, gatewaycore.ValidateAccountImageTestOutput(base64.StdEncoding.EncodeToString([]byte("not SVG")), "svg"))
	require.Error(t, gatewaycore.ValidateAccountImageTestOutput(base64.StdEncoding.EncodeToString([]byte("not GIF")), "gif"))
	require.Error(t, gatewaycore.ValidateAccountImageTestOutput(image26AnimatedGIF(t, 1), "gif"))
	gifBytes, err := base64.StdEncoding.DecodeString(image26AnimatedGIF(t, 4))
	require.NoError(t, err)
	_, err = gatewaycore.OpenAIImagesGIFFrames(base64.StdEncoding.EncodeToString(gifBytes[:len(gifBytes)-1]))
	require.Error(t, err, "a truncated animation must not be confirmed")
}
