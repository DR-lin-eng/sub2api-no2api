package billing

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"strings"
)

func (s *BillingService) initOllamaFallbackPricing() {
	// ---- Ollama Cloud 托管模型（ollama 独占，别家无同名条目）----
	// Source: https://ollama.com/pricing（官方定价页，2026-09-12 检索）。
	// 与别家同名的 ollama 模型（glm-5.3 / kimi-k3 / minimax-m3 / deepseek-v4-pro
	// 等）复用上方既有同名条目，不在此重复。键名用 /v1/models 的 API id 形态；
	// 家族匹配规则见 getFallbackPricing 的 Ollama 分支。Ollama 无 priority tier
	// 公布价，*Priority 字段一律不填；未列出的 ollama 模型名保持 nil（白名单
	// 语义，getFallbackPricing 末尾 return nil），显式拒绝而非误配。
	// gpt-oss 两档（120b / 20b）价差约 4 倍，匹配必须按完整 tag 前缀分开，
	// 禁止裸 "gpt-oss" 前缀（见 getFallbackPricing）。
	s.fallbackPrices["gpt-oss:120b"] = &domain.ModelPricing{
		InputPricePerToken:     0.15e-6,  // $0.15 per MTok
		OutputPricePerToken:    0.60e-6,  // $0.60 per MTok
		CacheReadPricePerToken: 0.014e-6, // $0.014 per MTok (cache hit)
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["gpt-oss:20b"] = &domain.ModelPricing{
		InputPricePerToken:     0.07e-6,  // $0.07 per MTok
		OutputPricePerToken:    0.30e-6,  // $0.30 per MTok
		CacheReadPricePerToken: 0.035e-6, // $0.035 per MTok (cache hit)
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["gemma4:31b"] = &domain.ModelPricing{
		InputPricePerToken:     0.14e-6, // $0.14 per MTok
		OutputPricePerToken:    0.40e-6, // $0.40 per MTok
		CacheReadPricePerToken: 0.05e-6, // $0.05 per MTok (cache hit)
		SupportsCacheBreakdown: false,
	}
	// mistral-large-3 / qwen3.5 / nemotron-3-nano 官方未公布 cached-input 档
	// （定价页标注 "-"，非 0）。CacheReadPricePerToken 为 0 的语义是把缓存输入
	// 按免费计（computeTokenBreakdown 直接乘该字段），为不低估成本，保守取输入价。
	s.fallbackPrices["mistral-large-3:675b"] = &domain.ModelPricing{
		InputPricePerToken:     0.50e-6, // $0.50 per MTok
		OutputPricePerToken:    1.50e-6, // $1.50 per MTok
		CacheReadPricePerToken: 0.50e-6, // cached-input 未公布，保守按输入价
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["qwen3.5:397b"] = &domain.ModelPricing{
		InputPricePerToken:     0.60e-6, // $0.60 per MTok
		OutputPricePerToken:    3.60e-6, // $3.60 per MTok
		CacheReadPricePerToken: 0.60e-6, // cached-input 未公布，保守按输入价
		SupportsCacheBreakdown: false,
	}
	// nemotron 三款价差约 12 倍（输出 $0.24 vs $3.00 per MTok），逐款精确匹配，
	// 禁止裸 "nemotron" 兜底前缀（见 getFallbackPricing）。
	s.fallbackPrices["nemotron-3-super"] = &domain.ModelPricing{
		InputPricePerToken:     0.015e-6, // $0.015 per MTok
		OutputPricePerToken:    0.60e-6,  // $0.60 per MTok
		CacheReadPricePerToken: 0.015e-6, // $0.015 per MTok (cache hit)
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["nemotron-3-nano:30b"] = &domain.ModelPricing{
		InputPricePerToken:     0.06e-6, // $0.06 per MTok
		OutputPricePerToken:    0.24e-6, // $0.24 per MTok
		CacheReadPricePerToken: 0.06e-6, // cached-input 未公布，保守按输入价
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["nemotron-3-ultra"] = &domain.ModelPricing{
		InputPricePerToken:     0.10e-6, // $0.10 per MTok
		OutputPricePerToken:    3.00e-6, // $3.00 per MTok
		CacheReadPricePerToken: 0.10e-6, // $0.10 per MTok (cache hit)
		SupportsCacheBreakdown: false,
	}

}

func ollamaModelPricingKey(model string) string {
	model = strings.ToLower(strings.TrimSpace(model))
	for _, key := range []string{"gpt-oss:120b", "gpt-oss:20b", "gemma4:31b", "mistral-large-3:675b", "qwen3.5:397b", "nemotron-3-super", "nemotron-3-nano:30b", "nemotron-3-ultra"} {
		if model == key || strings.HasPrefix(model, key+"-") {
			return key
		}
	}
	if model == "gemma4" {
		return "gemma4:31b"
	}
	if model == "mistral-large-3" {
		return "mistral-large-3:675b"
	}
	return ""
}

// Positive deterministic lookup is used for the new platform's admission.
// Tagged unknown names cannot fall into the global gpt-family catch-all.
func (s *BillingService) HasIdentifiedPositiveTokenPricing(model string) bool {
	if s == nil {
		return false
	}
	p, ok := s.identifiedPositivePricing(model)
	if !ok {
		if base, _, found := strings.Cut(model, ":"); found {
			p, ok = s.identifiedPositivePricing(base)
		}
	}
	return ok && p != nil
}
func (s *BillingService) identifiedPositivePricing(model string) (*domain.ModelPricing, bool) {
	model = strings.ToLower(strings.TrimSpace(model))
	if model == "deepseek-v4.1-flash" {
		model = "deepseek-v4-flash"
	}
	if cny := s.cnyOfficialPricing(model); cny != nil && (cny.InputPricePerToken > 0 || cny.OutputPricePerToken > 0) {
		return cny, true
	}
	if s.pricingService != nil {
		if p := s.pricingService.GetIdentifiedModelPricing(model); p != nil && !p.TokenPricingAbsent && (p.InputCostPerToken > 0 || p.OutputCostPerToken > 0) {
			return &domain.ModelPricing{InputPricePerToken: p.InputCostPerToken, OutputPricePerToken: p.OutputCostPerToken, CacheReadPricePerToken: p.CacheReadInputTokenCost, CacheCreationPricePerToken: p.CacheCreationInputTokenCost}, true
		}
	}
	key := model
	if known := systemOnePriceKey(model); known != "" {
		key = known
	} else if known := ollamaModelPricingKey(model); known != "" {
		key = known
	}
	p := s.fallbackPrices[key]
	return p, p != nil && (p.InputPricePerToken > 0 || p.OutputPricePerToken > 0)
}

// ResolvedConfiguredPriceHasValue excludes multiplier-only wildcard cards.
func ResolvedConfiguredPriceHasValue(resolved *domain.ResolvedPricing) bool {
	if resolved == nil || resolved.ChannelPricing == nil {
		return false
	}
	pricing := resolved.ChannelPricing
	if pricing.InputPrice != nil || pricing.OutputPrice != nil || pricing.PerRequestPrice != nil || pricing.ImageInputPrice != nil || pricing.ImageOutputPrice != nil {
		return true
	}
	for _, tier := range pricing.Intervals {
		if tier.InputPrice != nil || tier.OutputPrice != nil || tier.PerRequestPrice != nil {
			return true
		}
	}
	return false
}
