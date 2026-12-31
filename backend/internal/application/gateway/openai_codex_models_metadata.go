package gateway

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"

	"github.com/tidwall/gjson"
)

// ImageInputModelsExtraKey lets custom OpenAI API-key accounts (e.g. vLLM/SGLang)
// declare model IDs whose Codex /models manifest should advertise ["text","image"].
const ImageInputModelsExtraKey = "image_input_models"

var codexTextAndImageModalitiesJSON = json.RawMessage(`["text","image"]`)

// AccountDeclaresImageInputModel reports whether account.Extra["image_input_models"]
// lists modelID (case-insensitively).
func AccountDeclaresImageInputModel(account *domain.Account, modelID string) bool {
	target := strings.TrimSpace(modelID)
	if account == nil || target == "" || len(account.Extra) == 0 {
		return false
	}
	raw, ok := account.Extra[ImageInputModelsExtraKey]
	if !ok || raw == nil {
		return false
	}
	switch items := raw.(type) {
	case []string:
		for _, item := range items {
			if strings.EqualFold(strings.TrimSpace(item), target) {
				return true
			}
		}
	case []any:
		for _, item := range items {
			if s, ok := item.(string); ok && strings.EqualFold(strings.TrimSpace(s), target) {
				return true
			}
		}
	}
	return false
}

func accountHasDeclaredImageInputModels(account *domain.Account) bool {
	if account == nil || len(account.Extra) == 0 {
		return false
	}
	switch items := account.Extra[ImageInputModelsExtraKey].(type) {
	case []string:
		return len(items) > 0
	case []any:
		return len(items) > 0
	default:
		return false
	}
}

// CodexManifestProjectionEnabled requires local conditional validation whenever
// account metadata may affect the body, independently of upstream cache ETags.
func CodexManifestProjectionEnabled(account *domain.Account) bool {
	return account != nil && (!account.IsOpenAIPassthroughEnabled() || account.IsOpenAIPassthroughModelFilterEnabled() || accountHasDeclaredImageInputModels(account) || (account.IsOpenAI() && (account.IsOAuth() || account.IsShadow())))
}

func codexMetadataOverrides(account *domain.Account) map[string]modelcatalog.Descriptor {
	if account == nil {
		return nil
	}
	raw, err := json.Marshal(account.Extra["model_metadata_overrides"])
	if err != nil || len(raw) > modelcatalog.MaxSnapshotBytes {
		return nil
	}
	var out map[string]modelcatalog.Descriptor
	if json.Unmarshal(raw, &out) != nil || len(out) > modelcatalog.MaxModels {
		return nil
	}
	for id, d := range out {
		if !modelcatalog.ValidID(id) {
			return nil
		}
		out[id] = modelcatalog.Normalize(d, id)
	}
	return out
}

func applyCodexMetadataOverride(entry modelcatalog.Descriptor, override modelcatalog.Descriptor) modelcatalog.Descriptor {
	for key, value := range override {
		if key != "id" && key != "slug" {
			entry[key] = value
		}
	}
	return entry
}

func EnrichCodexModelsManifest(body []byte, account *domain.Account) ([]byte, error) {
	return enrichCodexModelsManifest(body, account, false)
}
func enrichCodexModelsManifest(body []byte, account *domain.Account, generated bool) ([]byte, error) {
	envelope, entries, err := codexMappingCatalogEntries(body)
	if err != nil {
		return nil, err
	}
	if len(entries) > modelcatalog.MaxModels {
		return nil, fmt.Errorf("codex model count exceeds limit")
	}
	snapshot := modelcatalog.ReadSnapshot(nil)
	if account != nil {
		snapshot = modelcatalog.ReadSnapshot(account.Extra)
	}
	overrides := codexMetadataOverrides(account)
	var mapping map[string]string
	if account != nil && account.Credentials["model_mapping"] != nil && !account.IsOpenAIPassthroughEnabled() {
		// Mapping memoization must not write through a shared account snapshot.
		local := *account
		mapping = local.GetModelMapping()
	}
	var miniMaxOrigin, checkedOrigin bool
	changed := false
	for i, raw := range entries {
		var entry modelcatalog.Descriptor
		if json.Unmarshal(raw, &entry) != nil || entry == nil {
			continue
		}
		var id string
		if json.Unmarshal(entry["slug"], &id) != nil || !modelcatalog.ValidID(id) {
			continue
		}
		metadataID := id
		if mapped, ok := domain.ResolveRequestedModelInMapping(mapping, id); ok && (openai.IsGPT63AstraModelSpelling(mapped) || openai.IsGPT63AstraModelSpelling(id)) {
			metadataID = mapped
		}
		fallback := CodexKnownModelFallback(metadataID)
		var storedMetadata modelcatalog.Descriptor
		if snapshot != nil {
			storedMetadata = snapshot.Models[metadataID]
			fallback = modelcatalog.Fill(storedMetadata, fallback)
		}
		merged := modelcatalog.Fill(entry, fallback)
		delete(merged, "id")
		if openai.IsGPT63AstraModelSpelling(metadataID) {
			applyGPT63CodexModelCompatibility(merged, entry, storedMetadata, account, metadataID)
		}
		if miniMaxImageModel(metadataID) && len(entry["input_modalities"]) == 0 && len(storedMetadata["input_modalities"]) == 0 {
			if !checkedOrigin {
				miniMaxOrigin = officialMiniMaxOrigin(account)
				checkedOrigin = true
			}
			if miniMaxOrigin {
				merged["input_modalities"] = codexTextAndImageModalitiesJSON
			}
		}
		if AccountDeclaresImageInputModel(account, id) {
			merged["input_modalities"] = codexTextAndImageModalitiesJSON
		}
		merged = applyCodexMetadataOverride(merged, overrides[id])
		normalizeCodexReasoningLevels(merged)
		completeCodexInstructions(merged, metadataID, generated, len(entries))
		encoded, err := json.Marshal(merged)
		if err != nil {
			return nil, err
		}
		// Compare decoded content, avoiding unnecessary ETag changes for whitespace.
		old, _ := json.Marshal(entry)
		if !bytes.Equal(old, encoded) {
			entries[i] = encoded
			changed = true
		}
	}
	if !changed {
		return body, nil
	}
	envelope["models"], err = json.Marshal(entries)
	if err != nil {
		return nil, err
	}
	return json.Marshal(envelope)
}

func astraAudioAvailable(account *domain.Account, declared json.RawMessage) bool {
	if domain.ShouldForwardOpenAIResponsesViaRawChatCompletions(account) {
		return false
	}
	if len(declared) > 0 {
		var values []string
		if json.Unmarshal(declared, &values) != nil {
			return false
		}
		for _, v := range values {
			if strings.EqualFold(strings.TrimSpace(v), "audio") {
				return true
			}
		}
		return false
	}
	return account.IsOAuth() || (account.IsOpenAIApiKey() && isOfficialOpenAIModelsBaseURL(account.GetOpenAIBaseURL()))
}

func applyGPT63CodexModelCompatibility(entry, upstream, stored modelcatalog.Descriptor, account *domain.Account, modelID string) {
	// The embedded descriptor already carries the full template. Only parse
	// model_messages when the upstream supplied its own value.
	if raw, ok := upstream["model_messages"]; ok {
		var messages map[string]json.RawMessage
		if json.Unmarshal(raw, &messages) == nil && messages != nil {
			var current string
			_ = json.Unmarshal(messages["instructions_template"], &current)
			if current == "" || current == openai.CodexBaseInstructionsForModel("gpt-5.5") {
				messages["instructions_template"], _ = json.Marshal(openai.CodexBaseInstructionsForModel(modelID))
				entry["model_messages"], _ = json.Marshal(messages)
			}
		} else if messages == nil {
			entry["model_messages"] = codexGPT63AstraMetadata["model_messages"]
		}
	}
	if account == nil || !account.IsOpenAIApiKey() {
		return
	}
	entry["use_responses_lite"] = json.RawMessage("false")
	declared := upstream["input_modalities"]
	if len(declared) == 0 {
		declared = stored["input_modalities"]
	}
	if len(declared) == 0 && !astraAudioAvailable(account, nil) {
		entry["input_modalities"] = codexTextAndImageModalitiesJSON
	}
	if domain.ShouldForwardOpenAIResponsesViaRawChatCompletions(account) {
		var modes []string
		if json.Unmarshal(entry["input_modalities"], &modes) == nil && len(modes) > 0 {
			filtered := modes[:0]
			for _, m := range modes {
				if !strings.EqualFold(m, "audio") {
					filtered = append(filtered, m)
				}
			}
			if len(filtered) != len(modes) {
				entry["input_modalities"], _ = json.Marshal(filtered)
			}
		}
	}
}

func normalizeCodexReasoningLevels(entry modelcatalog.Descriptor) {
	raw, ok := entry["supported_reasoning_levels"]
	if !ok {
		return
	}
	var values []json.RawMessage
	if json.Unmarshal(raw, &values) != nil {
		return
	}
	for i, value := range values {
		var effort string
		if json.Unmarshal(value, &effort) == nil {
			values[i], _ = json.Marshal(map[string]string{"effort": effort, "description": effort})
		}
	}
	if values != nil {
		entry["supported_reasoning_levels"], _ = json.Marshal(values)
	}
}

// Reuse a neutral fallback for custom IDs. Never advertise a GPT identity
// for a different family or amplify an arbitrary model list with long prompts.
var neutralCodexInstructions = json.RawMessage(`"You are Codex, a coding agent."`)

// Keep an explicit base prompt and any nested provider fields. Only generated
// descriptors need a new model_messages object. Forwarded catalog entries
// with neither field retain their original representation.
func completeCodexInstructions(entry modelcatalog.Descriptor, id string, generated bool, count int) {
	if v := entry["base_instructions"]; len(v) > 2 && v[0] == '"' {
		return
	}
	if raw := entry["model_messages"]; len(raw) > 0 {
		if tpl := gjson.GetBytes(raw, "instructions_template"); tpl.Type == gjson.String && tpl.Str != "" {
			entry["base_instructions"] = json.RawMessage(tpl.Raw)
			return
		}
	}
	if !generated {
		return
	}
	name := domain.CanonicalizeOpenAIModelAliasSpelling(id)
	prompt := neutralCodexInstructions
	if count <= 128 && domain.NormalizeKnownOpenAICodexModel(name) != "" && strings.HasPrefix(name, "gpt-") && !strings.HasPrefix(name, "gpt-oss") && !strings.HasPrefix(name, "gpt-image") {
		prompt, _ = json.Marshal(openai.CodexBaseInstructionsForModel(id))
	}
	entry["base_instructions"] = prompt
	if len(entry["model_messages"]) == 0 {
		entry["model_messages"], _ = json.Marshal(map[string]json.RawMessage{"instructions_template": prompt})
	}
}
