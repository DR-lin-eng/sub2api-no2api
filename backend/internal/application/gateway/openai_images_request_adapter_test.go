package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"strconv"
	"strings"
	"testing"

	appcatalog "github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

type customImageModelResolverStub struct {
	capabilities map[string]bool
	adapters     map[string]map[string]any
}

func (s customImageModelResolverStub) HasCapability(_ context.Context, model, capability string) (bool, error) {
	return capability == "image" && s.capabilities[model], nil
}

func (s customImageModelResolverStub) ResolveVideoAPIType(context.Context, string) (string, bool, error) {
	return "", false, nil
}

func (s customImageModelResolverStub) ResolveRequestAdapter(
	_ context.Context,
	model string,
) (map[string]any, bool, error) {
	adapter, ok := s.adapters[model]
	return adapter, ok, nil
}

func (s customImageModelResolverStub) ResolveModelAttributes(
	context.Context,
	string,
) (map[string]any, bool, error) {
	return nil, false, nil
}

func (s customImageModelResolverStub) ResolveMediaLimits(context.Context, string) (map[string]any, bool, error) {
	return nil, false, nil
}

func (s customImageModelResolverStub) ValidateVideoRequest(context.Context, string, []byte) error {
	return nil
}

func TestCustomImageModelMappingUsesClientConfigAndAdapter(t *testing.T) {
	clientAdapter := map[string]any{"version": 1, "body": map[string]any{"mode": "off"}}
	svc := &OpenAIGatewayService{customModelCapabilities: customImageModelResolverStub{
		capabilities: map[string]bool{"public-image": true},
		adapters:     map[string]map[string]any{"public-image": clientAdapter},
	}}

	require.NoError(t, svc.validateOpenAIImagesMappedModel(
		context.Background(), "vendor-model-v2", "public-image", "channel-image",
	))
	adapter, configured, err := svc.resolveCustomModelRequestAdapter(
		context.Background(), "public-image", "channel-image", "vendor-model-v2",
	)
	require.NoError(t, err)
	require.True(t, configured)
	require.Equal(t, clientAdapter, adapter)
}

func TestValidateCustomModelRequestAdapterRejectsUnsafeAndMalformedRules(t *testing.T) {
	valid := map[string]any{
		"version": 1,
		"upstream": map[string]any{
			"path":         "/v1/images/generations",
			"content_type": "application/json",
		},
		"headers": map[string]any{
			"set": map[string]any{"x-provider-mode": "{{request.model}}"},
		},
		"body": map[string]any{
			"mode":  "merge",
			"value": map[string]any{"image": "{{request.input_images}}"},
		},
	}
	require.NoError(t, appcatalog.ValidateCustomModelRequestAdapter(valid))

	for name, adapter := range map[string]map[string]any{
		"absolute URL": {
			"upstream": map[string]any{"path": "https://internal.example/upload"},
		},
		"authorization header": {
			"headers": map[string]any{"set": map[string]any{"Authorization": "secret"}},
		},
		"malformed variable": {
			"body": map[string]any{"mode": "merge", "value": map[string]any{"prompt": "{{token}}"}},
		},
		"unsupported mode": {
			"body": map[string]any{"mode": "append"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := appcatalog.ValidateCustomModelRequestAdapter(adapter)
			require.ErrorIs(t, err, domain.ErrCustomModelConfigInvalid)
		})
	}
}

func TestApplyOpenAIImagesRequestAdapterMergesJSONAndRewritesEndpoint(t *testing.T) {
	parsed := &OpenAIImagesRequest{Endpoint: domain.OpenAIImagesEditsEndpoint}
	body := []byte(`{"model":"image-model","prompt":"cat","response_format":"url","extra":{"a":1}}`)
	adapter := map[string]any{
		"version": 1,
		"match": map[string]any{
			"endpoint": domain.OpenAIImagesEditsEndpoint,
		},
		"upstream": map[string]any{
			"path":         domain.OpenAIImagesGenerationsEndpoint,
			"content_type": "application/json",
		},
		"headers": map[string]any{
			"set": map[string]any{"x-provider-mode": "image"},
		},
		"body": map[string]any{
			"mode": "merge",
			"value": map[string]any{
				"response_format": nil,
				"extra":           map[string]any{"b": 2},
			},
		},
	}

	adapted, err := applyOpenAIImagesRequestAdapter(body, "application/json", parsed, "upstream-image-model", adapter)
	require.NoError(t, err)
	require.Equal(t, domain.OpenAIImagesGenerationsEndpoint, adapted.Endpoint)
	require.Equal(t, "application/json", adapted.ContentType)
	require.Equal(t, "image", adapted.Headers["x-provider-mode"])

	var payload map[string]any
	require.NoError(t, json.Unmarshal(adapted.Body, &payload))
	require.NotContains(t, payload, "response_format")
	require.Equal(t, "cat", payload["prompt"])
	require.Equal(t, map[string]any{"a": float64(1), "b": float64(2)}, payload["extra"])
}

func TestApplyOpenAIImagesRequestAdapterPrefixRewriteKeepsRemainingPath(t *testing.T) {
	adapter := map[string]any{
		"version": 1,
		"match": map[string]any{
			"endpoint": "/v1/images/",
			"mode":     "prefix",
		},
		"upstream": map[string]any{"path": "/openai/v1/images"},
	}
	body := []byte(`{"model":"image-model","prompt":"cat"}`)

	adapted, err := applyOpenAIImagesRequestAdapter(
		body,
		"application/json",
		&OpenAIImagesRequest{Endpoint: "/v1/images/edits"},
		"upstream-image-model",
		adapter,
	)
	require.NoError(t, err)
	require.Equal(t, "/openai/v1/images/edits", adapted.Endpoint)

	adapted, err = applyOpenAIImagesRequestAdapter(
		body,
		"application/json",
		&OpenAIImagesRequest{Endpoint: "/v1/images2/edits"},
		"upstream-image-model",
		adapter,
	)
	require.NoError(t, err)
	require.Equal(t, "/v1/images2/edits", adapted.Endpoint)
}

func TestValidateCustomModelRequestAdapterRejectsUnknownMatchMode(t *testing.T) {
	err := appcatalog.ValidateCustomModelRequestAdapter(map[string]any{
		"version": 1,
		"match": map[string]any{
			"endpoint": "/v1/images/edits",
			"mode":     "regex",
		},
	})
	require.ErrorIs(t, err, domain.ErrCustomModelConfigInvalid)
}

func TestApplyOpenAIImagesRequestAdapterConvertsMultipartFilesToDataURIArray(t *testing.T) {
	var input bytes.Buffer
	writer := multipart.NewWriter(&input)
	require.NoError(t, writer.WriteField("model", "image-model"))
	require.NoError(t, writer.WriteField("prompt", "cat"))
	require.NoError(t, writer.WriteField("n", "2"))
	file, err := writer.CreateFormFile("image", "cat.png")
	require.NoError(t, err)
	_, err = file.Write([]byte("\x89PNG\r\n\x1a\nimage"))
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	adapter := map[string]any{
		"version": 1,
		"match": map[string]any{
			"endpoint": domain.OpenAIImagesEditsEndpoint,
		},
		"upstream": map[string]any{
			"path":         domain.OpenAIImagesGenerationsEndpoint,
			"content_type": "application/json",
		},
		"body": map[string]any{
			"mode":  "off",
			"value": map[string]any{},
		},
	}

	adapted, err := applyOpenAIImagesRequestAdapter(
		input.Bytes(),
		writer.FormDataContentType(),
		&OpenAIImagesRequest{Endpoint: domain.OpenAIImagesEditsEndpoint},
		"upstream-image-model",
		adapter,
	)
	require.NoError(t, err)

	var payload map[string]any
	require.NoError(t, json.Unmarshal(adapted.Body, &payload))
	require.Equal(t, "image-model", payload["model"])
	require.Equal(t, "cat", payload["prompt"])
	require.Equal(t, float64(2), payload["n"])
	images, ok := payload["image"].([]any)
	require.True(t, ok)
	require.Len(t, images, 1)
	require.Contains(t, images[0], "data:image/png;base64,")
}

func TestApplyOpenAIImagesRequestAdapterRejectsOversizedMultipartPart(t *testing.T) {
	var input bytes.Buffer
	writer := multipart.NewWriter(&input)
	file, err := writer.CreateFormFile("image", "oversized.png")
	require.NoError(t, err)
	_, err = file.Write(bytes.Repeat([]byte{'x'}, domain.OpenAIImageMaxUploadPartSize+1))
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	adapter := map[string]any{
		"upstream": map[string]any{"content_type": "application/json"},
	}
	_, err = applyOpenAIImagesRequestAdapter(
		input.Bytes(),
		writer.FormDataContentType(),
		&OpenAIImagesRequest{Endpoint: domain.OpenAIImagesEditsEndpoint},
		"upstream-image-model",
		adapter,
	)
	require.ErrorContains(t, err, "multipart field image exceeds")
}

func TestApplyOpenAIImagesRequestAdapterRejectsTooManyMultipartParts(t *testing.T) {
	var input bytes.Buffer
	writer := multipart.NewWriter(&input)
	for index := 0; index <= domain.OpenAIImageMaxMultipartParts; index++ {
		require.NoError(t, writer.WriteField(fmt.Sprintf("field_%d", index), ""))
	}
	require.NoError(t, writer.Close())

	adapter := map[string]any{
		"upstream": map[string]any{"content_type": "application/json"},
	}
	_, err := applyOpenAIImagesRequestAdapter(
		input.Bytes(),
		writer.FormDataContentType(),
		&OpenAIImagesRequest{Endpoint: domain.OpenAIImagesEditsEndpoint},
		"upstream-image-model",
		adapter,
	)
	require.ErrorContains(t, err, "multipart request exceeds 64 parts")
}

func TestApplyOpenAIImagesRequestAdapterRejectsRenderedUnsafeEndpoint(t *testing.T) {
	for _, prompt := range []string{"https://attacker.example/collect", "../admin"} {
		t.Run(prompt, func(t *testing.T) {
			body := []byte(`{"model":"public-model","prompt":` + strconv.Quote(prompt) + `}`)
			adapter := map[string]any{
				"upstream": map[string]any{
					"path":         "/v1/{{request.prompt}}",
					"content_type": "application/json",
				},
			}

			_, err := applyOpenAIImagesRequestAdapter(
				body,
				"application/json",
				&OpenAIImagesRequest{
					Endpoint: domain.OpenAIImagesGenerationsEndpoint,
					Model:    "public-model",
					Prompt:   prompt,
				},
				"upstream-image-model",
				adapter,
			)
			require.ErrorContains(t, err, "custom model upstream path must be an absolute URL path")
		})
	}
}

func TestApplyOpenAIImagesRequestAdapterRejectsBodyAmplification(t *testing.T) {
	body := []byte(`{"model":"public-model","payload":"` + strings.Repeat("a", 1<<20) + `"}`)
	adapter := map[string]any{
		"upstream": map[string]any{"content_type": "application/json"},
		"body": map[string]any{
			"mode": "replace",
			"value": map[string]any{
				"first":  "{{request.body}}",
				"second": "{{request.body}}",
			},
		},
	}

	_, err := applyOpenAIImagesRequestAdapter(
		body,
		"application/json",
		&OpenAIImagesRequest{Endpoint: domain.OpenAIImagesGenerationsEndpoint, Model: "public-model"},
		"upstream-image-model",
		adapter,
	)
	require.ErrorContains(t, err, "adapted image request body exceeds")
}

func TestApplyOpenAIImagesRequestAdapterAllowsSingleBodyProjection(t *testing.T) {
	body := []byte(`{"model":"public-model","payload":"` + strings.Repeat("a", 1<<20) + `"}`)
	adapter := map[string]any{
		"upstream": map[string]any{"content_type": "application/json"},
		"body": map[string]any{
			"mode": "replace",
			"value": map[string]any{
				"forwarded": "{{request.body}}",
			},
		},
	}

	adapted, err := applyOpenAIImagesRequestAdapter(
		body,
		"application/json",
		&OpenAIImagesRequest{Endpoint: domain.OpenAIImagesGenerationsEndpoint, Model: "public-model"},
		"upstream-image-model",
		adapter,
	)
	require.NoError(t, err)
	require.Less(t, int64(len(adapted.Body)), customModelAdaptedRequestBodyLimit(len(body)))
}

func TestCustomModelJSONValueFitsWithinLimitMatchesMarshal(t *testing.T) {
	value := map[string]any{
		"escaped": "quotes=\" slash=\\ controls=\n html=<&>",
		"unicode": "snowman \u2603 separators \u2028\u2029",
		"values":  []any{nil, true, false, float64(12.5), int64(-42), uint64(42)},
		"nested":  map[string]string{"key": "value"},
	}
	encoded, err := json.Marshal(value)
	require.NoError(t, err)

	fits, err := customModelJSONValueFitsWithinLimit(value, int64(len(encoded)))
	require.NoError(t, err)
	require.True(t, fits)

	fits, err = customModelJSONValueFitsWithinLimit(value, int64(len(encoded)-1))
	require.NoError(t, err)
	require.False(t, fits)
}

func BenchmarkApplyOpenAIImagesRequestAdapter(b *testing.B) {
	body := []byte(`{"model":"public-model","prompt":"` + strings.Repeat("a", 64<<10) + `"}`)
	parsed := &OpenAIImagesRequest{
		Endpoint: domain.OpenAIImagesGenerationsEndpoint,
		Model:    "public-model",
		Prompt:   strings.Repeat("a", 64<<10),
		N:        1,
	}
	adapter := map[string]any{
		"upstream": map[string]any{"content_type": "application/json"},
		"body": map[string]any{
			"mode": "merge",
			"value": map[string]any{
				"provider_model": "{{request.upstream_model}}",
			},
		},
	}

	b.ReportAllocs()
	b.SetBytes(int64(len(body)))
	for b.Loop() {
		if _, err := applyOpenAIImagesRequestAdapter(
			body,
			"application/json",
			parsed,
			"upstream-image-model",
			adapter,
		); err != nil {
			b.Fatal(err)
		}
	}
}

func TestApplyOpenAIImagesRequestAdapterRendersTypedVariables(t *testing.T) {
	body := []byte(`{"model":"public-model","prompt":"draw a cat","metadata":{"tenant":"demo"}}`)
	adapter := map[string]any{
		"upstream": map[string]any{
			"content_type": "application/json",
		},
		"body": map[string]any{
			"mode": "replace",
			"value": map[string]any{
				"model":   "{{request.upstream_model}}",
				"prompt":  "{{request.prompt}}",
				"count":   "{{request.n}}",
				"enabled": "{{request.stream}}",
				"tenant":  "{{request.body.metadata.tenant}}",
			},
		},
	}

	adapted, err := applyOpenAIImagesRequestAdapter(
		body,
		"application/json",
		&OpenAIImagesRequest{
			Endpoint: domain.OpenAIImagesGenerationsEndpoint,
			Model:    "public-model",
			Prompt:   "draw a cat",
			N:        3,
			Stream:   true,
		},
		"upstream-model",
		adapter,
	)
	require.NoError(t, err)

	var payload map[string]any
	require.NoError(t, json.Unmarshal(adapted.Body, &payload))
	require.Equal(t, "upstream-model", payload["model"])
	require.Equal(t, "draw a cat", payload["prompt"])
	require.Equal(t, float64(3), payload["count"])
	require.Equal(t, true, payload["enabled"])
	require.Equal(t, "demo", payload["tenant"])
}
