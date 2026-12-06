package protocol

import (
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

type geminiThinkingParam int

const (
	geminiThinkingParamNone geminiThinkingParam = iota
	geminiThinkingParamBudget
	geminiThinkingParamLevel
)

const (
	gemini25ProMaxThinkingBudget       = 32768
	gemini25ProMinThinkingBudget       = 128
	gemini25FlashMaxThinkingBudget     = 24576
	gemini25FlashLiteMinThinkingBudget = 512
)

func geminiThinkingParamForModel(model string) geminiThinkingParam {
	name := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model)), "models/")
	rest, ok := strings.CutPrefix(name, "gemini-")
	if !ok {
		return geminiThinkingParamNone
	}
	for _, kind := range []string{"image", "tts", "embedding", "live", "audio"} {
		if strings.Contains(rest, kind) {
			return geminiThinkingParamNone
		}
	}
	version, _, _ := strings.Cut(rest, "-")
	majorText, minorText, _ := strings.Cut(version, ".")
	major, err := strconv.Atoi(majorText)
	if err != nil {
		return geminiThinkingParamNone
	}
	minor := 0
	if minorText != "" {
		if minor, err = strconv.Atoi(minorText); err != nil {
			return geminiThinkingParamNone
		}
	}
	switch {
	case major >= 3:
		return geminiThinkingParamLevel
	case major == 2 && minor >= 5:
		return geminiThinkingParamBudget
	default:
		return geminiThinkingParamNone
	}
}

func geminiModelNameCarriesThinkingTier(model string) bool {
	name := strings.ToLower(strings.TrimSpace(model))
	for _, suffix := range []string{"-minimal", "-low", "-medium", "-high", "-xhigh", "-max", "-tiered"} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

type claudeThinkingIntent struct {
	ThinkingType string `json:"-" yaml:"-"`
	Tier         string `json:"-" yaml:"-"`
	budgetTokens int
}

func ParseClaudeThinkingIntent(claudeBody []byte) claudeThinkingIntent {
	intent := claudeThinkingIntent{
		ThinkingType: strings.ToLower(strings.TrimSpace(gjson.GetBytes(claudeBody, "thinking.type").String())),
	}
	if intent.ThinkingType == "disabled" {
		intent.Tier = "minimal"
		return intent
	}
	switch strings.ToLower(strings.TrimSpace(gjson.GetBytes(claudeBody, "output_config.effort").String())) {
	case "none", "minimal":
		intent.Tier = "minimal"
	case "low":
		intent.Tier = "low"
	case "medium":
		intent.Tier = "medium"
	case "high", "xhigh", "max":
		intent.Tier = "high"
	}
	if intent.ThinkingType == "enabled" {
		intent.budgetTokens = int(gjson.GetBytes(claudeBody, "thinking.budget_tokens").Int())
	}
	return intent
}

func GeminiThinkingLevelFor(model string, intent claudeThinkingIntent) string {
	tier := intent.Tier
	if tier == "" && intent.budgetTokens > 0 {
		switch {
		case intent.budgetTokens <= 1024:
			tier = "low"
		case intent.budgetTokens <= 8192:
			tier = "medium"
		default:
			tier = "high"
		}
	}
	name := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model)), "models/")
	isFlash := strings.Contains(name, "flash")
	if tier == "minimal" && !isFlash {
		tier = "low"
	}
	if tier == "medium" && !isFlash && !strings.HasPrefix(name, "gemini-3.1-pro") && !strings.HasPrefix(name, "gemini-4-carbon") {
		tier = "high"
	}
	return tier
}

func geminiThinkingBudgetFor(model string, intent claudeThinkingIntent) (budget int, ok bool) {
	name := strings.ToLower(model)
	isPro := strings.Contains(name, "pro")
	maxBudget, minPositive := gemini25FlashMaxThinkingBudget, 1
	switch {
	case isPro:
		maxBudget, minPositive = gemini25ProMaxThinkingBudget, gemini25ProMinThinkingBudget
	case strings.Contains(name, "flash-lite"):
		minPositive = gemini25FlashLiteMinThinkingBudget
	}
	switch intent.Tier {
	case "minimal":
		if isPro {
			return gemini25ProMinThinkingBudget, true
		}
		return 0, true
	case "low":
		budget = 1024
	case "medium":
		budget = 8192
	case "high":
		budget = maxBudget
	default:
		if intent.budgetTokens <= 0 {
			return 0, false
		}
		budget = intent.budgetTokens
	}
	budget = min(max(budget, minPositive), maxBudget)
	return budget, true
}

// Build the small thinkingConfig once and patch the request once. Repeated
// sjson writes would copy an entire multi-megabyte conversation per field.
func ApplyGeminiCompatThinkingConfig(geminiReq, claudeBody []byte, upstreamModel string, includeThoughts bool) []byte {
	param := geminiThinkingParamForModel(upstreamModel)
	if param == geminiThinkingParamNone {
		return geminiReq
	}
	intent := ParseClaudeThinkingIntent(claudeBody)
	thinking := make(map[string]any, 2)
	if existing := gjson.GetBytes(geminiReq, "generationConfig.thinkingConfig"); existing.IsObject() {
		if err := jsonx.Unmarshal([]byte(existing.Raw), &thinking); err != nil {
			return geminiReq
		}
	}
	thinkingOff := false
	if !geminiModelNameCarriesThinkingTier(upstreamModel) {
		switch param {
		case geminiThinkingParamLevel:
			if level := GeminiThinkingLevelFor(upstreamModel, intent); level != "" {
				thinking["thinkingLevel"] = level
			}
		case geminiThinkingParamBudget:
			if budget, ok := geminiThinkingBudgetFor(upstreamModel, intent); ok {
				thinking["thinkingBudget"] = budget
				thinkingOff = budget == 0
			}
		}
	}
	if includeThoughts && !thinkingOff {
		thinking["includeThoughts"] = true
	}
	if len(thinking) == 0 {
		return geminiReq
	}
	updated, err := sjson.SetBytes(geminiReq, "generationConfig.thinkingConfig", thinking)
	if err != nil {
		return geminiReq
	}
	return updated
}
