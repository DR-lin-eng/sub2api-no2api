package handler

import (
	"context"
	"strings"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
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
		(account.Platform != domain.PlatformOpenAI && account.Platform != domain.PlatformAnthropic && !account.IsCNProvider()) {
		return body, false, nil
	}
	maxEffort, mappings := key.Group.MaxReasoningEffort, key.Group.ReasoningEffortMappings
	if account.IsCNProvider() && c != nil && c.Request != nil && strings.HasSuffix(c.Request.URL.Path, "/messages") {
		if strings.TrimSpace(gjson.GetBytes(body, "output_config.effort").Str) == "" {
			return body, false, nil
		}
		_, mappings = anthropicCompatibleReasoningEffortPolicy(maxEffort, mappings)
	}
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

// Apply mappings only to the selected request copy. The final wire check may
// lower an unsupported native tier but must never chain the client's rules.
func bindAttemptEffort(ctx context.Context, c *gin.Context, key *domain.APIKey, a *domain.Account, original []byte, messages bool) context.Context {
	if a == nil || key == nil || key.Group == nil || !a.IsCNProvider() || key.Group.Platform != domain.PlatformComposite {
		return ctx
	}
	group := key.Group
	if group.MaxReasoningEffort == "" && len(group.ReasoningEffortMappings) == 0 {
		return ctx
	}
	if messages && strings.TrimSpace(gjson.GetBytes(original, "output_config.effort").Str) == "" {
		return ctx
	}
	ctx = gatewaycore.WithRawRequestedReasoningEffort(ctx, original)
	if messages && !compositePoolAttemptPolicyApplies(c, key) && c.GetBool("cn_messages_bound") {
		return ctx
	}
	return gatewaycore.WithCNFinalEffort(ctx, group)
}
