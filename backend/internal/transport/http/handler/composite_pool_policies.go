package handler

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

// The request retains its pool; only the selected attempt chooses a policy
// family. Apply the policy to an attempt copy so failover cannot rewrite the
// body later sent through another platform.
func applyCompositePoolReasoningPolicy(c *gin.Context, base context.Context, key *domain.APIKey, account *domain.Account, body []byte) ([]byte, bool, error) {
	if !routing.CompositePoolActive(base) {
		return body, false, nil
	}
	return applySelectedAccountReasoningPolicy(c, key, account, body)
}

func applySelectedAccountReasoningPolicy(c *gin.Context, key *domain.APIKey, account *domain.Account, body []byte) ([]byte, bool, error) {
	if key == nil || key.Group == nil || account == nil ||
		(account.Platform != domain.PlatformOpenAI && account.Platform != domain.PlatformAnthropic) {
		return body, false, nil
	}
	maxEffort, mappings := key.Group.MaxReasoningEffort, key.Group.ReasoningEffortMappings
	if account.Platform == domain.PlatformAnthropic {
		maxEffort, mappings = anthropicCompatibleReasoningEffortPolicy(maxEffort, mappings)
	}
	return applyReasoningEffortPolicyRecordingRequested(c, body, maxEffort, mappings, key.Group.MaxReasoningEffortOverLimit)
}

func anthropicCompatibleReasoningEffortPolicy(maxEffort string, mappings []domain.ReasoningEffortMapping) (string, []domain.ReasoningEffortMapping) {
	if domain.NormalizeMaxReasoningEffort(maxEffort) == "minimal" {
		maxEffort = "low"
	}
	for _, mapping := range mappings {
		if domain.NormalizeMaxReasoningEffort(mapping.To) == "minimal" {
			mappings = append([]domain.ReasoningEffortMapping(nil), mappings...)
			for i := range mappings {
				if domain.NormalizeMaxReasoningEffort(mappings[i].To) == "minimal" {
					mappings[i].To = "low"
				}
			}
			break
		}
	}
	return maxEffort, mappings
}
