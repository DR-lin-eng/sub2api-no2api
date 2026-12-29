package accounts

import (
	"sort"
	"strings"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
)

var openAIAccountTestModelsByID = func() map[string]openai.Model {
	models := make(map[string]openai.Model, len(openai.DefaultModels))
	for _, model := range openai.DefaultModels {
		models[model.ID] = model
	}
	return models
}()

// OpenAIAccountTestModels uses the account's configured public models even
// when a compatible upstream omits its image models from discovery.
func OpenAIAccountTestModels(account *domain.Account) []openai.Model {
	passthrough := account.IsOpenAIPassthroughEnabled()
	if passthrough && !account.IsOpenAIPassthroughModelFilterEnabled() {
		return openai.DefaultModels
	}
	mapping := account.GetModelMapping()
	if len(mapping) == 0 {
		return openai.DefaultModels
	}

	oauth := account.IsOpenAIOAuth()
	ids := make([]string, 0, len(mapping))
	for id, target := range mapping {
		if id == "" || id != strings.TrimSpace(id) || strings.Contains(id, "*") {
			continue
		}
		if oauth && (domain.IsGPTImageGenerationModel(id) || !passthrough && domain.IsGPTImageGenerationModel(target)) {
			continue // OAuth image eligibility is shared with pinned model discovery.
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	models := make([]openai.Model, 0, len(ids))
	for _, id := range ids {
		model, ok := openAIAccountTestModelsByID[id]
		if !ok {
			model = openai.Model{ID: id, Object: "model", Type: "model", DisplayName: id}
		}
		models = append(models, model)
	}
	if oauth {
		seen := make(map[string]struct{}, len(models))
		for _, model := range models {
			seen[model.ID] = struct{}{}
		}
		return append(models, gatewaycore.OAuthImageModels(account, seen)...)
	}
	if len(models) == 0 {
		// A wildcard is a rule, not a model ID. Offer matching concrete defaults
		// when available and allow manual entry for provider-specific IDs.
		for _, model := range openai.DefaultModels {
			if _, ok := domain.ResolveRequestedModelInMapping(mapping, model.ID); ok {
				models = append(models, model)
			}
		}
	}
	return models
}
