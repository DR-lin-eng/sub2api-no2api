package gateway

import (
	"encoding/json"
	"slices"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
)

// Each account's metadata is parsed once per catalog. The advertised tiers are
// limited to those supported by every account that can serve the public model.
func localCodexServiceTiers(ids []string, accounts []domain.Account, group *domain.Group) map[string]json.RawMessage {
	candidates := make(map[string][]json.RawMessage)
	fallbacks := make(map[string]json.RawMessage)
	for i := range accounts {
		account := &accounts[i]
		mapping := account.GetModelMapping()
		if account.IsOpenAIPassthroughEnabled() && !account.IsOpenAIPassthroughModelFilterEnabled() {
			mapping = nil
		}
		var snapshot *modelcatalog.Snapshot
		if account.Extra[modelcatalog.ExtraKey] != nil {
			snapshot = modelcatalog.ReadSnapshot(account.Extra)
		}
		overrides := codexMetadataOverrides(account)
		for _, id := range ids {
			if group != nil {
				if routed := group.GetRoutingAccountIDs(id); len(routed) > 0 && !slices.Contains(routed, account.ID) {
					continue
				}
			}
			if !account.IsModelSupported(id) {
				continue
			}
			target := id
			if !account.IsOpenAIPassthroughEnabled() {
				if mapped, ok := domain.ResolveRequestedModelInMapping(mapping, id); ok {
					target = mapped
				}
			}
			tiers, cached := fallbacks[target]
			if !cached {
				tiers = CodexKnownModelFallback(target)["service_tiers"]
				fallbacks[target] = tiers
			}
			if snapshot != nil {
				if raw, exists := snapshot.Models[target]["service_tiers"]; exists {
					tiers = raw
				}
			}
			if raw, exists := overrides[target]["service_tiers"]; exists {
				tiers = raw
			}
			if raw, exists := overrides[id]["service_tiers"]; exists {
				tiers = raw
			}
			candidates[id] = append(candidates[id], tiers)
		}
	}
	result := make(map[string]json.RawMessage)
	for id, tiers := range candidates {
		if intersection, declared := modelcatalog.IntersectServiceTiers(tiers); declared {
			result[id] = intersection
		}
	}
	return result
}
