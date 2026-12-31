package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"

	"github.com/tidwall/gjson"
)

// BuildLocalCodexModelsFallbackManifest builds a Codex models manifest from
// the group's schedulable OpenAI accounts when no upstream can serve /models.
// Candidates follow the /v1/models catalog: explicit model_mapping keys, OAuth
// capability snapshots, and the default catalog for unrestricted accounts. An
// enabled group allowlist then narrows the list with the same listing filter.
//
// configured=false with a nil error means the local list is empty; callers must
// keep the original upstream error instead of returning an empty manifest.
func (s *OpenAIGatewayService) BuildLocalCodexModelsFallbackManifest(ctx context.Context, group *domain.Group, ifNoneMatch string) (*CodexModelsManifest, bool, error) {
	if s == nil || group == nil || group.Platform != domain.PlatformOpenAI || s.accountRepo == nil {
		return nil, false, nil
	}
	accounts, err := s.accountRepo.ListSchedulableByGroupID(ctx, group.ID)
	if err != nil {
		return nil, false, fmt.Errorf("load local Codex models accounts: %w", err)
	}
	openAIAccounts := make([]domain.Account, 0, len(accounts))
	for _, account := range accounts {
		if account.Platform == domain.PlatformOpenAI {
			openAIAccounts = append(openAIAccounts, account)
		}
	}
	if len(openAIAccounts) == 0 {
		return nil, false, nil
	}
	modelIDs := s.CodexChannelModelFilter(ctx, group, nil).FilterIDs(localCodexFallbackModelIDs(group, openAIAccounts))
	if len(modelIDs) == 0 {
		return nil, false, nil
	}
	body, err := buildLocalCodexModelsManifestBody(modelIDs, openAIAccounts, group)
	if err != nil {
		return nil, false, fmt.Errorf("build local Codex models manifest: %w", err)
	}
	if body == nil || CodexModelsManifestIsEmpty(body) {
		return nil, false, nil
	}
	manifest := &CodexModelsManifest{Body: body, ETag: codexModelsManifestBodyETag(body)}
	if codexModelsManifestETagMatches(ifNoneMatch, manifest.ETag) {
		manifest.Body = nil
		manifest.NotModified = true
	}
	return manifest, true, nil
}

func localCodexFallbackModelIDs(group *domain.Group, accounts []domain.Account) []string {
	seen := make(map[string]struct{})
	candidates := make([]string, 0)
	// Wildcard mapping keys stay candidates only under an enabled allowlist:
	// FilterForListing expands them to the concrete allowlist entries they cover.
	keepWildcards := group != nil && group.ModelAllowlistEnabled()
	add := func(model string) {
		model = strings.TrimSpace(model)
		if model == "" || (!keepWildcards && strings.Contains(model, "*")) {
			return
		}
		key := strings.ToLower(model)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		candidates = append(candidates, model)
	}
	unrestricted := false
	for i := range accounts {
		account := &accounts[i]
		if account.IsOpenAIPassthroughEnabled() && !account.IsOpenAIPassthroughModelFilterEnabled() {
			unrestricted = true
			continue
		}
		if mapping := account.GetModelMapping(); len(mapping) > 0 {
			keys := make([]string, 0, len(mapping))
			for model := range mapping {
				keys = append(keys, model)
			}
			sort.Strings(keys)
			for _, model := range keys {
				add(model)
			}
			continue
		}
		if account.IsOAuth() {
			if supported, ok := account.OAuthSupportedModels(); ok {
				for _, model := range supported {
					add(model)
				}
				continue
			}
		}
		unrestricted = true
	}
	if unrestricted {
		for _, model := range openai.DefaultModelIDs() {
			add(model)
		}
	}
	if group != nil && group.ModelAllowlistEnabled() {
		candidates = group.ModelAllowlist.FilterForListing(candidates)
	}
	filtered := make([]string, 0, len(candidates))
	for _, model := range filterRetiredOpenAIModelIDs(accounts, candidates) {
		if strings.Contains(model, "*") || domain.IsOpenAIImageGenerationModel(model) {
			continue
		}
		filtered = append(filtered, model)
	}
	return filtered
}

// Only the listed Astra IDs and aliases can inherit the bundled descriptor.
// Discover these first. No account snapshots are decoded for unrelated models.
type astraCapability struct {
	seen, conflict, audio, lite bool
}

func localAstraCapabilities(ids []string, accounts []domain.Account) map[string]*astraCapability {
	candidates := make(map[string]*astraCapability)
	listed := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		listed[id] = struct{}{}
		if openai.IsGPT63AstraModelSpelling(id) {
			candidates[id] = &astraCapability{}
		}
	}
	for i := range accounts {
		a := &accounts[i]
		if a.IsOpenAIPassthroughEnabled() {
			continue
		}
		for alias, target := range a.GetModelMapping() {
			if !openai.IsGPT63AstraModelSpelling(target) {
				continue
			}
			if strings.Contains(alias, "*") {
				for _, id := range ids {
					if domain.MatchWildcard(alias, id) {
						candidates[id] = &astraCapability{}
					}
				}
			} else if _, ok := listed[alias]; ok {
				candidates[alias] = &astraCapability{}
			}
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	for i := range accounts {
		a := &accounts[i]
		passthrough := a.IsOpenAIPassthroughEnabled()
		mapping := a.GetModelMapping()
		if passthrough && !a.IsOpenAIPassthroughModelFilterEnabled() {
			mapping = nil
		}
		var supported map[string]bool
		if len(mapping) == 0 && !passthrough {
			if list, ok := a.OAuthSupportedModels(); ok {
				supported = make(map[string]bool, len(list))
				for _, id := range list {
					supported[strings.ToLower(id)] = true
				}
			}
		}
		var snapshot *modelcatalog.Snapshot
		var overrides map[string]modelcatalog.Descriptor
		loaded := false
		for alias, caps := range candidates {
			if caps.conflict || (supported != nil && !supported[strings.ToLower(alias)]) {
				continue
			}
			target := alias
			if len(mapping) > 0 {
				mapped, ok := domain.ResolveRequestedModelInMapping(mapping, alias)
				if !ok {
					continue
				}
				if !passthrough {
					target = mapped
				}
			}
			if !openai.IsGPT63AstraModelSpelling(target) {
				caps.conflict = true
				continue
			}
			if !loaded {
				if a.Extra[modelcatalog.ExtraKey] != nil {
					snapshot = modelcatalog.ReadSnapshot(a.Extra)
				}
				if a.Extra["model_metadata_overrides"] != nil {
					overrides = codexMetadataOverrides(a)
				}
				loaded = true
			}
			var declared json.RawMessage
			if snapshot != nil {
				declared = snapshot.Models[target]["input_modalities"]
			}
			if v, ok := overrides[target]["input_modalities"]; ok {
				declared = v
			}
			if v, ok := overrides[alias]["input_modalities"]; ok {
				declared = v
			}
			audio := astraAudioAvailable(a, declared)
			caps.audio = (!caps.seen || caps.audio) && audio
			caps.lite = (!caps.seen || caps.lite) && a.IsOAuth()
			caps.seen = true
		}
	}
	return candidates
}

func buildLocalCodexModelsManifestBody(ids []string, accounts []domain.Account, groups ...*domain.Group) ([]byte, error) {
	if len(ids) > modelcatalog.MaxModels {
		return nil, nil
	}
	candidates := localAstraCapabilities(ids, accounts)
	claudeImages := claudeImageCapabilities(ids, accounts)
	var group *domain.Group
	if len(groups) > 0 {
		group = groups[0]
	}
	serviceTiers := localCodexServiceTiers(ids, accounts, group)
	models := make([]modelcatalog.Descriptor, 0, len(ids))
	for _, id := range ids {
		if !modelcatalog.ValidID(id) {
			continue
		}
		var entry modelcatalog.Descriptor
		if caps := candidates[id]; caps != nil && caps.seen && !caps.conflict {
			entry = CodexKnownModelFallback("gpt-6.3-astra")
			if !caps.audio {
				entry["input_modalities"] = codexTextAndImageModalitiesJSON
			}
			if !caps.lite {
				entry["use_responses_lite"] = json.RawMessage("false")
			}
			if id != "gpt-6.3-astra" {
				entry["display_name"], _ = json.Marshal(id)
			}
		} else if openai.IsGPT63AstraModelSpelling(id) {
			entry = modelcatalog.Descriptor{}
		} else {
			entry = CodexKnownModelFallback(id)
		}
		if image, ok := claudeImages[id]; ok {
			if image {
				entry["input_modalities"] = codexTextAndImageModalitiesJSON
			} else {
				entry["input_modalities"] = json.RawMessage(`["text"]`)
			}
		}
		delete(entry, "id")
		if tiers, declared := serviceTiers[id]; declared {
			entry["service_tiers"] = tiers
		}
		entry["slug"], _ = json.Marshal(id)
		normalizeCodexReasoningLevels(entry)
		completeCodexInstructions(entry, id, true, len(ids))
		models = append(models, entry)
	}
	if len(models) == 0 {
		return nil, nil
	}
	return json.Marshal(map[string]any{"models": models})
}

// CodexModelsManifestIsEmpty reports whether a Codex manifest advertises no
// models. Bodies that cannot be decoded are never treated as empty so they keep
// their existing validation path.
func CodexModelsManifestIsEmpty(body []byte) bool {
	models := gjson.GetBytes(body, "models")
	return models.IsArray() && len(models.Array()) == 0
}
