package gateway

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/tidwall/gjson"
)

// ClaudeGroupCatalog supplies the Codex shape without probing Anthropic or MiniMax.
// Pure OpenAI composite groups retain normal remote discovery.
func (s *OpenAIGatewayService) ClaudeGroupCatalog(ctx context.Context, group *domain.Group, defaults []string, etag string, resolvers ...*routing.CompositeRouteResolver) (*CodexModelsManifest, error) {
	if s == nil || s.accountRepo == nil {
		return nil, ErrPinnedModelsUnavailable
	}
	accounts, err := s.accountRepo.ListSchedulableByGroupID(ctx, group.ID)
	if err != nil {
		return nil, err
	}
	var resolver *routing.CompositeRouteResolver
	if len(resolvers) > 0 {
		resolver = resolvers[0]
	}
	var routes []string
	if group.Platform == domain.PlatformComposite && resolver != nil {
		routes, _ = resolver.ListExactPublicModels(ctx, group.ID, routing.CompositeRouteEndpointResponses, false)
	}
	if group.Platform == domain.PlatformComposite && len(routes) == 0 && !slices.ContainsFunc(accounts, func(a domain.Account) bool {
		return a.Platform != domain.PlatformOpenAI && a.Platform != domain.PlatformMultimodal
	}) {
		return nil, nil
	}
	var candidates []string
	seen := make(map[string]bool)
	add := func(id string) {
		if !seen[id] && (modelcatalog.ValidID(id) || group.ModelAllowlistEnabled() && strings.Contains(id, "*")) && !domain.IsGPTImageGenerationModel(id) {
			seen[id] = true
			candidates = append(candidates, id)
		}
	}
	for i := range accounts {
		a := &accounts[i]
		if a.Platform == domain.PlatformMultimodal || (group.Platform != domain.PlatformComposite && a.Platform != group.Platform) {
			continue
		}
		if mapping := a.GetModelMapping(); len(mapping) > 0 {
			for id := range mapping {
				add(id)
			}
		} else if supported, ok := a.OAuthSupportedModels(); ok {
			for _, id := range supported {
				add(id)
			}
		} else if a.Platform == domain.PlatformAnthropic {
			for _, id := range defaults {
				add(id)
			}
		} else if a.IsMiniMax() {
			for _, id := range DefaultMiniMaxModelIDs() {
				add(id)
			}
		} else if a.IsOpenAI() {
			for _, id := range openai.DefaultModelIDs() {
				add(id)
			}
		}
		if len(candidates) > modelcatalog.MaxModels {
			return nil, errors.New("group model catalog exceeds limit")
		}
	}
	for _, id := range routes {
		add(id)
	}
	sort.Strings(candidates)
	if group.ModelAllowlistEnabled() {
		candidates = group.ModelAllowlist.FilterForListing(candidates)
	} else if group.CustomModelsListEnabled() {
		candidates = (domain.GroupRuntimeModelAllowlist{Enabled: true, Models: group.ModelsListConfig.Models}).FilterForListing(candidates)
	}
	candidates = s.CodexChannelModelFilter(ctx, group, resolver).FilterIDs(candidates)
	body, err := buildLocalCodexModelsManifestBody(candidates, accounts, group)
	if err != nil {
		return nil, err
	}
	if body == nil {
		body = []byte(`{"models":[]}`)
	}
	if len(body) > modelcatalog.MaxBodyBytes {
		return nil, errors.New("group catalog exceeds byte limit")
	}
	return catalogForClient(body, etag), nil
}

func DefaultMiniMaxModelIDs() []string {
	return []string{"MiniMax-M4", "MiniMax-M4-Highspeed", "MiniMax-M3", "MiniMax-M3.1-Flash", "MiniMax-M2.7", "MiniMax-M2.5"}
}

func miniMaxImageModel(id string) bool {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "minimax-m3", "minimax-m3.1-flash", "minimax-m4", "minimax-m4-highspeed":
		return true
	}
	return false
}

// Resolve the actual Responses origin once per account, outside the model loop.
func officialMiniMaxOrigin(a *domain.Account) bool {
	if a == nil || a.Type != domain.AccountTypeAPIKey || (!a.IsMiniMax() && !a.IsOpenAI()) {
		return false
	}
	base := a.GetOpenAIBaseURL()
	if a.IsMiniMax() && a.IsAdaptiveAPIProtocol() {
		base = a.GetCNProtocolBaseURL(domain.APIProtocolResponses)
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "api.minimaxi.com", "api.minimax.cn", "api.minimax.io", "api-us.minimax.io":
		return true
	}
	return false
}

// Compute the intersection for each public model, decoding each account
// snapshot at most once. A text-only pool member vetoes image capability.
func claudeImageCapabilities(ids []string, accounts []domain.Account) map[string]bool {
	var result map[string]bool
	hasMiniMaxID := slices.ContainsFunc(ids, miniMaxImageModel)
	for i := range accounts {
		a := &accounts[i]
		if a.Platform != domain.PlatformAnthropic && !a.IsMiniMax() && !a.IsOpenAI() {
			continue
		}
		mapping := a.GetModelMapping()
		if a.IsOpenAI() {
			// Unrelated OpenAI models keep their own catalog and Astra policies.
			if a.Type != domain.AccountTypeAPIKey {
				continue
			}
			if a.IsOpenAIPassthroughEnabled() && !a.IsOpenAIPassthroughModelFilterEnabled() {
				mapping = nil
			}
			if !hasMiniMaxID {
				relevant := false
				for _, target := range mapping {
					if miniMaxImageModel(target) {
						relevant = true
						break
					}
				}
				if !relevant {
					continue
				}
			}
		}
		official := officialMiniMaxOrigin(a)
		if result == nil {
			result = make(map[string]bool)
		}
		var snapshot *modelcatalog.Snapshot
		if a.Extra[modelcatalog.ExtraKey] != nil {
			snapshot = modelcatalog.ReadSnapshot(a.Extra)
		}
		var overrides map[string]modelcatalog.Descriptor
		if a.Extra["model_metadata_overrides"] != nil {
			overrides = codexMetadataOverrides(a)
		}
		var supported map[string]struct{}
		if len(mapping) == 0 && a.IsOAuth() {
			if ids, ok := a.OAuthSupportedModels(); ok {
				supported = make(map[string]struct{}, len(ids))
				for _, id := range ids {
					supported[id] = struct{}{}
				}
			}
		}
		for _, id := range ids {
			if allowed, seen := result[id]; seen && !allowed {
				continue
			}
			target := id
			if len(mapping) != 0 {
				var ok bool
				target, ok = domain.ResolveRequestedModelInMapping(mapping, id)
				if !ok {
					continue
				}
			} else if supported != nil {
				if _, ok := supported[id]; !ok {
					continue
				}
			}
			if a.IsOpenAI() {
				if a.IsOpenAIPassthroughEnabled() {
					target = id
				}
				if !miniMaxImageModel(target) {
					continue
				}
			}
			if a.IsMiniMax() && len(mapping) == 0 && !strings.HasPrefix(strings.ToLower(id), "minimax-") {
				continue
			}

			modes := overrides[id]["input_modalities"]
			if len(modes) == 0 {
				modes = overrides[target]["input_modalities"]
			}
			if (a.Platform == domain.PlatformAnthropic || len(modes) == 0) && (AccountDeclaresImageInputModel(a, target) || AccountDeclaresImageInputModel(a, id)) {
				result[id] = true
				continue
			}
			if len(modes) == 0 && snapshot != nil {
				modes = snapshot.Models[target]["input_modalities"]
			}
			if values := gjson.ParseBytes(modes).Array(); len(values) > 0 || (a.Platform != domain.PlatformAnthropic && len(modes) > 0) {
				result[id] = slices.ContainsFunc(values, func(v gjson.Result) bool { return strings.EqualFold(v.Str, "image") })
			} else {
				result[id] = (a.Platform == domain.PlatformAnthropic && isClaudeCodexImageInputFallbackModel(target)) || (official && miniMaxImageModel(target))
			}
		}
	}
	return result
}

func isClaudeCodexImageInputFallbackModel(modelID string) bool {
	normalized := strings.ToLower(strings.TrimSpace(modelID))
	for {
		previous := normalized
		for _, prefix := range []string{"models/", "anthropic/", "claude/", "anthropic."} {
			if strings.HasPrefix(normalized, prefix) {
				normalized = normalized[len(prefix):]
				break
			}
		}
		for _, prefix := range bedrockCrossRegionPrefixes {
			if strings.HasPrefix(normalized, prefix) {
				normalized = normalized[len(prefix):]
				break
			}
		}
		if normalized == previous {
			break
		}
	}
	return strings.HasPrefix(normalized, "claude-")
}
