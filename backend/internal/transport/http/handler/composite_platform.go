package handler

import (
	"strings"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func compositeAccountPoolCandidates(c *gin.Context) ([]string, bool) {
	if c == nil || c.Request == nil {
		return nil, false
	}
	if _, resolved := approuting.ResolvedTargetPlatformFromContext(c.Request.Context()); resolved {
		return nil, false
	}
	candidates := approuting.CompositeCandidatePlatformsFromContext(c.Request.Context())
	return candidates, len(candidates) > 0
}

func compositeCandidatesWithinAllowed(candidates, allowed []string) bool {
	if len(candidates) == 0 {
		return false
	}
	for _, candidate := range candidates {
		found := false
		for _, platform := range allowed {
			if candidate == platform {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func ensureCompositeTargetPlatform(c *gin.Context, apiKey *domain.APIKey, model string) {
	if c == nil || c.Request == nil || apiKey == nil || apiKey.Group == nil || apiKey.Group.Platform != domain.PlatformComposite {
		return
	}
	if _, ok := approuting.ResolvedTargetPlatformFromContext(c.Request.Context()); ok {
		return
	}
	if _, pool := compositeAccountPoolCandidates(c); pool {
		return
	}
	if platform, ok := approuting.DetectModelPlatform(model); ok {
		c.Request = c.Request.WithContext(approuting.WithResolvedTargetPlatform(c.Request.Context(), platform))
	}
}

func compositeTargetPlatformAllowed(c *gin.Context, apiKey *domain.APIKey, model string, allowed ...string) bool {
	if c == nil || c.Request == nil || apiKey == nil || apiKey.Group == nil || apiKey.Group.Platform != domain.PlatformComposite {
		return true
	}
	ensureCompositeTargetPlatform(c, apiKey, model)
	if candidates, pool := compositeAccountPoolCandidates(c); pool {
		return compositeCandidatesWithinAllowed(candidates, allowed)
	}
	platform, ok := approuting.ResolvedTargetPlatformFromContext(c.Request.Context())
	if !ok {
		return false
	}
	for _, allowedPlatform := range allowed {
		if platform == allowedPlatform {
			return true
		}
	}
	return false
}

func compositeTargetPlatformResolved(c *gin.Context, apiKey *domain.APIKey, model string) bool {
	if c == nil || c.Request == nil || apiKey == nil || apiKey.Group == nil || apiKey.Group.Platform != domain.PlatformComposite {
		return true
	}
	ensureCompositeTargetPlatform(c, apiKey, model)
	if _, pool := compositeAccountPoolCandidates(c); pool {
		return true
	}
	_, ok := approuting.ResolvedTargetPlatformFromContext(c.Request.Context())
	return ok
}

func effectiveAPIKeyPlatform(c *gin.Context, apiKey *domain.APIKey) string {
	if c != nil && c.Request != nil {
		if platform, ok := approuting.ResolvedTargetPlatformFromContext(c.Request.Context()); ok {
			return platform
		}
	}
	if apiKey == nil || apiKey.Group == nil {
		return ""
	}
	return apiKey.Group.Platform
}

func openAIReasoningEffortPolicyForRequest(c *gin.Context, apiKey *domain.APIKey) (string, []domain.ReasoningEffortMapping, string, bool) {
	if apiKey == nil || apiKey.Group == nil {
		return "", nil, "", false
	}
	if apiKey.Group.Platform != domain.PlatformOpenAI && apiKey.Group.Platform != domain.PlatformComposite {
		return "", nil, "", false
	}
	if platform := effectiveAPIKeyPlatform(c, apiKey); platform != domain.PlatformOpenAI && !domain.IsCNProvider(platform) {
		return "", nil, "", false
	}
	return apiKey.Group.MaxReasoningEffort, apiKey.Group.ReasoningEffortMappings, apiKey.Group.MaxReasoningEffortOverLimit, true
}

func applyOpenAIReasoningEffortPolicyForRequest(c *gin.Context, apiKey *domain.APIKey, body []byte) ([]byte, bool, error) {
	maxEffort, mappings, overLimit, ok := openAIReasoningEffortPolicyForRequest(c, apiKey)
	if !ok {
		return body, false, nil
	}
	return applyReasoningEffortPolicyRecordingRequested(c, body, maxEffort, mappings, overLimit)
}

func applyReasoningEffortPolicyRecordingRequested(c *gin.Context, body []byte, maxEffort string, mappings []domain.ReasoningEffortMapping, overLimit string) ([]byte, bool, error) {
	if maxEffort == "" && len(mappings) == 0 {
		return body, false, nil
	}
	model := ""
	if c != nil && c.Request != nil {
		model, _ = approuting.RequestedPublicModelFromContext(c.Request.Context())
	}
	capped, changed, pendingPersistent, err := gatewaycore.ApplyEffortForClientModel(body, model, maxEffort, mappings, overLimit)
	if err == nil && c != nil && c.Request != nil {
		ctx := gatewaycore.WithRawRequestedReasoningEffort(c.Request.Context(), body)
		if changed {
			requested := gatewaycore.RequestedReasoningEffortFromBody(body)
			ctx = gatewaycore.WithRequestedReasoningEffort(ctx, requested)
		}
		if pendingPersistent {
			ctx = gatewaycore.WithPendingPersistentReasoningEffort(ctx)
		}
		c.Request = c.Request.WithContext(ctx)
	}
	return capped, changed, err
}

func bindOpenAIReasoningEffortPolicyForMessagesRequest(c *gin.Context, apiKey *domain.APIKey, body []byte) {
	if c == nil || c.Request == nil {
		return
	}
	maxEffort, mappings, overLimit, ok := openAIReasoningEffortPolicyForRequest(c, apiKey)
	if !ok {
		return
	}
	if maxEffort == "" && len(mappings) == 0 {
		return
	}
	// Do not map synthesized defaults. An explicit disable can still match none.
	effort := gjson.GetBytes(body, "output_config.effort")
	if strings.TrimSpace(effort.Str) == "" {
		if domain.IsCNProvider(effectiveAPIKeyPlatform(c, apiKey)) || gjson.GetBytes(body, "thinking.type").Str != "disabled" {
			return
		}
		var disabled []domain.ReasoningEffortMapping
		for _, mapping := range mappings {
			if strings.EqualFold(mapping.From, "none") {
				disabled = append(disabled, mapping)
			}
		}
		mappings = disabled
	}
	requested := gatewaycore.RequestedReasoningEffortFromBody(body)
	ctx := gatewaycore.WithPendingRequestedReasoningEffort(gatewaycore.WithRawRequestedReasoningEffort(c.Request.Context(), body), requested)
	if domain.IsCNProvider(effectiveAPIKeyPlatform(c, apiKey)) {
		c.Set("cn_messages_bound", true)
		_, mappings = anthropicCompatibleReasoningEffortPolicy(maxEffort, mappings)
	}
	c.Request = c.Request.WithContext(gatewaycore.WithOpenAIReasoningEffortPolicyForModel(ctx, maxEffort, mappings, overLimit, clientRequestedModel(c, gjson.GetBytes(body, "model").Str)))
}

func groupForcesOpenAIImageTool(c *gin.Context, apiKey *domain.APIKey) bool {
	if apiKey == nil {
		return false
	}
	return gatewaycore.GroupForcesOpenAIImageToolForPlatform(apiKey.Group, effectiveAPIKeyPlatform(c, apiKey))
}

// anthropicReasoningEffortPolicyForRequest returns the group policy for native
// Anthropic Messages requests. Composite mappings may target "minimal", which
// Claude does not accept, so they are raised to "low".
func anthropicReasoningEffortPolicyForRequest(c *gin.Context, apiKey *domain.APIKey) (string, []domain.ReasoningEffortMapping, string, bool) {
	if apiKey == nil || apiKey.Group == nil {
		return "", nil, "", false
	}
	if apiKey.Group.Platform != domain.PlatformAnthropic && apiKey.Group.Platform != domain.PlatformComposite {
		return "", nil, "", false
	}
	if platform := effectiveAPIKeyPlatform(c, apiKey); platform != domain.PlatformAnthropic && !domain.IsCNProvider(platform) {
		return "", nil, "", false
	}
	maxEffort := apiKey.Group.MaxReasoningEffort
	if effectiveAPIKeyPlatform(c, apiKey) == domain.PlatformAnthropic && domain.NormalizeMaxReasoningEffort(maxEffort) == "minimal" {
		maxEffort = "low"
	}
	mappings := apiKey.Group.ReasoningEffortMappings
	for i := range mappings {
		if domain.NormalizeMaxReasoningEffort(mappings[i].To) == "minimal" {
			mappings = append([]domain.ReasoningEffortMapping(nil), apiKey.Group.ReasoningEffortMappings...)
			for j := range mappings {
				if domain.NormalizeMaxReasoningEffort(mappings[j].To) == "minimal" {
					mappings[j].To = "low"
				}
			}
			break
		}
	}
	return maxEffort, mappings, apiKey.Group.MaxReasoningEffortOverLimit, true
}

func applyAnthropicReasoningEffortPolicyForRequest(c *gin.Context, apiKey *domain.APIKey, body []byte) ([]byte, bool, error) {
	maxEffort, mappings, overLimit, ok := anthropicReasoningEffortPolicyForRequest(c, apiKey)
	if !ok {
		return body, false, nil
	}
	return applyReasoningEffortPolicyRecordingRequested(c, body, maxEffort, mappings, overLimit)
}

// Compatibility routes carry OpenAI effort fields before conversion to Anthropic.
func applyAnthropicCompatEffortPolicyForRequest(c *gin.Context, apiKey *domain.APIKey, body []byte) ([]byte, bool, error) {
	if apiKey == nil || apiKey.Group == nil {
		return body, false, nil
	}
	if effectiveAPIKeyPlatform(c, apiKey) != domain.PlatformAnthropic {
		return applyOpenAIReasoningEffortPolicyForRequest(c, apiKey, body)
	}
	return applyReasoningEffortPolicyRecordingRequested(c, body, apiKey.Group.MaxReasoningEffort, apiKey.Group.ReasoningEffortMappings, apiKey.Group.MaxReasoningEffortOverLimit)
}

func openAIWSReasoningEffortPolicyForAccount(c *gin.Context, apiKey *domain.APIKey, account *domain.Account) (string, []domain.ReasoningEffortMapping, string, bool) {
	if maxEffort, mappings, overLimit, ok := openAIReasoningEffortPolicyForRequest(c, apiKey); ok {
		return maxEffort, mappings, overLimit, true
	}
	if compositePoolAttemptPolicyApplies(c, apiKey) && account != nil && account.Platform == domain.PlatformOpenAI && apiKey != nil && apiKey.Group != nil {
		return apiKey.Group.MaxReasoningEffort, apiKey.Group.ReasoningEffortMappings, apiKey.Group.MaxReasoningEffortOverLimit, true
	}
	return "", nil, "", false
}
