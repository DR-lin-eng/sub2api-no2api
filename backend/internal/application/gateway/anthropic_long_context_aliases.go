package gateway

import (
	"encoding/json"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
)

const anthropicLongContextMinWindow = 900_000

// addAnthropicLongContextAliases publishes "<model>[1m]" for the models this
// account already contributes to the list when its cached upstream metadata
// snapshot reports a long context window. It reads only the account that the
// caller already loaded; the result is cached with the models list.
func addAnthropicLongContextAliases(modelSet map[string]struct{}, account *domain.Account) {
	if account == nil || account.Platform != domain.PlatformAnthropic || account.Extra == nil {
		return
	}
	snapshot := modelcatalog.ReadSnapshot(account.Extra)
	if snapshot == nil || len(snapshot.Models) == 0 {
		return
	}
	publish := func(public, upstream string) {
		if strings.Contains(public, "*") || hasClaudeCodeLongContextSuffix(public) {
			return
		}
		if _, listed := modelSet[public]; !listed {
			return
		}
		descriptor, ok := snapshot.Models[upstream]
		if !ok {
			return
		}
		var window int64
		if json.Unmarshal(descriptor["context_window"], &window) != nil || window < anthropicLongContextMinWindow {
			return
		}
		modelSet[public+domain.ClaudeCodeLongContextModelSuffix] = struct{}{}
	}
	if mapping := account.GetModelMapping(); len(mapping) > 0 {
		for public, upstream := range mapping {
			publish(public, upstream)
		}
		return
	}
	if supported, ok := account.OAuthSupportedModels(); ok {
		for _, model := range supported {
			publish(model, model)
		}
	}
}

func hasClaudeCodeLongContextSuffix(model string) bool {
	n := len(domain.ClaudeCodeLongContextModelSuffix)
	return len(model) > n && strings.EqualFold(model[len(model)-n:], domain.ClaudeCodeLongContextModelSuffix)
}
