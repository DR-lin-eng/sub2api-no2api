//go:build unit

package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIImagesResponsesDriverOverrideKeepsImageToolModel(t *testing.T) {
	for _, override := range []string{"", "  ", " gpt-5.6-sol "} {
		t.Run(override, func(t *testing.T) {
			t.Setenv("SUB2API_IMAGES_MAIN_MODEL", override)
			wantDriver := domain.OpenAIImagesResponsesMainModel
			if strings.TrimSpace(override) != "" {
				wantDriver = strings.TrimSpace(override)
			}
			parsed := &OpenAIImagesRequest{Endpoint: domain.OpenAIImagesGenerationsEndpoint, Model: "gpt-image-2.5-flare", Prompt: "draw a cup"}
			body, err := buildOpenAIImagesResponsesRequest(parsed, parsed.Model)
			require.NoError(t, err)
			require.Equal(t, wantDriver, gjson.GetBytes(body, "model").String())
			require.Equal(t, "gpt-image-2.5-flare", gjson.GetBytes(body, "tools.0.model").String())
		})
	}
}

func TestNormalizeOpenAIResponsesImageOnlyModelUsesConfiguredDriver(t *testing.T) {
	t.Setenv("SUB2API_IMAGES_MAIN_MODEL", "gpt-5.6-sol")
	body := map[string]any{"model": "gpt-image-2.5-sunburst", "input": "draw"}
	require.True(t, normalizeOpenAIResponsesImageOnlyModel(body))
	require.Equal(t, "gpt-5.6-sol", body["model"])
	require.Equal(t, "gpt-image-2.5-sunburst", body["tools"].([]any)[0].(map[string]any)["model"])
}

func TestOpenAIImagesToolUsagePreservesBoundedImageInputTokens(t *testing.T) {
	var usage domain.OpenAIUsage
	svc := &OpenAIGatewayService{}
	svc.parseOpenAIImagesSSEUsageBytes([]byte(`{"type":"response.completed","response":{"tool_usage":{"image_gen":{"input_tokens":1550,"input_tokens_details":{"image_tokens":1521},"output_tokens":515,"output_tokens_details":{"image_tokens":515}}}}}`), &usage)
	require.Equal(t, 1550, usage.InputTokens)
	require.Equal(t, 1521, usage.ImageInputTokens)
	require.Equal(t, 515, usage.ImageOutputTokens)

	usage = domain.OpenAIUsage{}
	svc.parseOpenAIImagesSSEUsageBytes([]byte(`{"type":"response.completed","response":{"tool_usage":{"image_gen":{"input_tokens":10,"input_tokens_details":{"image_tokens":99},"output_tokens":1,"output_tokens_details":{"image_tokens":1}}}}}`), &usage)
	require.Equal(t, 10, usage.ImageInputTokens)
}

func TestOpenAIImagesRetiredDriverErrorDoesNotCooldownImageModel(t *testing.T) {
	t.Setenv("SUB2API_IMAGES_MAIN_MODEL", "gpt-5.4-mini")
	repo := &testutil.ModelNotFoundAccountRepoStub{}
	svc := &OpenAIGatewayService{rateLimitService: nilcontract.Normalize[GatewayRateLimitPolicy](appscheduler.NewRateLimitService(repo, nil, nil, nil, nil))}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	resp := &http.Response{
		StatusCode: http.StatusBadRequest,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(`{"error":{"type":"invalid_request_error","message":"The 'gpt-5.4-mini' model is not supported when using Codex with a ChatGPT account."}}`)),
	}
	account := &domain.Account{ID: 77, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	_, err := svc.handleOpenAIImagesErrorResponse(context.Background(), resp, c, account, "gpt-image-2.5-flare")
	require.Error(t, err)
	require.Empty(t, repo.ModelRateLimitCalls)
	require.Empty(t, repo.TempCalls)
	require.Contains(t, rec.Body.String(), "gpt-5.4-mini")
}
