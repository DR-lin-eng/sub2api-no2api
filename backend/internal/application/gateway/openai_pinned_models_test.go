package gateway

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type pinRepo struct {
	ports.AccountRepository
	accounts []*domain.Account
}

func (r pinRepo) GetByIDs(context.Context, []int64) ([]*domain.Account, error) {
	return r.accounts, nil
}

func (r pinRepo) ListSchedulableByGroupIDAndPlatform(context.Context, int64, string) ([]domain.Account, error) {
	return []domain.Account{*r.accounts[0]}, nil
}

func (r pinRepo) GetByID(_ context.Context, id int64) (*domain.Account, error) {
	for _, a := range r.accounts {
		if a.ID == id {
			return a, nil
		}
	}
	return nil, domain.ErrNoAvailableAccounts
}

func TestPinnedOpenAIModelsSources(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"models":[{"slug":"gpt-6.3-astra","context_window":1050000,"max_context_window":1050000,"display_name":"Astra","instructions":"private"},{"slug":"bad-meta","context_window":-1,"max_context_window":"invalid"}]}`)
	}))
	defer srv.Close()
	previous := chatgptCodexModelsURL
	chatgptCodexModelsURL = srv.URL
	defer func() { chatgptCodexModelsURL = previous }()
	var requests atomic.Int32
	svc := newCodexModelsAPIKeyTestService(&codexModelsHTTPUpstreamStub{do: func(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
		if strings.HasPrefix(req.URL.String(), srv.URL+"?") {
			return srv.Client().Do(req)
		}
		requests.Add(1)
		if req.URL.String() != "https://api.openai.com/v1/models" || req.Header.Get("Originator") != "" {
			t.Errorf("unexpected API key request %v", req.URL)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"gpt-image-2","owned_by":"api-provider"},{"id":"gpt-api"}]}`))}, nil
	}})
	oauth, key := newCodexModelsTestAccount(), newCodexModelsAPIKeyTestAccount("")
	oauth.Extra = map[string]any{"openai_passthrough": true}
	for _, a := range []*domain.Account{oauth, key} {
		a.Status = domain.StatusActive
		a.Schedulable = true
		a.GroupIDs = []int64{45}
	}
	svc.accountRepo = pinRepo{accounts: []*domain.Account{key, oauth}}
	pins := &domain.GroupCodexModelsManifestConfig{Enabled: true, AccountIDs: []int64{1, 2}}
	g := &domain.Group{ID: 45, Platform: domain.PlatformOpenAI, ModelsListConfig: domain.GroupModelsListConfig{Manifest: pins}, AllowImageGeneration: true}
	m, first, err := svc.FetchPinnedModels(t.Context(), g, false, "", "", 1)
	require.NoError(t, err)
	require.Equal(t, int64(1), first)
	require.NotContains(t, string(m.Body), "private")
	require.Equal(t, "gpt-6.3-astra", gjson.GetBytes(m.Body, "data.0.id").Str)
	require.EqualValues(t, 1050000, gjson.GetBytes(m.Body, "data.0.context_window").Int())
	require.EqualValues(t, 1050000, gjson.GetBytes(m.Body, "data.0.max_context_window").Int())
	require.False(t, gjson.GetBytes(m.Body, "data.1.context_window").Exists())
	require.False(t, gjson.GetBytes(m.Body, "data.1.max_context_window").Exists())
	require.Equal(t, "api-provider", gjson.GetBytes(m.Body, `data.#(id=="gpt-image-2").owned_by`).Str)
	require.Contains(t, string(m.Body), "gpt-image-2.6-flare")
	again, _, err := svc.FetchPinnedModels(t.Context(), g, false, "", m.ETag, 1)
	require.NoError(t, err)
	require.True(t, again.NotModified)
	require.EqualValues(t, 1, requests.Load())

	pins.AccountIDs = []int64{1}
	g.AllowImageGeneration = false
	m, _, err = svc.FetchPinnedModels(t.Context(), g, false, "", "", 1)
	require.NoError(t, err)
	require.NotContains(t, string(m.Body), "gpt-image")
	oauth.Extra = nil
	oauth.Credentials["model_mapping"] = map[string]any{"custom-img": "gpt-image-2", "gpt-image-fake": "absent-text", "astra": "gpt-6.3-astra"}
	g.AllowImageGeneration = true
	g.ModelAllowlist = domain.GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"custom-img", "astra", "gpt-image-fake"}}
	m, _, err = svc.FetchPinnedModels(t.Context(), g, false, "", "", 1)
	require.NoError(t, err)
	require.JSONEq(t, `["custom-img","astra"]`, gjson.GetBytes(m.Body, "data.#.id").Raw)
	require.EqualValues(t, 1050000, gjson.GetBytes(m.Body, "data.1.context_window").Int())
	m, _, err = svc.FetchPinnedModels(t.Context(), g, true, "", "", 1)
	require.NoError(t, err)
	require.Equal(t, "astra", gjson.GetBytes(m.Body, "models.0.slug").Str)
	oauth.GroupIDs = nil
	_, _, err = svc.FetchPinnedModels(t.Context(), g, false, "", "", 1)
	require.ErrorIs(t, err, ErrPinnedModelsUnavailable)
	pins.FallbackToScheduler = true
	g.ModelAllowlist = domain.GroupRuntimeModelAllowlist{}
	m, first, err = svc.FetchPinnedModels(t.Context(), g, false, "", "", 1)
	require.NoError(t, err)
	require.Equal(t, key.ID, first)
	require.JSONEq(t, `["gpt-image-2","gpt-api"]`, gjson.GetBytes(m.Body, "data.#.id").Raw)
}

func TestBuildCodexModelsManifestForGroupUsesAnthropicClaudeImageCapabilities(t *testing.T) {
	t.Parallel()

	newAccount := func(id int64, model string, mapping map[string]any, declared []any, modalities []string) domain.Account {
		account := domain.Account{
			ID: id, Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey,
			Credentials: map[string]any{},
		}
		if len(mapping) > 0 {
			account.Credentials["model_mapping"] = mapping
		}
		if declared != nil {
			account.Extra = map[string]any{ImageInputModelsExtraKey: declared}
		}
		if modalities != nil {
			if account.Extra == nil {
				account.Extra = map[string]any{}
			}
			raw, _ := json.Marshal(modalities)
			account.Extra[modelcatalog.ExtraKey] = modelcatalog.Snapshot{Version: 1, Models: map[string]modelcatalog.Descriptor{model: {"input_modalities": raw}}}
		}
		return account
	}

	tests := []struct {
		name       string
		platform   string
		model      string
		accounts   []domain.Account
		modalities []any
	}{
		{
			name: "native Anthropic Claude model", platform: domain.PlatformAnthropic,
			model:      "claude-sonnet-5-5",
			accounts:   []domain.Account{newAccount(1, "claude-sonnet-5-5", nil, nil, nil)},
			modalities: []any{"text", "image"},
		},
		{
			name: "composite Claude alias mapped to Anthropic", platform: domain.PlatformComposite,
			model:      "reasoning-alias",
			accounts:   []domain.Account{newAccount(2, "claude-opus-4-8", map[string]any{"reasoning-alias": "claude-opus-4-8"}, nil, nil)},
			modalities: []any{"text", "image"},
		},
		{
			name: "third-party Anthropic-compatible model", platform: domain.PlatformAnthropic,
			model:      "company-coding-model",
			accounts:   []domain.Account{newAccount(3, "company-coding-model", nil, nil, nil)},
			modalities: []any{"text"},
		},
		{
			name: "declared third-party multimodal model", platform: domain.PlatformAnthropic,
			model:      "company-vision-model",
			accounts:   []domain.Account{newAccount(4, "company-vision-model", nil, []any{"company-vision-model"}, nil)},
			modalities: []any{"text", "image"},
		},
		{
			name: "synced text-only metadata overrides the Claude fallback", platform: domain.PlatformAnthropic,
			model:      "claude-sonnet-5-5",
			accounts:   []domain.Account{newAccount(5, "claude-sonnet-5-5", nil, nil, []string{"text"})},
			modalities: []any{"text"},
		},
		{
			name: "synced multimodal metadata for a third-party model", platform: domain.PlatformAnthropic,
			model:      "company-vision-model",
			accounts:   []domain.Account{newAccount(6, "company-vision-model", nil, nil, []string{"text", "image"})},
			modalities: []any{"text", "image"},
		},
		{
			name: "declaration overrides synced text-only metadata", platform: domain.PlatformAnthropic,
			model:      "company-vision-model",
			accounts:   []domain.Account{newAccount(9, "company-vision-model", nil, []any{"company-vision-model"}, []string{"text"})},
			modalities: []any{"text", "image"},
		},
		{
			name: "audio modality from synced metadata is removed", platform: domain.PlatformAnthropic,
			model:      "claude-sonnet-5-5",
			accounts:   []domain.Account{newAccount(10, "claude-sonnet-5-5", nil, nil, []string{"text", "image", "audio"})},
			modalities: []any{"text", "image"},
		},
		{
			name: "Bedrock US profile mapped from public Claude name", platform: domain.PlatformAnthropic,
			model:      "claude-sonnet-4-6",
			accounts:   []domain.Account{newAccount(11, "us.anthropic.claude-sonnet-4-6", map[string]any{"claude-sonnet-4-6": "us.anthropic.claude-sonnet-4-6"}, nil, nil)},
			modalities: []any{"text", "image"},
		},
		{
			name: "Bedrock global profile mapped from public Claude name", platform: domain.PlatformAnthropic,
			model:      "claude-sonnet-5-5",
			accounts:   []domain.Account{newAccount(12, "global.anthropic.claude-sonnet-5-5", map[string]any{"claude-sonnet-5-5": "global.anthropic.claude-sonnet-5-5"}, nil, nil)},
			modalities: []any{"text", "image"},
		},
		{
			name: "Bedrock profile with non-Claude model stays text only", platform: domain.PlatformAnthropic,
			model:      "claude-sonnet-4-6",
			accounts:   []domain.Account{newAccount(13, "us.amazon.nova-pro-v1:0", map[string]any{"claude-sonnet-4-6": "us.amazon.nova-pro-v1:0"}, nil, nil)},
			modalities: []any{"text"},
		},
		{
			name: "provider-qualified non-Claude mapping stays text only", platform: domain.PlatformAnthropic,
			model:      "company-coding-model",
			accounts:   []domain.Account{newAccount(14, "anthropic/company-coding-model", map[string]any{"company-coding-model": "anthropic/company-coding-model"}, nil, nil)},
			modalities: []any{"text"},
		},
		{
			name: "claude alias for non-Claude mapping stays text only", platform: domain.PlatformAnthropic,
			model:      "company-coding-model",
			accounts:   []domain.Account{newAccount(15, "claude/company-coding-model", map[string]any{"company-coding-model": "claude/company-coding-model"}, nil, nil)},
			modalities: []any{"text"},
		},
		{
			name: "provider-qualified Claude mapping advertises image input", platform: domain.PlatformAnthropic,
			model:      "claude-sonnet-4-6",
			accounts:   []domain.Account{newAccount(16, "anthropic/claude-sonnet-4-6", map[string]any{"claude-sonnet-4-6": "anthropic/claude-sonnet-4-6"}, nil, nil)},
			modalities: []any{"text", "image"},
		},
		{
			name: "mixed pool keeps text only", platform: domain.PlatformAnthropic,
			model: "claude-sonnet-5-5",
			accounts: []domain.Account{
				newAccount(7, "claude-sonnet-5-5", nil, nil, nil),
				newAccount(8, "claude-sonnet-5-5", nil, nil, []string{"text"}),
			},
			modalities: []any{"text"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newCodexFallbackTestService(tt.accounts)
			group := &domain.Group{ID: 800, Platform: tt.platform}
			manifest, err := svc.ClaudeGroupCatalog(t.Context(), group, []string{tt.model}, "")
			require.NoError(t, err)
			require.NotNil(t, manifest)
			require.Equal(t, tt.modalities, gjson.GetBytes(manifest.Body, "models.0.input_modalities").Value())
			require.Equal(t, tt.model, gjson.GetBytes(manifest.Body, "models.0.slug").Str)
		})
	}
}

func TestChannelModelFilterPinnedAndCodexETag(t *testing.T) {
	ctx := context.Background()
	a := newCodexModelsAPIKeyTestAccount("https://models.example/v1")
	a.Status, a.Schedulable, a.GroupIDs = domain.StatusActive, true, []int64{10}
	svc := newCodexModelsAPIKeyTestService(&codexModelsHTTPUpstreamStub{do: func(*http.Request, string, int64, int) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"public","extra":true},{"id":"other"}]}`))}, nil
	}})
	svc.accountRepo = pinRepo{accounts: []*domain.Account{a}}
	g := &domain.Group{ID: 10, Platform: domain.PlatformOpenAI, ModelsListConfig: domain.GroupModelsListConfig{Manifest: &domain.GroupCodexModelsManifestConfig{Enabled: true, AccountIDs: []int64{a.ID}}}}
	initial, _, err := svc.FetchPinnedModels(ctx, g, false, "", "", 1)
	require.NoError(t, err)
	require.Contains(t, string(initial.Body), "other")
	fixture := testutil.NewChannelFixture()
	fixture.GroupPlatform[10] = g.Platform
	fixture.ChannelByGroupID[10] = &domain.Channel{ID: 1, Status: domain.StatusActive, GroupIDs: []int64{10}, RestrictModels: true, ModelPricing: []domain.ChannelModelPricing{{Platform: g.Platform, Models: []string{"public"}}}}
	svc.channelService = routing.NewChannelService(fixture.Repository(), nil, nil, nil)
	filtered, _, err := svc.FetchPinnedModels(ctx, g, false, "", initial.ETag, 1)
	require.NoError(t, err)
	require.False(t, filtered.NotModified)
	require.NotEqual(t, initial.ETag, filtered.ETag)
	require.JSONEq(t, `["public"]`, gjson.GetBytes(filtered.Body, "data.#.id").Raw)
	again, _, err := svc.FetchPinnedModels(ctx, g, false, "", filtered.ETag, 1)
	require.NoError(t, err)
	require.True(t, again.NotModified)
	manifest, err := FilterCodexCatalog([]byte(`{"models":[{"slug":"public","extra":true},{"slug":"other"}],"metadata":{"version":1}}`), svc.CodexChannelModelFilter(ctx, g, nil), "")
	require.NoError(t, err)
	require.JSONEq(t, `{"models":[{"slug":"public","extra":true}],"metadata":{"version":1}}`, string(manifest.Body))
}
