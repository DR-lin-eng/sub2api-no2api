package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGPT6AstraForwardNormalizesUnsupportedReasoningEffort(t *testing.T) {

	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"usage":{"input_tokens":1,"output_tokens":2}}`)),
	}}
	cfg := &config.Config{}
	cfg.Security.URLAllowlist.Enabled = false
	svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
	account := &domain.Account{
		ID:          606,
		Name:        "astra-apikey",
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeAPIKey,
		Concurrency: 1,
		Credentials: map[string]any{
			"api_key":  "sk-test",
			"base_url": "https://example.com",
			"model_mapping": map[string]any{
				"astra": "gpt-6-astra",
			},
		},
		Extra: map[string]any{"use_responses_api": true},
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/openai/v1/responses", nil)
	SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)

	result, err := svc.Forward(context.Background(), c, account, []byte(
		`{"model":"astra","stream":false,"reasoning":{"effort":"minimal"},"input":"hello"}`,
	))

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, "gpt-6-astra", gjson.GetBytes(upstream.LastBody, "model").String())
	require.Equal(t, "low", gjson.GetBytes(upstream.LastBody, "reasoning.effort").String())
	require.NotNil(t, result.ReasoningEffort)
	require.Equal(t, "low", *result.ReasoningEffort)
}

func TestGPT6AstraResponsesShapeOnChatURLNormalizesUnsupportedReasoningEffort(t *testing.T) {

	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(strings.Join([]string{
			`data: {"id":"resp_astra_shape","type":"response.completed","response":{"id":"resp_astra_shape","object":"response","model":"gpt-6-astra","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":1,"output_tokens":2,"total_tokens":3}}}`,
			"",
			"data: [DONE]",
			"",
		}, "\n"))),
	}}
	cfg := &config.Config{}
	cfg.Security.URLAllowlist.Enabled = false
	svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
	account := &domain.Account{
		ID:          608,
		Name:        "astra-shape-apikey",
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeAPIKey,
		Concurrency: 1,
		Credentials: map[string]any{
			"api_key":  "sk-test",
			"base_url": "https://example.com",
		},
		Extra: map[string]any{"openai_responses_supported": true},
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/openai/v1/chat/completions", nil)

	result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, []byte(
		`{"model":"gpt-6-astra","stream":false,"service_tier":"fast","reasoning":{"effort":"minimal"},"input":"hello"}`,
	), "", "")

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, "low", gjson.GetBytes(upstream.LastBody, "reasoning.effort").String())
	require.Equal(t, "priority", gjson.GetBytes(upstream.LastBody, "service_tier").String())
	require.NotNil(t, result.ReasoningEffort)
	require.Equal(t, "low", *result.ReasoningEffort)
	require.NotNil(t, result.ServiceTier)
	require.Equal(t, "priority", *result.ServiceTier)
}

func TestGPT6AstraChatCompletionsNormalizesUnsupportedReasoningEffort(t *testing.T) {
	tests := []struct {
		name         string
		useResponses bool
		upstreamBody string
		effortPath   string
	}{
		{
			name:         "Chat conversion",
			useResponses: true,
			upstreamBody: strings.Join([]string{
				`data: {"id":"resp_astra","type":"response.completed","response":{"id":"resp_astra","object":"response","model":"gpt-6-astra","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":1,"output_tokens":2,"total_tokens":3}}}`,
				"",
				"data: [DONE]",
				"",
			}, "\n"),
			effortPath: "reasoning.effort",
		},
		{
			name:         "Raw Chat",
			useResponses: false,
			upstreamBody: `{"id":"chatcmpl_astra","object":"chat.completion","model":"gpt-6-astra","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`,
			effortPath:   "reasoning_effort",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			contentType := "application/json"
			if tt.useResponses {
				contentType = "text/event-stream"
			}
			upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{contentType}},
				Body:       io.NopCloser(strings.NewReader(tt.upstreamBody)),
			}}
			cfg := &config.Config{}
			cfg.Security.URLAllowlist.Enabled = false
			svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
			account := &domain.Account{
				ID:          607,
				Name:        "astra-chat-apikey",
				Platform:    domain.PlatformOpenAI,
				Type:        domain.AccountTypeAPIKey,
				Concurrency: 1,
				Credentials: map[string]any{
					"api_key":  "sk-test",
					"base_url": "https://example.com",
				},
				Extra: map[string]any{"openai_responses_supported": tt.useResponses},
			}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/openai/v1/chat/completions", nil)

			result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, []byte(
				`{"model":"gpt-6-astra","stream":false,"reasoning_effort":"none","temperature":0.3,"top_p":0.9,"messages":[{"role":"user","content":"hello"}]}`,
			), "", "")

			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, "low", gjson.GetBytes(upstream.LastBody, tt.effortPath).String())
			if tt.useResponses {
				require.False(t, gjson.GetBytes(upstream.LastBody, "temperature").Exists())
				require.False(t, gjson.GetBytes(upstream.LastBody, "top_p").Exists())
			}
			require.NotNil(t, result.ReasoningEffort)
			require.Equal(t, "low", *result.ReasoningEffort)
		})
	}
}
