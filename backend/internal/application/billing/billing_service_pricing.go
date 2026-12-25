package billing

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
)

// getFallbackPricing 根据模型系列获取回退价格
func (s *BillingService) GetFallbackPricing(model string) *domain.ModelPricing {
	if domain.IsGPTImage26Model(model) {
		p := openAIGPTImage25FallbackPricing
		return &domain.ModelPricing{InputPricePerToken: p.InputCostPerToken, CacheReadPricePerToken: p.CacheReadInputTokenCost, ImageInputPricePerToken: p.InputCostPerImageToken, ImageCacheReadPricePerToken: p.CacheReadInputImageTokenCost, ImageOutputPricePerToken: p.OutputCostPerImageToken}
	}

	modelLower := normalizeAntigravityClaudeTierAlias(strings.ToLower(model))
	geminiModel := NormalizeGeminiThinkingTierAlias(LastSegment(strings.TrimSpace(modelLower)))
	if base := geminiRoutePriceModel(geminiModel); base != "" {
		geminiModel = base
	}
	switch geminiModel {
	case "gemini-4-carbon", "gemini-4-neon", "gemini-helium", "gemini-3.5-flash-lite":
		return s.fallbackPrices[geminiModel]
	}
	if id := qwen3InputPricingID(modelLower); id != "" {
		return s.fallbackPrices[id]
	}
	if id := grok47FastPricingID(modelLower); id != "" {
		return s.fallbackPrices[id]
	}
	if key := systemOnePriceKey(modelLower); key != "" {
		return s.fallbackPrices[key]
	}

	if id := claude.SignedThinkingModelID(LastSegment(modelLower)); id != "" {
		return s.fallbackPrices[id]
	}
	if id := claude5PricingID(modelLower); id != "" {
		return s.fallbackPrices[id]
	}

	// 按模型系列匹配
	if strings.Contains(modelLower, "opus") {
		// "opus-5" 必须先判：不能用裸 "5" 匹配，否则 claude-opus-4-5 会被误判。
		if ContainsModelFamily(modelLower, "opus-5") || ContainsModelFamily(modelLower, "opus5") {
			return s.fallbackPrices["claude-opus-5"]
		}
		if strings.Contains(modelLower, "4.8") || strings.Contains(modelLower, "4-8") {
			return s.fallbackPrices["claude-opus-4.8"]
		}
		if strings.Contains(modelLower, "4.7") || strings.Contains(modelLower, "4-7") {
			return s.fallbackPrices["claude-opus-4.7"]
		}
		if strings.Contains(modelLower, "4.6") || strings.Contains(modelLower, "4-6") {
			return s.fallbackPrices["claude-opus-4.6"]
		}
		if strings.Contains(modelLower, "4.5") || strings.Contains(modelLower, "4-5") {
			return s.fallbackPrices["claude-opus-4.5"]
		}
		return s.fallbackPrices["claude-3-opus"]
	}
	if strings.Contains(modelLower, "sonnet") {
		if strings.Contains(modelLower, "4") && !strings.Contains(modelLower, "3") {
			return s.fallbackPrices["claude-sonnet-4"]
		}
		return s.fallbackPrices["claude-3-5-sonnet"]
	}
	if strings.Contains(modelLower, "haiku") {
		if strings.Contains(modelLower, "3-5") || strings.Contains(modelLower, "3.5") {
			return s.fallbackPrices["claude-3-5-haiku"]
		}
		return s.fallbackPrices["claude-3-haiku"]
	}
	// Claude 未知型号统一回退到 Sonnet，避免计费中断。
	if strings.Contains(modelLower, "claude") {
		return s.fallbackPrices["claude-sonnet-4"]
	}
	if strings.Contains(modelLower, "gemini-3.1-pro") || strings.Contains(modelLower, "gemini-3-1-pro") {
		return s.fallbackPrices["gemini-3.1-pro"]
	}
	if strings.Contains(modelLower, "gemini-3.5-flash-lite") || strings.Contains(modelLower, "gemini-3-5-flash-lite") {
		return s.fallbackPrices["gemini-3.5-flash-lite"]
	}
	if strings.Contains(modelLower, "gemini-3.6-flash") || strings.Contains(modelLower, "gemini-3-6-flash") {
		return s.fallbackPrices["gemini-3.6-flash"]
	}
	if strings.Contains(modelLower, "gemini-3.7-flash") || strings.Contains(modelLower, "gemini-3-7-flash") {
		return s.fallbackPrices["gemini-3.7-flash"]
	}
	if isGeminiNanoBanana3Model(LastSegment(modelLower)) {
		return s.fallbackPrices["gemini-nano-banana-3"]
	}
	if strings.Contains(modelLower, "gemini-3.8-flash") || strings.Contains(modelLower, "gemini-3-8-flash") {
		return s.fallbackPrices["gemini-3.8-flash"]
	}

	if strings.Contains(modelLower, "gemini-4-neon") {
		return s.fallbackPrices["gemini-4-neon"]
	}
	if strings.Contains(modelLower, "gemini-4-hydrogen") {
		return s.fallbackPrices["gemini-4-hydrogen"]
	}

	if NormalizeGeminiThinkingTierAlias(LastSegment(strings.TrimSpace(modelLower))) == "gemini-4-carbon" {
		return s.fallbackPrices["gemini-4-carbon"]
	}
	if strings.Contains(modelLower, "gemini-4-argon-cyber") {
		return s.fallbackPrices["gemini-4-argon-cyber-permissive"]
	}
	if strings.Contains(modelLower, "gemini-4-argon") {
		return s.fallbackPrices["gemini-4-argon"]
	}
	if strings.Contains(modelLower, "deepseek-v4-flash-vision-exp") {
		return s.fallbackPrices["deepseek-v4-flash-vision-exp"]
	}
	if strings.Contains(modelLower, "deepseek-v4-flash") {
		return s.fallbackPrices["deepseek-v4-flash"]
	}
	if strings.Contains(modelLower, "deepseek-v4-pro") {
		return s.fallbackPrices["deepseek-v4-pro"]
	}
	if strings.HasPrefix(modelLower, "deepseek-") {
		return s.fallbackPrices["deepseek-v4-flash"]
	}

	// ---- 国产 LLM 兜底匹配 ----
	// 匹配策略：长 key 优先（具体模型 → 系列 / 厂商），未知型号不回退以避免误计价。
	// 与 DeepSeek 一样采用"白名单"语义：未在本表命中的国产模型 alias 一律不返回兜底价。

	// 智谱 GLM（z.ai 公开 SKU：glm-5.2 / glm-5.1 / glm-5 / glm-5-turbo / glm-4.7 / glm-4.6 / glm-4.5 等）
	// 匹配顺序：先判别最高 tier，再依次降级。
	if strings.Contains(modelLower, "glm-5.4") {
		return s.fallbackPrices["glm-5.4"]
	}
	if strings.Contains(modelLower, "glm-5.3-flashx") || strings.Contains(modelLower, "glm-5.3flashx") {
		return s.fallbackPrices["glm-5.3-flashx"]
	}
	if strings.Contains(modelLower, "glm-5.3-flash") || strings.Contains(modelLower, "glm-5.3flash") {
		return s.fallbackPrices["glm-5.3-flash"]
	}
	if strings.Contains(modelLower, "glm-5.3") {
		return s.fallbackPrices["glm-5.3"]
	}
	if strings.Contains(modelLower, "glm-5.2") {
		return s.fallbackPrices["glm-5.2"]
	}
	if strings.Contains(modelLower, "glm-5.1") {
		return s.fallbackPrices["glm-5.1"]
	}
	if strings.Contains(modelLower, "glm-5-turbo") || strings.Contains(modelLower, "glm-5turbo") {
		return s.fallbackPrices["glm-5-turbo"]
	}
	if strings.Contains(modelLower, "glm-5") {
		return s.fallbackPrices["glm-5"]
	}
	if strings.Contains(modelLower, "glm-4.7-flashx") {
		return s.fallbackPrices["glm-4.7-flashx"]
	}
	if strings.Contains(modelLower, "glm-4.7-flash") {
		return s.fallbackPrices["glm-4.7-flash"]
	}
	if strings.Contains(modelLower, "glm-4.7") {
		return s.fallbackPrices["glm-4.7"]
	}
	modelID := domain.LastOpenAIModelSegment(modelLower)
	switch modelID {
	case "glm-4.5v", "glm-4.6v", "glm-4.6v-flash", "glm-4.6v-flashx", "minimax-m4-highspeed":
		return s.fallbackPrices[modelID]
	case "kimi-for-coding-highspeed":
		return s.fallbackPrices["kimi-k2.7-code-highspeed"]
	}
	if strings.Contains(modelLower, "glm-4.6") {
		return s.fallbackPrices["glm-4.6"]
	}
	if strings.Contains(modelLower, "glm-4.5-flash") {
		return s.fallbackPrices["glm-4.5-flash"]
	}
	if strings.Contains(modelLower, "glm-4.5-x") || strings.Contains(modelLower, "glm-4.5x") {
		return s.fallbackPrices["glm-4.5-x"]
	}
	if strings.Contains(modelLower, "glm-4.5-airx") || strings.Contains(modelLower, "glm-4.5airx") {
		return s.fallbackPrices["glm-4.5-airx"]
	}
	if strings.Contains(modelLower, "glm-4.5-air") || strings.Contains(modelLower, "glm-4.5air") {
		return s.fallbackPrices["glm-4.5-air"]
	}
	if strings.Contains(modelLower, "glm-4.5") {
		return s.fallbackPrices["glm-4.5"]
	}
	if strings.Contains(modelLower, "glm-4-32b") {
		return s.fallbackPrices["glm-4-32b-0414-128k"]
	}

	// 月之暗面 Kimi（kimi-k3 / k3 / k3-256k / kimi-k2.6 / kimi-for-coding / kimi-k2.5 / kimi-k2-thinking / kimi-k2）
	// K2-0905 / K2-0711 官方未保留定价，不进入 fallback。
	// K3 规则置于 K2 前：API Platform 仅官方 kimi-k3（及 / 路径后缀）；
	// Code bare aliases 仅精确 k3 / k3-256k 或 /k3|/k3-256k 后缀，避免 kimi-k30 等未知型号误命中。
	// 注意：kimi-k3[1m] 是 Claude Code 上下文选择语法，不是 Kimi API 模型 ID，不进入 fallback。
	if strings.Contains(modelLower, "kimi-for-coding") {
		return s.fallbackPrices["kimi-for-coding"]
	}
	if id := kimiK31PriceID(modelLower); id != "" {
		return s.fallbackPrices[id]
	}
	if modelLower == "kimi-k3" || strings.HasSuffix(modelLower, "/kimi-k3") ||
		modelLower == "k3" || modelLower == "k3-256k" ||
		strings.HasSuffix(modelLower, "/k3") || strings.HasSuffix(modelLower, "/k3-256k") {
		return s.fallbackPrices["kimi-k3"]
	}
	if strings.Contains(modelLower, "kimi-k2.7-code-highspeed") || strings.Contains(modelLower, "kimi-k2-7-code-highspeed") {
		return s.fallbackPrices["kimi-k2.7-code-highspeed"]
	}
	if strings.Contains(modelLower, "kimi-k2.7-code") || strings.Contains(modelLower, "kimi-k2-7-code") {
		return s.fallbackPrices["kimi-k2.7-code"]
	}
	if strings.Contains(modelLower, "kimi-k2.6") || strings.Contains(modelLower, "kimi-k2-6") {
		return s.fallbackPrices["kimi-k2.6"]
	}
	if strings.Contains(modelLower, "kimi-k2.5") || strings.Contains(modelLower, "kimi-k2-5") {
		return s.fallbackPrices["kimi-k2.5"]
	}
	if strings.Contains(modelLower, "kimi-k2-thinking") || strings.Contains(modelLower, "kimi-k2-thinking-") {
		return s.fallbackPrices["kimi-k2-thinking"]
	}
	if strings.Contains(modelLower, "kimi-k2") || strings.Contains(modelLower, "kimi/k2") {
		return s.fallbackPrices["kimi-k2"]
	}

	// MiniMax M 系列（M3 / M2.7 / M2.5 / M2.1 / M2；含 highspeed 变体）
	if domain.LastOpenAIModelSegment(modelLower) == "minimax-m4" {
		return s.fallbackPrices["minimax-m4"]
	}
	if strings.Contains(modelLower, "minimax-m3.1-flash") || strings.Contains(modelLower, "minimax-m3-1-flash") {
		return s.fallbackPrices["minimax-m3.1-flash"]
	}
	if strings.Contains(modelLower, "minimax-m3") {
		return s.fallbackPrices["minimax-m3"]
	}
	if strings.Contains(modelLower, "minimax-m2.7-highspeed") || strings.Contains(modelLower, "minimax-m2-7-highspeed") {
		return s.fallbackPrices["minimax-m2.7-highspeed"]
	}
	if strings.Contains(modelLower, "minimax-m2.7") || strings.Contains(modelLower, "minimax-m2-7") {
		return s.fallbackPrices["minimax-m2.7"]
	}
	if strings.Contains(modelLower, "minimax-m2.5") || strings.Contains(modelLower, "minimax-m2-5") {
		return s.fallbackPrices["minimax-m2.5"]
	}
	if strings.Contains(modelLower, "minimax-m2.1") || strings.Contains(modelLower, "minimax-m2-1") {
		return s.fallbackPrices["minimax-m2.1"]
	}
	if strings.Contains(modelLower, "minimax-m2") || strings.Contains(modelLower, "minimax-m-2") {
		return s.fallbackPrices["minimax-m2"]
	}

	// 火山方舟 豆包 Embedding（多模态向量化）。
	// most-specific-first：放在未来任何 doubao-embedding / doubao 宽匹配之前。
	// 覆盖带版本后缀的别名（如 doubao-embedding-vision-251215）。
	if strings.Contains(modelLower, "doubao-embedding-vision") {
		return s.fallbackPrices["doubao-embedding-vision"]
	}

	// OpenAI（GPT-5 / GPT-6 / Codex 族）：仅匹配已知型号，避免未知 OpenAI 型号误计价。
	if strings.Contains(modelLower, "gpt-6-cyber") {
		return s.fallbackPrices["gpt-6-cyber"]
	}
	if strings.Contains(modelLower, "gpt-6-rosalind") {
		return s.fallbackPrices["gpt-6-rosalind"]
	}
	if normalized := domain.NormalizeKnownOpenAICodexModel(modelLower); normalized != "" {
		switch normalized {
		case "gpt-6.3-astra", "gpt-6.3-astra-healthcare", "gpt-6.2-astra", "gpt-6.2-sol":
			return s.fallbackPrices[normalized]
		case "gpt-6-astra":
			return s.fallbackPrices["gpt-6-astra"]
		case "gpt-6.1-sol":
			return s.fallbackPrices["gpt-6.1-sol"]
		case "gpt-6.1-terra":
			return s.fallbackPrices["gpt-6.1-terra"]
		case "gpt-6-sol":
			return s.fallbackPrices["gpt-6-sol"]
		case "gpt-6-luna":
			return s.fallbackPrices["gpt-6-luna"]
		case "gpt-5.6-sol":
			return s.fallbackPrices["gpt-5.6-sol"]
		case "gpt-5.6-terra":
			return s.fallbackPrices["gpt-5.6-terra"]
		case "gpt-5.6-luna":
			return s.fallbackPrices["gpt-5.6-luna"]
		case "gpt-5.5-pro":
			return s.fallbackPrices["gpt-5.5-pro"]
		case "gpt-5.5":
			return s.fallbackPrices["gpt-5.5"]
		case "gpt-5.4-mini":
			return s.fallbackPrices["gpt-5.4-mini"]
		case "gpt-5.4-nano":
			return s.fallbackPrices["gpt-5.4-nano"]
		case "gpt-5.4":
			return s.fallbackPrices["gpt-5.4"]
		case "gpt-5.2":
			return s.fallbackPrices["gpt-5.2"]
		case "gpt-5.3-codex", "gpt-5.3-codex-spark":
			return s.fallbackPrices["gpt-5.3-codex"]
		}
	}

	switch modelLower {
	case "grok", "grok-latest", "grok-4.5", "grok-4.5-latest":
		return s.fallbackPrices["grok-4.5"]
	case "grok-4.6", "grok-4.6-latest":
		return s.fallbackPrices["grok-4.6"]
	case "grok-4.3",
		"grok-4.20-0309-reasoning",
		"grok-4.20-0309-non-reasoning",
		"grok-4.20-multi-agent-0309",
		"grok-4.20-reasoning",
		"grok-4.20-non-reasoning":
		return s.fallbackPrices["grok-4.3"]
	case "grok-build", "grok-build-latest", "grok-build-0.1", "grok-composer", "grok-composer-2.5-fast", "composer-2.5":
		return s.fallbackPrices["grok-build-0.1"]
	}

	if pricing := s.grokUnknownTextFamilyFallback(modelLower); pricing != nil {
		return pricing
	}

	return nil
}

func (s *BillingService) grokUnknownTextFamilyFallback(model string) *domain.ModelPricing {
	if s == nil || !isGrokUnknownTextFamilyModel(model) {
		return nil
	}
	return s.fallbackPrices["grok-4.5"]
}

func isGrokUnknownTextFamilyModel(model string) bool {
	native := strings.ToLower(strings.TrimSpace(xai.StripGrokProviderPrefix(model)))
	if isGrokMediaFamilyModel(native) {
		return false
	}
	switch {
	case native == "grok", native == "grok-latest":
		return true
	case strings.HasPrefix(native, "grok-build"),
		strings.HasPrefix(native, "grok-composer"),
		strings.HasPrefix(native, "composer-"):
		return true
	case len(native) > len("grok-") && strings.HasPrefix(native, "grok-"):
		rest := native[len("grok-"):]
		return rest[0] >= '0' && rest[0] <= '9'
	default:
		return false
	}
}

// Per-unit media IDs must not inherit a token card merely because they carry
// a numeric Grok version. Vision chat models remain token-billed.
func isGrokMediaFamilyModel(native string) bool {
	for _, marker := range []string{"imagine", "image", "video", "audio", "speech", "tts", "transcribe", "realtime"} {
		if strings.Contains(native, marker) {
			return true
		}
	}
	return false
}

// HasIdentifiedTokenPricing reports whether an externally supplied model name
// is deterministically present in a token price source. Unlike GetModelPricing,
// it rejects broad family fallbacks such as an arbitrary name containing
// "haiku" or "opus".
func (s *BillingService) HasIdentifiedTokenPricing(model string) bool {
	if s == nil {
		return false
	}
	model = strings.ToLower(strings.TrimSpace(model))
	if model == "" {
		return false
	}
	if key := systemOnePriceKey(model); key != "" && s.fallbackPrices[key] != nil {
		return true
	}
	if s.pricingService != nil {
		pricing := s.pricingService.GetIdentifiedModelPricing(model)
		if pricing != nil && !pricing.TokenPricingAbsent {
			return true
		}
	}
	if id := grok47FastPricingID(model); id != "" {
		model = id
	}
	pricing, ok := s.fallbackPrices[model]
	return ok && pricing != nil
}

// GetModelPricing 获取模型价格配置
func (s *BillingService) GetModelPricing(model string) (*domain.ModelPricing, error) {
	return s.GetModelPricingAt(model, timezone.Now())
}

func (s *BillingService) GetModelPricingAt(model string, pricingAt time.Time) (*domain.ModelPricing, error) {
	if strings.Contains(model, ":") {
		if _, ok := s.identifiedPositivePricing(model); ok {
			return s.getModelPricingAtOnce(model, pricingAt, true)
		}
		if base, _, found := strings.Cut(model, ":"); found {
			if _, ok := s.identifiedPositivePricing(base); ok {
				return s.getModelPricingAtOnce(base, pricingAt, true)
			}
		}
		if strings.HasPrefix(strings.ToLower(model), "gpt-oss") {
			return nil, ErrModelPricingUnavailable
		}
	}
	return s.getModelPricingAtOnce(model, pricingAt, false)
}

func tokenPricingFromCatalog(model string, litellmPricing *LiteLLMModelPricing) *domain.ModelPricing {
	if litellmPricing.aliasTarget != "" {
		model = litellmPricing.aliasTarget
	}
	// 启用 5m/1h 分类计费的条件：
	// 1. 存在 1h 价格
	// 2. 1h 价格 > 5m 价格（防止 LiteLLM 数据错误导致少收费）
	price5m := litellmPricing.CacheCreationInputTokenCost
	price1h := litellmPricing.CacheCreationInputTokenCostAbove1hr
	enableBreakdown := price1h > 0 && price1h > price5m
	pricing := &domain.ModelPricing{
		CatalogAliasTarget:                 litellmPricing.aliasTarget,
		PriceOverrides:                     litellmPricing.priceOverrides,
		InputPricePerToken:                 litellmPricing.InputCostPerToken,
		InputPricePerTokenPriority:         litellmPricing.InputCostPerTokenPriority,
		OutputPricePerToken:                litellmPricing.OutputCostPerToken,
		OutputPricePerTokenPriority:        litellmPricing.OutputCostPerTokenPriority,
		CacheCreationPricePerToken:         litellmPricing.CacheCreationInputTokenCost,
		CacheCreationPricePerTokenPriority: litellmPricing.CacheCreationInputTokenCostPriority,
		CacheReadPricePerToken:             litellmPricing.CacheReadInputTokenCost,
		CacheReadPricePerTokenPriority:     litellmPricing.CacheReadInputTokenCostPriority,
		CacheCreation5mPrice:               price5m,
		CacheCreation1hPrice:               price1h,
		SupportsCacheBreakdown:             enableBreakdown,
		LongContextInputThreshold:          litellmPricing.LongContextInputTokenThreshold,
		LongContextThresholdInclusive:      grok47FastPricingID(model) != "" && litellmPricing.LongContextInputTokenThreshold == 200000,
		LongContextInputMultiplier:         litellmPricing.LongContextInputCostMultiplier,
		LongContextOutputMultiplier:        litellmPricing.LongContextOutputCostMultiplier,
		ImageInputPricePerToken:            litellmPricing.InputCostPerImageToken,
		ImageCacheReadPricePerToken:        litellmPricing.CacheReadInputImageTokenCost,
		ImageOutputPricePerToken:           litellmPricing.OutputCostPerImageToken,
	}
	// The provider Fast card doubles all tokens, including both write TTLs.
	// A flat priority write price alone would leave the split buckets unscaled.
	if enableBreakdown && pricing.InputPricePerTokenPriority > 0 &&
		pricing.InputPricePerTokenPriority == 2*pricing.InputPricePerToken &&
		pricing.OutputPricePerTokenPriority == 2*pricing.OutputPricePerToken &&
		pricing.CacheCreationPricePerTokenPriority == 2*pricing.CacheCreationPricePerToken &&
		pricing.CacheReadPricePerTokenPriority == 2*pricing.CacheReadPricePerToken &&
		claude.SignedThinkingModelID(LastSegment(model)) == claude.Opus56 {
		pricing.ApplyServiceTierMultiplier = true
	}
	return pricing
}

func (s *BillingService) getModelPricingAtOnce(model string, pricingAt time.Time, identifiedOnly bool) (*domain.ModelPricing, error) {

	// 标准化模型名称（转小写）
	model = strings.ToLower(model)

	if price, _ := s.SeedanceVideoPricing(model, "720p", false); price != nil {
		return price, nil
	}
	if cny := s.cnyOfficialPricing(model); cny != nil {
		return s.applyModelSpecificPricingPolicyEx(model, cny, false, pricingAt), nil
	}

	// 1. 优先从动态价格服务获取
	if s.pricingService != nil {
		litellmPricing := s.pricingService.GetModelPricing(model)
		if identifiedOnly {
			litellmPricing = s.pricingService.GetIdentifiedModelPricing(model)
		}
		// 仅有图片价、无 token 价的条目（如 LiteLLM 的 imagen 类模型）不能用于
		// token 计费：直接返回会把 token 流量按 $0 计费。跳过后走 fallback，
		// 无 fallback 则 fail-closed（ErrModelPricingUnavailable）。
		// 图片计费路径（getDefaultImagePrice / getImageUnitPrice）直接读
		// PricingService，不受影响。
		if litellmPricing != nil && litellmPricing.TokenPricingAbsent {
			litellmPricing = nil
		}
		if litellmPricing != nil {
			return s.applyModelSpecificPricingPolicyEx(model, tokenPricingFromCatalog(model, litellmPricing), true, pricingAt), nil
		}
	}

	if key := systemOnePriceKey(model); key != "" {
		return s.fallbackPrices[key], nil
	}
	if key := ollamaModelPricingKey(model); key != "" {
		return s.fallbackPrices[key], nil
	}
	if identifiedOnly {
		if pricing := s.fallbackPrices[model]; pricing != nil {
			return s.applyModelSpecificPricingPolicyEx(model, pricing, false, pricingAt), nil
		}
		return nil, fmt.Errorf("%w for model: %s", ErrModelPricingUnavailable, model)
	}
	// 2. 使用硬编码回退价格
	fallback := s.GetFallbackPricing(model)
	if fallback != nil {
		// 按模型名去重:每个模型每进程最多打一条 warn,避免热路径每请求刷屏（issue #3394）。
		// model 在函数入口已 ToLower,故 GLM-5.2 / glm-5.2 视为同一条目。
		if _, seen := s.fallbackWarnSeen.LoadOrStore(model, struct{}{}); !seen {
			log.Printf("[Billing] Using fallback pricing for model: %s", model)
		}
		return s.applyModelSpecificPricingPolicyEx(model, fallback, true, pricingAt), nil
	}

	return nil, fmt.Errorf("%w for model: %s", ErrModelPricingUnavailable, model)
}

// GetModelPricingWithChannel 获取模型定价，渠道配置的价格覆盖默认值
// 渠道存在时，未配置的图片输出价格归零（不回退到 LiteLLM）
func (s *BillingService) GetModelPricingWithChannel(model string, channelPricing *domain.ChannelModelPricing) (*domain.ModelPricing, error) {
	pricing, err := s.GetModelPricing(model)
	if err != nil {
		return nil, err
	}
	if channelPricing == nil {
		return pricing, nil
	}
	// 防止修改 fallbackPrices 中的共享指针
	cloned := *pricing
	pricing = &cloned
	pricing.ApplyServiceTierMultiplier = true
	if channelPricing.InputPrice != nil {
		pricing.InputPricePerToken = *channelPricing.InputPrice
	}
	if channelPricing.OutputPrice != nil {
		pricing.OutputPricePerToken = *channelPricing.OutputPrice
	}
	if channelPricing.CacheWritePrice != nil {
		pricing.CacheCreationPricePerToken = *channelPricing.CacheWritePrice
		pricing.CacheCreationPriceExplicit = true
		pricing.CacheCreation5mPrice = *channelPricing.CacheWritePrice
		pricing.CacheCreation1hPrice = *channelPricing.CacheWritePrice
	}
	ApplyChannelCacheWriteTTLPrices(pricing, channelPricing.CacheWritePrice, channelPricing.CacheWrite1hPrice, channelPricing.CacheWrite12hPrice)
	ApplyChannelServiceTierMultipliers(pricing, channelPricing.FastMultiplier, channelPricing.FlexMultiplier, channelPricing.UltrafastMultiplier)
	pricing.ReasoningEffortMultipliers = channelPricing.ReasoningEffortMultipliers
	if channelPricing.CacheReadPrice != nil {
		pricing.CacheReadPricePerToken = *channelPricing.CacheReadPrice
		pricing.ImageCacheReadPricePerToken = *channelPricing.CacheReadPrice
	}
	ApplyChannelImagePriceOverrides(channelPricing, pricing)
	return pricing, nil
}

// systemOnePriceKey accepts only the Jev namespace and the two Clef names
// with optional Ollama tags. Callers normalize case before resolving a key.
func systemOnePriceKey(model string) string {
	if strings.HasPrefix(model, "jev-") && len(model) > 4 {
		return "jev-latest"
	}
	if strings.HasPrefix(model, "clef") {
		base, _, _ := strings.Cut(model, ":")
		if base == "clef" || base == "clef-2" {
			return base
		}
	}
	return ""
}

// Preserve the established hyphenated spellings without matching unknown preview variants.
func kimiK31PriceID(model string) string {
	switch strings.TrimPrefix(domain.LastOpenAIModelSegment(model), "kimi-") {
	case "k3.1-pro", "k3-1-pro":
		return "kimi-k3.1-pro"
	case "k3.1-pro-highspeed", "k3-1-pro-highspeed":
		return "kimi-k3.1-pro-highspeed"
	}
	return ""
}
