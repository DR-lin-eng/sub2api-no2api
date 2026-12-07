package handler

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/gin-gonic/gin"
)

// The request retains its pool; only the selected attempt chooses a policy
// family. Apply the policy to an attempt copy so failover cannot rewrite the
// body later sent through another platform.
func applyCompositePoolReasoningPolicy(c *gin.Context, base context.Context, key *service.APIKey, account *service.Account, body []byte) ([]byte, bool, error) {
	if !routing.CompositePoolActive(base) {
		return body, false, nil
	}
	return applySelectedAccountReasoningPolicy(c, key, account, body)
}

func applySelectedAccountReasoningPolicy(c *gin.Context, key *service.APIKey, account *service.Account, body []byte) ([]byte, bool, error) {
	if key == nil || key.Group == nil || account == nil ||
		(account.Platform != service.PlatformOpenAI && account.Platform != service.PlatformAnthropic) {
		return body, false, nil
	}
	maxEffort, mappings := key.Group.MaxReasoningEffort, key.Group.ReasoningEffortMappings
	if account.Platform == service.PlatformAnthropic {
		maxEffort, mappings = anthropicCompatibleReasoningEffortPolicy(maxEffort, mappings)
	}
	return applyReasoningEffortPolicyRecordingRequested(c, body, maxEffort, mappings, key.Group.MaxReasoningEffortOverLimit)
}

func anthropicCompatibleReasoningEffortPolicy(maxEffort string, mappings []service.ReasoningEffortMapping) (string, []service.ReasoningEffortMapping) {
	if service.NormalizeMaxReasoningEffort(maxEffort) == "minimal" {
		maxEffort = "low"
	}
	for _, mapping := range mappings {
		if service.NormalizeMaxReasoningEffort(mapping.To) == "minimal" {
			mappings = append([]service.ReasoningEffortMapping(nil), mappings...)
			for i := range mappings {
				if service.NormalizeMaxReasoningEffort(mappings[i].To) == "minimal" {
					mappings[i].To = "low"
				}
			}
			break
		}
	}
	return maxEffort, mappings
}
