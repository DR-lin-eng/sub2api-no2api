package routing

import (
	"context"
	"strings"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// PlazaGroupAccountSource provides the schedulable accounts belonging to a group
// so Model Plaza only exposes models that at least one schedulable account in
// that group can actually serve.
type PlazaGroupAccountSource interface {
	ListGroupModelCatalogAccounts(ctx context.Context, groupID int64) ([]domain.Account, error)
}

type plazaGroupAccountCache struct {
	source  PlazaGroupAccountSource
	byGroup map[int64][]domain.Account
}

func newPlazaGroupAccountCache(source PlazaModelSource) *plazaGroupAccountCache {
	accSource, _ := source.(PlazaGroupAccountSource)
	if accSource == nil {
		return nil
	}
	return &plazaGroupAccountCache{
		source:  accSource,
		byGroup: make(map[int64][]domain.Account),
	}
}

func (c *plazaGroupAccountCache) accountsForGroup(ctx context.Context, groupID int64) ([]domain.Account, error) {
	if c == nil || c.source == nil {
		return nil, nil
	}
	if accounts, ok := c.byGroup[groupID]; ok {
		return accounts, nil
	}
	accounts, err := c.source.ListGroupModelCatalogAccounts(ctx, groupID)
	if err != nil {
		return nil, err
	}
	c.byGroup[groupID] = accounts
	return accounts, nil
}

type plazaAvailableModelsCache struct {
	source PlazaModelSource
	memo   map[plazaGroupPlatformKey][]string
	loaded map[plazaGroupPlatformKey]bool
}

type plazaGroupPlatformKey struct {
	groupID  int64
	platform string
}

func newPlazaAvailableModelsCache(source PlazaModelSource) *plazaAvailableModelsCache {
	if source == nil {
		return nil
	}
	return &plazaAvailableModelsCache{
		source: source,
		memo:   make(map[plazaGroupPlatformKey][]string),
		loaded: make(map[plazaGroupPlatformKey]bool),
	}
}

func (c *plazaAvailableModelsCache) get(ctx context.Context, groupID int64, platform string) []string {
	if c == nil || c.source == nil {
		return nil
	}
	key := plazaGroupPlatformKey{groupID: groupID, platform: platform}
	if c.loaded[key] {
		return c.memo[key]
	}
	gid := groupID
	models := c.source.GetAvailableModels(ctx, &gid, platform)
	c.memo[key] = models
	c.loaded[key] = true
	return models
}

// groupAllowsPlazaModel checks group-level allowlist and custom models list rules.
func groupAllowsPlazaModel(group *domain.Group, modelName string) bool {
	if group == nil {
		return true
	}
	modelName = strings.TrimSpace(modelName)
	if modelName == "" {
		return false
	}
	if group.ModelAllowlistEnabled() && !group.ModelAllowlist.Allows(modelName) {
		return false
	}
	if group.CustomModelsListEnabled() {
		matched := false
		for _, allowed := range group.ModelsListConfig.Models {
			if strings.EqualFold(strings.TrimSpace(allowed), modelName) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// channelMappedTargetModel resolves a channel-level model mapping for (platform, modelName)
// using exact match first and longest wildcard prefix match second.
func channelMappedTargetModel(ch *domain.Channel, platform, modelName string) string {
	if ch == nil || len(ch.ModelMapping) == 0 {
		return ""
	}
	mapping := ch.ModelMapping[platform]
	if len(mapping) == 0 {
		return ""
	}
	lower := strings.ToLower(strings.TrimSpace(modelName))
	if lower == "" {
		return ""
	}
	bestWildLen := -1
	bestWildTarget := ""
	for src, dst := range mapping {
		srcTrim := strings.TrimSpace(src)
		dstTrim := strings.TrimSpace(dst)
		if srcTrim == "" || dstTrim == "" {
			continue
		}
		if prefix, isWild := domain.SplitWildcardSuffix(srcTrim); isWild {
			prefixLower := strings.ToLower(prefix)
			if strings.HasPrefix(lower, prefixLower) && len(prefixLower) > bestWildLen {
				bestWildLen = len(prefixLower)
				bestWildTarget = dstTrim
			}
			continue
		}
		if strings.EqualFold(srcTrim, lower) {
			return dstTrim
		}
	}
	return bestWildTarget
}

// channelAllowsAutoModel returns false when the group's active channel restricts
// models and modelName does not match any pricing entry for platform.
func channelAllowsAutoModel(ch *domain.Channel, platform, modelName string) bool {
	if ch == nil || !ch.RestrictModels {
		return true
	}
	modelLower := domain.NormalizeChannelPricingModelName(modelName)
	if modelLower == "" {
		return false
	}
	for i := range ch.ModelPricing {
		pricing := &ch.ModelPricing[i]
		if !strings.EqualFold(pricing.Platform, platform) {
			continue
		}
		for _, candidate := range pricing.Models {
			if prefix, isWild := domain.SplitWildcardSuffix(candidate); isWild {
				if strings.HasPrefix(modelLower, domain.NormalizeChannelPricingModelName(prefix)) {
					return true
				}
				continue
			}
			if domain.NormalizeChannelPricingModelName(candidate) == modelLower {
				return true
			}
		}
	}
	return false
}

func accountMatchesPlazaPlatform(acc *domain.Account, platform string) bool {
	if acc == nil {
		return false
	}
	if acc.Platform == platform {
		return true
	}
	if (platform == domain.PlatformAnthropic || platform == domain.PlatformGemini) &&
		acc.Platform == domain.PlatformAntigravity && acc.IsMixedSchedulingEnabled() {
		return true
	}
	return false
}

func accountsSupportPlazaModel(accounts []domain.Account, platform, requestedModel, routedModel string) bool {
	for i := range accounts {
		acc := &accounts[i]
		if !accountMatchesPlazaPlatform(acc, platform) {
			continue
		}
		if acc.IsModelSupportedForRequest(requestedModel, routedModel) {
			return true
		}
	}
	return false
}

func hasMatchingPlatformAccount(accounts []domain.Account, platform string) bool {
	for i := range accounts {
		if accountMatchesPlazaPlatform(&accounts[i], platform) {
			return true
		}
	}
	return false
}

func hasUnrestrictedAccountForPlatform(accounts []domain.Account, platform string) bool {
	for i := range accounts {
		acc := &accounts[i]
		if !accountMatchesPlazaPlatform(acc, platform) {
			continue
		}
		if acc.IsOpenAIPassthroughEnabled() && !acc.IsOpenAIPassthroughModelFilterEnabled() {
			return true
		}
		if acc.IsOAuth() && !acc.HasExplicitModelMapping() {
			if _, ok := acc.OAuthSupportedModels(); ok {
				continue
			}
			return true
		}
		if len(acc.GetModelMapping()) == 0 {
			return true
		}
	}
	return false
}

func modelInAvailableList(available []string, requestedModel, routedModel string) bool {
	req := strings.TrimSpace(requestedModel)
	routed := strings.TrimSpace(routedModel)
	for _, candidate := range available {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if req != "" && strings.EqualFold(candidate, req) {
			return true
		}
		if routed != "" && strings.EqualFold(candidate, routed) {
			return true
		}
	}
	return false
}

func resolvePlazaAutoCandidates(
	ctx context.Context,
	group *domain.Group,
	groupChannel *domain.Channel,
	platform string,
	accountCache *plazaGroupAccountCache,
	availableCache *plazaAvailableModelsCache,
) ([]string, error) {
	var rawCandidates []string
	var groupAccounts []domain.Account

	if accountCache != nil {
		var err error
		groupAccounts, err = accountCache.accountsForGroup(ctx, group.ID)
		if err != nil {
			return nil, err
		}
		if !hasMatchingPlatformAccount(groupAccounts, platform) {
			return nil, nil
		}
		available := availableCache.get(ctx, group.ID, platform)
		switch {
		case available != nil && hasUnrestrictedAccountForPlatform(groupAccounts, platform):
			rawCandidates = mergePlazaModelIDs(available, plazaDefaultModelCandidateIDs(platform))
		case available != nil:
			rawCandidates = available
		default:
			rawCandidates = plazaDefaultModelCandidateIDs(platform)
		}
	} else if availableCache != nil {
		available := availableCache.get(ctx, group.ID, platform)
		if available != nil {
			rawCandidates = available
		} else {
			rawCandidates = plazaDefaultModelCandidateIDs(platform)
		}
	} else {
		rawCandidates = plazaDefaultModelCandidateIDs(platform)
	}

	filtered := make([]string, 0, len(rawCandidates))
	for _, modelName := range rawCandidates {
		modelName = strings.TrimSpace(modelName)
		if modelName == "" {
			continue
		}
		if !groupAllowsPlazaModel(group, modelName) {
			continue
		}
		if !channelAllowsAutoModel(groupChannel, platform, modelName) {
			continue
		}
		if accountCache != nil {
			routed := channelMappedTargetModel(groupChannel, platform, modelName)
			if !accountsSupportPlazaModel(groupAccounts, platform, modelName, routed) {
				continue
			}
		}
		filtered = append(filtered, modelName)
	}
	return filtered, nil
}

func plazaAutoPlatforms(groupPlatform string) []string {
	switch groupPlatform {
	case domain.PlatformComposite:
		return matchingPlatforms(groupPlatform)
	case domain.PlatformAnthropic, domain.PlatformGemini, domain.PlatformOpenAI, domain.PlatformAntigravity, domain.PlatformGrok,
		domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax, domain.PlatformOpenCodeGo, domain.PlatformCommandCode, domain.PlatformCline, domain.PlatformMultimodal:
		return []string{groupPlatform}
	default:
		return nil
	}
}

func plazaDefaultModelCandidateIDs(platform string) []string {
	switch platform {
	case domain.PlatformAnthropic, domain.PlatformGemini, domain.PlatformOpenAI, domain.PlatformAntigravity, domain.PlatformGrok,
		domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax, domain.PlatformOpenCodeGo, domain.PlatformCommandCode, domain.PlatformCline, domain.PlatformMultimodal:
		return DefaultModelsListCandidateIDs(platform)
	default:
		return nil
	}
}

func mergePlazaModelIDs(primary, secondary []string) []string {
	seen := make(map[string]struct{}, len(primary)+len(secondary))
	merged := make([]string, 0, len(primary)+len(secondary))
	for _, models := range [][]string{primary, secondary} {
		for _, model := range models {
			model = strings.TrimSpace(model)
			if model == "" {
				continue
			}
			key := strings.ToLower(model)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			merged = append(merged, model)
		}
	}
	return merged
}

func inferModelSupportsVision(lower string) bool {
	if strings.Contains(lower, "image") || strings.Contains(lower, "video") || strings.Contains(lower, "veo") || strings.Contains(lower, "sora") {
		return false
	}
	for _, token := range []string{
		"claude-3", "claude-4", "claude-opus-4", "claude-sonnet-4", "claude-haiku-4",
		"gpt-4o", "gpt-4.1", "gpt-5", "o3", "o4",
		"gemini-", "grok-2-vision", "grok-3", "grok-4", "vl", "kimi-k2.5",
	} {
		if strings.Contains(lower, token) {
			return true
		}
	}
	return false
}

func inferModelSupportsReasoning(lower string) bool {
	for _, token := range []string{
		"o1", "o3", "o4", "gpt-5", "deepseek-r1", "deepseek-reasoner",
		"claude-opus-4", "claude-sonnet-4", "claude-3-7", "claude-3.7",
		"gemini-2.5", "gemini-3", "thinking", "reason", "qwq", "grok-3-mini", "grok-4",
	} {
		if strings.Contains(lower, token) {
			return true
		}
	}
	return false
}

// deepseekOfficialTimePricing returns the display-only recurring peak schedule
// matching BillingService.deepseekPeakMultiplierAt (Beijing weekdays 09:00-12:00
// and 14:00-18:00 at 2x).
func deepseekOfficialTimePricing() *domain.ChannelTimePricing {
	return &domain.ChannelTimePricing{
		Timezone:     "Asia/Shanghai",
		WeekdaysOnly: true,
		Periods: []domain.ChannelTimePricingPeriod{
			{StartTime: "09:00", EndTime: "12:00", Multiplier: 2},
			{StartTime: "14:00", EndTime: "18:00", Multiplier: 2},
		},
	}
}

// plazaAttachDeepSeekOfficialTimePricing attaches the official DeepSeek peak/off-peak
// schedule for display on catalog/fallback-priced DeepSeek models when the group enables
// DeepSeek official peak pricing and no explicit channel TimePricing is configured.
func plazaAttachDeepSeekOfficialTimePricing(
	modelName string,
	pricing *domain.ChannelModelPricing,
	group *domain.Group,
	usesDefaultPricing bool,
) *domain.ChannelModelPricing {
	if !usesDefaultPricing || group == nil || !group.DeepSeekPeakPricingEnabled || pricing == nil {
		return pricing
	}
	if !appbilling.IsDeepSeekModel(modelName) {
		return pricing
	}
	if pricing.BillingMode != "" && pricing.BillingMode != domain.BillingModeToken {
		return pricing
	}
	if pricing.TimePricing != nil && len(pricing.TimePricing.Periods) > 0 {
		return pricing
	}
	cloned := *pricing
	cloned.TimePricing = deepseekOfficialTimePricing()
	return &cloned
}
