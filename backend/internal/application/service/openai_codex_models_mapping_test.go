package service

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCodexPassthroughModelFilterRetainsSourceNamesAndSharedManifest(t *testing.T) {
	body := []byte(`{"models":[{"slug":"qwen-max","display_name":"Qwen"},{"slug":"qwen-plus"},{"slug":"gpt-6.1-sol"}]}`)
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
		Extra:       map[string]any{"openai_passthrough": true, "openai_passthrough_model_filter": true},
		Credentials: map[string]any{"model_mapping": map[string]any{"qwen-*": "must-not-rewrite", "absent": "gpt-6.1-sol"}}}
	manifest := &CodexModelsManifest{Body: body, ETag: `"shared"`}
	got, err := ProjectCodexModelsManifestForAccount(manifest, account, nil, "")
	require.NoError(t, err)
	require.JSONEq(t, `{"models":[{"slug":"qwen-max","display_name":"Qwen"},{"slug":"qwen-plus"}]}`, string(got.Body))
	require.Equal(t, body, manifest.Body)
	require.NotEqual(t, manifest.ETag, got.ETag)
}

func TestCodexManifestAccountMappingPreservesMetadataAndCache(t *testing.T) {
	body := []byte(`{"revision":"fixture","models":[{"slug":"target","future":{"keep":true},"service_tiers":[]},{"slug":"other"}]}`)
	account := &Account{Credentials: map[string]any{"model_mapping": map[string]any{"alias": "target"}}}
	manifest := &CodexModelsManifest{Body: body, ETag: `"original"`}
	projected, err := ProjectCodexModelsManifestForAccount(manifest, account, &Group{}, "")
	require.NoError(t, err)
	require.JSONEq(t, `{"revision":"fixture","models":[{"slug":"alias","display_name":"alias","future":{"keep":true},"service_tiers":[]}]}`, string(projected.Body))
	require.Equal(t, body, manifest.Body)
	require.Equal(t, `"original"`, manifest.ETag)
	require.NotEqual(t, manifest.ETag, projected.ETag)
	conditional, err := ProjectCodexModelsManifestForAccount(manifest, account, &Group{}, projected.ETag)
	require.NoError(t, err)
	require.True(t, conditional.NotModified)
}

func TestCodexManifestIdentityMappingKeepsExactBytesAndETag(t *testing.T) {
	body := []byte("{\n \"models\": [ {\"slug\":\"target\",\"future\":true} ]\n}")
	account := &Account{Credentials: map[string]any{"model_mapping": map[string]any{"target": "target"}}}
	manifest := &CodexModelsManifest{Body: body, ETag: `"original"`}
	projected, err := ProjectCodexModelsManifestForAccount(manifest, account, &Group{}, "")
	require.NoError(t, err)
	require.True(t, bytes.Equal(body, projected.Body))
	require.Equal(t, manifest.ETag, projected.ETag)
}

func TestCodexManifestNullServiceTiersUsesEmptyArray(t *testing.T) {
	out, err := adjustAPIKeyCodexModelsManifest([]byte(`{"models":[{"slug":"custom","service_tiers":null,"future":"kept"}]}`), nil)
	require.NoError(t, err)
	var envelope struct {
		Models []map[string]json.RawMessage `json:"models"`
	}
	require.NoError(t, json.Unmarshal(out, &envelope))
	require.Equal(t, "[]", string(envelope.Models[0]["service_tiers"]))
	require.Equal(t, `"kept"`, string(envelope.Models[0]["future"]))
}

func TestAdjustAPIKeyCodexManifestAdvertisesSearchToolOnlyForChatBridge(t *testing.T) {
	body := []byte(`{"models":[{"slug":"explicit-off","supports_search_tool":false},{"slug":"explicit-on","supports_search_tool":true},{"slug":"generated"}]}`)
	decode := func(raw []byte) []map[string]json.RawMessage {
		var envelope struct {
			Models []map[string]json.RawMessage `json:"models"`
		}
		require.NoError(t, json.Unmarshal(raw, &envelope))
		return envelope.Models
	}

	chatBridge := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Extra: map[string]any{"openai_responses_supported": false}}
	bridged, err := adjustAPIKeyCodexModelsManifest(body, codexSearchToolBridgeAccount(chatBridge))
	require.NoError(t, err)
	models := decode(bridged)
	require.Equal(t, "false", string(models[0]["supports_search_tool"]))
	require.Equal(t, "true", string(models[1]["supports_search_tool"]))
	require.Equal(t, "true", string(models[2]["supports_search_tool"]))

	native, err := adjustAPIKeyCodexModelsManifest(body, nil)
	require.NoError(t, err)
	_, generated := decode(native)[2]["supports_search_tool"]
	require.False(t, generated)

	nativeResponses := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Extra: map[string]any{"openai_responses_supported": true}}
	require.True(t, shouldForwardOpenAIResponsesViaRawChatCompletions(chatBridge))
	require.False(t, shouldForwardOpenAIResponsesViaRawChatCompletions(nativeResponses))
	require.False(t, shouldForwardOpenAIResponsesViaRawChatCompletions(&Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth}))
	require.Nil(t, codexSearchToolBridgeAccount(nativeResponses))

	request := codexModelsManifestRequest{accountID: 1, url: "https://example.test/models"}
	request.account = nativeResponses
	nativeKey := buildCodexModelsManifestCacheKey(request)
	request.account = chatBridge
	require.NotEqual(t, nativeKey, buildCodexModelsManifestCacheKey(request))
}

func TestAdjustAPIKeyCodexManifestSkipsSearchToolForForcedImageModels(t *testing.T) {
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Extra: map[string]any{
		"openai_responses_supported":  false,
		featureKeyOpenAIForceImageAPI: true,
	}}
	require.True(t, account.ForceOpenAIImageAPI())
	out, err := adjustAPIKeyCodexModelsManifest([]byte(`{"models":[{"slug":"gpt-image-1"},{"slug":"gpt-5.4"}]}`), codexSearchToolBridgeAccount(account))
	require.NoError(t, err)
	var envelope struct {
		Models []map[string]json.RawMessage `json:"models"`
	}
	require.NoError(t, json.Unmarshal(out, &envelope))
	_, imageAdvertised := envelope.Models[0]["supports_search_tool"]
	require.False(t, imageAdvertised)
	require.Equal(t, "true", string(envelope.Models[1]["supports_search_tool"]))
}
