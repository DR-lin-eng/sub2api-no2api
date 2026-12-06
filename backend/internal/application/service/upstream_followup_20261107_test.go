//go:build unit

package service

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestNativeImageCacheBillingPreservesImageMultiplier(t *testing.T) {
	usage, ok := gatewaycore.CodexDirectImagesUsage([]byte(`{"usage":{"input_tokens":100,"input_tokens_details":{"image_tokens":80,"cached_tokens":40,"cached_tokens_details":{"image_tokens":30,"text_tokens":10}},"output_tokens":20}}`))
	require.True(t, ok)
	require.Equal(t, 80, usage.ImageInputTokens)
	require.Equal(t, 30, usage.ImageCacheReadTokens)
	svc := appbilling.NewBillingServiceWithFallbackPrices(nil, nil)
	price, err := svc.GetModelPricing("gpt-image-2.6-flare")
	require.NoError(t, err)
	imageMultiplier := 3.0
	cost := svc.ComputeTokenBreakdown(price, UsageTokens{InputTokens: 60, ImageInputTokens: 50, OutputTokens: 20, ImageOutputTokens: 20, CacheReadTokens: 40, ImageCacheReadTokens: 30}, 2, &imageMultiplier, "", false)
	require.InDelta(t, 0.0011225, cost.TotalCost, 1e-12)
	require.InDelta(t, 0.003305, cost.ActualCost, 1e-12)
	require.InDelta(t, 0.0000725, cost.CacheReadCost, 1e-12)
}

func TestTerraCodexMetadataRetainsExplicitUpstreamValues(t *testing.T) {
	body := []byte(`{"models":[{"slug":"gpt-6.1-terra","supports_parallel_tool_calls":false,"supported_reasoning_levels":[]}]}`)
	result, err := gatewaycore.EnrichCodexModelsManifest(body, &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth})
	require.NoError(t, err)
	require.EqualValues(t, 500000, gjson.GetBytes(result, "models.0.context_window").Int())
	require.False(t, gjson.GetBytes(result, "models.0.supports_parallel_tool_calls").Bool())
	require.Equal(t, "[]", gjson.GetBytes(result, "models.0.supported_reasoning_levels").Raw)
	var descriptor struct {
		ModelMessages struct {
			Instructions string `json:"instructions_template"`
		} `json:"model_messages"`
	}
	require.NoError(t, json.Unmarshal(openai.CodexGPT61TerraMetadata, &descriptor))
	require.Equal(t, descriptor.ModelMessages.Instructions, openai.CodexBaseInstructionsForModel("gpt-6.1-terra"))
	// Returned metadata is request-owned; callers cannot mutate the compiled descriptor.
	first := gatewaycore.CodexKnownModelFallback("gpt-6.1-terra")
	first["context_window"] = json.RawMessage(`1`)
	require.JSONEq(t, `500000`, string(gatewaycore.CodexKnownModelFallback("gpt-6.1-terra")["context_window"]))
	for _, typ := range []string{AccountTypeOAuth, AccountTypeSetupToken} {
		require.True(t, gatewaycore.OpenAISubscriptionLongContextExempt(&Account{Platform: PlatformOpenAI, Type: typ}, &OpenAIForwardResult{UpstreamModel: "gpt-6.1-terra"}))
	}
	require.False(t, gatewaycore.OpenAISubscriptionLongContextExempt(&Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}, &OpenAIForwardResult{UpstreamModel: "gpt-6.1-terra"}))
}

func TestNativeImagesRewriteRetainsUnknownFields(t *testing.T) {
	body := []byte(`{"future":{"enabled":true},"data":[{"b64_json":"AA==","future_item":{"value":1},"output_format":"gif"}]}`)
	result, err := gatewaycore.RewriteCodexDirectImagesResponse(body, &OpenAIImagesRequest{Model: "gpt-image-2.6-flare", ResponseFormat: "url"})
	require.NoError(t, err)
	require.True(t, gjson.GetBytes(result, "future.enabled").Bool())
	require.EqualValues(t, 1, gjson.GetBytes(result, "data.0.future_item.value").Int())
	require.Equal(t, "data:image/gif;base64,AA==", gjson.GetBytes(result, "data.0.url").String())
	require.False(t, gjson.GetBytes(result, "data.0.b64_json").Exists())
}

func TestNativeImagesResponseIgnoresNullAndRejectsNonStringOutput(t *testing.T) {
	body := []byte(`{"data":[null,{"b64_json":"AA=="}]}`)
	result, err := gatewaycore.RewriteCodexDirectImagesResponse(body, &OpenAIImagesRequest{Model: "gpt-image-2.6-flare"})
	require.NoError(t, err)
	require.Equal(t, gjson.Null, gjson.GetBytes(result, "data.0").Type)
	images, err := gatewaycore.ParseCodexDirectImagesResponse(body)
	require.NoError(t, err)
	require.Len(t, images, 1)
	_, err = gatewaycore.ParseCodexDirectImagesResponse([]byte(`{"data":[{"b64_json":42}]}`))
	require.Error(t, err)
}

func TestNativeImagesStreamEmptyUsagePreservesObservedSettlement(t *testing.T) {
	body := "data: {\"type\":\"image_generation.partial_image\",\"usage\":{\"input_tokens\":100,\"input_tokens_details\":{\"image_tokens\":80,\"cached_tokens\":40,\"cached_tokens_details\":{\"image_tokens\":30}},\"output_tokens\":40}}\n\n" +
		"data: {\"type\":\"image_generation.completed\",\"b64_json\":\"AA==\",\"usage\":{}}\n\n"
	c, _ := newOpenAIImagesTestContext(t, nil)
	response := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body))}
	svc := newOpenAIImagesService(nil)
	usage, count, _, _, err := svc.HandleOpenAIImagesStreamingResponseWithDirect(response, c, time.Now(), "b64_json", &OpenAIImagesRequest{Model: "gpt-image-2.6-flare", Stream: true})
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.Equal(t, 100, usage.InputTokens)
	require.Equal(t, 80, usage.ImageInputTokens)
	require.Equal(t, 40, usage.OutputTokens)
	require.Equal(t, 40, usage.ImageOutputTokens)
	require.Equal(t, 40, usage.CacheReadInputTokens)
	require.Equal(t, 30, usage.ImageCacheReadTokens)
}
