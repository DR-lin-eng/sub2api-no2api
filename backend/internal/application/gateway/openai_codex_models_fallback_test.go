package gateway

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type codexFallbackAccountRepo struct {
	ports.AccountRepository
	accounts []domain.Account
}

func (r codexFallbackAccountRepo) ListSchedulableByGroupID(context.Context, int64) ([]domain.Account, error) {
	return append([]domain.Account(nil), r.accounts...), nil
}

func (r codexFallbackAccountRepo) ListModelAvailabilityCandidates(context.Context, *int64, []string, bool) ([]domain.Account, error) {
	return append([]domain.Account(nil), r.accounts...), nil
}

func newCodexFallbackTestService(accounts []domain.Account) *OpenAIGatewayService {
	return NewOpenAIGatewayService(
		codexFallbackAccountRepo{accounts: accounts},
		nil, nil, nil, nil, nil, nil,
		nil, // cfg
		nil, nil, nil, nil, nil,
		nil, // httpUpstream
		nil, nil, nil, nil, nil, nil, nil, nil,
	)
}

func codexFallbackManifestSlugs(t *testing.T, manifest *CodexModelsManifest) []string {
	t.Helper()
	require.NotNil(t, manifest)
	var envelope struct {
		Models []struct {
			Slug string `json:"slug"`
		} `json:"models"`
	}
	require.NoError(t, json.Unmarshal(manifest.Body, &envelope))
	slugs := make([]string, 0, len(envelope.Models))
	for _, model := range envelope.Models {
		slugs = append(slugs, model.Slug)
	}
	return slugs
}

func newCodexFallbackAPIKeyAccount(mapping map[string]any) domain.Account {
	credentials := map[string]any{
		"api_key":  "sk-fallback",
		"base_url": "https://upstream.example/v1",
	}
	if len(mapping) > 0 {
		credentials["model_mapping"] = mapping
	}
	return domain.Account{
		ID:          1,
		Name:        "fallback-upstream",
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeAPIKey,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 1,
		Credentials: credentials,
	}
}

func TestBuildLocalCodexModelsFallbackManifestAllowlistStaysWithinServableModels(t *testing.T) {
	accounts := []domain.Account{
		newCodexFallbackAPIKeyAccount(map[string]any{"mapped-alias": "upstream-model"}),
	}
	group := &domain.Group{ID: 7, Platform: domain.PlatformOpenAI}
	group.ModelAllowlist = domain.GroupRuntimeModelAllowlist{
		Enabled: true,
		Models:  []string{"gpt-5.6-luna", "*", "gpt-6.2-sol", "gpt-5.6-luna"},
	}

	manifest, configured, err := newCodexFallbackTestService(accounts).
		BuildLocalCodexModelsFallbackManifest(context.Background(), group, "")

	require.NoError(t, err)
	require.True(t, configured)
	// Like /v1/models, the allowlist only lists models the group accounts can
	// serve; the mapping-restricted account cannot serve the concrete entries.
	require.Equal(t, []string{"mapped-alias"}, codexFallbackManifestSlugs(t, manifest))
}

func TestBuildLocalCodexModelsFallbackManifestWildcardOnlyAllowlistStaysWithinAllowlist(t *testing.T) {
	accounts := []domain.Account{
		newCodexFallbackAPIKeyAccount(map[string]any{"gpt-5.5-custom": "upstream-model", "other-alias": "upstream-model"}),
	}
	group := &domain.Group{ID: 7, Platform: domain.PlatformOpenAI}
	group.ModelAllowlist = domain.GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"gpt-5.5*"}}

	manifest, configured, err := newCodexFallbackTestService(accounts).
		BuildLocalCodexModelsFallbackManifest(context.Background(), group, "")

	require.NoError(t, err)
	require.True(t, configured)
	// The only account is restricted to its mapping, so the default catalog is
	// not a candidate: advertising gpt-5.5 would offer a model it cannot serve.
	require.Equal(t, []string{"gpt-5.5-custom"}, codexFallbackManifestSlugs(t, manifest))
}

func TestBuildLocalCodexModelsFallbackManifestWildcardOnlyAllowlistExpandsDefaultCatalog(t *testing.T) {
	accounts := []domain.Account{newCodexFallbackAPIKeyAccount(nil)}
	group := &domain.Group{ID: 7, Platform: domain.PlatformOpenAI}
	group.ModelAllowlist = domain.GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"gpt-5.5*"}}

	manifest, configured, err := newCodexFallbackTestService(accounts).
		BuildLocalCodexModelsFallbackManifest(context.Background(), group, "")

	require.NoError(t, err)
	require.True(t, configured)
	slugs := codexFallbackManifestSlugs(t, manifest)
	require.Contains(t, slugs, "gpt-5.5")
	for _, slug := range slugs {
		require.True(t, group.ModelAllowlist.Allows(slug), "fallback must not advertise %q outside the allowlist", slug)
	}
	require.NotContains(t, slugs, "gpt-5.6-sol")
}

func TestBuildLocalCodexModelsFallbackManifestWildcardOnlyAllowlistWithoutMatchKeepsUpstreamError(t *testing.T) {
	accounts := []domain.Account{newCodexFallbackAPIKeyAccount(map[string]any{"alias-a": "target-a"})}
	group := &domain.Group{ID: 7, Platform: domain.PlatformOpenAI}
	group.ModelAllowlist = domain.GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"no-such-family-*"}}

	manifest, configured, err := newCodexFallbackTestService(accounts).
		BuildLocalCodexModelsFallbackManifest(context.Background(), group, "")

	require.NoError(t, err)
	require.False(t, configured)
	require.Nil(t, manifest)
}

func TestBuildLocalCodexModelsFallbackManifestUsesAccountModelMapping(t *testing.T) {
	accounts := []domain.Account{
		newCodexFallbackAPIKeyAccount(map[string]any{"alias-b": "target-b", "alias-a": "target-a"}),
	}
	group := &domain.Group{ID: 7, Platform: domain.PlatformOpenAI}

	manifest, configured, err := newCodexFallbackTestService(accounts).
		BuildLocalCodexModelsFallbackManifest(context.Background(), group, "")

	require.NoError(t, err)
	require.True(t, configured)
	require.Equal(t, []string{"alias-a", "alias-b"}, codexFallbackManifestSlugs(t, manifest))
}

func TestBuildLocalCodexModelsFallbackManifestUsesDefaultModels(t *testing.T) {
	accounts := []domain.Account{newCodexFallbackAPIKeyAccount(nil)}
	group := &domain.Group{ID: 7, Platform: domain.PlatformOpenAI}

	manifest, configured, err := newCodexFallbackTestService(accounts).
		BuildLocalCodexModelsFallbackManifest(context.Background(), group, "")

	require.NoError(t, err)
	require.True(t, configured)
	slugs := codexFallbackManifestSlugs(t, manifest)
	require.Contains(t, slugs, "gpt-5.6-sol")
	// Dedicated media models cannot be advertised in a Codex manifest.
	require.NotContains(t, slugs, "gpt-image-2")
}

func TestBuildLocalCodexModelsFallbackManifestFiltersRetiredModels(t *testing.T) {
	accounts := []domain.Account{{
		ID:          1,
		Name:        "fallback-oauth",
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 1,
		Credentials: map[string]any{"access_token": "token"},
	}}
	group := &domain.Group{ID: 7, Platform: domain.PlatformOpenAI}

	manifest, configured, err := newCodexFallbackTestService(accounts).
		BuildLocalCodexModelsFallbackManifest(context.Background(), group, "")

	require.NoError(t, err)
	require.True(t, configured)
	slugs := codexFallbackManifestSlugs(t, manifest)
	require.Contains(t, slugs, "gpt-5.6-sol")
	require.NotContains(t, slugs, "gpt-5.5")
}

func TestBuildLocalCodexModelsFallbackManifestEmptyLocalList(t *testing.T) {
	accounts := []domain.Account{newCodexFallbackAPIKeyAccount(nil)}
	group := &domain.Group{ID: 7, Platform: domain.PlatformOpenAI}
	group.ModelAllowlist = domain.GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"gpt-image-2"}}

	manifest, configured, err := newCodexFallbackTestService(accounts).
		BuildLocalCodexModelsFallbackManifest(context.Background(), group, "")

	require.NoError(t, err)
	require.False(t, configured)
	require.Nil(t, manifest)
}

func TestBuildLocalCodexModelsFallbackManifestSupportsETagRevalidation(t *testing.T) {
	accounts := []domain.Account{newCodexFallbackAPIKeyAccount(nil)}
	group := &domain.Group{ID: 7, Platform: domain.PlatformOpenAI}
	service := newCodexFallbackTestService(accounts)

	first, configured, err := service.BuildLocalCodexModelsFallbackManifest(context.Background(), group, "")
	require.NoError(t, err)
	require.True(t, configured)
	require.NotEmpty(t, first.ETag)

	second, configured, err := service.BuildLocalCodexModelsFallbackManifest(context.Background(), group, first.ETag)
	require.NoError(t, err)
	require.True(t, configured)
	require.True(t, second.NotModified)
	require.Nil(t, second.Body)
	require.Equal(t, first.ETag, second.ETag)
}

func TestBuildLocalCodexModelsFallbackManifestWildcardMappingExpandsConcreteAllowlist(t *testing.T) {
	accounts := []domain.Account{newCodexFallbackAPIKeyAccount(map[string]any{"gpt-5.5*": "upstream-model"})}
	group := &domain.Group{ID: 7, Platform: domain.PlatformOpenAI}
	group.ModelAllowlist = domain.GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"gpt-5.5", "gpt-5.5-pro", "gpt-4.1"}}

	manifest, configured, err := newCodexFallbackTestService(accounts).
		BuildLocalCodexModelsFallbackManifest(context.Background(), group, "")

	require.NoError(t, err)
	require.True(t, configured)
	require.Equal(t, []string{"gpt-5.5", "gpt-5.5-pro"}, codexFallbackManifestSlugs(t, manifest))
}

func TestBuildLocalCodexModelsFallbackManifestWildcardMappingWithoutAllowlistIsEmpty(t *testing.T) {
	accounts := []domain.Account{newCodexFallbackAPIKeyAccount(map[string]any{"gpt-5.5*": "upstream-model"})}
	group := &domain.Group{ID: 7, Platform: domain.PlatformOpenAI}

	manifest, configured, err := newCodexFallbackTestService(accounts).
		BuildLocalCodexModelsFallbackManifest(context.Background(), group, "")

	require.NoError(t, err)
	require.False(t, configured)
	require.Nil(t, manifest)
}

func TestBuildLocalCodexModelsFallbackManifestGPT63Capabilities(t *testing.T) {
	const model = "gpt-6.3-astra"
	for _, tc := range []struct {
		name      string
		baseURL   string
		wantAudio bool
	}{
		{name: "custom relay is conservative", baseURL: "https://relay.example/v1"},
		{name: "official Responses account advertises audio", baseURL: "https://api.openai.com/v1", wantAudio: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := newCodexFallbackAPIKeyAccount(map[string]any{model: model})
			account.Credentials["base_url"] = tc.baseURL
			group := &domain.Group{ID: 7, Platform: domain.PlatformOpenAI}
			manifest, configured, err := newCodexFallbackTestService([]domain.Account{account}).
				BuildLocalCodexModelsFallbackManifest(context.Background(), group, "")
			require.NoError(t, err)
			require.True(t, configured)
			require.Equal(t, []string{model}, codexFallbackManifestSlugs(t, manifest))
			require.Equal(t, "1", gjson.GetBytes(manifest.Body, "models.0.priority").Raw)
			if tc.wantAudio {
				require.Equal(t, `["text","image","audio"]`, gjson.GetBytes(manifest.Body, "models.0.input_modalities").Raw)
			} else {
				require.Equal(t, `["text","image"]`, gjson.GetBytes(manifest.Body, "models.0.input_modalities").Raw)
			}
			require.Contains(t, gjson.GetBytes(manifest.Body, "models.0.supported_reasoning_levels").Raw, "persistent")
		})
	}
}

func TestCodexMiniMaxImageModalities(t *testing.T) {
	const alias = "vision-alias"
	apiKey := func(id int64, model, base string) domain.Account {
		return domain.Account{ID: id, Platform: domain.PlatformMiniMax, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
			"api_protocol": domain.APIProtocolResponses, "base_url": base,
			"model_mapping": map[string]any{alias: model},
		}}
	}
	official := apiKey(1, "MiniMax-M4", "")
	compatible := apiKey(2, "MiniMax-M4", "https://relay.example/v1")
	declared := apiKey(3, "local-model", "https://relay.example/v1")
	declared.Extra = map[string]any{ImageInputModelsExtraKey: []any{"LOCAL-MODEL"}}
	synced := apiKey(4, "local-model", "https://relay.example/v1")
	synced.Extra = map[string]any{modelcatalog.ExtraKey: modelcatalog.Snapshot{Version: 1, Models: map[string]modelcatalog.Descriptor{"local-model": {"input_modalities": json.RawMessage(`["text", "image"]`)}}}}
	textOnly := apiKey(5, "MiniMax-M4", "")
	textOnly.Extra = map[string]any{modelcatalog.ExtraKey: modelcatalog.Snapshot{Version: 1, Models: map[string]modelcatalog.Descriptor{"MiniMax-M4": {"input_modalities": json.RawMessage(`["text"]`)}}}}
	adaptive := apiKey(6, "MiniMax-M4", "")
	adaptive.Credentials["api_protocol"] = domain.APIProtocolAdaptive
	adaptive.Credentials["api_base_urls"] = map[string]any{domain.APIProtocolResponses: "https://relay.example/v1"}
	openAI := apiKey(7, "MiniMax-M4", "https://api.minimax.io/v1")
	openAI.Platform = domain.PlatformOpenAI
	for _, tc := range []struct {
		name     string
		accounts []domain.Account
		image    bool
	}{
		{"default mainland M4", []domain.Account{official}, true},
		{"mainland M3", []domain.Account{apiKey(1, "MiniMax-M3", "https://api.minimax.cn/v1/")}, true},
		{"international Flash", []domain.Account{apiKey(1, "MiniMax-M3.1-Flash", "https://api.minimax.io/v1")}, true},
		{"US highspeed", []domain.Account{apiKey(1, "MiniMax-M4-Highspeed", "https://api-us.minimax.io/v1")}, true},
		{"official URL via OpenAI-compatible group", []domain.Account{openAI}, true},
		{"older text model", []domain.Account{apiKey(1, "MiniMax-M2.7", "")}, false},
		{"unknown variant", []domain.Account{apiKey(1, "MiniMax-M4-custom", "")}, false},
		{"custom endpoint", []domain.Account{compatible}, false},
		{"unrelated lookalike host", []domain.Account{apiKey(1, "MiniMax-M4", "https://api.minimax.io.example/v1")}, false},
		{"custom adaptive Responses endpoint", []domain.Account{adaptive}, false},
		{"synced text only", []domain.Account{textOnly}, false},
		{"synced image", []domain.Account{synced}, true},
		{"explicit account override", []domain.Account{declared}, true},
		{"mixed capabilities", []domain.Account{official, compatible}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newCodexFallbackTestService(tc.accounts)
			platforms := []string{tc.accounts[0].Platform}
			if !tc.accounts[0].IsOpenAI() {
				platforms = append(platforms, domain.PlatformComposite)
			}
			for _, platform := range platforms {
				group := &domain.Group{ID: 122, Platform: platform}
				var manifest *CodexModelsManifest
				var err error
				if tc.accounts[0].IsOpenAI() {
					manifest, _, err = svc.BuildLocalCodexModelsFallbackManifest(t.Context(), group, "")
				} else {
					manifest, err = svc.ClaudeGroupCatalog(t.Context(), group, nil, "")
				}
				require.NoError(t, err)
				require.NotNil(t, manifest)
				raw := manifest.Body
				require.Equal(t, alias, gjson.GetBytes(raw, "models.0.slug").Str)
				expected := `["text"]`
				if tc.image {
					expected = `["text","image"]`
				}
				require.JSONEq(t, expected, gjson.GetBytes(raw, "models.0.input_modalities").Raw)
			}
		})
	}
}
