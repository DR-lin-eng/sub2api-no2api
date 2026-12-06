package gateway

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func resolveOpenAICompactFallbackForwardModels(account *domain.Account, requestedModel, mappedModel string) []string {
	if account == nil {
		return nil
	}
	primaryUpstreamModel := domain.NormalizeOpenAIModelForUpstream(account, mappedModel)
	rawCandidates := account.ResolveCompactFallbackModels(requestedModel, mappedModel)
	if len(rawCandidates) == 0 {
		return nil
	}

	result := make([]string, 0, len(rawCandidates))
	seen := make(map[string]bool, len(rawCandidates)+1)
	if primaryUpstreamModel != "" {
		seen[strings.ToLower(primaryUpstreamModel)] = true
	}
	for _, candidate := range rawCandidates {
		trimmed := strings.TrimSpace(candidate)
		if trimmed == "" {
			continue
		}
		upstreamModel := domain.NormalizeOpenAIModelForUpstream(account, trimmed)
		if upstreamModel == "" {
			continue
		}
		if domain.IsRetiredOpenAISubscriptionModel(account, upstreamModel) {
			continue
		}
		key := strings.ToLower(upstreamModel)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, upstreamModel)
	}
	return result
}
