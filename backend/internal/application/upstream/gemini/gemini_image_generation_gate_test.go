//go:build unit

package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"

	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestIsGeminiImageGenerationIntent(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		models []string
		want   bool
	}{
		{name: "pro image", models: []string{"gemini-3-pro-image"}, want: true},
		{name: "flash image preview with prefix", models: []string{"models/gemini-3.1-flash-image-preview"}, want: true},
		{name: "image generation experimental", models: []string{"gemini-2.0-flash-exp-image-generation"}, want: true},
		{name: "imageless suffix", models: []string{"gemini-3-pro-imageless"}, want: false},
		{name: "image without gemini prefix", models: []string{"unknown-image", "my-image-chat"}, want: false},
		{name: "nano banana 3", models: []string{"gemini-nano-banana-3"}, want: true},
		{name: "nano banana 3 with models prefix", models: []string{"models/gemini-nano-banana-3"}, want: true},
		{name: "interactions svg_layering task", body: `{"generation_config":{"image_config":{"task":"svg_layering"}}}`, models: []string{"my-alias"}, want: true},
		{name: "interactions response_format image object", body: `{"response_format":{"type":"image","image_size":"8K"}}`, models: []string{"my-alias"}, want: true},
		{name: "interactions response_format image_size without type", body: `{"response_format":{"image_size":"8K","background":"transparent"}}`, models: []string{"my-alias"}, want: true},
		{name: "interactions response_format array with image", body: `{"response_format":[{"type":"text"},{"type":"image","image_size":"4K"}]}`, models: []string{"my-alias"}, want: true},
		{name: "interactions response_format text json schema is not image", body: `{"response_format":{"type":"text","mime_type":"application/json","schema":{"type":"object"}}}`, models: []string{"gemini-3.7-flash"}, want: false},
		{name: "banana alias without resolved image model", models: []string{"nano-banana-2"}, want: false},
		{name: "any resolved name", models: []string{"my-alias", "gemini-2.5-flash-image"}, want: true},
		{name: "text model", models: []string{"gemini-3.7-flash", "gemini-3.1-pro-preview"}, want: false},
		{name: "empty", models: []string{"", "  "}, want: false},
		{name: "camelCase modalities", body: `{"generationConfig":{"responseModalities":["TEXT","IMAGE"]}}`, models: []string{"gemini-3.7-flash"}, want: true},
		{name: "snake_case modalities", body: `{"generation_config":{"response_modalities":["image"]}}`, want: true},
		{name: "mixed case keys", body: `{"generationConfig":{"response_modalities":[" Image "]}}`, want: true},
		{name: "text only modalities", body: `{"generationConfig":{"responseModalities":["TEXT"]}}`, models: []string{"gemini-3.7-flash"}, want: false},
		{name: "modalities string not array", body: `{"generationConfig":{"responseModalities":"IMAGE"}}`, want: true},
		{name: "no generation config", body: `{"contents":[{"parts":[{"text":"IMAGE"}]}]}`, want: false},
		{name: "integer enum modalities", body: `{"generationConfig":{"responseModalities":[1,2]}}`, want: true},
		{name: "integer enum text only", body: `{"generationConfig":{"responseModalities":[1]}}`, want: false},
		{name: "duplicate generationConfig keys", body: `{"generationConfig":{"responseModalities":["TEXT"]},"generationConfig":{"responseModalities":["IMAGE"]}}`, want: true},
		{name: "duplicate modalities keys", body: `{"generationConfig":{"responseModalities":["TEXT"],"responseModalities":["IMAGE"]}}`, want: true},
		{name: "invalid json", body: `{"generationConfig":{"responseModalities":["IMAGE"]`, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, gatewayprotocol.IsGeminiImageGenerationIntent([]byte(tc.body), tc.models...))
		})
	}
}

func TestGeminiImageGenerationDenied_GroupScope(t *testing.T) {
	cases := []struct {
		name  string
		group *domain.Group
		want  bool
	}{
		{name: "ungrouped key", group: nil, want: false},
		{name: "gemini disabled", group: &domain.Group{Platform: domain.PlatformGemini}, want: true},
		{name: "antigravity disabled", group: &domain.Group{Platform: domain.PlatformAntigravity}, want: true},
		{name: "composite disabled", group: &domain.Group{Platform: domain.PlatformComposite}, want: true},
		{name: "gemini enabled", group: &domain.Group{Platform: domain.PlatformGemini, AllowImageGeneration: true}, want: false},
		{name: "anthropic group without the switch", group: &domain.Group{Platform: domain.PlatformAnthropic}, want: false},
		{name: "openai group gated elsewhere", group: &domain.Group{Platform: domain.PlatformOpenAI}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, gatewayprotocol.GeminiImageGenerationDenied(tc.group, nil, "gemini-3-pro-image"))
		})
	}
}

func withGeminiImageGateAPIKey(c *gin.Context, group *domain.Group) {
	c.Set("api_key", &domain.APIKey{ID: 1, Group: group})
}

func imageDisabledGroup() *domain.Group {
	return &domain.Group{ID: 10, Platform: domain.PlatformGemini, AllowImageGeneration: false}
}

func requireGeminiImagePermissionError(t *testing.T, rec *httptest.ResponseRecorder, wantGoogleStatus string) {
	t.Helper()
	require.Equal(t, http.StatusBadRequest, rec.Code)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	errObj, ok := payload["error"].(map[string]any)
	require.True(t, ok, "error object: %s", rec.Body.String())
	require.Equal(t, gatewayprotocol.ImageGenerationPermissionMessage(), errObj["message"])
	if wantGoogleStatus != "" {
		require.Equal(t, wantGoogleStatus, errObj["status"])
	} else {
		require.Equal(t, "invalid_request_error", errObj["type"])
	}
}

func TestGeminiForwardNative_ImageGenerationDisabledGroupRejectsBeforeUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	textBody := []byte(`{"contents":[{"role":"user","parts":[{"text":"draw a cat"}]}]}`)
	imageModalityBody := []byte(`{"contents":[{"role":"user","parts":[{"text":"draw a cat"}]}],"generationConfig":{"responseModalities":["TEXT","IMAGE"]}}`)

	cases := []struct {
		name    string
		model   string
		mapping map[string]any
		body    []byte
	}{
		{name: "image model", model: "gemini-3-pro-image", body: textBody},
		{name: "account mapping alias to image model", model: "my-draw", mapping: map[string]any{"my-draw": "gemini-3.1-flash-image"}, body: textBody},
		{name: "text model asking for image modality", model: "gemini-3.7-flash", body: imageModalityBody},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, httpStub := newGeminiImageGateTestService()
			c, rec := newGeminiNativeTestContext(t)
			withGeminiImageGateAPIKey(c, imageDisabledGroup())
			account := geminiImageGateTestAccount("")
			if tc.mapping != nil {
				account.Credentials["model_mapping"] = tc.mapping
			}

			result, err := svc.ForwardNative(context.Background(), c, account, tc.model, "generateContent", false, tc.body)
			require.Error(t, err)
			require.Nil(t, result)
			require.Zero(t, httpStub.calls)
			requireGeminiImagePermissionError(t, rec, "INVALID_ARGUMENT")
		})
	}
}

func TestGeminiForwardNative_ImageGenerationGateAllowsPermittedRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := []byte(`{"contents":[{"role":"user","parts":[{"text":"draw a cat"}]}]}`)

	cases := []struct {
		name   string
		group  *domain.Group
		model  string
		action string
	}{
		{name: "group allows image generation", group: &domain.Group{ID: 34, Platform: domain.PlatformGemini, AllowImageGeneration: true}, model: "gemini-3-pro-image", action: "generateContent"},
		{name: "ungrouped key", group: nil, model: "gemini-3-pro-image", action: "generateContent"},
		{name: "text model in disabled group", group: imageDisabledGroup(), model: "gemini-3.7-flash", action: "generateContent"},
		{name: "countTokens on image model", group: imageDisabledGroup(), model: "gemini-3-pro-image", action: "countTokens"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, httpStub := newGeminiImageGateTestService()
			c, rec := newGeminiNativeTestContext(t)
			withGeminiImageGateAPIKey(c, tc.group)

			_, _ = svc.ForwardNative(context.Background(), c, geminiImageGateTestAccount(""), tc.model, tc.action, false, body)
			require.Equal(t, 1, httpStub.calls)
			require.NotEqual(t, http.StatusBadRequest, rec.Code)
		})
	}
}

func TestGeminiCompatForward_ImageGenerationDisabledGroupRejectsBeforeUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc, httpStub := newGeminiImageGateTestService()
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	withGeminiImageGateAPIKey(c, imageDisabledGroup())
	body := []byte(`{"model":"gemini-3-pro-image","max_tokens":16,"messages":[{"role":"user","content":"draw a cat"}]}`)

	result, err := svc.Forward(context.Background(), c, geminiImageGateTestAccount(""), body)
	require.Error(t, err)
	require.Nil(t, result)
	require.Zero(t, httpStub.calls)
	requireGeminiImagePermissionError(t, rec, "")
}

func TestGeminiForwardAsChatCompletions_ImageGenerationDisabledGroupRejectsBeforeUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc, httpStub := newGeminiImageGateTestService()
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	body := []byte(`{"model":"gemini-3.1-flash-image","messages":[{"role":"user","content":"draw a cat"}]}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
	withGeminiImageGateAPIKey(c, imageDisabledGroup())

	result, err := svc.ForwardAsChatCompletions(context.Background(), c, geminiImageGateTestAccount(""), body)
	require.Error(t, err)
	require.Nil(t, result)
	require.Zero(t, httpStub.calls)
	requireGeminiImagePermissionError(t, rec, "")
}

func newAntigravityImageGateAccount() *domain.Account {
	account := testutil.NewAntigravityCompatAccount(domain.AccountTypeOAuth)
	account.Credentials["model_mapping"] = map[string]any{
		"gemini-3-pro-image": "gemini-3-pro-image",
		"my-draw":            "gemini-3.1-flash-image",
	}
	return account
}

func TestAntigravityForwards_ImageGenerationGate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	geminiBody := []byte(`{"contents":[{"role":"user","parts":[{"text":"draw a cat"}]}]}`)
	claudeBody := []byte(`{"model":"my-draw","max_tokens":16,"stream":true,"messages":[{"role":"user","content":"draw a cat"}]}`)
	chatBody := []byte(`{"model":"gemini-3-pro-image","stream":true,"messages":[{"role":"user","content":"draw a cat"}]}`)

	forwards := []struct {
		name             string
		path             string
		body             []byte
		wantGoogleStatus string
		forward          func(*antigravityupstream.AntigravityGatewayService, *gin.Context, *domain.Account) (*domain.ForwardResult, error)
	}{
		{
			name:             "ForwardGemini",
			path:             "/v1beta/models/gemini-3-pro-image:streamGenerateContent",
			body:             geminiBody,
			wantGoogleStatus: "INVALID_ARGUMENT",
			forward: func(svc *antigravityupstream.AntigravityGatewayService, c *gin.Context, account *domain.Account) (*domain.ForwardResult, error) {
				return svc.ForwardGemini(context.Background(), c, account, "gemini-3-pro-image", "streamGenerateContent", true, geminiBody, false)
			},
		},
		{
			name: "Forward",
			path: "/v1/messages",
			body: claudeBody,
			forward: func(svc *antigravityupstream.AntigravityGatewayService, c *gin.Context, account *domain.Account) (*domain.ForwardResult, error) {
				return svc.Forward(context.Background(), c, account, claudeBody, false)
			},
		},
		{
			name: "ForwardAsChatCompletions",
			path: "/v1/chat/completions",
			body: chatBody,
			forward: func(svc *antigravityupstream.AntigravityGatewayService, c *gin.Context, account *domain.Account) (*domain.ForwardResult, error) {
				return svc.ForwardAsChatCompletions(context.Background(), c, account, chatBody, nil)
			},
		},
	}
	for _, fw := range forwards {
		t.Run(fw.name+"/disabled group rejects", func(t *testing.T) {
			upstream := &testutil.QueuedHTTPUpstreamStub{}
			svc := newAntigravityCompatService(config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize}, upstream)
			c, rec := testutil.NewAntigravityCompatContext(http.MethodPost, fw.path, fw.body)
			withGeminiImageGateAPIKey(c, &domain.Group{ID: 20, Platform: domain.PlatformAntigravity, AllowImageGeneration: false})

			result, err := fw.forward(svc, c, newAntigravityImageGateAccount())
			require.Error(t, err)
			require.Nil(t, result)
			require.Zero(t, upstream.CallCount)
			requireGeminiImagePermissionError(t, rec, fw.wantGoogleStatus)
		})
		t.Run(fw.name+"/enabled group reaches upstream", func(t *testing.T) {
			upstream := &testutil.QueuedHTTPUpstreamStub{Responses: []*http.Response{testutil.AntigravityCompatSuccessResponse()}}
			svc := newAntigravityCompatService(config.GatewayConfig{MaxLineSize: appbilling.DefaultMaxLineSize}, upstream)
			c, rec := testutil.NewAntigravityCompatContext(http.MethodPost, fw.path, fw.body)
			withGeminiImageGateAPIKey(c, &domain.Group{ID: 21, Platform: domain.PlatformAntigravity, AllowImageGeneration: true})

			_, _ = fw.forward(svc, c, newAntigravityImageGateAccount())
			require.Equal(t, 1, upstream.CallCount)
			require.NotEqual(t, http.StatusBadRequest, rec.Code)
		})
	}
}

func newGeminiImageGateTestService() (*GeminiMessagesCompatService, *geminiCompatHTTPUpstreamStub) {
	stub := &geminiCompatHTTPUpstreamStub{response: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"candidates":[{"content":{"parts":[{"text":"hello"}]}}]}`))}}
	return &GeminiMessagesCompatService{httpUpstream: stub, cfg: &config.Config{}}, stub
}

func geminiImageGateTestAccount(_ string) *domain.Account {
	return &domain.Account{ID: 811, Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "fixture", "base_url": "https://generativelanguage.googleapis.com"}, Concurrency: 1}
}
