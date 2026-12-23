package gateway

import (
	"fmt"
	"net/http"
	"strings"

	vertexupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/vertex"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
)

func validateClaude55Request(body []byte, model string) error {
	id := claude.SignedThinkingModelID(model)
	if id == "" {
		return nil
	}
	fields := make(map[string]gjson.Result, 6)
	// The read-only view is local to validation. No result escapes or mutates
	// body; avoid copying MiB histories just to inspect six small fields.
	jsonview.ParseRaw(body).ForEach(func(key, value gjson.Result) bool {
		switch key.String() {
		case "thinking", "output_config", "tool_choice", "temperature", "top_p", "top_k":
			fields[key.String()] = value
		}
		return true
	})
	get := func(path string) gjson.Result {
		key, rest, nested := strings.Cut(path, ".")
		v := fields[key]
		if nested {
			return v.Get(rest)
		}
		return v
	}
	is56 := id == claude.Opus56 || id == claude.Sonnet56
	if is56 {
		for _, field := range []string{"top_k", "thinking.budget_tokens"} {
			if value := get(field); value.Exists() && value.Type != gjson.Null {
				return fmt.Errorf("%s does not support %s; omit it", model, field)
			}
		}
		temperature, topP := get("temperature"), get("top_p")
		hasTemperature := temperature.Exists() && temperature.Type != gjson.Null
		hasTopP := topP.Exists() && topP.Type != gjson.Null
		if hasTemperature && (temperature.Type != gjson.Number || temperature.Float() != 1) {
			return fmt.Errorf("%s does not support non-default temperature", model)
		}
		if hasTopP && (topP.Type != gjson.Number || topP.Float() != 0.99) {
			return fmt.Errorf("%s does not support non-default top_p", model)
		}
		if hasTemperature && hasTopP {
			return fmt.Errorf("%s does not allow temperature and top_p together; omit both", model)
		}
	}
	if effort := get("output_config.effort"); effort.Exists() {
		switch effort.String() {
		case "low", "medium", "high", "xhigh", "max":
		default:
			return fmt.Errorf("%s has unsupported output_config.effort", model)
		}
	}
	if mode := get("thinking.type"); mode.Exists() {
		switch mode.String() {
		case "adaptive", "enabled", "disabled", "between_tools":
		default:
			return fmt.Errorf("%s has unsupported thinking.type", model)
		}
	}
	isSonnet55 := id == "claude-sonnet-5-5"
	isHaiku55 := id == "claude-haiku-5-5"
	isFableOrMythos52 := id == "claude-fable-5-2" || id == "claude-mythos-5-2"
	thinkingType := get("thinking.type").String()
	switch thinkingType {
	case "disabled", "enabled":
		if isHaiku55 {
			// haiku-5-5：enabled 一律 400（用 adaptive）；disabled 仅 high 及以下
			// 可用，xhigh/max 上 400。见官方 migration guide。
			if thinkingType == "enabled" {
				return fmt.Errorf("claude-haiku-5-5 requires adaptive thinking; omit thinking or use thinking.type=adaptive and output_config.effort")
			}
			switch get("output_config.effort").String() {
			case "xhigh", "max":
				return fmt.Errorf("claude-haiku-5-5 thinking.type=disabled supports only low, medium or high effort")
			}
			break
		}
		if isSonnet55 {
			return fmt.Errorf("claude-sonnet-5-5 requires adaptive thinking or thinking.type=between_tools; omit thinking or use one of those modes")
		}
		if isFableOrMythos52 || is56 {
			return fmt.Errorf("%s requires adaptive thinking; omit thinking or use thinking.type=adaptive and output_config.effort", model)
		}
		return fmt.Errorf("claude-opus-5-5 requires adaptive thinking; omit thinking or use thinking.type=adaptive and output_config.effort")
	case "between_tools":
		if !isSonnet55 {
			if isHaiku55 {
				return fmt.Errorf("claude-haiku-5-5 requires adaptive thinking; thinking.type=between_tools is unsupported (use thinking.type=disabled at high effort or below)")
			}
			return fmt.Errorf("%s requires adaptive thinking; thinking.type=between_tools is unsupported", model)
		}
		effort := get("output_config.effort").String()
		if effort == "xhigh" || effort == "max" {
			return fmt.Errorf("claude-sonnet-5-5 thinking.type=between_tools supports only low, medium or high effort")
		}
		for _, field := range []string{"thinking.display", "thinking.budget_tokens", "thinking.block_binding"} {
			if get(field).Exists() {
				return fmt.Errorf("claude-sonnet-5-5 thinking.type=between_tools does not support %s", field)
			}
		}
	}
	modelName := id
	if isFableOrMythos52 || is56 {
		modelName = model
	}
	// haiku-5-5 接受强制 tool_choice（响应以 tool call 开头、无 thinking 块），
	// 与 opus/sonnet-5-5 不同，不拦截。见官方 migration guide。
	if !isHaiku55 {
		if get("tool_choice").String() == "required" {
			return fmt.Errorf("%s does not support forced tool_choice; use auto or none", modelName)
		}
		switch get("tool_choice.type").String() {
		case "any", "tool", "function", "custom", "namespace":
			return fmt.Errorf("%s does not support forced tool_choice; use auto or none", modelName)
		}
	}
	if isSonnet55 || isHaiku55 || isFableOrMythos52 {
		if temperature := get("temperature"); temperature.Exists() && (temperature.Type != gjson.Number || temperature.Float() != 1) {
			return fmt.Errorf("%s does not support non-default temperature", modelName)
		}
		// Haiku 5.5 只接受显式 top_p=0.99；保留 Sonnet 5.5 既有的区间策略。
		if topP := get("top_p"); topP.Exists() && (topP.Type != gjson.Number ||
			((isHaiku55 || isFableOrMythos52) && topP.Float() != 0.99) || (isSonnet55 && (topP.Float() < 0.99 || topP.Float() > 1))) {
			return fmt.Errorf("%s does not support non-default top_p", modelName)
		}
		if get("top_k").Exists() {
			return fmt.Errorf("%s does not support top_k", modelName)
		}
		if (isHaiku55 || isFableOrMythos52) && get("temperature").Exists() && get("top_p").Exists() {
			return fmt.Errorf("%s does not allow temperature and top_p together; omit both", modelName)
		}
	}
	return nil
}

// Only the final outgoing headers matter, including account overrides. The
// legacy streaming beta gates no body fields. Inspect tools once, without
// copying the schema or changing per-tool eager_input_streaming.
func filterClaudeToolsetBeta(headers http.Header, body []byte, model string) {
	for key, values := range headers {
		if !strings.EqualFold(key, "anthropic-beta") {
			continue
		}
		for _, value := range values {
			if !strings.Contains(value, claude.BetaFineGrainedToolStreaming) {
				continue
			}
			if hasStableClaudeToolset(body, model) {
				stripLegacyStreamingBeta(headers)
			}
			return
		}
	}
}

func hasStableClaudeToolset(body []byte, model string) bool {
	view := jsonview.ParseRaw(body)
	if model == "" {
		model = view.Get("model").String()
	}
	switch claude.SignedThinkingModelID(model) {
	case claude.Opus56, claude.Sonnet56, "claude-sonnet-5-5", "claude-haiku-5-5":
	default:
		return false
	}
	tools := view.Get("tools")
	if !tools.IsArray() {
		return false
	}
	matched := false
	tools.ForEach(func(_, tool gjson.Result) bool {
		switch tool.Get("type").String() {
		case "computer_toolset_20260801", "browser_toolset_20260801":
			matched = true
			return false
		}
		return true
	})
	return matched
}

func stripLegacyStreamingBeta(headers http.Header) {
	for key, values := range headers {
		if !strings.EqualFold(key, "anthropic-beta") {
			continue
		}
		kept := values[:0]
		for _, value := range values {
			if filtered := stripBetaTokensWithSet(value, map[string]struct{}{claude.BetaFineGrainedToolStreaming: {}}); filtered != "" {
				kept = append(kept, filtered)
			}
		}
		if len(kept) == 0 {
			delete(headers, key)
		} else {
			headers[key] = kept
		}
	}
}

// Resolve before conversion: aliases do not identify the upstream thinking policy.
// Keep the original request model separately for response and billing contracts.
func resolveClaudeForwardModel(account *domain.Account, model string) string {
	if account == nil {
		return model
	}
	if account.IsBedrock() {
		if mapped, ok := ResolveBedrockModelID(account, model); ok {
			return mapped
		}
	}
	mapped := model
	if account.Type == domain.AccountTypeAPIKey || account.Type == domain.AccountTypeServiceAccount {
		mapped = account.GetMappedModel(model)
	}
	if mapped == model && account.Platform == domain.PlatformAnthropic && account.Type == domain.AccountTypeServiceAccount {
		mapped = vertexupstream.NormalizeVertexAnthropicModelID(claude.NormalizeModelID(model))
	} else if mapped == model && account.Platform == domain.PlatformAnthropic && account.Type != domain.AccountTypeAPIKey {
		mapped = claude.NormalizeModelID(model)
	}
	return mapped
}
