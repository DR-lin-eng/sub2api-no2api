package billing

import (
	"bytes"
	"encoding/json"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// resolvePricingAliases applies target overrides before alias overrides.
// Each reference edge is consumed once, including cycles and missing targets.
func resolvePricingAliases(raw map[string]json.RawMessage, overrides map[string]json.RawMessage) (map[string]domain.TokenPriceOverrides, map[string]string) {
	pending := make(map[string]string)
	for name, data := range raw {
		if !bytes.Contains(data, []byte("alias_of")) {
			continue
		}
		var entry LiteLLMRawEntry
		if json.Unmarshal(data, &entry) == nil && entry.AliasOf != "" && !entry.hasPrice() {
			pending[name] = entry.AliasOf
		}
	}
	flags := make(map[string]domain.TokenPriceOverrides, len(overrides))
	targets := make(map[string]string, len(pending))
	apply := func(name string) {
		patch, exists := overrides[name]
		if !exists {
			return
		}
		merged, valid := mergePricingOverrideEntry(raw[name], patch)
		if !valid {
			return
		}
		raw[name] = merged
		inherited, explicit := flags[name], tokenPriceOverridesFromPatch(patch)
		flags[name] = domain.TokenPriceOverrides{
			Input:     inherited.Input || explicit.Input,
			Output:    inherited.Output || explicit.Output,
			CacheRead: inherited.CacheRead || explicit.CacheRead,
		}
	}
	for name := range overrides {
		if _, exists := raw[name]; exists && pending[name] == "" {
			apply(name)
		}
	}
	for start := range pending {
		var path []string
		target := start
		for pending[target] != "" {
			path = append(path, target)
			next := pending[target]
			delete(pending, target)
			target = next
		}
		for i := len(path) - 1; i >= 0; i-- {
			name := path[i]
			if base, exists := raw[target]; exists && target != "sample_spec" {
				raw[name] = base
				flags[name] = flags[target]
				targets[name] = target
				if canonical := targets[target]; canonical != "" {
					targets[name] = canonical
				}
			}
			apply(name)
			target = name
		}
	}
	return flags, targets
}

func (e LiteLLMRawEntry) hasPrice() bool {
	return e.InputCostPerToken != nil || e.OutputCostPerToken != nil || e.OutputCostPerImage != nil || e.OutputCostPerImageToken != nil || e.InputCostPerImageToken != nil
}
