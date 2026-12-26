package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/geminicli"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
	middleware2 "github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/server/middleware"

	"github.com/gin-gonic/gin"
)

// Models handles listing available models
// GET /v1/models
// Returns models based on account configurations (model_mapping whitelist)
// Falls back to default models if no whitelist is configured
func (h *GatewayHandler) Models(c *gin.Context) {
	apiKey, _ := middleware2.GetAPIKeyFromContext(c)
	ctx := c.Request.Context()
	if forced, ok := middleware2.GetForcePlatformFromContext(c); ok && strings.TrimSpace(forced) != "" {
		ctx = context.WithValue(ctx, ctxkey.ForcePlatform, strings.TrimSpace(forced))
		c.Request = c.Request.WithContext(ctx)
	}
	if apiKey != nil && len(apiKey.GroupBindings) > 0 {
		bindings := domain.EligibleAPIKeyGroupBindings(apiKey)
		if len(bindings) != 1 || len(apiKey.GroupBindings) > 1 {
			models, platform := h.apiKeyBindingsAvailableModels(c.Request.Context(), bindings)
			if forcedPlatform, ok := middleware2.GetForcePlatformFromContext(c); ok && strings.TrimSpace(forcedPlatform) != "" {
				platform = strings.TrimSpace(forcedPlatform)
			}
			writeModelsList(c, platform, models)
			return
		}
	}

	var groupID *int64
	var platform string

	if apiKey != nil && apiKey.Group != nil {
		groupID = &apiKey.Group.ID
		platform = apiKey.Group.Platform
	}
	if forcedPlatform, ok := middleware2.GetForcePlatformFromContext(c); ok && strings.TrimSpace(forcedPlatform) != "" {
		platform = strings.TrimSpace(forcedPlatform)
	}

	if platform == domain.PlatformOpenAI && apiKey != nil && apiKey.Group.HasPinnedManifest() {
		if metadataPriorityAdmissionEnabled(c, h.concurrencyHelper) {
			subject, ok := middleware2.GetAuthSubjectFromContext(c)
			if !ok {
				c.AbortWithStatus(http.StatusUnauthorized)
				return
			}
			release, err := acquireMetadataUserSlot(c, h.concurrencyHelper, subject)
			if err != nil {
				c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": gin.H{"type": "rate_limit_error", "message": "Model discovery concurrency limit exceeded"}})
				return
			}
			if release != nil {
				defer release()
			}
		}
		servePinnedCatalog(c, h.openAIGatewayService, apiKey.Group, false, h.maxAccountSwitches)
		return
	}
	filter := h.gatewayService.ChannelModelFilter(ctx, groupID)
	if platform == domain.PlatformComposite {
		availableModels := h.compositeAvailableModels(c.Request.Context(), groupID, true)
		if apiKey != nil && apiKey.Group != nil && apiKey.Group.ModelAllowlistEnabled() {
			source := availableModels
			if len(source) == 0 {
				source = defaultModelIDsForPlatform(domain.PlatformComposite)
			}
			writeAllowlistedModelsList(c, domain.PlatformComposite, filter.FilterIDs(apiKey.Group.ModelAllowlist.FilterForListing(source)))
			return
		}
		if apiKey != nil && apiKey.Group != nil && apiKey.Group.CustomModelsListEnabled() {
			availableModels = filterModelsByCustomList(availableModels, defaultModelIDsForPlatform(domain.PlatformComposite), apiKey.Group.ModelsListConfig.Models)
			writeCustomModelsList(c, domain.PlatformComposite, filter.FilterIDs(availableModels))
			return
		}
		if len(availableModels) > 0 {
			writeModelsList(c, domain.PlatformComposite, filter.FilterIDs(availableModels))
			return
		}
		writeModelsList(c, domain.PlatformComposite, filter.FilterIDs(defaultModelIDsForPlatform(domain.PlatformComposite)))
		return
	}

	// Get available models from account configurations for the selected group platform.
	availableModels, videoSources := h.gatewayService.GetAvailableModelsWithVideoSources(c.Request.Context(), groupID, platform)
	if platform == domain.PlatformMultimodal {
		if apiKey != nil && apiKey.Group != nil && apiKey.Group.ModelAllowlistEnabled() {
			availableModels = apiKey.Group.ModelAllowlist.FilterForListing(availableModels)
		} else if apiKey != nil && apiKey.Group != nil && apiKey.Group.CustomModelsListEnabled() {
			availableModels = filterModelsByCustomList(availableModels, nil, apiKey.Group.ModelsListConfig.Models)
		}
		writeModelsWithVideoSources(c, filter.FilterIDs(availableModels), platform, true, videoSources)
		return
	}
	if apiKey != nil && apiKey.Group != nil && apiKey.Group.ModelAllowlistEnabled() {
		source := modelListingSource(platform, availableModels, defaultModelIDsForPlatform(platform))
		writeAllowlistedModelsList(c, platform, filter.FilterIDs(apiKey.Group.ModelAllowlist.FilterForListing(source)))
		return
	}
	if apiKey != nil && apiKey.Group != nil && apiKey.Group.CustomModelsListEnabled() {
		fallbackModels := defaultModelIDsForPlatform(platform)
		if platform == domain.PlatformOpenAI && availableModels != nil {
			fallbackModels = nil
		}
		availableModels = filterModelsByCustomList(customModelsListSource(platform, availableModels, fallbackModels), fallbackModels, apiKey.Group.ModelsListConfig.Models)
		writeCustomModelsList(c, platform, filter.FilterIDs(availableModels))
		return
	}

	if len(availableModels) > 0 || (platform == domain.PlatformOpenAI && availableModels != nil) {
		writeModelsList(c, platform, filter.FilterIDs(availableModels))
		return
	}

	// Fallback to default models
	if platform == domain.PlatformOpenAI {
		writeModelsListResponse(c, filterDefaultModels(openai.DefaultModels, filter, func(m openai.Model) string { return m.ID }))
		return
	}

	if platform == domain.PlatformGemini {
		writeModelsListResponse(c, filterDefaultModels(geminicli.DefaultModels, filter, func(m geminicli.Model) string { return m.ID }))
		return
	}
	if platform == domain.PlatformTypeSafe {
		writeModelsList(c, platform, filter.FilterIDs([]string{"jev-latest"}))
		return
	}
	if platform == domain.PlatformGrok {
		writeGrokModelsList(c, filter.FilterIDs(xai.DefaultModelIDs()))
		return
	}
	if platform == domain.PlatformMultimodal {
		writeModelsList(c, platform, filter.FilterIDs(defaultModelIDsForPlatform(platform)))
		return
	}
	if domain.IsCNProvider(platform) || platform == domain.PlatformOllamaCloud || platform == domain.PlatformOpenCodeGo {
		writeModelsList(c, platform, filter.FilterIDs(defaultModelIDsForPlatform(platform)))
		return
	}

	writeModelsListResponse(c, filterDefaultModels(claude.DefaultModels, filter, func(m claude.Model) string { return m.ID }))
}

func (h *GatewayHandler) apiKeyBindingsAvailableModels(ctx context.Context, bindings []domain.APIKeyRuntimeGroupBinding) ([]string, string) {
	seen := make(map[string]struct{})
	models := make([]string, 0)
	platform := domain.PlatformAnthropic
	loaded := make(map[int64][]string, len(bindings))
	for i := range bindings {
		group := bindings[i].Group
		if group == nil {
			continue
		}
		platform = group.Platform
		groupID := group.ID
		groupModels, ok := loaded[groupID]
		if !ok {
			if group.Platform == domain.PlatformComposite {
				groupModels = h.compositeAvailableModels(ctx, &groupID, true)
			} else {
				catalog, _ := h.gatewayService.GroupModelCatalog(ctx, &groupID)
				var linked bool
				groupModels, linked = catalog[group.Platform]
				if linked && groupModels == nil {
					groupModels = defaultModelIDsForPlatform(group.Platform)
				}
			}
			loaded[groupID] = groupModels
		}
		if group.CustomModelsListEnabled() {
			fallback := defaultModelIDsForPlatform(group.Platform)
			if group.Platform == domain.PlatformOpenAI && groupModels != nil {
				fallback = nil
			}
			groupModels = filterModelsByCustomList(customModelsListSource(group.Platform, groupModels, fallback), fallback, group.ModelsListConfig.Models)
		}
		if group.ModelAllowlistEnabled() {
			fallback := defaultModelIDsForPlatform(group.Platform)
			groupModels = group.ModelAllowlist.FilterForListing(modelListingSource(group.Platform, groupModels, fallback))
		}
		for _, model := range h.gatewayService.ChannelModelFilter(ctx, &groupID).FilterIDs(groupModels) {
			model = strings.TrimSpace(model)
			if model == "" {
				continue
			}
			if _, exists := seen[model]; exists {
				continue
			}
			seen[model] = struct{}{}
			models = append(models, model)
		}
	}
	return models, platform
}

func (h *GatewayHandler) compositeAvailableModels(ctx context.Context, groupID *int64, includeSystemOne bool) []string {
	if h == nil || h.gatewayService == nil {
		return nil
	}
	seen := make(map[string]struct{})
	models := make([]string, 0)
	catalog, _ := h.gatewayService.GroupModelCatalog(ctx, groupID)
	for _, platform := range []string{
		domain.PlatformAnthropic, domain.PlatformGemini, domain.PlatformOpenAI, domain.PlatformAntigravity, domain.PlatformGrok,
		domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax,
		domain.PlatformOpenCodeGo, domain.PlatformCommandCode, domain.PlatformCline, domain.PlatformOllamaCloud, domain.PlatformTypeSafe, domain.PlatformMultimodal,
	} {
		if platform == domain.PlatformTypeSafe && !includeSystemOne {
			continue
		}
		platformModels, linked := catalog[platform]
		if platformModels == nil {
			if linked {
				platformModels = defaultModelIDsForPlatform(platform)
			}
		}
		for _, model := range platformModels {
			model = strings.TrimSpace(model)
			if model == "" {
				continue
			}
			if _, ok := seen[model]; ok {
				continue
			}
			seen[model] = struct{}{}
			models = append(models, model)
		}
	}
	if routeModels, err := h.gatewayService.GetCompositeRouteModels(ctx, groupID, "", includeSystemOne); err == nil {
		for _, model := range routeModels {
			if _, exists := seen[model]; !exists {
				seen[model] = struct{}{}
				models = append(models, model)
			}
		}
	}
	return models
}

func writeModelsList(c *gin.Context, platform string, modelIDs []string) {
	if platform == domain.PlatformOpenAI {
		writeOpenAIModelsList(c, modelIDs, true)
		return
	}
	if platform == domain.PlatformGrok {
		writeGrokModelsList(c, modelIDs)
		return
	}
	if platform == domain.PlatformMultimodal {
		writeOpenAIModelsListOwnedBy(c, modelIDs, domain.PlatformMultimodal, true)
		return
	}
	models := make([]claude.Model, 0, len(modelIDs))
	for _, modelID := range modelIDs {
		models = append(models, claude.Model{
			ID:          modelID,
			Type:        "model",
			DisplayName: modelID,
			CreatedAt:   "2024-01-01T00:00:00Z",
		})
	}
	writeModelsListResponse(c, models)
}

func writeCustomModelsList(c *gin.Context, platform string, modelIDs []string) {
	if platform == domain.PlatformOpenAI {
		writeOpenAIModelsList(c, modelIDs)
		return
	}
	writeModelsList(c, platform, modelIDs)
}

func writeAllowlistedModelsList(c *gin.Context, platform string, modelIDs []string) {
	if platform == domain.PlatformOpenAI {
		writeOpenAIModelsList(c, modelIDs)
		return
	}
	writeModelsList(c, platform, modelIDs)
}

type grokReasoningEffortOption struct {
	Value   string `json:"value"`
	Label   string `json:"label"`
	Default bool   `json:"default,omitempty"`
}

type grokModelListItem struct {
	xai.Model
	SupportsReasoningEffort bool                        `json:"supportsReasoningEffort,omitempty"`
	ReasoningEffort         string                      `json:"reasoningEffort,omitempty"`
	ReasoningEfforts        []grokReasoningEffortOption `json:"reasoningEfforts,omitempty"`
}

func writeGrokModelsList(c *gin.Context, modelIDs []string) {
	defaults := xai.DefaultModels()
	defaultsByID := make(map[string]xai.Model, len(defaults))
	for _, model := range defaults {
		defaultsByID[model.ID] = model
	}

	models := make([]grokModelListItem, 0, len(modelIDs))
	for _, modelID := range modelIDs {
		model, ok := defaultsByID[modelID]
		if !ok {
			model = xai.Model{
				ID:          modelID,
				Object:      "model",
				OwnedBy:     "xai",
				DisplayName: modelID,
			}
		}
		item := grokModelListItem{Model: model}
		if grokModelSupportsConfigurableReasoning(modelID) {
			item.SupportsReasoningEffort = true
			item.ReasoningEffort = "high"
			item.ReasoningEfforts = []grokReasoningEffortOption{
				{Value: "low", Label: "Low"},
				{Value: "medium", Label: "Medium"},
				{Value: "high", Label: "High", Default: true},
			}
		}
		models = append(models, item)
	}

	writeModelsListResponse(c, models)
}

// writeModelsListResponse serves both the collection and optional
// /models/:model retrieval. Collection responses retain their existing shape;
// item retrieval returns the complete selected entry with all capability fields.
func writeModelsListResponse(c *gin.Context, models any) {
	if c == nil || c.Param("model") == "" {
		c.JSON(http.StatusOK, gin.H{"object": "list", "data": models})
		return
	}
	body, err := json.Marshal(gin.H{"object": "list", "data": models})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"type": "api_error", "message": "Failed to encode model catalogue"}})
		return
	}
	var envelope struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": gin.H{"type": "upstream_error", "message": "Invalid model catalogue"}})
		return
	}
	wanted := c.Param("model")
	for _, raw := range envelope.Data {
		var entry struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &entry); err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": gin.H{"type": "upstream_error", "message": "Invalid model catalogue entry"}})
			return
		}
		if entry.ID == wanted {
			c.Data(http.StatusOK, "application/json", raw)
			return
		}
	}
	c.JSON(http.StatusNotFound, gin.H{"error": gin.H{
		"type": "invalid_request_error", "code": "model_not_found", "param": "model",
		"message": fmt.Sprintf("Model %q does not exist or is not available for this group", wanted),
	}})
}

func grokModelSupportsConfigurableReasoning(modelID string) bool {
	switch strings.ToLower(strings.TrimSpace(modelID)) {
	case "grok-4.5", "grok-4.5-latest", "grok", "grok-latest", "grok-build", "grok-build-latest", "grok-build-0.1":
		return true
	default:
		return false
	}
}

func writeOpenAIModelsList(c *gin.Context, modelIDs []string, legacyCreatedAt ...bool) {
	writeOpenAIModelsListOwnedBy(c, modelIDs, "openai", len(legacyCreatedAt) > 0 && legacyCreatedAt[0])
}

// writeOpenAIModelsListOwnedBy renders an OpenAI-shaped catalogue while
// stamping unknown model IDs with the owning platform. Multimodal models are
// not part of the OpenAI default catalogue, so they must not be reported as
// owned by "openai".
func writeOpenAIModelsListOwnedBy(c *gin.Context, modelIDs []string, ownedBy string, legacyCreatedAt bool) {
	writeModelsWithVideoSources(c, modelIDs, ownedBy, legacyCreatedAt, gatewaycore.VideoSources{})
}

func writeModelsWithVideoSources(c *gin.Context, modelIDs []string, ownedBy string, legacyCreatedAt bool, videoSources gatewaycore.VideoSources) {
	defaultsByID := make(map[string]openai.Model, len(openai.DefaultModels))
	for _, model := range openai.DefaultModels {
		defaultsByID[model.ID] = model
	}

	type listedModel struct {
		openai.Model
		CreatedAt        string   `json:"created_at,omitempty"`
		OutputModalities []string `json:"output_modalities,omitempty"`
	}
	createdAt := ""
	if legacyCreatedAt {
		createdAt = "2024-01-01T00:00:00Z"
	}
	models := make([]listedModel, 0, len(modelIDs))
	for _, modelID := range modelIDs {
		modes, _ := videoSources.OutputModalities(modelID)
		source := ownedBy
		if _, ok := videoSources.Rules(modelID); ok {
			source = gatewaycore.ThirdPartyVideoSource
		} else if model, ok := defaultsByID[modelID]; ok {
			models = append(models, listedModel{Model: model, CreatedAt: createdAt, OutputModalities: modes})
			continue
		}
		models = append(models, listedModel{Model: openai.Model{
			ID:          modelID,
			Object:      "model",
			Created:     1704067200,
			OwnedBy:     source,
			Type:        "model",
			DisplayName: modelID,
		}, CreatedAt: createdAt, OutputModalities: modes})
	}
	writeModelsListResponse(c, models)
}

func customModelsListSource(platform string, availableModels, fallbackModels []string) []string {
	if platform == domain.PlatformOpenAI && availableModels != nil {
		return availableModels
	}
	if platform == domain.PlatformAnthropic && len(availableModels) > 0 {
		return mergeModelIDs(availableModels, fallbackModels)
	}
	return availableModels
}

func modelListingSource(platform string, availableModels, fallbackModels []string) []string {
	if platform == domain.PlatformOpenAI && availableModels != nil {
		return availableModels
	}
	if len(availableModels) == 0 {
		return fallbackModels
	}
	if platform == domain.PlatformAnthropic {
		return mergeModelIDs(availableModels, fallbackModels)
	}
	return availableModels
}

func filterModelsByCustomList(availableModels, fallbackModels, selectedModels []string) []string {
	if len(selectedModels) == 0 {
		return availableModels
	}
	source := availableModels
	if len(source) == 0 {
		source = fallbackModels
	}
	if len(source) == 0 {
		return nil
	}

	allowed := make([]string, 0, len(source))
	for _, model := range source {
		model = strings.TrimSpace(model)
		if model != "" {
			allowed = append(allowed, model)
		}
	}

	seen := make(map[string]struct{}, len(selectedModels))
	filtered := make([]string, 0, len(selectedModels))
	for _, model := range selectedModels {
		model = strings.TrimSpace(model)
		if model == "" {
			continue
		}
		if !customModelsListAllowsModel(allowed, model) {
			continue
		}
		if _, ok := seen[model]; ok {
			continue
		}
		seen[model] = struct{}{}
		filtered = append(filtered, model)
	}
	return filtered
}

func customModelsListAllowsModel(availablePatterns []string, model string) bool {
	for _, pattern := range availablePatterns {
		if pattern == model {
			return true
		}
		if strings.HasSuffix(pattern, "*") && strings.HasPrefix(model, strings.TrimSuffix(pattern, "*")) {
			return true
		}
	}
	return false
}

func defaultModelIDsForPlatform(platform string) []string {
	switch platform {
	case domain.PlatformOpenAI:
		return openai.DefaultModelIDs()
	case domain.PlatformGemini:
		ids := make([]string, 0, len(geminicli.DefaultModels))
		for _, model := range geminicli.DefaultModels {
			ids = append(ids, model.ID)
		}
		return ids
	case domain.PlatformAntigravity:
		models := antigravity.DefaultModels()
		ids := make([]string, 0, len(models))
		for _, model := range models {
			ids = append(ids, model.ID)
		}
		return ids
	case domain.PlatformAnthropic:
		ids := make([]string, 0, len(claude.DefaultModels)+len(antigravity.DefaultModels()))
		for _, model := range claude.DefaultModels {
			ids = append(ids, model.ID)
		}
		for _, model := range antigravity.DefaultModels() {
			ids = append(ids, model.ID)
		}
		return mergeModelIDs(ids, nil)
	case domain.PlatformGrok:
		return xai.DefaultModelIDs()
	case domain.PlatformMultimodal:
		return approuting.DefaultMultimodalModelIDs()
	case domain.PlatformKimi:
		return []string{"kimi-k3.1-pro", "kimi-k3.1-pro-highspeed", "kimi-k3", "kimi-k2.7-code", "kimi-k2.7-code-highspeed", "kimi-k2.6"}
	case domain.PlatformZhipu:
		return []string{"glm-5.3", "glm-5.3-flash", "glm-5.3-flashx", "glm-5.2", "glm-5.1", "glm-5", "glm-4.7", "glm-4.6"}
	case domain.PlatformDeepseek:
		return []string{"deepseek-flash", "deepseek-v4-pro", "deepseek-v4-flash", "deepseek-v4-flash-vision-exp"}
	case domain.PlatformMiniMax:
		return gatewaycore.DefaultMiniMaxModelIDs()
	case domain.PlatformTypeSafe:
		return []string{"jev-latest"}
	case domain.PlatformOpenCodeGo:
		return approuting.DefaultOpenCodeGoModelIDs()
	case domain.PlatformCommandCode:
		return approuting.DefaultCommandCodeModelIDs()
	case domain.PlatformOllamaCloud:
		return domain.DefaultOllamaCloudModelIDs()
	case domain.PlatformCline:
		return approuting.DefaultClineModelIDs()
	case domain.PlatformComposite:
		ids := make([]string, 0)
		seen := make(map[string]struct{})
		for _, concretePlatform := range []string{
			domain.PlatformAnthropic, domain.PlatformGemini, domain.PlatformOpenAI, domain.PlatformAntigravity, domain.PlatformGrok,
			domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax,
			domain.PlatformOpenCodeGo, domain.PlatformCommandCode, domain.PlatformCline, domain.PlatformOllamaCloud, domain.PlatformMultimodal,
		} {
			for _, id := range defaultModelIDsForPlatform(concretePlatform) {
				if _, ok := seen[id]; ok {
					continue
				}
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
		}
		return ids
	default:
		ids := make([]string, 0, len(claude.DefaultModels))
		for _, model := range claude.DefaultModels {
			ids = append(ids, model.ID)
		}
		return ids
	}
}

func mergeModelIDs(primary, secondary []string) []string {
	seen := make(map[string]struct{}, len(primary)+len(secondary))
	merged := make([]string, 0, len(primary)+len(secondary))
	for _, models := range [][]string{primary, secondary} {
		for _, model := range models {
			model = strings.TrimSpace(model)
			if model == "" {
				continue
			}
			if _, ok := seen[model]; ok {
				continue
			}
			seen[model] = struct{}{}
			merged = append(merged, model)
		}
	}
	return merged
}

// AntigravityModels 返回 Antigravity 支持的全部模型
// GET /antigravity/models
func (h *GatewayHandler) AntigravityModels(c *gin.Context) {
	models := antigravity.DefaultModels()
	if apiKey, ok := middleware2.GetAPIKeyFromContext(c); ok && apiKey != nil && apiKey.Group != nil {
		filter := h.gatewayService.ChannelModelFilter(context.WithValue(c.Request.Context(), ctxkey.ForcePlatform, domain.PlatformAntigravity), &apiKey.Group.ID)
		filtered := make([]antigravity.ClaudeModel, 0, len(models))
		for _, model := range models {
			if (!apiKey.Group.ModelAllowlistEnabled() || apiKey.Group.ModelAllowlist.Allows(model.ID)) && (filter == nil || filter(model.ID)) {
				filtered = append(filtered, model)
			}
		}
		models = filtered
	}
	c.JSON(http.StatusOK, gin.H{
		"object": "list",
		"data":   models,
	})
}

func cloneAPIKeyWithGroup(apiKey *domain.APIKey, group *domain.Group) *domain.APIKey {
	if apiKey == nil || group == nil {
		return apiKey
	}
	cloned := *apiKey
	groupID := group.ID
	cloned.GroupID = &groupID
	cloned.Group = group
	return &cloned
}

func filterDefaultModels[T any](models []T, filter gatewaycore.ChannelModelFilter, id func(T) string) []T {
	if filter == nil {
		return models
	}
	out := make([]T, 0, len(models))
	for _, model := range models {
		if filter(id(model)) {
			out = append(out, model)
		}
	}
	return out
}
