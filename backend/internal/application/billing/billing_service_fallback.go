package billing

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// initFallbackPricing 初始化硬编码回退价格（当动态价格不可用时使用）
// 价格单位：USD per token（与LiteLLM格式一致）
func (s *BillingService) initFallbackPricing() {
	s.fallbackPrices["gemini-helium"] = &domain.ModelPricing{
		InputPricePerToken: 1.5e-6, OutputPricePerToken: 7.5e-6, CacheReadPricePerToken: 0.075e-6,
		InputPricePerTokenPriority: 2.7e-6, OutputPricePerTokenPriority: 13.5e-6, CacheReadPricePerTokenPriority: 0.135e-6,
	}
	s.initOllamaFallbackPricing()
	s.initGeminiArgonFallbackPricing()
	s.initGrok47FastFallbackPricing()
	s.initQwen3InputFallbackPricing()
	s.initClaude5FallbackPricing()
	// Claude 4.5 Opus
	s.fallbackPrices["claude-opus-4.5"] = &domain.ModelPricing{
		InputPricePerToken:         5e-6,    // $5 per MTok
		OutputPricePerToken:        25e-6,   // $25 per MTok
		CacheCreationPricePerToken: 6.25e-6, // $6.25 per MTok
		CacheReadPricePerToken:     0.5e-6,  // $0.50 per MTok
		SupportsCacheBreakdown:     false,
	}

	// Claude 4 Sonnet
	s.fallbackPrices["claude-sonnet-4"] = &domain.ModelPricing{
		InputPricePerToken:         3e-6,    // $3 per MTok
		OutputPricePerToken:        15e-6,   // $15 per MTok
		CacheCreationPricePerToken: 3.75e-6, // $3.75 per MTok
		CacheReadPricePerToken:     0.3e-6,  // $0.30 per MTok
		SupportsCacheBreakdown:     false,
	}

	// Claude 3.5 Sonnet
	s.fallbackPrices["claude-3-5-sonnet"] = &domain.ModelPricing{
		InputPricePerToken:         3e-6,    // $3 per MTok
		OutputPricePerToken:        15e-6,   // $15 per MTok
		CacheCreationPricePerToken: 3.75e-6, // $3.75 per MTok
		CacheReadPricePerToken:     0.3e-6,  // $0.30 per MTok
		SupportsCacheBreakdown:     false,
	}

	// Claude 3.5 Haiku
	s.fallbackPrices["claude-3-5-haiku"] = &domain.ModelPricing{
		InputPricePerToken:         1e-6,    // $1 per MTok
		OutputPricePerToken:        5e-6,    // $5 per MTok
		CacheCreationPricePerToken: 1.25e-6, // $1.25 per MTok
		CacheReadPricePerToken:     0.1e-6,  // $0.10 per MTok
		SupportsCacheBreakdown:     false,
	}

	// Claude 3 Opus
	s.fallbackPrices["claude-3-opus"] = &domain.ModelPricing{
		InputPricePerToken:         15e-6,    // $15 per MTok
		OutputPricePerToken:        75e-6,    // $75 per MTok
		CacheCreationPricePerToken: 18.75e-6, // $18.75 per MTok
		CacheReadPricePerToken:     1.5e-6,   // $1.50 per MTok
		SupportsCacheBreakdown:     false,
	}

	// Claude 3 Haiku
	s.fallbackPrices["claude-3-haiku"] = &domain.ModelPricing{
		InputPricePerToken:         0.25e-6, // $0.25 per MTok
		OutputPricePerToken:        1.25e-6, // $1.25 per MTok
		CacheCreationPricePerToken: 0.3e-6,  // $0.30 per MTok
		CacheReadPricePerToken:     0.03e-6, // $0.03 per MTok
		SupportsCacheBreakdown:     false,
	}

	// Claude 4.6 Opus (与4.5同价)
	s.fallbackPrices["claude-opus-4.6"] = s.fallbackPrices["claude-opus-4.5"]

	// Claude 4.7 Opus (暂与4.6同价，待官方定价更新)
	s.fallbackPrices["claude-opus-4.7"] = s.fallbackPrices["claude-opus-4.6"]

	// Claude 4.8 Opus / Claude Opus 5（官方同价：$5 输入 / $25 输出 per MTok）。
	// 缺少这两条时 getFallbackPricing 会掉到 claude-3-opus（$15/$75），造成 3 倍超收。
	s.fallbackPrices["claude-opus-4.8"] = s.fallbackPrices["claude-opus-4.7"]
	s.fallbackPrices["claude-opus-5"] = s.fallbackPrices["claude-opus-4.8"]

	s.initClaude55FallbackPricing()
	s.initClaude52FallbackPricing()

	s.fallbackPrices["gemini-nano-banana-3"] = &domain.ModelPricing{InputPricePerToken: 1.5e-6, OutputPricePerToken: 7.5e-6, ImageOutputPricePerToken: 30e-6}
	// Gemini 3.1 Pro
	s.fallbackPrices["gemini-3.1-pro"] = &domain.ModelPricing{
		InputPricePerToken:         2e-6,   // $2 per MTok
		OutputPricePerToken:        12e-6,  // $12 per MTok
		CacheCreationPricePerToken: 2e-6,   // $2 per MTok
		CacheReadPricePerToken:     0.2e-6, // $0.20 per MTok
		SupportsCacheBreakdown:     false,
	}

	// Gemini 3.6 Flash (Google AI pricing: $1.50 input / $7.50 output /
	// $0.15 cached input per MTok). Antigravity's -high/-low/-medium/-tiered
	// aliases are matched below so unavailable remote pricing never records
	// token-bearing requests at $0.
	s.fallbackPrices["gemini-3.6-flash"] = &domain.ModelPricing{
		InputPricePerToken:     1.5e-6,
		OutputPricePerToken:    7.5e-6,
		CacheReadPricePerToken: 0.15e-6,
		SupportsCacheBreakdown: false,
	}

	// Gemini 3.7 Flash non-promotional rates ($1.50/$7.50/$0.15 per MTok).
	s.fallbackPrices["gemini-3.7-flash"] = &domain.ModelPricing{
		InputPricePerToken: 1.5e-6, OutputPricePerToken: 7.5e-6,
		CacheReadPricePerToken: 0.15e-6, SupportsCacheBreakdown: false,
	}

	// Gemini 3.8 Flash non-promotional rates ($1.50/$7.50/$0.15 per MTok).
	s.fallbackPrices["gemini-3.8-flash"] = &domain.ModelPricing{
		InputPricePerToken: 1.5e-6, OutputPricePerToken: 7.5e-6,
		CacheReadPricePerToken: 0.15e-6, SupportsCacheBreakdown: false,
	}

	// OpenAI GPT-5.4（业务指定价格）
	s.fallbackPrices["gpt-5.4"] = &domain.ModelPricing{
		InputPricePerToken:             2.5e-6,  // $2.5 per MTok
		InputPricePerTokenPriority:     5e-6,    // $5 per MTok
		OutputPricePerToken:            15e-6,   // $15 per MTok
		OutputPricePerTokenPriority:    30e-6,   // $30 per MTok
		CacheCreationPricePerToken:     2.5e-6,  // $2.5 per MTok
		CacheReadPricePerToken:         0.25e-6, // $0.25 per MTok
		CacheReadPricePerTokenPriority: 0.5e-6,  // $0.5 per MTok
		SupportsCacheBreakdown:         false,
		LongContextInputThreshold:      openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:     openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:    openAIGPT54LongContextOutputMultiplier,
	}
	// GPT-5.5 / GPT-5.5 Pro 暂无独立定价，回退到 GPT-5.4。
	s.fallbackPrices["gpt-5.5"] = s.fallbackPrices["gpt-5.4"]
	s.fallbackPrices["gpt-5.5-pro"] = s.fallbackPrices["gpt-5.4"]

	s.initGPT63FallbackPricing()

	// OpenAI GPT-6.2 Standard/Fast cards, reviewed 2026-11-18.
	// Ultrafast's time-limited multiplier follows the billing pricing instant.
	s.fallbackPrices["gpt-6.2-astra"] = &domain.ModelPricing{
		InputPricePerToken:                 8e-6,
		InputPricePerTokenPriority:         16e-6,
		OutputPricePerToken:                40e-6,
		OutputPricePerTokenPriority:        80e-6,
		CacheCreationPricePerToken:         10e-6,
		CacheCreationPricePerTokenPriority: 20e-6,
		CacheReadPricePerToken:             0.4e-6,
		CacheReadPricePerTokenPriority:     0.8e-6,
		LongContextInputThreshold:          openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:         openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:        openAIGPT54LongContextOutputMultiplier,
	}
	s.fallbackPrices["gpt-6.2-sol"] = &domain.ModelPricing{
		InputPricePerToken:                 2e-6,
		InputPricePerTokenPriority:         4e-6,
		OutputPricePerToken:                10e-6,
		OutputPricePerTokenPriority:        20e-6,
		CacheCreationPricePerToken:         2.5e-6,
		CacheCreationPricePerTokenPriority: 5e-6,
		CacheReadPricePerToken:             0.1e-6,
		CacheReadPricePerTokenPriority:     0.2e-6,
		LongContextInputThreshold:          openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:         openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:        openAIGPT54LongContextOutputMultiplier,
	}

	// OpenAI GPT-6 Astra 官方价格（USD/token）。Fast 为 Standard 的 2 倍，
	// Flex 为 Standard 的 0.5 倍；超过 272K 输入后整次请求输入/缓存 2 倍、输出 1.5 倍。
	s.fallbackPrices["gpt-6-astra"] = &domain.ModelPricing{
		InputPricePerToken:                 10e-6,
		InputPricePerTokenPriority:         20e-6,
		OutputPricePerToken:                50e-6,
		OutputPricePerTokenPriority:        100e-6,
		CacheCreationPricePerToken:         12.5e-6,
		CacheCreationPricePerTokenPriority: 25e-6,
		CacheReadPricePerToken:             1e-6,
		CacheReadPricePerTokenPriority:     2e-6,
		LongContextInputThreshold:          openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:         openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:        openAIGPT54LongContextOutputMultiplier,
	}
	s.fallbackPrices["gpt-6.1-sol"] = &domain.ModelPricing{
		InputPricePerToken:                 2e-6,
		InputPricePerTokenPriority:         4e-6,
		OutputPricePerToken:                10e-6,
		OutputPricePerTokenPriority:        20e-6,
		CacheCreationPricePerToken:         2.5e-6,
		CacheCreationPricePerTokenPriority: 5e-6,
		CacheReadPricePerToken:             0.1e-6,
		CacheReadPricePerTokenPriority:     0.2e-6,
		LongContextInputThreshold:          openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:         openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:        openAIGPT54LongContextOutputMultiplier,
	}
	s.fallbackPrices["gpt-6.1-terra"] = &domain.ModelPricing{
		InputPricePerToken:                 1e-6,
		InputPricePerTokenPriority:         2e-6,
		OutputPricePerToken:                5e-6,
		OutputPricePerTokenPriority:        10e-6,
		CacheCreationPricePerToken:         1.25e-6,
		CacheCreationPricePerTokenPriority: 2.5e-6,
		CacheReadPricePerToken:             0.05e-6,
		CacheReadPricePerTokenPriority:     0.1e-6,
		LongContextInputThreshold:          openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:         openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:        openAIGPT54LongContextOutputMultiplier,
	}
	s.fallbackPrices["gpt-6-sol"] = &domain.ModelPricing{
		InputPricePerToken:                 2e-6,
		InputPricePerTokenPriority:         4e-6,
		OutputPricePerToken:                10e-6,
		OutputPricePerTokenPriority:        20e-6,
		CacheCreationPricePerToken:         2.5e-6,
		CacheCreationPricePerTokenPriority: 5e-6,
		CacheReadPricePerToken:             0.2e-6,
		CacheReadPricePerTokenPriority:     0.4e-6,
		LongContextInputThreshold:          openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:         openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:        openAIGPT54LongContextOutputMultiplier,
	}
	s.fallbackPrices["gpt-6-luna"] = &domain.ModelPricing{
		InputPricePerToken:                 0.1e-6,
		InputPricePerTokenPriority:         0.2e-6,
		OutputPricePerToken:                0.5e-6,
		OutputPricePerTokenPriority:        1e-6,
		CacheCreationPricePerToken:         0.125e-6,
		CacheCreationPricePerTokenPriority: 0.25e-6,
		CacheReadPricePerToken:             0.01e-6,
		CacheReadPricePerTokenPriority:     0.02e-6,
		LongContextInputThreshold:          openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:         openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:        openAIGPT54LongContextOutputMultiplier,
	}

	// Gemini 3.5 Flash-Lite ($0.30 / $2.50 / $0.03 per MTok)
	s.fallbackPrices["gemini-3.5-flash-lite"] = &domain.ModelPricing{
		InputPricePerToken:             0.3e-6,
		InputPricePerTokenPriority:     0.54e-6,
		OutputPricePerToken:            2.5e-6,
		OutputPricePerTokenPriority:    4.5e-6,
		CacheReadPricePerToken:         0.03e-6,
		CacheReadPricePerTokenPriority: 0.054e-6,
		SupportsCacheBreakdown:         false,
	}
	// OpenAI GPT-6 Cyber & Rosalind ($20/$100 and $10/$50 per MTok, standard rates)
	s.fallbackPrices["gpt-6-cyber"] = &domain.ModelPricing{
		InputPricePerToken:                 20e-6,
		InputPricePerTokenPriority:         40e-6,
		OutputPricePerToken:                100e-6,
		OutputPricePerTokenPriority:        200e-6,
		CacheCreationPricePerToken:         25e-6,
		CacheCreationPricePerTokenPriority: 50e-6,
		CacheReadPricePerToken:             2e-6,
		CacheReadPricePerTokenPriority:     4e-6,
		LongContextInputThreshold:          openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:         openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:        openAIGPT54LongContextOutputMultiplier,
	}
	s.fallbackPrices["gpt-6-rosalind"] = &domain.ModelPricing{
		InputPricePerToken:                 10e-6,
		InputPricePerTokenPriority:         20e-6,
		OutputPricePerToken:                50e-6,
		OutputPricePerTokenPriority:        100e-6,
		CacheCreationPricePerToken:         12.5e-6,
		CacheCreationPricePerTokenPriority: 25e-6,
		CacheReadPricePerToken:             1e-6,
		CacheReadPricePerTokenPriority:     2e-6,
		LongContextInputThreshold:          openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:         openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:        openAIGPT54LongContextOutputMultiplier,
	}

	// OpenAI GPT-5.6 官方正价（USD/token）。缓存写入为输入价的 1.25 倍。
	// Sol 早期优惠价已结束，恢复官方正价 $5 / $30 / $0.50 / $6.25 per MTok。
	s.fallbackPrices["gpt-5.6-sol"] = &domain.ModelPricing{
		InputPricePerToken:                 5e-6,
		InputPricePerTokenPriority:         10e-6,
		OutputPricePerToken:                30e-6,
		OutputPricePerTokenPriority:        60e-6,
		CacheCreationPricePerToken:         6.25e-6,
		CacheCreationPricePerTokenPriority: 12.5e-6,
		CacheReadPricePerToken:             0.5e-6,
		CacheReadPricePerTokenPriority:     1e-6,
		LongContextInputThreshold:          openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:         openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:        openAIGPT54LongContextOutputMultiplier,
	}
	s.fallbackPrices["gpt-5.6-terra"] = &domain.ModelPricing{
		InputPricePerToken:                 2e-6,
		InputPricePerTokenPriority:         4e-6,
		OutputPricePerToken:                12e-6,
		OutputPricePerTokenPriority:        24e-6,
		CacheCreationPricePerToken:         2.5e-6,
		CacheCreationPricePerTokenPriority: 5e-6,
		CacheReadPricePerToken:             0.2e-6,
		CacheReadPricePerTokenPriority:     0.4e-6,
		LongContextInputThreshold:          openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:         openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:        openAIGPT54LongContextOutputMultiplier,
	}
	s.fallbackPrices["gpt-5.6-luna"] = &domain.ModelPricing{
		InputPricePerToken:                 0.2e-6,
		InputPricePerTokenPriority:         0.4e-6,
		OutputPricePerToken:                1.2e-6,
		OutputPricePerTokenPriority:        2.4e-6,
		CacheCreationPricePerToken:         0.25e-6,
		CacheCreationPricePerTokenPriority: 0.5e-6,
		CacheReadPricePerToken:             0.02e-6,
		CacheReadPricePerTokenPriority:     0.04e-6,
		LongContextInputThreshold:          openAIGPT54LongContextInputThreshold,
		LongContextInputMultiplier:         openAIGPT54LongContextInputMultiplier,
		LongContextOutputMultiplier:        openAIGPT54LongContextOutputMultiplier,
	}

	s.fallbackPrices["gpt-5.4-mini"] = &domain.ModelPricing{
		InputPricePerToken:     7.5e-7,
		OutputPricePerToken:    4.5e-6,
		CacheReadPricePerToken: 7.5e-8,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["gpt-5.4-nano"] = &domain.ModelPricing{
		InputPricePerToken:     2e-7,
		OutputPricePerToken:    1.25e-6,
		CacheReadPricePerToken: 2e-8,
		SupportsCacheBreakdown: false,
	}
	// OpenAI GPT-5.2（本地兜底）
	s.fallbackPrices["gpt-5.2"] = &domain.ModelPricing{
		InputPricePerToken:             1.75e-6,
		InputPricePerTokenPriority:     3.5e-6,
		OutputPricePerToken:            14e-6,
		OutputPricePerTokenPriority:    28e-6,
		CacheCreationPricePerToken:     1.75e-6,
		CacheReadPricePerToken:         0.175e-6,
		CacheReadPricePerTokenPriority: 0.35e-6,
		SupportsCacheBreakdown:         false,
	}
	// Codex 族兜底统一按 GPT-5.3 Codex 价格计费
	s.fallbackPrices["gpt-5.3-codex"] = &domain.ModelPricing{
		InputPricePerToken:             1.5e-6, // $1.5 per MTok
		InputPricePerTokenPriority:     3e-6,   // $3 per MTok
		OutputPricePerToken:            12e-6,  // $12 per MTok
		OutputPricePerTokenPriority:    24e-6,  // $24 per MTok
		CacheCreationPricePerToken:     1.5e-6, // $1.5 per MTok
		CacheReadPricePerToken:         0.15e-6,
		CacheReadPricePerTokenPriority: 0.3e-6,
		SupportsCacheBreakdown:         false,
	}

	// ============================================================
	// 国产 LLM 兜底定价（数据源：各家官方定价页/USD 口径）
	// 顺序：DeepSeek → 智谱 GLM → 月之暗面 Kimi → MiniMax
	// 覆盖逻辑见同文件 getFallbackPricing()
	// ============================================================

	// ---- DeepSeek V4 系列 ----
	// 2026-09-10 官方 Flash 低谷价为 $0.15/$0.60/$0.003 per MTok；
	// 2026-09-14 04:00 UTC 起 Pro 请求由上游按 Flash 价计费。
	s.fallbackPrices["deepseek-v4-pro"] = &domain.ModelPricing{
		InputPricePerToken:     DeepseekProOffPeakInputPrice,
		OutputPricePerToken:    DeepseekProOffPeakOutputPrice,
		CacheReadPricePerToken: DeepseekProOffPeakCacheRead,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["deepseek-v4-flash"] = &domain.ModelPricing{
		InputPricePerToken:     deepseekFlashOffPeakInputPrice,
		OutputPricePerToken:    DeepseekFlashOffPeakOutputPrice,
		CacheReadPricePerToken: deepseekFlashOffPeakCacheRead,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["deepseek-v4-flash-vision-exp"] = &domain.ModelPricing{
		InputPricePerToken:     deepseekFlashOffPeakInputPrice,
		OutputPricePerToken:    DeepseekFlashOffPeakOutputPrice,
		CacheReadPricePerToken: deepseekFlashOffPeakCacheRead,
		SupportsCacheBreakdown: false,
	}

	// System One list rates (USD per input token). Temporary discounts are
	// operator overrides. Sources: https://docs.typesafe.ai/models and https://ollama.com/pricing
	jev := &domain.ModelPricing{InputPricePerToken: 0.042e-6}
	for _, id := range []string{"jev-latest", "jev-preview", "jev-1.16.0", "jev-1.14.0", "jev-1.13.0"} {
		s.fallbackPrices[id] = jev
	}
	clef := &domain.ModelPricing{InputPricePerToken: 0.24e-6}
	s.fallbackPrices["clef"], s.fallbackPrices["clef-2"] = clef, clef

	// ---- 智谱 GLM（Z.AI）----
	// Source: https://docs.z.ai/guides/overview/pricing (USD per 1M tokens)
	// 注意：CacheReadPricePerToken 即"缓存命中"价格，CacheCreationPricePerToken 留空（智谱未公开写入价，按 0 处理）。
	// GLM-4.6 与 GLM-4.5 在 z.ai 国际版上定价一致；GLM-4.5 国内按 ¥0.8/¥2，汇率换算后约 $0.112/$0.28，与国际版 $0.6/$2.2 不同，本分支采用国际版 USD 口径与现有 Claude/GPT 一致。
	// GLM-5.3 / GLM-5.2 与 GLM-5.1 在 z.ai 上同价。
	s.fallbackPrices["glm-5.3-flash"] = &domain.ModelPricing{
		InputPricePerToken:     0.15e-6,
		OutputPricePerToken:    0.5e-6,
		CacheReadPricePerToken: 0.03e-6,
		SupportsCacheBreakdown: false,
	}
	// GLM-5.4 目前只在 GLM Coding Plan 提供，官方无按 token 价目；按 GLM-5.3 代理计费，避免落入 glm-5 档。
	s.fallbackPrices["glm-5.4"] = &domain.ModelPricing{
		InputPricePerToken:     1.4e-6,
		OutputPricePerToken:    4.4e-6,
		CacheReadPricePerToken: 0.26e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["glm-5.3-flashx"] = &domain.ModelPricing{
		InputPricePerToken:     0.37e-6,
		OutputPricePerToken:    1.25e-6,
		CacheReadPricePerToken: 0.075e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["glm-5.3"] = &domain.ModelPricing{
		InputPricePerToken:     1.4e-6,
		OutputPricePerToken:    4.4e-6,
		CacheReadPricePerToken: 0.26e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["glm-5.2"] = &domain.ModelPricing{
		InputPricePerToken:     1.4e-6,
		OutputPricePerToken:    4.4e-6,
		CacheReadPricePerToken: 0.26e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["glm-5.1"] = &domain.ModelPricing{
		InputPricePerToken:     1.4e-6, // $1.40 per MTok
		OutputPricePerToken:    4.4e-6, // $4.40 per MTok
		CacheReadPricePerToken: 0.26e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["glm-5"] = &domain.ModelPricing{
		InputPricePerToken:     1e-6, // $1.00 per MTok
		OutputPricePerToken:    3.2e-6,
		CacheReadPricePerToken: 0.2e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["glm-5-turbo"] = &domain.ModelPricing{
		InputPricePerToken:     1.2e-6,
		OutputPricePerToken:    4e-6,
		CacheReadPricePerToken: 0.24e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["glm-4.7"] = &domain.ModelPricing{
		InputPricePerToken:     0.6e-6, // $0.60 per MTok
		OutputPricePerToken:    2.2e-6,
		CacheReadPricePerToken: 0.11e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["glm-4.7-flashx"] = &domain.ModelPricing{
		InputPricePerToken:     0.07e-6, // $0.07 per MTok
		OutputPricePerToken:    0.4e-6,
		CacheReadPricePerToken: 0.01e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["glm-4.6"] = &domain.ModelPricing{
		InputPricePerToken:     0.6e-6, // $0.60 per MTok
		OutputPricePerToken:    2.2e-6,
		CacheReadPricePerToken: 0.11e-6,
		SupportsCacheBreakdown: false,
	}
	// Z.AI lists separate rates for the vision models, including free GLM-4.6V-Flash.
	s.fallbackPrices["glm-4.6v"] = &domain.ModelPricing{
		InputPricePerToken:     0.30e-6,
		OutputPricePerToken:    0.90e-6,
		CacheReadPricePerToken: 0.05e-6,
	}
	s.fallbackPrices["glm-4.6v-flashx"] = &domain.ModelPricing{
		InputPricePerToken:     0.04e-6,
		OutputPricePerToken:    0.40e-6,
		CacheReadPricePerToken: 0.004e-6,
	}
	s.fallbackPrices["glm-4.6v-flash"] = &domain.ModelPricing{}
	s.fallbackPrices["glm-4.5v"] = &domain.ModelPricing{
		InputPricePerToken:     0.60e-6,
		OutputPricePerToken:    1.80e-6,
		CacheReadPricePerToken: 0.11e-6,
	}
	s.fallbackPrices["glm-4.5"] = &domain.ModelPricing{
		InputPricePerToken:     0.6e-6, // $0.60 per MTok
		OutputPricePerToken:    2.2e-6,
		CacheReadPricePerToken: 0.11e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["glm-4.5-x"] = &domain.ModelPricing{
		InputPricePerToken:     2.2e-6, // $2.20 per MTok
		OutputPricePerToken:    8.9e-6,
		CacheReadPricePerToken: 0.45e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["glm-4.5-air"] = &domain.ModelPricing{
		InputPricePerToken:     0.2e-6, // $0.20 per MTok
		OutputPricePerToken:    1.1e-6,
		CacheReadPricePerToken: 0.03e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["glm-4.5-airx"] = &domain.ModelPricing{
		InputPricePerToken:     1.1e-6,
		OutputPricePerToken:    4.5e-6,
		CacheReadPricePerToken: 0.22e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["glm-4-32b-0414-128k"] = &domain.ModelPricing{
		InputPricePerToken:     0.1e-6, // $0.10 per MTok
		OutputPricePerToken:    0.1e-6,
		SupportsCacheBreakdown: false,
	}
	// GLM-4.5-Flash / GLM-4.7-Flash 在 z.ai 上为 Free，保留 zero-cost entry 防止未知 alias 误计费。
	s.fallbackPrices["glm-4.5-flash"] = &domain.ModelPricing{
		InputPricePerToken:     0,
		OutputPricePerToken:    0,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["glm-4.7-flash"] = &domain.ModelPricing{
		InputPricePerToken:     0,
		OutputPricePerToken:    0,
		SupportsCacheBreakdown: false,
	}

	// ---- 月之暗面 Kimi（K 系列）----
	// Source: https://platform.moonshot.cn/docs/pricing/overview (元/百万 tokens 口径)
	//       交叉验证：https://www.tmtpost.com/7961404.html (USD 口径)
	// Moonshot V1 (¥2/¥5/¥10 多 tier) 公开页未直接标注 USD 价，本分支不覆盖，避免误计价。
	// K2-0905 / K2-0711 官方页面未保留定价，不覆盖。
	// Kimi 国际站 USD 价目：https://platform.kimi.ai/docs/pricing/chat
	// K3 系列缓存写入：5m TTL 与输入同价，1h TTL 为输入价 2 倍；用量未区分 TTL 时按 5m 计。
	// Kimi Code bare aliases（k3 / k3-256k）官方无按 token 价目；复用 API Platform
	// kimi-k3 档位作代理计费 fallback（同 kimi-for-coding 对 K2.6 的处理口径）。
	s.fallbackPrices["kimi-k3.1-pro"] = &domain.ModelPricing{
		InputPricePerToken:         2e-6,
		OutputPricePerToken:        10e-6,
		CacheCreationPricePerToken: 2e-6,
		CacheCreation5mPrice:       2e-6,
		CacheCreation1hPrice:       4e-6,
		CacheReadPricePerToken:     0.20e-6,
		SupportsCacheBreakdown:     true,
	}
	s.fallbackPrices["kimi-k3.1-pro-highspeed"] = &domain.ModelPricing{
		InputPricePerToken:         4e-6,
		OutputPricePerToken:        20e-6,
		CacheCreationPricePerToken: 4e-6,
		CacheCreation5mPrice:       4e-6,
		CacheCreation1hPrice:       8e-6,
		CacheReadPricePerToken:     0.20e-6,
		SupportsCacheBreakdown:     true,
	}
	s.fallbackPrices["kimi-k3"] = &domain.ModelPricing{
		InputPricePerToken:         3e-6,  // $3.00 per MTok (cache miss)
		OutputPricePerToken:        15e-6, // $15.00 per MTok
		CacheCreationPricePerToken: 3e-6,  // $3.00 per MTok (5m write)
		CacheCreation5mPrice:       3e-6,
		CacheCreation1hPrice:       6e-6,    // $6.00 per MTok (1h write)
		CacheReadPricePerToken:     0.30e-6, // $0.30 per MTok (cache hit)
		SupportsCacheBreakdown:     true,
	}
	s.fallbackPrices["kimi-k2.7-code"] = &domain.ModelPricing{
		InputPricePerToken:     0.95e-6,
		OutputPricePerToken:    4e-6,
		CacheReadPricePerToken: 0.19e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["kimi-k2.7-code-highspeed"] = &domain.ModelPricing{
		InputPricePerToken:     1.90e-6,
		OutputPricePerToken:    8e-6,
		CacheReadPricePerToken: 0.38e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["kimi-k2.6"] = &domain.ModelPricing{
		InputPricePerToken:     0.95e-6, // $0.95 per MTok (cache miss)
		OutputPricePerToken:    4e-6,    // $4.00 per MTok
		CacheReadPricePerToken: 0.16e-6, // $0.16 per MTok (cache hit)
		SupportsCacheBreakdown: false,
	}
	// kimi-for-coding 走 Kimi Coding endpoint，按当前 K2.6 coding 档位兜底计费。
	s.fallbackPrices["kimi-for-coding"] = &domain.ModelPricing{
		InputPricePerToken:     0.95e-6,
		OutputPricePerToken:    4e-6,
		CacheReadPricePerToken: 0.16e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["kimi-k2.5"] = &domain.ModelPricing{
		InputPricePerToken:     0.60e-6, // $0.60 per MTok
		OutputPricePerToken:    3e-6,    // $3.00 per MTok
		CacheReadPricePerToken: 0.098e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["kimi-k2-thinking"] = &domain.ModelPricing{
		InputPricePerToken:     0.56e-6, // ¥4/百万 ≈ $0.56
		OutputPricePerToken:    2.24e-6, // ¥16/百万
		CacheReadPricePerToken: 0.14e-6, // ¥1/百万
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["kimi-k2"] = &domain.ModelPricing{
		InputPricePerToken:     0.56e-6, // ¥4/百万
		OutputPricePerToken:    2.24e-6, // ¥16/百万
		CacheReadPricePerToken: 0.14e-6, // ¥1/百万
		SupportsCacheBreakdown: false,
	}

	// ---- MiniMax M 系列 ----
	// Source: https://platform.minimax.io/docs/guides/pricing-paygo
	// MiniMax M3 标准价已含永久五折；输入 >512K 时整次请求按 2 倍计费。
	// Priority（service_tier=priority）为标准价 1.5 倍。
	s.fallbackPrices["minimax-m4"] = &domain.ModelPricing{
		InputPricePerToken:     0.80e-6,
		OutputPricePerToken:    3.10e-6,
		CacheReadPricePerToken: 0.05e-6,
	}

	// MiniMax's standard API endpoint rates; US Hosting has a separate price list.
	s.fallbackPrices["minimax-m4-highspeed"] = &domain.ModelPricing{
		InputPricePerToken:     1.60e-6,
		OutputPricePerToken:    6.20e-6,
		CacheReadPricePerToken: 0.10e-6,
	}
	s.fallbackPrices["minimax-m3.1-flash"] = &domain.ModelPricing{
		InputPricePerToken:     0.15e-6,
		OutputPricePerToken:    0.60e-6,
		CacheReadPricePerToken: 0.015e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["minimax-m3"] = &domain.ModelPricing{
		InputPricePerToken:             0.30e-6,
		InputPricePerTokenPriority:     0.45e-6,
		OutputPricePerToken:            1.20e-6,
		OutputPricePerTokenPriority:    1.80e-6,
		CacheReadPricePerToken:         0.06e-6,
		CacheReadPricePerTokenPriority: 0.09e-6,
		SupportsCacheBreakdown:         false,
		LongContextInputThreshold:      minimaxM3LongContextInputThreshold,
		LongContextInputMultiplier:     2,
		LongContextOutputMultiplier:    2,
	}
	s.fallbackPrices["minimax-m2.7"] = &domain.ModelPricing{
		InputPricePerToken:     0.30e-6, // $0.30 per MTok
		OutputPricePerToken:    1.20e-6,
		CacheReadPricePerToken: 0.06e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["minimax-m2.7-highspeed"] = &domain.ModelPricing{
		InputPricePerToken:     0.60e-6,
		OutputPricePerToken:    2.40e-6,
		CacheReadPricePerToken: 0.06e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["minimax-m2.5"] = &domain.ModelPricing{
		InputPricePerToken:     0.30e-6,
		OutputPricePerToken:    1.20e-6,
		CacheReadPricePerToken: 0.03e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["minimax-m2.1"] = &domain.ModelPricing{
		InputPricePerToken:     0.30e-6,
		OutputPricePerToken:    1.20e-6,
		CacheReadPricePerToken: 0.03e-6,
		SupportsCacheBreakdown: false,
	}
	s.fallbackPrices["minimax-m2"] = &domain.ModelPricing{
		InputPricePerToken:     0.30e-6,
		OutputPricePerToken:    1.20e-6,
		CacheReadPricePerToken: 0.03e-6,
		SupportsCacheBreakdown: false,
	}

	// ---- 火山方舟 豆包 Embedding（多模态向量化）----
	// doubao-embedding-vision 图文向量化：上游 usage 回传 prompt_tokens_details.{text_tokens,image_tokens}，
	// 按量付费官方价 文本 ¥0.7/MTok、图片 ¥1.8/MTok；汇率口径 ÷7.14（与本表其他国产模型一致，¥1≈$0.14）。
	// embedding 无 output，OutputPricePerToken 置 0。
	s.fallbackPrices["doubao-embedding-vision"] = &domain.ModelPricing{
		InputPricePerToken:      0.098e-6, // ¥0.7/MTok ≈ $0.098（文本输入）
		ImageInputPricePerToken: 0.252e-6, // ¥1.8/MTok ≈ $0.252（图片输入）
		OutputPricePerToken:     0,
		SupportsCacheBreakdown:  false,
	}

	// xAI Grok 4.5: $2 input / $0.30 cached input / $6 output below 200k.
	s.fallbackPrices["grok-4.5"] = &domain.ModelPricing{
		InputPricePerToken:            2e-6,
		OutputPricePerToken:           6e-6,
		CacheReadPricePerToken:        0.3e-6,
		SupportsCacheBreakdown:        false,
		LongContextInputThreshold:     200000,
		LongContextThresholdInclusive: true,
		LongContextInputMultiplier:    2,
		LongContextOutputMultiplier:   2,
	}

	// xAI Grok 4.6: $2 input / $0.50 cached input / $6 output below
	// 200k prompt tokens; at 200k and above all token prices are doubled.
	s.fallbackPrices["grok-4.6"] = &domain.ModelPricing{
		InputPricePerToken:            2e-6,
		OutputPricePerToken:           6e-6,
		CacheReadPricePerToken:        0.5e-6,
		SupportsCacheBreakdown:        false,
		LongContextInputThreshold:     200000,
		LongContextThresholdInclusive: true,
		LongContextInputMultiplier:    2,
		LongContextOutputMultiplier:   2,
	}

	// xAI Grok 4.3: $1.25 input / $0.20 cached / $2.50 output below 200k.
	s.fallbackPrices["grok-4.3"] = &domain.ModelPricing{
		InputPricePerToken:            1.25e-6,
		OutputPricePerToken:           2.5e-6,
		CacheReadPricePerToken:        0.2e-6,
		SupportsCacheBreakdown:        false,
		LongContextInputThreshold:     200000,
		LongContextThresholdInclusive: true,
		LongContextInputMultiplier:    2,
		LongContextOutputMultiplier:   2,
	}
	// xAI Grok Build 0.1 (official docs: $1 input / $0.20 cached input /
	// $2 output per MTok). Composer is available only through Grok Build and
	// has no standalone public API rate card, so its aliases use this coding
	// model rate instead of silently billing at zero.
	s.fallbackPrices["grok-build-0.1"] = &domain.ModelPricing{
		InputPricePerToken:            1e-6,
		OutputPricePerToken:           2e-6,
		CacheReadPricePerToken:        0.2e-6,
		SupportsCacheBreakdown:        false,
		LongContextInputThreshold:     200000,
		LongContextThresholdInclusive: true,
		LongContextInputMultiplier:    2,
		LongContextOutputMultiplier:   2,
	}
}
