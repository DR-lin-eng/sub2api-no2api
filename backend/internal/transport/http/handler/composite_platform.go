package handler

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func compositeAccountPoolCandidates(c *gin.Context) ([]string, bool) {
	if c == nil || c.Request == nil {
		return nil, false
	}
	if _, resolved := service.ResolvedTargetPlatformFromContext(c.Request.Context()); resolved {
		return nil, false
	}
	candidates := service.CompositeCandidatePlatformsFromContext(c.Request.Context())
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

func ensureCompositeTargetPlatform(c *gin.Context, apiKey *service.APIKey, model string) {
	if c == nil || c.Request == nil || apiKey == nil || apiKey.Group == nil || apiKey.Group.Platform != service.PlatformComposite {
		return
	}
	if _, ok := service.ResolvedTargetPlatformFromContext(c.Request.Context()); ok {
		return
	}
	if _, pool := compositeAccountPoolCandidates(c); pool {
		return
	}
	if platform, ok := service.DetectModelPlatform(model); ok {
		c.Request = c.Request.WithContext(service.WithResolvedTargetPlatform(c.Request.Context(), platform))
	}
}

func compositeTargetPlatformAllowed(c *gin.Context, apiKey *service.APIKey, model string, allowed ...string) bool {
	if c == nil || c.Request == nil || apiKey == nil || apiKey.Group == nil || apiKey.Group.Platform != service.PlatformComposite {
		return true
	}
	ensureCompositeTargetPlatform(c, apiKey, model)
	if candidates, pool := compositeAccountPoolCandidates(c); pool {
		return compositeCandidatesWithinAllowed(candidates, allowed)
	}
	platform, ok := service.ResolvedTargetPlatformFromContext(c.Request.Context())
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

func compositeTargetPlatformResolved(c *gin.Context, apiKey *service.APIKey, model string) bool {
	if c == nil || c.Request == nil || apiKey == nil || apiKey.Group == nil || apiKey.Group.Platform != service.PlatformComposite {
		return true
	}
	ensureCompositeTargetPlatform(c, apiKey, model)
	if _, pool := compositeAccountPoolCandidates(c); pool {
		return true
	}
	_, ok := service.ResolvedTargetPlatformFromContext(c.Request.Context())
	return ok
}

func effectiveAPIKeyPlatform(c *gin.Context, apiKey *service.APIKey) string {
	if c != nil && c.Request != nil {
		if platform, ok := service.ResolvedTargetPlatformFromContext(c.Request.Context()); ok {
			return platform
		}
	}
	if apiKey == nil || apiKey.Group == nil {
		return ""
	}
	return apiKey.Group.Platform
}

func openAIReasoningEffortPolicyForRequest(c *gin.Context, apiKey *service.APIKey) (string, []service.ReasoningEffortMapping, string, bool) {
	if apiKey == nil || apiKey.Group == nil {
		return "", nil, "", false
	}
	if apiKey.Group.Platform != service.PlatformOpenAI && apiKey.Group.Platform != service.PlatformComposite {
		return "", nil, "", false
	}
	if effectiveAPIKeyPlatform(c, apiKey) != service.PlatformOpenAI {
		return "", nil, "", false
	}
	return apiKey.Group.MaxReasoningEffort, apiKey.Group.ReasoningEffortMappings, apiKey.Group.MaxReasoningEffortOverLimit, true
}

func applyOpenAIReasoningEffortPolicyForRequest(c *gin.Context, apiKey *service.APIKey, body []byte) ([]byte, bool, error) {
	maxEffort, mappings, overLimit, ok := openAIReasoningEffortPolicyForRequest(c, apiKey)
	if !ok {
		return body, false, nil
	}
	return applyReasoningEffortPolicyRecordingRequested(c, body, maxEffort, mappings, overLimit)
}

func applyReasoningEffortPolicyRecordingRequested(c *gin.Context, body []byte, maxEffort string, mappings []service.ReasoningEffortMapping, overLimit string) ([]byte, bool, error) {
	capped, changed, err := service.ApplyOpenAIReasoningEffortPolicy(body, maxEffort, mappings, overLimit)
	if changed && err == nil && c != nil && c.Request != nil {
		requested := service.RequestedReasoningEffortFromBody(body)
		c.Request = c.Request.WithContext(service.WithRequestedReasoningEffort(c.Request.Context(), requested))
	}
	return capped, changed, err
}

func bindOpenAIReasoningEffortPolicyForMessagesRequest(c *gin.Context, apiKey *service.APIKey, body []byte) {
	if c == nil || c.Request == nil {
		return
	}
	// The Messages bridge synthesizes a default effort when output_config.effort
	// is omitted. Bind a group policy only for an explicit client value.
	effort := gjson.GetBytes(body, "output_config.effort")
	if !effort.Exists() || effort.Type != gjson.String || strings.TrimSpace(effort.String()) == "" {
		return
	}
	maxEffort, mappings, overLimit, ok := openAIReasoningEffortPolicyForRequest(c, apiKey)
	if !ok {
		return
	}
	// Reported in usage only if the bound policy later rewrites the effort.
	requested := service.RequestedReasoningEffortFromBody(body)
	ctx := service.WithPendingRequestedReasoningEffort(c.Request.Context(), requested)
	c.Request = c.Request.WithContext(service.WithOpenAIReasoningEffortPolicy(ctx, maxEffort, mappings, overLimit))
}

func groupForcesOpenAIImageTool(c *gin.Context, apiKey *service.APIKey) bool {
	if apiKey == nil {
		return false
	}
	return service.GroupForcesOpenAIImageToolForPlatform(apiKey.Group, effectiveAPIKeyPlatform(c, apiKey))
}

// anthropicReasoningEffortPolicyForRequest returns the group policy for native
// Anthropic Messages requests. Composite mappings may target "minimal", which
// Claude does not accept, so they are raised to "low".
func anthropicReasoningEffortPolicyForRequest(c *gin.Context, apiKey *service.APIKey) (string, []service.ReasoningEffortMapping, string, bool) {
	if apiKey == nil || apiKey.Group == nil {
		return "", nil, "", false
	}
	if apiKey.Group.Platform != service.PlatformAnthropic && apiKey.Group.Platform != service.PlatformComposite {
		return "", nil, "", false
	}
	if effectiveAPIKeyPlatform(c, apiKey) != service.PlatformAnthropic {
		return "", nil, "", false
	}
	maxEffort := apiKey.Group.MaxReasoningEffort
	if service.NormalizeMaxReasoningEffort(maxEffort) == "minimal" {
		maxEffort = "low"
	}
	mappings := apiKey.Group.ReasoningEffortMappings
	for i := range mappings {
		if service.NormalizeMaxReasoningEffort(mappings[i].To) == "minimal" {
			mappings = append([]service.ReasoningEffortMapping(nil), apiKey.Group.ReasoningEffortMappings...)
			for j := range mappings {
				if service.NormalizeMaxReasoningEffort(mappings[j].To) == "minimal" {
					mappings[j].To = "low"
				}
			}
			break
		}
	}
	return maxEffort, mappings, apiKey.Group.MaxReasoningEffortOverLimit, true
}

func applyAnthropicReasoningEffortPolicyForRequest(c *gin.Context, apiKey *service.APIKey, body []byte) ([]byte, bool, error) {
	maxEffort, mappings, overLimit, ok := anthropicReasoningEffortPolicyForRequest(c, apiKey)
	if !ok {
		return body, false, nil
	}
	return applyReasoningEffortPolicyRecordingRequested(c, body, maxEffort, mappings, overLimit)
}

// Compatibility routes carry OpenAI effort fields before conversion to Anthropic.
func applyAnthropicCompatEffortPolicyForRequest(c *gin.Context, apiKey *service.APIKey, body []byte) ([]byte, bool, error) {
	if apiKey == nil || apiKey.Group == nil {
		return body, false, nil
	}
	if effectiveAPIKeyPlatform(c, apiKey) != service.PlatformAnthropic {
		return applyOpenAIReasoningEffortPolicyForRequest(c, apiKey, body)
	}
	return applyReasoningEffortPolicyRecordingRequested(c, body, apiKey.Group.MaxReasoningEffort, apiKey.Group.ReasoningEffortMappings, apiKey.Group.MaxReasoningEffortOverLimit)
}

func openAIWSReasoningEffortPolicyForAccount(c *gin.Context, apiKey *service.APIKey, account *service.Account) (string, []service.ReasoningEffortMapping, string, bool) {
	if maxEffort, mappings, overLimit, ok := openAIReasoningEffortPolicyForRequest(c, apiKey); ok {
		return maxEffort, mappings, overLimit, true
	}
	if compositePoolAttemptPolicyApplies(c, apiKey) && account != nil && account.Platform == service.PlatformOpenAI && apiKey != nil && apiKey.Group != nil {
		return apiKey.Group.MaxReasoningEffort, apiKey.Group.ReasoningEffortMappings, apiKey.Group.MaxReasoningEffortOverLimit, true
	}
	return "", nil, "", false
}
