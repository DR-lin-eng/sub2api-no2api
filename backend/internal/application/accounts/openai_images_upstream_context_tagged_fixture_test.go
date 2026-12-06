//go:build unit || benchmark || schedulerfixture

package accounts

import (
	bytes "bytes"
	io "io"
	http "net/http"
	httptest "net/http/httptest"
	strings "strings"
	testing "testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	gin "github.com/gin-gonic/gin"
)

func newOpenAIImagesContext(t *testing.T, body []byte) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return c
}

func enableLegacyOpenAIImagesForTest(svc *gatewaycore.OpenAIGatewayService) {
	raw, ok := gatewayCompositionSettings.Load(svc)
	if !ok {
		panic("image fixture requires an actual SettingService")
	}
	setting, ok := raw.(*appsettings.SettingService)
	if !ok {
		panic("image fixture requires its actual SettingService")
	}
	setting.RefreshOpenAIImagesMode(true)
}

func newOpenAIImagesAPIKeyAccount() *domain.Account {
	return &domain.Account{
		ID: 31, Name: "openai-apikey-images", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "sk-test", "base_url": "https://api.openai.com/v1"},
	}
}

func openAIImagesJSONResponse() *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}, "X-Request-Id": []string{"req_img_ctx"}},
		Body: io.NopCloser(strings.NewReader(
			`{"created":1710000000,"data":[{"b64_json":"aGVsbG8="}],"usage":{"input_tokens":10,"output_tokens":20,"total_tokens":30}}`,
		)),
	}
}
