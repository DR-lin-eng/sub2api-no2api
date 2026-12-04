package service

import (
	"context"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
)

const (
	modelRateLimitsKey                 = "model_rate_limits"
	antigravityGeminiModelRateLimitKey = "antigravity:gemini"
	antigravityArgonModelRateLimitKey  = "antigravity:gemini:argon"
	openAIImageGenerationRateLimitKey  = "openai:image_generation"
	// anthropicFableRateLimitKey 是 Anthropic 7d_oi（Fable 专属 7d 窗口）限流的
	// 家族级 scope：命中后所有 Fable 变体（含 [1m] 等后缀）都不再调度到该账号。
	anthropicFableRateLimitKey = "claude-fable-5"
)

// isRateLimitActiveForKey 检查指定 key 的限流是否生效
func (a *Account) isRateLimitActiveForKey(key string) bool {
	resetAt, reason := a.modelRateLimitState(key)
	if a.bypassesLocalOpenAI429ModelRateLimit(reason) {
		return false
	}
	return resetAt != nil && time.Now().Before(*resetAt)
}

// getRateLimitRemainingForKey 获取指定 key 的限流剩余时间，0 表示未限流或已过期
func (a *Account) getRateLimitRemainingForKey(key string) time.Duration {
	resetAt, reason := a.modelRateLimitState(key)
	if a.bypassesLocalOpenAI429ModelRateLimit(reason) {
		return 0
	}
	if resetAt == nil {
		return 0
	}
	remaining := time.Until(*resetAt)
	if remaining > 0 {
		return remaining
	}
	return 0
}

func (a *Account) isModelRateLimitedWithContext(ctx context.Context, requestedModel string) bool {
	for _, key := range a.modelRateLimitKeysForRequest(ctx, requestedModel) {
		if a.isRateLimitActiveForKey(key) {
			return true
		}
	}
	return false
}

// GetModelRateLimitRemainingTime 获取模型限流剩余时间
// 返回 0 表示未限流或已过期
func (a *Account) GetModelRateLimitRemainingTime(requestedModel string) time.Duration {
	return a.GetModelRateLimitRemainingTimeWithContext(context.Background(), requestedModel)
}

func (a *Account) GetModelRateLimitRemainingTimeWithContext(ctx context.Context, requestedModel string) time.Duration {
	remaining := time.Duration(0)
	for _, key := range a.modelRateLimitKeysForRequest(ctx, requestedModel) {
		if keyRemaining := a.getRateLimitRemainingForKey(key); keyRemaining > remaining {
			remaining = keyRemaining
		}
	}
	return remaining
}

const (
	// modelRateLimitDiagnosticOtherReason buckets empty and unrecognized reasons
	// so diagnostic cardinality stays bounded.
	modelRateLimitDiagnosticOtherReason = "other"
	// modelRateLimitDiagnosticTempUnschedReason covers structured JSON reasons
	// written by model-level temporary-unschedulable rules.
	modelRateLimitDiagnosticTempUnschedReason = "temp_unschedulable"
)

// modelRateLimitDiagnostic describes the active model-level cooldown. It is
// used only for selection-failure diagnostics, never for scheduling.
type modelRateLimitDiagnostic struct {
	Scope     string
	Reason    string
	Remaining time.Duration
}

// activeModelRateLimitDiagnostic returns the longest active model cooldown for
// the request and its normalized persisted reason.
func (a *Account) activeModelRateLimitDiagnostic(ctx context.Context, requestedModel string) (modelRateLimitDiagnostic, bool) {
	if a == nil {
		return modelRateLimitDiagnostic{}, false
	}
	best := modelRateLimitDiagnostic{}
	found := false
	for _, key := range a.modelRateLimitKeysForRequest(ctx, requestedModel) {
		remaining := a.getRateLimitRemainingForKey(key)
		if remaining <= 0 {
			continue
		}
		if !found || remaining > best.Remaining {
			_, reason := a.modelRateLimitState(key)
			best = modelRateLimitDiagnostic{Scope: key, Reason: normalizeModelRateLimitDiagnosticReason(reason), Remaining: remaining}
			found = true
		}
	}
	return best, found
}

// modelRateLimitDiagnosticReasonPrefixes lists controlled reasons that write
// model-level cooldowns, so upstream response text never reaches logs.
var modelRateLimitDiagnosticReasonPrefixes = []string{
	upstreamModelNotFoundReason,
	upstreamCodexPlanGatedModelReason,
	openAIImageRateLimitReason,
	openAIModelRateLimitReason,
	openAIImagesBalanceRateLimitReason,
	anthropicFableWindowReason,
	anthropicFableCreditsRequiredReason,
	bedrockThrottlingReason,
}

func normalizeModelRateLimitDiagnosticReason(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return modelRateLimitDiagnosticOtherReason
	}
	for _, known := range modelRateLimitDiagnosticReasonPrefixes {
		if raw == known || strings.HasPrefix(raw, known+":") || strings.HasPrefix(raw, known+" ") {
			return known
		}
	}
	if strings.HasPrefix(raw, "{") {
		return modelRateLimitDiagnosticTempUnschedReason
	}
	return modelRateLimitDiagnosticOtherReason
}

func (a *Account) modelRateLimitKeysForRequest(ctx context.Context, requestedModel string) []string {
	if a == nil {
		return nil
	}

	modelKey := a.GetMappedModel(requestedModel)
	if a.Platform == PlatformAntigravity {
		modelKey = resolveFinalAntigravityModelKey(ctx, a, requestedModel)
	}
	modelKey = strings.TrimSpace(modelKey)
	if modelKey == "" {
		return nil
	}

	keys := []string{modelKey}
	switch a.Platform {
	case PlatformAntigravity:
		keys = antigravityModelRateLimitKeys(a, modelKey)
	case PlatformOpenAI:
		if openAIImageGenerationRateLimitApplies(ctx, requestedModel, modelKey) && modelKey != openAIImageGenerationRateLimitKey {
			keys = append(keys, openAIImageGenerationRateLimitKey)
		}
	case PlatformAnthropic:
		if isAnthropicFableModel(modelKey) && modelKey != anthropicFableRateLimitKey {
			keys = append(keys, anthropicFableRateLimitKey)
		}
	}
	return keys
}

// isAnthropicFableModel 判断是否为 Fable 模型家族（claude-fable-5、claude-fable-5[1m] 等变体）
func isAnthropicFableModel(model string) bool {
	return strings.Contains(strings.ToLower(model), "fable")
}

func openAIImageGenerationRateLimitApplies(ctx context.Context, requestedModel, modelKey string) bool {
	if isOpenAIImageGenerationModel(requestedModel) || isOpenAIImageGenerationModel(modelKey) {
		return true
	}
	return OpenAIImageGenerationIntentFromContext(ctx)
}

func WithOpenAIImageGenerationIntent(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, ctxkey.OpenAIImageGenerationIntent, true)
}

func OpenAIImageGenerationIntentFromContext(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	enabled, ok := ctx.Value(ctxkey.OpenAIImageGenerationIntent).(bool)
	return ok && enabled
}

func WithOpenAIImagesEndpoint(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, ctxkey.OpenAIImagesEndpoint, true)
}

func OpenAIImagesEndpointFromContext(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	enabled, ok := ctx.Value(ctxkey.OpenAIImagesEndpoint).(bool)
	return ok && enabled
}

func resolveFinalAntigravityModelKey(ctx context.Context, account *Account, requestedModel string) string {
	modelKey := mapAntigravityModel(account, requestedModel)
	if modelKey == "" {
		return ""
	}
	// thinking 会影响 Antigravity 最终模型名（例如 claude-sonnet-4-5 -> claude-sonnet-4-5-thinking）
	if enabled, ok := ThinkingEnabledFromContext(ctx); ok {
		modelKey = applyThinkingModelSuffix(modelKey, enabled)
	}
	return modelKey
}

func antigravityModelRateLimitKeys(account *Account, model string) []string {
	model = strings.TrimSpace(model)
	if model == "" {
		return nil
	}
	keys := []string{model}
	if isAntigravityGeminiTextModel(model) && model != antigravityGeminiModelRateLimitKey {
		familyKey := antigravityGeminiModelRateLimitKey
		// Pro accounts have an independent Argon pool. Keep Ultra and unknown
		// plans on the historical shared Gemini scope.
		if account != nil && strings.EqualFold(strings.TrimSpace(antigravity.TierIDToPlanType(account.GetCredential("plan_type"))), "Pro") {
			normalized := normalizeAntigravityModelName(model)
			if normalized == "gemini-4-argon" || strings.HasPrefix(normalized, "gemini-4-argon-") {
				familyKey = antigravityArgonModelRateLimitKey
			}
		}
		keys = append(keys, familyKey)
	}
	return keys
}

func (a *Account) modelRateLimitState(scope string) (*time.Time, string) {
	if a == nil || a.Extra == nil || scope == "" {
		return nil, ""
	}
	rawLimits, ok := a.Extra[modelRateLimitsKey].(map[string]any)
	if !ok {
		return nil, ""
	}
	rawLimit, ok := rawLimits[scope].(map[string]any)
	if !ok {
		return nil, ""
	}
	reason, _ := rawLimit["reason"].(string)
	resetAtRaw, ok := rawLimit["rate_limit_reset_at"].(string)
	if !ok || strings.TrimSpace(resetAtRaw) == "" {
		return nil, reason
	}
	resetAt, err := time.Parse(time.RFC3339, resetAtRaw)
	if err != nil {
		return nil, reason
	}
	return &resetAt, reason
}

func (a *Account) bypassesLocalOpenAI429ModelRateLimit(reason string) bool {
	if !a.BypassesLocalOpenAI429SchedulingBlocks() {
		return false
	}
	reason = strings.TrimSpace(reason)
	return isOpenAIQuotaModelRateLimitReason(reason) ||
		reason == openAIImageRateLimitReason ||
		tempUnschedulableReasonHasStatusCode(reason, 429)
}

func isAntigravityGeminiTextModel(model string) bool {
	normalized := normalizeAntigravityModelName(model)
	return strings.HasPrefix(normalized, "gemini-") && !strings.Contains(normalized, "-image")
}
