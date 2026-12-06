package gateway

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	settings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"

	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func forwardLegacyOpenAIImagesForTest(svc *OpenAIGatewayService, ctx context.Context, c *gin.Context, account *domain.Account, body []byte, parsed *OpenAIImagesRequest, mapped string) (*domain.OpenAIForwardResult, error) {
	enableLegacyOpenAIImagesForTest(svc)
	return svc.ForwardImages(ctx, c, account, body, parsed, mapped)
}

func TestForwardOpenAIImagesAPIKeyNonStreamDetachesUpstreamContext(t *testing.T) {
	body := []byte(`{"model":"gpt-image-2","prompt":"draw a cat","response_format":"b64_json"}`)
	c := newOpenAIImagesContext(t, body)
	recorder := &testutil.HttpUpstreamRecorder{Resp: openAIImagesJSONResponse()}
	svc := newOpenAIImagesService(recorder)
	parsed, err := svc.ParseOpenAIImagesRequest(c, body)
	require.NoError(t, err)
	require.False(t, parsed.Stream)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err := forwardLegacyOpenAIImagesForTest(svc, ctx, c, newOpenAIImagesAPIKeyAccount(), body, parsed, "")

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, 1, result.ImageCount)
	require.NotNil(t, recorder.LastReq)
	require.NoError(t, recorder.LastReq.Context().Err())
}

func TestDetachUpstreamContextSemantics(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	detached, release := detachUpstreamContext(ctx)
	defer release()
	require.NoError(t, detached.Err())

	same, releaseStream := detachStreamUpstreamContext(ctx, false)
	defer releaseStream()
	require.ErrorIs(t, same.Err(), context.Canceled)
}

func enableLegacyOpenAIImagesForTest(svc *OpenAIGatewayService) {
	if svc.settingService == nil {
		svc.settingService = nilcontract.Normalize[GatewaySettingsReader](&settings.SettingService{})
	}
	setting, ok := svc.settingService.(*settings.SettingService)
	if !ok {
		panic("image fixture requires its actual SettingService")
	}
	setting.RefreshOpenAIImagesMode(true)
}

func newOpenAIImagesContext(t *testing.T, body []byte) *gin.Context {
	t.Helper()

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return c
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

func newOpenAIImagesService(upstream ports.HTTPUpstream) *OpenAIGatewayService {
	return &OpenAIGatewayService{
		httpUpstream: upstream,
		cfg: &config.Config{Security: config.SecurityConfig{
			URLAllowlist: config.URLAllowlistConfig{Enabled: false},
		}},
	}
}

func newOpenAIImagesAPIKeyAccount() *domain.Account {
	return &domain.Account{
		ID: 31, Name: "openai-apikey-images", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "sk-test", "base_url": "https://api.openai.com/v1"},
	}
}
