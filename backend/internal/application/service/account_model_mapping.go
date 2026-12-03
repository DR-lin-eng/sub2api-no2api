package service

import (
	"reflect"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/typesafe"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
)

// OAuthSupportedModelsExtraKey stores the last successful, upstream observed
// model capability snapshot for an OAuth account. It is deliberately kept in
// accounts.extra instead of credentials.model_mapping: an automatically
// observed snapshot must not turn into a user-visible explicit whitelist or
// overwrite an administrator's mapping.
const OAuthSupportedModelsExtraKey = "oauth_supported_models"

// OpenAIOAuthSupportedModelsExtraKey is retained as a compatibility alias for
// snapshots written by an earlier worker implementation.
const OpenAIOAuthSupportedModelsExtraKey = "openai_oauth_supported_models"

// OAuthSupportedModelsSyncedAtExtraKey records when the capability snapshot
// was obtained. The timestamp is informational; a failed refresh keeps the
// previous known-good snapshot so routing fails closed.
const OAuthSupportedModelsSyncedAtExtraKey = "oauth_supported_models_synced_at"

// OpenAIOAuthSupportedModelsSyncedAtExtraKey is the legacy OpenAI-specific
// timestamp key accepted while rolling upgrades are in progress.
const OpenAIOAuthSupportedModelsSyncedAtExtraKey = "openai_oauth_supported_models_synced_at"

const (
	// OpenAICompactModeAuto follows compact-probe results when deciding compact eligibility.
	OpenAICompactModeAuto = "auto"
	// OpenAICompactModeForceOn always treats the account as compact-supported.
	OpenAICompactModeForceOn = "force_on"
	// OpenAICompactModeForceOff always treats the account as compact-unsupported.
	OpenAICompactModeForceOff = "force_off"
)

func normalizeOpenAICompactMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case OpenAICompactModeForceOn:
		return OpenAICompactModeForceOn
	case OpenAICompactModeForceOff:
		return OpenAICompactModeForceOff
	default:
		return OpenAICompactModeAuto
	}
}

func stringMappingFromRaw(raw any) map[string]string {
	switch mapping := raw.(type) {
	case map[string]any:
		if len(mapping) == 0 {
			return nil
		}
		result := make(map[string]string, len(mapping))
		for key, value := range mapping {
			if str, ok := value.(string); ok {
				result[key] = str
			}
		}
		if len(result) == 0 {
			return nil
		}
		return result
	case map[string]string:
		if len(mapping) == 0 {
			return nil
		}
		result := make(map[string]string, len(mapping))
		for key, value := range mapping {
			result[key] = value
		}
		return result
	default:
		return nil
	}
}

func stringSliceFromRaw(raw any) ([]string, bool) {
	switch value := raw.(type) {
	case string:
		return []string{value}, true
	case []string:
		return append([]string(nil), value...), true
	case []any:
		result := make([]string, 0, len(value))
		for _, item := range value {
			str, ok := item.(string)
			if !ok {
				continue
			}
			result = append(result, str)
		}
		return result, true
	default:
		return nil, false
	}
}

func stringSliceMappingFromRaw(raw any) map[string][]string {
	switch mapping := raw.(type) {
	case map[string]any:
		if len(mapping) == 0 {
			return nil
		}
		result := make(map[string][]string, len(mapping))
		for key, value := range mapping {
			if items, ok := stringSliceFromRaw(value); ok {
				result[key] = items
			}
		}
		if len(result) == 0 {
			return nil
		}
		return result
	case map[string]string:
		if len(mapping) == 0 {
			return nil
		}
		result := make(map[string][]string, len(mapping))
		for key, value := range mapping {
			result[key] = []string{value}
		}
		return result
	case map[string][]string:
		if len(mapping) == 0 {
			return nil
		}
		result := make(map[string][]string, len(mapping))
		for key, value := range mapping {
			result[key] = append([]string(nil), value...)
		}
		return result
	default:
		return nil
	}
}

func (a *Account) GetModelMapping() map[string]string {
	if a.Platform == PlatformTypeSafe {
		if raw, ok := a.Credentials["model_mapping"]; !ok || raw == nil {
			return map[string]string{typesafe.JevLatestModel: typesafe.JevLatestModel}
		}
	}
	credentialsPtr := mapPtr(a.Credentials)
	rawMapping, _ := a.Credentials["model_mapping"].(map[string]any)
	rawPtr := mapPtr(rawMapping)
	rawLen := len(rawMapping)
	rawSig := uint64(0)
	rawSigReady := false

	if a.modelMappingCacheReady &&
		a.modelMappingCacheCredentialsPtr == credentialsPtr &&
		a.modelMappingCacheRawPtr == rawPtr &&
		a.modelMappingCacheRawLen == rawLen {
		rawSig = modelMappingSignature(rawMapping)
		rawSigReady = true
		if a.modelMappingCacheRawSig == rawSig {
			return a.modelMappingCache
		}
	}

	mapping := a.resolveModelMapping(rawMapping)
	if !rawSigReady {
		rawSig = modelMappingSignature(rawMapping)
	}

	a.modelMappingCache = mapping
	a.modelMappingCacheReady = true
	a.modelMappingCacheCredentialsPtr = credentialsPtr
	a.modelMappingCacheRawPtr = rawPtr
	a.modelMappingCacheRawLen = rawLen
	a.modelMappingCacheRawSig = rawSig
	return mapping
}

func (a *Account) resolveModelMapping(rawMapping map[string]any) map[string]string {
	if a.Credentials == nil {
		// Antigravity 平台使用默认映射
		if a.Platform == domain.PlatformAntigravity {
			return domain.DefaultAntigravityModelMapping
		}
		if a.Platform == domain.PlatformGrok {
			return xai.DefaultModelMapping()
		}
		// Bedrock 默认映射由 forwardBedrock 统一处理（需配合 region prefix 调整）
		return nil
	}
	if len(rawMapping) == 0 {
		// Antigravity 平台使用默认映射
		if a.Platform == domain.PlatformAntigravity {
			return domain.DefaultAntigravityModelMapping
		}
		if a.Platform == domain.PlatformGrok {
			return xai.DefaultModelMapping()
		}
		return nil
	}

	result := make(map[string]string)
	for k, v := range rawMapping {
		if s, ok := v.(string); ok {
			result[k] = s
		}
	}
	if len(result) > 0 {
		if a.Platform == domain.PlatformAntigravity {
			ensureAntigravityDefaultPassthroughs(result, []string{
				"gemini-3-flash",
				"gemini-3.1-pro-high",
				"gemini-3.1-pro-low",
				"gemini-3.6-flash",
				"gemini-3.6-flash-high",
				"gemini-3.6-flash-low",
				"gemini-3.6-flash-medium",
				"gemini-3.6-flash-tiered",
				"gemini-3.7-flash",
				"gemini-3.7-flash-high",
				"gemini-3.7-flash-low",
				"gemini-3.7-flash-medium",
				"gemini-3.7-flash-tiered",
				"gemini-3.8-flash",
				"gemini-3.8-flash-high",
				"gemini-3.8-flash-low",
				"gemini-3.8-flash-medium",
				"gemini-3.8-flash-tiered",
			})
			applyAntigravityGemini31ProAliases(result)
		}
		return result
	}

	// Antigravity 平台使用默认映射
	if a.Platform == domain.PlatformAntigravity {
		return domain.DefaultAntigravityModelMapping
	}
	if a.Platform == domain.PlatformGrok {
		return xai.DefaultModelMapping()
	}
	return nil
}

func mapPtr(m map[string]any) uintptr {
	if m == nil {
		return 0
	}
	return reflect.ValueOf(m).Pointer()
}

func ensureAntigravityDefaultPassthrough(mapping map[string]string, model string) {
	if mapping == nil || model == "" {
		return
	}
	if _, exists := mapping[model]; exists {
		return
	}
	for pattern := range mapping {
		if matchWildcard(pattern, model) {
			return
		}
	}
	mapping[model] = model
}

func ensureAntigravityDefaultPassthroughs(mapping map[string]string, models []string) {
	for _, model := range models {
		ensureAntigravityDefaultPassthrough(mapping, model)
	}
}

func applyAntigravityGemini31ProAliases(mapping map[string]string) {
	target := strings.TrimSpace(mapping[domain.AntigravityGemini31ProAgentModel])
	if target == "" {
		return
	}

	aliases := []struct {
		model         string
		legacyTargets map[string]struct{}
	}{
		{
			model: "gemini-3.1-pro",
			legacyTargets: map[string]struct{}{
				"gemini-3.1-pro": {},
			},
		},
		{
			model: "gemini-3.1-pro-high",
			legacyTargets: map[string]struct{}{
				"gemini-3.1-pro-high": {},
			},
		},
		{
			model: "gemini-3.1-pro-preview",
			legacyTargets: map[string]struct{}{
				"gemini-3.1-pro-preview": {},
				"gemini-3.1-pro-high":    {},
			},
		},
	}

	for _, alias := range aliases {
		current, exists := mapping[alias.model]
		if exists {
			if _, legacy := alias.legacyTargets[current]; legacy {
				mapping[alias.model] = target
			}
			continue
		}
		if mappingHasWildcardForModel(mapping, alias.model) {
			continue
		}
		mapping[alias.model] = target
	}
}

func mappingHasWildcardForModel(mapping map[string]string, model string) bool {
	for pattern := range mapping {
		if matchWildcard(pattern, model) {
			return true
		}
	}
	return false
}

func normalizeRequestedModelForLookup(platform, requestedModel string) string {
	trimmed := strings.TrimSpace(requestedModel)
	if trimmed == "" {
		return ""
	}
	if platform != PlatformGemini && platform != PlatformAntigravity {
		return trimmed
	}
	if trimmed == "gemini-3.1-pro-preview-customtools" {
		return "gemini-3.1-pro-preview"
	}
	return trimmed
}

func mappingSupportsRequestedModel(mapping map[string]string, requestedModel string) bool {
	if requestedModel == "" {
		return false
	}
	if _, exists := mapping[requestedModel]; exists {
		return true
	}
	for pattern := range mapping {
		if matchWildcard(pattern, requestedModel) {
			return true
		}
	}
	return false
}

func resolveRequestedModelInMapping(mapping map[string]string, requestedModel string) (mappedModel string, matched bool) {
	if requestedModel == "" {
		return "", false
	}
	if mappedModel, exists := mapping[requestedModel]; exists {
		return mappedModel, true
	}
	return matchWildcardMappingResult(mapping, requestedModel)
}

func resolveRequestedModelInSliceMapping(mapping map[string][]string, requestedModel string) (mappedModels []string, matched bool) {
	if requestedModel == "" {
		return nil, false
	}
	if mappedModels, exists := mapping[requestedModel]; exists {
		return append([]string(nil), mappedModels...), true
	}
	return matchWildcardSliceMappingResult(mapping, requestedModel)
}

// IsModelSupported 检查模型是否在 model_mapping 中（支持通配符）。
// 对 OpenAI OAuth 的空映射，未知模型按 Codex 能力拒绝；渠道级别的别名
// 应通过 IsModelSupportedForRequest 传入映射后的上游模型。
//
// OpenAI OAuth 账号（Codex 上游）的空映射优先使用后台同步的实时能力
// 快照；首次同步或同步失败时回退到已知 Codex/Claude 模型。渠道级别的
// 未知别名会在调度前替换为实际模型后再检查。这样可避免把已下线或未知
// 模型原样发到 Codex，导致不可重试的 400 并错误消耗 OAuth 账号。
func (a *Account) IsModelSupported(requestedModel string) bool {
	return a.IsModelSupportedForRequest(requestedModel, "")
}

// IsModelSupportedForRequest checks account model support while allowing the
// scheduler to provide the model that will actually be sent upstream. This is
// needed for channel aliases: the client-facing alias may be unknown to Codex,
// while the channel has already mapped it to a supported model.
func (a *Account) IsModelSupportedForRequest(requestedModel, routedModel string) bool {
	return supportsOpenAIRequestModel(a, requestedModel, routedModel, false)
}

func (a *Account) isModelMappingSupportedForRequest(requestedModel, routedModel string) bool {
	// 透传模式仅替换认证、模型语义完全交由上游决定，因此放行所有模型。
	// 该短路必须在 model_mapping 判定之前：账号从"白名单模式"切换到透传后，
	// credentials 里常残留旧的非空 model_mapping，若不在此放行，透传账号会被
	// model_mapping 白名单错误排除出候选集，导致 no available accounts / 404（issue #4936）。
	if a.IsOpenAIPassthroughEnabled() {
		if !a.IsOpenAIPassthroughModelFilterEnabled() {
			return true
		}
		mapping := a.GetModelMapping()
		return len(mapping) == 0 || mappingSupportsRequestedModel(mapping, strings.TrimSpace(requestedModel))
	}
	// OAuth accounts with no administrator-provided mapping may have a
	// periodically refreshed upstream capability snapshot. Check it before
	// synthesized platform defaults (Antigravity/Grok) so a removed upstream
	// model is not admitted merely because the built-in compatibility catalog
	// still contains it.
	if a.IsOAuth() && !a.HasExplicitModelMapping() {
		if supportedModels, ok := a.OAuthSupportedModels(); ok {
			return isOAuthSyncedModel(a, requestedModel, routedModel, supportedModels)
		}
	}
	mapping := a.GetModelMapping()
	if len(mapping) == 0 {
		if a.IsOpenAIOAuth() {
			return isOpenAIOAuthServableModel(firstNonEmptyModel(routedModel, requestedModel))
		}
		if a.Platform == PlatformDeepseek {
			return isDeepseekServableModel(firstNonEmptyModel(routedModel, requestedModel))
		}
		return true // 无映射 = 允许所有
	}
	models := []string{requestedModel}
	if a.IsOpenAIOAuth() && strings.TrimSpace(routedModel) != "" && strings.TrimSpace(routedModel) != strings.TrimSpace(requestedModel) {
		// Channel mapping is applied before account mapping during Forward, so
		// once present it is the authoritative Codex capability input. API-key
		// compatibility channels retain their historical alias-first behavior.
		models = []string{routedModel}
	} else if strings.TrimSpace(routedModel) != "" && strings.TrimSpace(routedModel) != strings.TrimSpace(requestedModel) {
		models = append(models, routedModel)
	}
	for _, candidate := range models {
		if strings.TrimSpace(candidate) == "" {
			continue
		}
		if mappingSupportsRequestedModel(mapping, candidate) {
			return true
		}
		normalized := normalizeRequestedModelForLookup(a.Platform, candidate)
		if normalized != candidate && mappingSupportsRequestedModel(mapping, normalized) {
			return true
		}
	}
	return false
}

func firstNonEmptyModel(models ...string) string {
	for _, model := range models {
		if trimmed := strings.TrimSpace(model); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// GetMappedModel 获取映射后的模型名（支持通配符，最长优先匹配）
// 如果未配置 mapping，返回原始模型名
func (a *Account) GetMappedModel(requestedModel string) string {
	mappedModel, _ := a.ResolveMappedModel(requestedModel)
	return mappedModel
}

// ResolveMappedModel 获取映射后的模型名，并返回是否命中了账号级映射。
// matched=true 表示命中了精确映射或通配符映射，即使映射结果与原模型名相同。
func (a *Account) ResolveMappedModel(requestedModel string) (mappedModel string, matched bool) {
	mapping := a.GetModelMapping()
	if len(mapping) == 0 {
		return requestedModel, false
	}
	if mappedModel, matched := resolveRequestedModelInMapping(mapping, requestedModel); matched {
		return mappedModel, true
	}
	normalized := normalizeRequestedModelForLookup(a.Platform, requestedModel)
	if normalized != requestedModel {
		if mappedModel, matched := resolveRequestedModelInMapping(mapping, normalized); matched {
			return mappedModel, true
		}
	}
	return requestedModel, false
}

// GetOpenAICompactMode returns the compact routing mode for an OpenAI account.
// Missing or invalid values fall back to "auto".
func (a *Account) GetOpenAICompactMode() string {
	if a == nil || !a.IsOpenAI() || a.Extra == nil {
		return OpenAICompactModeAuto
	}
	mode, _ := a.Extra["openai_compact_mode"].(string)
	return normalizeOpenAICompactMode(mode)
}

// OpenAICompactSupportKnown reports whether compact capability is known for this
// account and, when known, whether it is supported.
func (a *Account) OpenAICompactSupportKnown() (supported bool, known bool) {
	if a == nil || !a.IsOpenAI() {
		return false, false
	}

	switch a.GetOpenAICompactMode() {
	case OpenAICompactModeForceOn:
		return true, true
	case OpenAICompactModeForceOff:
		return false, true
	}

	if a.Extra == nil {
		return false, false
	}
	supported, ok := a.Extra["openai_compact_supported"].(bool)
	if !ok {
		return false, false
	}
	return supported, true
}

// AllowsOpenAICompact reports whether the account may be considered for compact
// requests. Unknown capability remains allowed to avoid breaking older accounts
// before an explicit probe has been run.
func (a *Account) AllowsOpenAICompact() bool {
	if a == nil || !a.IsOpenAI() {
		return false
	}
	supported, known := a.OpenAICompactSupportKnown()
	if !known {
		return true
	}
	return supported
}

// GetCompactModelMapping returns compact-only model remapping configuration.
// This mapping is intended for /responses/compact only and does not affect
// normal /responses traffic.
func (a *Account) GetCompactModelMapping() map[string]string {
	if a == nil || a.Credentials == nil {
		return nil
	}
	return stringMappingFromRaw(a.Credentials["compact_model_mapping"])
}

// ResolveCompactMappedModel resolves compact-only model remapping and reports
// whether a compact-specific mapping rule matched.
func (a *Account) ResolveCompactMappedModel(requestedModel string) (mappedModel string, matched bool) {
	mapping := a.GetCompactModelMapping()
	if len(mapping) == 0 {
		return requestedModel, false
	}
	if mappedModel, matched := resolveRequestedModelInMapping(mapping, requestedModel); matched {
		return mappedModel, true
	}
	return requestedModel, false
}

// GetCompactModelFallbacks returns compact-only fallback model configuration.
// Values may be either a string model id or a JSON array of model ids. An empty
// array intentionally disables the built-in fallback for that key.
func (a *Account) GetCompactModelFallbacks() map[string][]string {
	if a == nil || a.Credentials == nil {
		return nil
	}
	return stringSliceMappingFromRaw(a.Credentials["compact_model_fallbacks"])
}

// ResolveCompactFallbackModels resolves alternate compact models for a compact
// reroute. It first honors account credentials and then falls back from Codex
// Spark to 5.4 mini by default, because Spark has a smaller and more volatile
// subscription quota than normal Codex models.
func (a *Account) ResolveCompactFallbackModels(requestedModel, mappedModel string) []string {
	requestedModel = strings.TrimSpace(requestedModel)
	mappedModel = strings.TrimSpace(mappedModel)

	mapping := a.GetCompactModelFallbacks()
	configured := false
	var candidates []string
	for _, key := range []string{mappedModel, requestedModel} {
		if key == "" || len(mapping) == 0 {
			continue
		}
		if models, matched := resolveRequestedModelInSliceMapping(mapping, key); matched {
			configured = true
			candidates = append(candidates, models...)
		}
	}
	if !configured && strings.EqualFold(mappedModel, "gpt-5.3-codex-spark") {
		candidates = append(candidates, "gpt-5.4-mini")
	}

	return compactModelFallbackCandidates(candidates, mappedModel)
}

// matchAntigravityWildcard 通配符匹配（仅支持末尾 *）
// 用于 model_mapping 的通配符匹配
func matchAntigravityWildcard(pattern, str string) bool {
	if strings.HasSuffix(pattern, "*") {
		prefix := pattern[:len(pattern)-1]
		return strings.HasPrefix(str, prefix)
	}
	return pattern == str
}

// matchWildcard 通用通配符匹配（仅支持末尾 *）
// 复用 Antigravity 的通配符逻辑，供其他平台使用
func matchWildcard(pattern, str string) bool {
	return matchAntigravityWildcard(pattern, str)
}

func matchWildcardMappingResult(mapping map[string]string, requestedModel string) (string, bool) {
	bestPattern := ""
	bestTarget := ""
	for pattern, target := range mapping {
		if !matchWildcard(pattern, requestedModel) {
			continue
		}
		if bestPattern == "" || len(pattern) > len(bestPattern) || (len(pattern) == len(bestPattern) && pattern < bestPattern) {
			bestPattern = pattern
			bestTarget = target
		}
	}
	if bestPattern == "" {
		return requestedModel, false // 无匹配，返回原始模型名
	}
	return bestTarget, true
}

func matchWildcardSliceMappingResult(mapping map[string][]string, requestedModel string) ([]string, bool) {
	bestPattern := ""
	var bestTarget []string
	for pattern, target := range mapping {
		if !matchWildcard(pattern, requestedModel) {
			continue
		}
		if bestPattern == "" || len(pattern) > len(bestPattern) || (len(pattern) == len(bestPattern) && pattern < bestPattern) {
			bestPattern = pattern
			bestTarget = target
		}
	}
	if bestPattern == "" {
		return nil, false
	}
	return append([]string(nil), bestTarget...), true
}

func compactModelFallbackCandidates(candidates []string, primaryModel string) []string {
	primaryModel = strings.TrimSpace(primaryModel)
	result := make([]string, 0, len(candidates))
	seen := make(map[string]bool, len(candidates)+1)
	if primaryModel != "" {
		seen[strings.ToLower(primaryModel)] = true
	}
	for _, candidate := range candidates {
		trimmed := strings.TrimSpace(candidate)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, trimmed)
	}
	return result
}
