package accounts

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAccountTestService_OpenAIImageOAuthHandlesOutputItemDoneFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/1/test", nil)

	upstream := &testutil.HttpUpstreamRecorder{
		Resp: &http.Response{
			StatusCode: http.StatusOK,
			Header: http.Header{
				"Content-Type": []string{"text/event-stream"},
			},
			Body: io.NopCloser(strings.NewReader(
				"data: {\"type\":\"response.output_item.done\",\"item\":{\"id\":\"ig_123\",\"type\":\"image_generation_call\",\"result\":\"aGVsbG8=\",\"revised_prompt\":\"draw a cat\",\"output_format\":\"png\"}}\n\n" +
					"data: {\"type\":\"response.completed\",\"response\":{\"created_at\":1710000006,\"tool_usage\":{\"image_gen\":{\"images\":1}},\"output\":[]}}\n\n" +
					"data: [DONE]\n\n",
			)),
		},
	}
	svc := &AccountTestService{httpUpstream: upstream}
	account := &domain.Account{
		ID:       53,
		Name:     "openai-oauth",
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"access_token": "token-123",
		},
	}

	err := svc.testOpenAIImageOAuth(c, context.Background(), account, "gpt-image-2", "draw a cat")
	require.NoError(t, err)
	require.NotNil(t, upstream.LastReq)
	require.Equal(t, accounttransport.HTTPUpstreamProfileOpenAI, accounttransport.HTTPUpstreamProfileFromContext(upstream.LastReq.Context()))
	require.Contains(t, rec.Body.String(), "Calling Codex /responses image tool")
	require.Contains(t, rec.Body.String(), "data:image/png;base64,aGVsbG8=")
	require.Contains(t, rec.Body.String(), "\"success\":true")
}

func TestAccountTestService_OpenAIImageAPIKeyUsesConfiguredV1BaseURL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/1/test", nil)

	upstream := &testutil.HttpUpstreamRecorder{
		Resp: &http.Response{
			StatusCode: http.StatusOK,
			Header: http.Header{
				"Content-Type": []string{"application/json"},
			},
			Body: io.NopCloser(strings.NewReader(`{"data":[{"b64_json":"aGVsbG8=","revised_prompt":"draw a cat"}]}`)),
		},
	}
	svc := &AccountTestService{
		httpUpstream: upstream,
		cfg:          &config.Config{},
	}
	account := &domain.Account{
		ID:       54,
		Name:     "openai-apikey",
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "test-api-key",
			"base_url": "https://image-upstream.example/v1",
		},
	}

	err := svc.testOpenAIImageAPIKey(c, context.Background(), account, "gpt-image-2", "draw a cat")
	require.NoError(t, err)
	require.NotNil(t, upstream.LastReq)
	require.Equal(t, accounttransport.HTTPUpstreamProfileOpenAI, accounttransport.HTTPUpstreamProfileFromContext(upstream.LastReq.Context()))
	require.Equal(t, "https://image-upstream.example/v1/images/generations", upstream.LastReq.URL.String())
	require.Equal(t, "Bearer test-api-key", upstream.LastReq.Header.Get("Authorization"))
	require.Contains(t, rec.Body.String(), "data:image/png;base64,aGVsbG8=")
	require.Contains(t, rec.Body.String(), "\"success\":true")
}

func TestAccountTestService_OpenAIImageProbeUsesEffectiveModel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name   string
		model  string
		target string
		extra  map[string]any
	}{
		{name: "mapped alias", model: "paint", target: "  gpt-image-2.5-flare  "},
		{name: "blank target", model: "gpt-image-2.5-flare", target: " "},
		{name: "passthrough", model: "gpt-image-2.5-flare", target: "stale-text", extra: map[string]any{
			"openai_passthrough": true,
		}},
		{name: "filtered passthrough", model: "gpt-image-2.5-flare", target: "stale-text", extra: map[string]any{
			"openai_passthrough": true, "openai_passthrough_model_filter": true,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/1/test", nil)
			upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": {"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"data":[{"b64_json":"aGVsbG8="}]}`)),
			}}
			svc := &AccountTestService{httpUpstream: upstream, cfg: &config.Config{}}
			account := &domain.Account{
				Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Extra: tc.extra,
				Credentials: map[string]any{
					"api_key":       "test-api-key",
					"base_url":      "https://image-upstream.example/v1",
					"model_mapping": map[string]any{tc.model: tc.target},
				},
			}
			require.NoError(t, svc.TestOpenAIAccountConnection(c, account, " "+tc.model+" ", "draw a cup", gatewaycore.AccountTestModeDefault))
			require.NotNil(t, upstream.LastReq)
			require.Equal(t, "/v1/images/generations", upstream.LastReq.URL.Path)
			var payload struct {
				Model  string `json:"model"`
				Prompt string `json:"prompt"`
			}
			require.NoError(t, json.Unmarshal(upstream.LastBody, &payload))
			require.Equal(t, "gpt-image-2.5-flare", payload.Model)
			require.Equal(t, "draw a cup", payload.Prompt)
			require.Contains(t, rec.Body.String(), `"success":true`)
		})
	}
}

func TestAccountTestService_OpenAIImageOAuthSurfacesSSEError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/1/test", nil)
	svc := &AccountTestService{httpUpstream: &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(
			"data: {\"type\":\"error\",\"error\":{\"type\":\"invalid_request_error\",\"message\":\"The selected image model is unavailable\"}}\n\n",
		)),
	}}}
	account := &domain.Account{ID: 55, Name: "openai-oauth", Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"access_token": "token-123"}}

	err := svc.testOpenAIImageOAuth(c, context.Background(), account, "gpt-image-2.5-flare", "draw a cup")
	require.ErrorContains(t, err, "The selected image model is unavailable")
	require.NotContains(t, rec.Body.String(), "No images returned")
}
