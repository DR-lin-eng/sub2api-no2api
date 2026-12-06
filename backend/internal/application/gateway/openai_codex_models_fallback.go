package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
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
	modelIDs := localCodexFallbackModelIDs(group, openAIAccounts)
	if len(modelIDs) == 0 {
		return nil, false, nil
	}
	body, err := buildLocalCodexModelsManifestBody(modelIDs)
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

func buildLocalCodexModelsManifestBody(modelIDs []string) ([]byte, error) {
	data := make([]map[string]string, 0, len(modelIDs))
	for _, model := range modelIDs {
		data = append(data, map[string]string{"id": model, "object": "model"})
	}
	list, err := json.Marshal(map[string]any{"object": "list", "data": data})
	if err != nil {
		return nil, err
	}
	body := ConvertOpenAIModelListToCodexManifest(list)
	if !gjson.GetBytes(body, "models").IsArray() {
		return nil, nil
	}
	return body, nil
}

// CodexModelsManifestIsEmpty reports whether a Codex manifest advertises no
// models. Bodies that cannot be decoded are never treated as empty so they keep
// their existing validation path.
func CodexModelsManifestIsEmpty(body []byte) bool {
	models := gjson.GetBytes(body, "models")
	return models.IsArray() && len(models.Array()) == 0
}
