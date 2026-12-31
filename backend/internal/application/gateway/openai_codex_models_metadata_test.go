package gateway

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func catalogMetadataFixture(t *testing.T, context int) *modelcatalog.Snapshot {
	t.Helper()
	raw, _ := json.Marshal(context)
	c := &modelcatalog.Catalog{Models: []string{"gpt-6.1-sol"}, Metadata: map[string]modelcatalog.Descriptor{"gpt-6.1-sol": {"context_window": raw, "supports_reasoning": json.RawMessage(`false`), "input_modalities": json.RawMessage(`[]`)}}}
	snapshot, err := c.Snapshot("fixture", time.Now())
	require.NoError(t, err)
	return snapshot
}

func TestCodexCatalogMetadataPrecedenceIsolationAndETag(t *testing.T) {
	account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"alias": "gpt-6.1-sol"}}, Extra: map[string]any{modelcatalog.ExtraKey: catalogMetadataFixture(t, 600000)}}
	manifest := &CodexModelsManifest{Body: []byte(`{"unknown":"preserved","models":[{"slug":"gpt-6.1-sol","max_output_tokens":32768}]}`), ETag: `"upstream"`}
	original := append([]byte(nil), manifest.Body...)
	projected, err := ProjectCodexModelsManifestForAccount(manifest, account, &domain.Group{}, "")
	require.NoError(t, err)
	require.Equal(t, int64(600000), gjson.GetBytes(projected.Body, "models.0.context_window").Int())
	require.Equal(t, "alias", gjson.GetBytes(projected.Body, "models.0.slug").String())
	require.Equal(t, "[]", gjson.GetBytes(projected.Body, "models.0.input_modalities").Raw)
	require.False(t, gjson.GetBytes(projected.Body, "models.0.supports_reasoning").Bool())
	require.Equal(t, "preserved", gjson.GetBytes(projected.Body, "unknown").String())
	require.Equal(t, original, manifest.Body)
	conditional, err := ProjectCodexModelsManifestForAccount(manifest, account, &domain.Group{}, projected.ETag)
	require.NoError(t, err)
	require.True(t, conditional.NotModified)
	other := *account
	other.ID = 2
	other.Extra = map[string]any{modelcatalog.ExtraKey: catalogMetadataFixture(t, 700000)}
	second, err := ProjectCodexModelsManifestForAccount(manifest, &other, &domain.Group{}, projected.ETag)
	require.NoError(t, err)
	require.False(t, second.NotModified)
	require.NotEqual(t, projected.ETag, second.ETag)
	require.Equal(t, int64(700000), gjson.GetBytes(second.Body, "models.0.context_window").Int())
	manifest.Body = []byte(`{"models":[{"slug":"gpt-6.1-sol","context_window":777777,"supports_reasoning":false,"input_modalities":[]}]}`)
	projected, err = ProjectCodexModelsManifestForAccount(manifest, account, &domain.Group{}, "")
	require.NoError(t, err)
	require.Equal(t, int64(777777), gjson.GetBytes(projected.Body, "models.0.context_window").Int())
	account.Extra["model_metadata_overrides"] = map[string]any{"alias": map[string]any{"context_window": 800000}}
	projected, err = ProjectCodexModelsManifestForAccount(manifest, account, &domain.Group{}, "")
	require.NoError(t, err)
	require.Equal(t, int64(800000), gjson.GetBytes(projected.Body, "models.0.context_window").Int())
}

func TestCodexStandardListMetadataAndKnownFallback(t *testing.T) {
	body := ConvertOpenAIModelListToCodexManifest([]byte(`{"data":[{"id":"gpt-6.1-sol","context_window":777777,"max_output_tokens":32768,"supports_reasoning":false,"input_modalities":[]},{"id":"gpt-6.1-sol-2026-10-01"}]}`))
	require.Equal(t, int64(777777), gjson.GetBytes(body, "models.0.context_window").Int())
	require.Equal(t, int64(32768), gjson.GetBytes(body, "models.0.max_output_tokens").Int())
	require.Equal(t, "[]", gjson.GetBytes(body, "models.0.input_modalities").Raw)
	require.Equal(t, int64(500000), gjson.GetBytes(body, "models.1.context_window").Int())
}

func BenchmarkCodexCatalogProjection(b *testing.B) {
	account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Extra: map[string]any{}}
	manifest := &CodexModelsManifest{Body: []byte(`{"models":[{"slug":"gpt-6.1-sol","context_window":777777,"input_modalities":[]}]}`)}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ProjectCodexModelsManifestForAccount(manifest, account, &domain.Group{}, ""); err != nil {
			b.Fatal(err)
		}
	}
}

func TestCodexCachedAdjustmentsDoNotOverrideStoredExplicitCapabilities(t *testing.T) {
	account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Extra: map[string]any{modelcatalog.ExtraKey: catalogMetadataFixture(t, 600000)}}
	raw := []byte(`{"models":[{"slug":"gpt-6.1-sol"}]}`)
	adjusted, err := adjustAPIKeyCodexModelsManifest(raw, nil)
	require.NoError(t, err)
	manifest := &CodexModelsManifest{Body: adjusted, rawBody: raw, apiKeyUpstream: true}
	projected, err := ProjectCodexModelsManifestForAccount(manifest, account, &domain.Group{}, "")
	require.NoError(t, err)
	require.Equal(t, "[]", gjson.GetBytes(projected.Body, "models.0.input_modalities").Raw)
	require.Equal(t, int64(600000), gjson.GetBytes(projected.Body, "models.0.context_window").Int())
}

func TestGPT63CodexMetadataProjection(t *testing.T) {
	const model = "gpt-6.3-astra"
	fallback := CodexKnownModelFallback(model)
	require.Equal(t, "1", string(fallback["priority"]))
	require.Contains(t, string(fallback["supported_reasoning_levels"]), "persistent")
	require.Equal(t, "priority", gjson.GetBytes(fallback["service_tiers"], "0.id").String())
	require.NotContains(t, string(fallback["service_tiers"]), "ultrafast")

	storedAudio := map[string]any{
		"version": modelcatalog.Version,
		"models": map[string]any{
			model: map[string]any{"input_modalities": []string{"text", "image", "audio"}},
		},
	}
	tests := []struct {
		name       string
		account    *domain.Account
		modalities string
	}{
		{name: "OAuth keeps official audio", account: &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}, modalities: `["text","image","audio"]`},
		{name: "official API key keeps Responses audio", account: &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://api.openai.com/v1"}}, modalities: `["text","image","audio"]`},
		{name: "custom relay does not claim undeclared audio", account: &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://relay.example/v1"}}, modalities: `["text","image"]`},
		{name: "custom relay keeps declared audio", account: &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://relay.example/v1"}, Extra: map[string]any{modelcatalog.ExtraKey: storedAudio}}, modalities: `["text","image","audio"]`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body, err := EnrichCodexModelsManifest([]byte(`{"models":[{"slug":"gpt-6.3-astra"}]}`), tc.account)
			require.NoError(t, err)
			require.JSONEq(t, tc.modalities, gjson.GetBytes(body, "models.0.input_modalities").Raw)
			require.Equal(t, "1", gjson.GetBytes(body, "models.0.priority").Raw)
			require.Equal(t, "persistent", gjson.GetBytes(body, "models.0.supported_reasoning_levels.6.effort").String())
			require.Contains(t, gjson.GetBytes(body, "models.0.model_messages.instructions_template").String(), "You are Codex")
			require.Contains(t, gjson.GetBytes(body, "models.0.service_tiers").Raw, "priority")
			require.NotContains(t, gjson.GetBytes(body, "models.0.service_tiers").Raw, "ultrafast")
		})
	}

	t.Run("mapped public alias inherits target metadata", func(t *testing.T) {
		account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
			"base_url":      "https://relay.example/v1",
			"model_mapping": map[string]any{"public": model},
		}}
		body, err := EnrichCodexModelsManifest([]byte(`{"models":[{"slug":"public"}]}`), account)
		require.NoError(t, err)
		require.Equal(t, "public", gjson.GetBytes(body, "models.0.slug").String())
		require.Equal(t, "1", gjson.GetBytes(body, "models.0.priority").Raw)
		require.Equal(t, `["text","image"]`, gjson.GetBytes(body, "models.0.input_modalities").Raw)
		require.Contains(t, gjson.GetBytes(body, "models.0.model_messages.instructions_template").String(), "You are Codex")
	})
}

func TestGeneratedCodexCatalogBaseInstructions(t *testing.T) {
	body, err := buildLocalCodexModelsManifestBody([]string{"custom-model", "gpt-5.5", "gpt-6.2-astra", "gpt-6.3-astra"}, nil)
	require.NoError(t, err)
	models := gjson.GetBytes(body, "models").Array()
	require.Len(t, models, 4)
	for _, item := range models {
		require.NotEmpty(t, item.Get("base_instructions").Str)
		require.Equal(t, item.Get("model_messages.instructions_template").Str, item.Get("base_instructions").Str)
	}
	require.NotContains(t, models[0].Get("base_instructions").Str, "GPT-")
	require.NotEqual(t, models[0].Get("base_instructions").Str, models[1].Get("base_instructions").Str)
	for _, tt := range []struct{ fields, want string }{
		{`"model_messages":{"instructions_template":"provider template","tools":true}`, "provider template"},
		{`"base_instructions":"explicit","model_messages":{"instructions_template":"new","tools":true}`, "explicit"},
	} {
		raw := []byte(`{"models":[{"slug":"gpt-6.2-astra",` + tt.fields + `}]}`)
		out, err := EnrichCodexModelsManifest(raw, nil)
		require.NoError(t, err)
		require.Equal(t, tt.want, gjson.GetBytes(out, "models.0.base_instructions").Str)
		require.True(t, gjson.GetBytes(out, "models.0.model_messages.tools").Bool())
	}
}

func TestLargeGeneratedCodexCatalogStaysBounded(t *testing.T) {
	ids := make([]string, modelcatalog.MaxModels)
	for i := range ids {
		ids[i] = fmt.Sprintf("team-%d/gpt-5.5", i)
	}
	data, err := buildLocalCodexModelsManifestBody(ids, nil)
	require.NoError(t, err)
	require.Less(t, len(data), modelcatalog.MaxBodyBytes)
	require.Equal(t, int64(len(ids)), gjson.GetBytes(data, "models.#").Int())
	require.NotEmpty(t, gjson.GetBytes(data, "models.0.base_instructions").Str)
}
