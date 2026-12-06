//go:build unit

package accounts

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Responses inherits the outer reasoning effort as image complexity when the
// tool omits complexity. Earlier image models reject that inherited option.
func legacyImageComplexityUpstream(t *testing.T, model string) *codexModelsHTTPUpstreamStub {
	t.Helper()
	return &codexModelsHTTPUpstreamStub{do: func(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
		require.Equal(t, "/backend-api/codex/responses", req.URL.Path)
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		if req.Header.Get("Content-Encoding") == "zstd" {
			decoder, err := zstd.NewReader(nil)
			require.NoError(t, err)
			defer decoder.Close()
			body, err = decoder.DecodeAll(body, nil)
			require.NoError(t, err)
		}
		require.True(t, gjson.ValidBytes(body))
		require.Equal(t, model, gjson.GetBytes(body, "tools.0.model").String())
		complexity := gjson.GetBytes(body, "tools.0.complexity").String()
		if complexity == "" {
			complexity = gjson.GetBytes(body, "reasoning.effort").String()
		}
		if complexity != "" {
			return &http.Response{
				StatusCode: http.StatusBadRequest,
				Header:     http.Header{"Content-Type": {"application/json"}},
				Body:       io.NopCloser(strings.NewReader(fmt.Sprintf(`{"error":{"type":"invalid_request_error","message":"svgComplexity '%s' is not supported for this image model."}}`, complexity))),
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader("data: {\"type\":\"response.completed\",\"response\":{\"created_at\":1710000000,\"tool_usage\":{\"image_gen\":{\"input_tokens\":10,\"output_tokens\":20,\"output_tokens_details\":{\"image_tokens\":20},\"images\":1}},\"output\":[{\"type\":\"image_generation_call\",\"result\":\"AA==\",\"output_format\":\"png\"}]}}\n\ndata: [DONE]\n\n")),
		}, nil
	}}
}

func TestOpenAIImagesLegacyReasoningAccountTest(t *testing.T) {
	for _, model := range []string{"gpt-image-2", "gpt-image-2.5-flare", "gpt-image-2.5-sunburst"} {
		t.Run(model, func(t *testing.T) {
			c, rec := newOpenAIImagesTestContext(t, nil)
			svc := &AccountTestService{httpUpstream: legacyImageComplexityUpstream(t, model)}
			err := svc.testOpenAIImageOAuth(c, context.Background(), directImagesTestAccount(), model, "draw a cat")
			require.NoError(t, err)
			require.Contains(t, rec.Body.String(), `"success":true`)
			require.Contains(t, rec.Body.String(), "data:image/png;base64,AA==")
		})
	}
}
