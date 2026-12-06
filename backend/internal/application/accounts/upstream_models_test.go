package accounts

import (
	context "context"
	errors "errors"
	io "io"
	http "net/http"
	strings "strings"
	testing "testing"
	time "time"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	config "github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	nilcontract "github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	testutil "github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	require "github.com/stretchr/testify/require"
)

func upstreamModelSyncTestConfig() *config.Config {
	return &config.Config{
		Security: config.SecurityConfig{
			URLAllowlist: config.URLAllowlistConfig{Enabled: false},
		},
	}
}

func grokOAuthModelSyncTestAccount(baseURL string) *domain.Account {
	credentials := map[string]any{
		"access_token":  "oauth-access-token",
		"refresh_token": "oauth-refresh-token",
		"expires_at":    time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
		"sub":           "grok-user-id",
		"email":         "grok-user@example.com",
	}
	if strings.TrimSpace(baseURL) != "" {
		credentials["base_url"] = baseURL
	}
	return &domain.Account{
		ID:          10,
		Platform:    domain.PlatformGrok,
		Type:        domain.AccountTypeOAuth,
		Credentials: credentials,
	}
}

type openAIModelsManifestFetcherStub struct {
	manifest *gatewaycore.CodexModelsManifest
	err      error
	calls    int
}

func (s *openAIModelsManifestFetcherStub) FetchCodexModelsManifest(context.Context, *domain.Account, string, string) (*gatewaycore.CodexModelsManifest, error) {
	s.calls++
	return s.manifest, s.err
}

func TestBuildV1ModelsURL(t *testing.T) {
	t.Parallel()

	require.Equal(t, "https://api.anthropic.com/v1/models", buildV1ModelsURL("https://api.anthropic.com"))
	require.Equal(t, "https://api.anthropic.com/v1/models", buildV1ModelsURL("https://api.anthropic.com/v1"))
	require.Equal(t, "https://api.anthropic.com/v1/models", buildV1ModelsURL("https://api.anthropic.com/v1/models"))
	require.Equal(t, "https://gateway.example.com/antigravity/v1/models", buildV1ModelsURL("https://gateway.example.com/antigravity/"))
}

func TestBuildOpenAIModelsURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		base string
		want string
	}{
		{
			name: "zhipu v4 coding base url",
			base: "https://open.bigmodel.cn/api/coding/paas/v4",
			want: "https://open.bigmodel.cn/api/coding/paas/v4/models",
		},
		{
			name: "openai v1 base url",
			base: "https://api.openai.com/v1",
			want: "https://api.openai.com/v1/models",
		},
		{
			name: "models url unchanged",
			base: "https://api.openai.com/v1/models",
			want: "https://api.openai.com/v1/models",
		},
		{
			name: "host fallback uses v1",
			base: "https://api.openai.com",
			want: "https://api.openai.com/v1/models",
		},
		{
			name: "trailing slash on v4",
			base: "https://open.bigmodel.cn/api/coding/paas/v4/",
			want: "https://open.bigmodel.cn/api/coding/paas/v4/models",
		},
		{
			name: "v2 base url",
			base: "https://gateway.example.com/openai/v2",
			want: "https://gateway.example.com/openai/v2/models",
		},
		{
			name: "v3 base url",
			base: "https://gateway.example.com/openai/v3",
			want: "https://gateway.example.com/openai/v3/models",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.want, gatewayprotocol.BuildOpenAIModelsURL(tt.base))
		})
	}
}

func TestBuildGeminiModelsURL(t *testing.T) {
	t.Parallel()

	require.Equal(t, "https://generativelanguage.googleapis.com/v1beta/models", buildGeminiModelsURL("https://generativelanguage.googleapis.com"))
	require.Equal(t, "https://generativelanguage.googleapis.com/v1beta/models", buildGeminiModelsURL("https://generativelanguage.googleapis.com/v1beta"))
	require.Equal(t, "https://generativelanguage.googleapis.com/v1beta/models", buildGeminiModelsURL("https://generativelanguage.googleapis.com/v1beta/models"))
}

func TestExtractUpstreamModelIDs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
		want []string
	}{
		{
			name: "openai and anthropic data array",
			body: `{"data":[{"id":"claude-sonnet-4-5"},{"id":"gpt-5"},{"id":"gpt-5"},{"id":""}]}`,
			want: []string{"claude-sonnet-4-5", "gpt-5"},
		},
		{
			name: "gemini models array strips prefix",
			body: `{"models":[{"name":"models/gemini-2.5-pro"},{"name":"gemini-2.5-flash"}]}`,
			want: []string{"gemini-2.5-flash", "gemini-2.5-pro"},
		},
		{
			name: "top level array",
			body: `[{"id":"z-model"},{"name":"models/a-model"}]`,
			want: []string{"a-model", "z-model"},
		},
		{
			name: "standard id wins over provider-specific model field",
			body: `{"data":[{"id":"canonical-id","model":"display-model"}]}`,
			want: []string{"canonical-id"},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := extractUpstreamModelIDs([]byte(tt.body))
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestExtractGrokUpstreamModelIDs(t *testing.T) {
	t.Parallel()

	models, err := extractGrokUpstreamModelIDs([]byte(`{"data":[{"id":"display-id","model":"grok-4.5"},{"modelId":"grok-build-0.1"},{"model_id":"grok-composer-2.5-fast"},{"name":"Grok Meta Display Name","_meta":{"model":"grok-meta"}},{"name":"grok-name"},{"id":"grok-safe","_meta":"not-an-object"}]}`))
	require.NoError(t, err)
	require.Equal(t, []string{"grok-4.5", "grok-build-0.1", "grok-composer-2.5-fast", "grok-meta", "grok-name", "grok-safe"}, models)
}

func TestBuildUpstreamModelsRequestsForAPIKeyAccounts(t *testing.T) {
	t.Parallel()

	svc := &AccountTestService{cfg: upstreamModelSyncTestConfig()}
	ctx := context.Background()

	anthropicReq, err := svc.buildAnthropicUpstreamModelsRequest(ctx, &domain.Account{
		Platform: domain.PlatformAnthropic,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "anthropic-key",
			"base_url": "https://anthropic.example.com/v1",
		},
	})
	require.NoError(t, err)
	require.Equal(t, "https://anthropic.example.com/v1/models", anthropicReq.URL.String())
	require.Equal(t, "anthropic-key", anthropicReq.Header.Get("x-api-key"))
	require.Equal(t, "2023-06-01", anthropicReq.Header.Get("anthropic-version"))

	anthropicBearerReq, err := svc.buildAnthropicUpstreamModelsRequest(ctx, &domain.Account{
		Platform: domain.PlatformAnthropic,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "ollama-key",
			"base_url": "https://ollama.com",
		},
		Extra: map[string]any{
			"anthropic_apikey_auth_scheme": domain.AnthropicAPIKeyAuthSchemeAuthorizationBearer,
		},
	})
	require.NoError(t, err)
	require.Equal(t, "https://ollama.com/v1/models", anthropicBearerReq.URL.String())
	require.Equal(t, "Bearer ollama-key", anthropicBearerReq.Header.Get("Authorization"))
	require.Empty(t, anthropicBearerReq.Header.Get("x-api-key"))
	require.Equal(t, "2023-06-01", anthropicBearerReq.Header.Get("anthropic-version"))

	openAIReq, err := svc.buildOpenAIUpstreamModelsRequest(ctx, &domain.Account{
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "openai-key",
			"base_url": "https://openai.example.com",
		},
	})
	require.NoError(t, err)
	require.Equal(t, "https://openai.example.com/v1/models", openAIReq.URL.String())
	require.Equal(t, "Bearer openai-key", openAIReq.Header.Get("Authorization"))

	grokReq, err := svc.buildUpstreamModelsRequest(ctx, &domain.Account{
		Platform: domain.PlatformGrok,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "xai-key",
			"base_url": "https://xai.example.com/v1",
		},
	})
	require.NoError(t, err)
	require.Equal(t, "https://xai.example.com/v1/models", grokReq.URL.String())
	require.Equal(t, "Bearer xai-key", grokReq.Header.Get("Authorization"))

	geminiReq, err := svc.buildGeminiUpstreamModelsRequest(ctx, &domain.Account{
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "gemini-key",
			"base_url": "https://generativelanguage.googleapis.com/v1beta",
		},
	})
	require.NoError(t, err)
	require.Equal(t, "https://generativelanguage.googleapis.com/v1beta/models", geminiReq.URL.String())
	require.Equal(t, "gemini-key", geminiReq.Header.Get("x-goog-api-key"))

	antigravityReq, err := svc.buildAntigravityAPIKeyModelsRequest(ctx, &domain.Account{
		Platform: domain.PlatformAntigravity,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "antigravity-key",
			"base_url": "https://gateway.example.com/antigravity",
		},
	})
	require.NoError(t, err)
	require.Equal(t, "https://gateway.example.com/antigravity/v1/models", antigravityReq.URL.String())
	require.Equal(t, "antigravity-key", antigravityReq.Header.Get("x-api-key"))

	multimodalReq, err := svc.buildUpstreamModelsRequest(ctx, &domain.Account{
		Platform: domain.PlatformMultimodal,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "multimodal-key",
			"base_url": "https://media.example.com",
		},
	})
	require.NoError(t, err)
	require.Equal(t, "https://media.example.com/v1/models", multimodalReq.URL.String())
	require.Equal(t, "Bearer multimodal-key", multimodalReq.Header.Get("Authorization"))
	require.Equal(t, "application/json", multimodalReq.Header.Get("Accept"))
}

func TestBuildMultimodalUpstreamModelsRequestRejectsNonAPIKey(t *testing.T) {
	t.Parallel()

	svc := &AccountTestService{cfg: upstreamModelSyncTestConfig()}
	_, err := svc.buildMultimodalUpstreamModelsRequest(context.Background(), &domain.Account{
		Platform: domain.PlatformMultimodal,
		Type:     domain.AccountTypeOAuth,
	})
	require.Error(t, err)

	var syncErr *openaiupstream.UpstreamModelSyncError
	require.True(t, errors.As(err, &syncErr))
	require.Equal(t, UpstreamModelSyncErrorUnsupported, syncErr.Kind)
}

func TestBuildMultimodalUpstreamModelsRequestRequiresBaseURL(t *testing.T) {
	t.Parallel()

	svc := &AccountTestService{cfg: upstreamModelSyncTestConfig()}
	_, err := svc.buildMultimodalUpstreamModelsRequest(context.Background(), &domain.Account{
		Platform: domain.PlatformMultimodal,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key": "multimodal-key",
		},
	})
	require.Error(t, err)

	var syncErr *openaiupstream.UpstreamModelSyncError
	require.True(t, errors.As(err, &syncErr))
	require.Equal(t, UpstreamModelSyncErrorConfiguration, syncErr.Kind)
}

func TestBuildMultimodalUpstreamModelsRequestRequiresAPIKey(t *testing.T) {
	t.Parallel()

	svc := &AccountTestService{cfg: upstreamModelSyncTestConfig()}
	_, err := svc.buildMultimodalUpstreamModelsRequest(context.Background(), &domain.Account{
		Platform: domain.PlatformMultimodal,
		Type:     domain.AccountTypeAPIKey,
	})
	require.Error(t, err)

	var syncErr *openaiupstream.UpstreamModelSyncError
	require.True(t, errors.As(err, &syncErr))
	require.Equal(t, UpstreamModelSyncErrorConfiguration, syncErr.Kind)
}

func TestBuildUpstreamModelsRequestSupportsGrokOAuth(t *testing.T) {
	t.Parallel()

	svc := &AccountTestService{
		cfg:               upstreamModelSyncTestConfig(),
		grokTokenProvider: nilcontract.Normalize[AccountGrokTokenProvider](grokupstream.NewGrokTokenProvider(nil, nil)),
	}
	req, err := svc.buildUpstreamModelsRequest(context.Background(), grokOAuthModelSyncTestAccount(""))
	require.NoError(t, err)
	require.Equal(t, "https://cli-chat-proxy.grok.com/v1/models", req.URL.String())
	require.Equal(t, "Bearer oauth-access-token", req.Header.Get("Authorization"))
	require.Equal(t, domain.GrokCLIVersion, req.Header.Get("X-Grok-Client-Version"))
	require.Equal(t, "interactive", req.Header.Get("X-Grok-Client-Mode"))
	require.Equal(t, gatewaycore.GrokUpstreamUserAgent, req.Header.Get("User-Agent"))
	require.Equal(t, "grok-user-id", req.Header.Get("X-UserID"))
	require.Equal(t, "grok-user@example.com", req.Header.Get("X-Email"))
	require.NotContains(t, req.Header.Get("Authorization"), "oauth-refresh-token")
}

func TestBuildUpstreamModelsRequestGrokOAuthRequiresTokenProvider(t *testing.T) {
	t.Parallel()

	svc := &AccountTestService{cfg: upstreamModelSyncTestConfig()}
	_, err := svc.buildUpstreamModelsRequest(context.Background(), grokOAuthModelSyncTestAccount(""))
	require.Error(t, err)

	var syncErr *openaiupstream.UpstreamModelSyncError
	require.True(t, errors.As(err, &syncErr))
	require.Equal(t, UpstreamModelSyncErrorConfiguration, syncErr.Kind)
	require.Contains(t, syncErr.SafeMessage(), "token provider")
}

func TestBuildAntigravityAPIKeyModelsRequestRejectsOfficialCloudCodeBase(t *testing.T) {
	t.Parallel()

	svc := &AccountTestService{cfg: upstreamModelSyncTestConfig()}
	_, err := svc.buildAntigravityAPIKeyModelsRequest(context.Background(), &domain.Account{
		Platform: domain.PlatformAntigravity,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "antigravity-key",
			"base_url": "https://cloudcode-pa.googleapis.com",
		},
	})
	require.Error(t, err)

	var syncErr *openaiupstream.UpstreamModelSyncError
	require.True(t, errors.As(err, &syncErr))
	require.Equal(t, UpstreamModelSyncErrorUnsupported, syncErr.Kind)
	require.Contains(t, syncErr.SafeMessage(), "compatible gateway")
}

func TestBuildAnthropicUpstreamModelsRequestRejectsBedrock(t *testing.T) {
	t.Parallel()

	svc := &AccountTestService{cfg: upstreamModelSyncTestConfig()}
	_, err := svc.buildAnthropicUpstreamModelsRequest(context.Background(), &domain.Account{
		Platform: domain.PlatformAnthropic,
		Type:     domain.AccountTypeBedrock,
	})
	require.Error(t, err)

	var syncErr *openaiupstream.UpstreamModelSyncError
	require.True(t, errors.As(err, &syncErr))
	require.Equal(t, UpstreamModelSyncErrorUnsupported, syncErr.Kind)
}

func TestFetchUpstreamSupportedModelsParsesOpenAIResponse(t *testing.T) {
	t.Parallel()

	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"data":[{"id":"gpt-5"},{"id":"gpt-5"},{"name":"o3"}]}`)),
	}}
	svc := &AccountTestService{
		httpUpstream: upstream,
		cfg:          upstreamModelSyncTestConfig(),
	}

	models, err := svc.FetchUpstreamSupportedModels(context.Background(), &domain.Account{
		ID:       7,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "openai-key",
			"base_url": "https://openai.example.com/v1",
		},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"gpt-5", "o3"}, models)
	require.Equal(t, "https://openai.example.com/v1/models", upstream.LastReq.URL.String())
	require.Equal(t, "Bearer openai-key", upstream.LastReq.Header.Get("Authorization"))
}

func TestFetchUpstreamSupportedModelsOpenAIOAuthUsesCodexManifest(t *testing.T) {
	t.Parallel()

	fetcher := &openAIModelsManifestFetcherStub{manifest: &gatewaycore.CodexModelsManifest{
		Body: []byte(`{"models":[{"slug":" z-model "},{"slug":""},{"slug":"a-model"},{"slug":"z-model"},{"slug":"   "}]}`),
	}}
	svc := &AccountTestService{openAIModelsManifest: fetcher}

	models, err := svc.FetchUpstreamSupportedModels(context.Background(), &domain.Account{
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"access_token": "oauth-access-token",
		},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"a-model", "z-model"}, models)
	require.Equal(t, 1, fetcher.calls)
}

func TestFetchUpstreamSupportedModelsOpenAIOAuthSanitizesManifestFailure(t *testing.T) {
	t.Parallel()

	fetcher := &openAIModelsManifestFetcherStub{err: errors.New("upstream leaked SECRET_TOKEN")}
	svc := &AccountTestService{openAIModelsManifest: fetcher}

	_, err := svc.FetchUpstreamSupportedModels(context.Background(), &domain.Account{
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
	})
	require.Error(t, err)

	var syncErr *openaiupstream.UpstreamModelSyncError
	require.ErrorAs(t, err, &syncErr)
	require.Equal(t, UpstreamModelSyncErrorUpstream, syncErr.Kind)
	require.Equal(t, "Failed to request OpenAI models manifest", syncErr.SafeMessage())
	require.NotContains(t, syncErr.SafeMessage(), "SECRET_TOKEN")
}

func TestFetchUpstreamSupportedModelsOpenAIOAuthRejectsUnusableManifest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		manifest *gatewaycore.CodexModelsManifest
	}{
		{name: "missing", manifest: nil},
		{name: "not_modified", manifest: &gatewaycore.CodexModelsManifest{NotModified: true}},
		{name: "invalid_json", manifest: &gatewaycore.CodexModelsManifest{Body: []byte(`{"models":[`)}},
		{name: "empty_models", manifest: &gatewaycore.CodexModelsManifest{Body: []byte(`{"models":[{"slug":"  "}]}`)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fetcher := &openAIModelsManifestFetcherStub{manifest: tt.manifest}
			_, err := (&AccountTestService{openAIModelsManifest: fetcher}).FetchUpstreamSupportedModels(
				context.Background(),
				&domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth},
			)
			require.Error(t, err)
			var syncErr *openaiupstream.UpstreamModelSyncError
			require.ErrorAs(t, err, &syncErr)
			require.Equal(t, UpstreamModelSyncErrorUpstream, syncErr.Kind)
		})
	}
}

func TestFetchUpstreamSupportedModelsOpenAIOAuthRequiresManifestService(t *testing.T) {
	t.Parallel()

	_, err := (&AccountTestService{}).FetchUpstreamSupportedModels(context.Background(), &domain.Account{
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
	})
	require.Error(t, err)

	var syncErr *openaiupstream.UpstreamModelSyncError
	require.ErrorAs(t, err, &syncErr)
	require.Equal(t, UpstreamModelSyncErrorConfiguration, syncErr.Kind)
	require.Equal(t, "OpenAI models manifest service is not configured", syncErr.SafeMessage())
}

func TestFetchUpstreamSupportedModelsParsesGrokAPIKeyResponse(t *testing.T) {
	t.Parallel()

	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"data":[{"id":"grok-4.5"},{"id":"grok-4.5"},{"id":"grok-imagine"}]}`)),
	}}
	svc := &AccountTestService{
		httpUpstream: upstream,
		cfg:          upstreamModelSyncTestConfig(),
	}

	models, err := svc.FetchUpstreamSupportedModels(context.Background(), &domain.Account{
		ID:       9,
		Platform: domain.PlatformGrok,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "xai-key",
			"base_url": "https://xai.example.com/v1",
		},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"grok-4.5", "grok-imagine"}, models)
	require.Equal(t, "https://xai.example.com/v1/models", upstream.LastReq.URL.String())
	require.Equal(t, "Bearer xai-key", upstream.LastReq.Header.Get("Authorization"))
}

func TestFetchUpstreamSupportedModelsParsesGrokOAuthResponse(t *testing.T) {
	t.Parallel()

	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"data":[{"model":"grok-4.5"},{"model":"grok-4.5"},{"modelId":"grok-build-0.1"}]}`)),
	}}
	svc := &AccountTestService{
		httpUpstream:      upstream,
		cfg:               upstreamModelSyncTestConfig(),
		grokTokenProvider: nilcontract.Normalize[AccountGrokTokenProvider](grokupstream.NewGrokTokenProvider(nil, nil)),
	}

	models, err := svc.FetchUpstreamSupportedModels(context.Background(), grokOAuthModelSyncTestAccount(""))
	require.NoError(t, err)
	require.Equal(t, []string{"grok-4.5", "grok-build-0.1"}, models)
	require.Equal(t, "https://cli-chat-proxy.grok.com/v1/models", upstream.LastReq.URL.String())
	require.Equal(t, "Bearer oauth-access-token", upstream.LastReq.Header.Get("Authorization"))
	require.Equal(t, domain.GrokCLIVersion, upstream.LastReq.Header.Get("X-Grok-Client-Version"))
	require.Equal(t, "interactive", upstream.LastReq.Header.Get("X-Grok-Client-Mode"))
	require.Equal(t, "grok-user-id", upstream.LastReq.Header.Get("X-UserID"))
	require.Equal(t, "grok-user@example.com", upstream.LastReq.Header.Get("X-Email"))
}

func TestBuildUpstreamModelsRequestGrokOAuthDoesNotSendIdentityToCustomBase(t *testing.T) {
	t.Parallel()

	svc := &AccountTestService{
		cfg:               upstreamModelSyncTestConfig(),
		grokTokenProvider: nilcontract.Normalize[AccountGrokTokenProvider](grokupstream.NewGrokTokenProvider(nil, nil)),
	}
	req, err := svc.buildUpstreamModelsRequest(context.Background(), grokOAuthModelSyncTestAccount("https://relay.example/v1"))
	require.NoError(t, err)
	require.Equal(t, "https://relay.example/v1/models", req.URL.String())
	require.Empty(t, req.Header.Get("X-UserID"))
	require.Empty(t, req.Header.Get("X-Email"))
}

func TestFetchUpstreamSupportedModelsDoesNotExposeUpstreamBody(t *testing.T) {
	t.Parallel()

	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusBadGateway,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"error":"SECRET_TOKEN should not be exposed"}`)),
	}}
	svc := &AccountTestService{
		httpUpstream: upstream,
		cfg:          upstreamModelSyncTestConfig(),
	}

	_, err := svc.FetchUpstreamSupportedModels(context.Background(), &domain.Account{
		ID:       8,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":  "openai-key",
			"base_url": "https://openai.example.com/v1",
		},
	})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "SECRET_TOKEN")

	var syncErr *openaiupstream.UpstreamModelSyncError
	require.True(t, errors.As(err, &syncErr))
	require.Equal(t, UpstreamModelSyncErrorUpstream, syncErr.Kind)
	require.NotContains(t, syncErr.SafeMessage(), "SECRET_TOKEN")
	require.Contains(t, syncErr.SafeMessage(), "HTTP 502")
}

func TestBuildDeepSeekUpstreamModelsRequestUsesAccountBaseURL(t *testing.T) {
	t.Parallel()

	svc := &AccountTestService{cfg: upstreamModelSyncTestConfig()}
	for baseURL, want := range map[string]string{
		"":                                     domain.DefaultDeepseekBaseURL,
		"https://relay.example.com/":           "https://relay.example.com",
		domain.DefaultDeepseekAnthropicBaseURL: domain.DefaultDeepseekBaseURL,
		"https://relay.example.com/anthropic":  "https://relay.example.com",
	} {
		req, err := svc.buildUpstreamModelsRequest(context.Background(), &domain.Account{
			Platform:    domain.PlatformDeepseek,
			Type:        domain.AccountTypeAPIKey,
			Credentials: map[string]any{"api_key": "ds-key", "base_url": baseURL},
		})
		require.NoError(t, err)
		require.Equal(t, strings.TrimRight(want, "/")+"/v1/models", req.URL.String())
		require.Equal(t, "Bearer ds-key", req.Header.Get("Authorization"))
	}
}
