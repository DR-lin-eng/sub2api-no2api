package gateway

import (
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/tidwall/gjson"
)

func rawAnthropicCacheCreationDetails(node gjson.Result, snapshot *gatewayprotocol.AnthropicCacheCreationSnapshot) {
	node.ForEach(func(key, value gjson.Result) bool {
		if value.Type == gjson.Null {
			return true
		}
		switch key.Str {
		case "ephemeral_5m_input_tokens":
			snapshot.FiveMinutes, snapshot.HasFiveMinutes = int(value.Int()), true
		case "ephemeral_1h_input_tokens":
			snapshot.OneHour, snapshot.HasOneHour = int(value.Int()), true
		}
		return true
	})
}

func mergeRawAnthropicCacheCreationUsage(node gjson.Result, dst *domain.ClaudeUsage) {
	aggregate := node.Get("cache_creation_input_tokens")
	snapshot := gatewayprotocol.AnthropicCacheCreationSnapshot{Aggregate: int(aggregate.Int()), HasAggregate: aggregate.Exists() && aggregate.Type != gjson.Null}
	rawAnthropicCacheCreationDetails(node.Get("cache_creation"), &snapshot)
	gatewayprotocol.MergeAnthropicCacheCreationSnapshot(dst, snapshot)
}

// Parse the usage object once. Content-only deltas never enter this function.
func mergeRawAnthropicUsage(node gjson.Result, usage *domain.ClaudeUsage, start bool) {
	var snapshot gatewayprotocol.AnthropicCacheCreationSnapshot
	var reads [4]int
	var prompt, miss int
	hasMiss := false
	node.ForEach(func(key, value gjson.Result) bool {
		if value.Type == gjson.Null {
			return true
		}
		switch key.Str {
		case "input_tokens":
			if start || value.Int() > 0 {
				usage.InputTokens = int(value.Int())
			}
		case "output_tokens":
			if value.Int() > 0 {
				usage.OutputTokens = int(value.Int())
			}
		case "cache_creation_input_tokens":
			snapshot.Aggregate, snapshot.HasAggregate = int(value.Int()), true
		case "cache_creation":
			rawAnthropicCacheCreationDetails(value, &snapshot)
		case "cache_read_input_tokens":
			reads[0] = int(value.Int())
		case "cached_tokens":
			reads[1] = int(value.Int())
		case "prompt_tokens_details":
			reads[2] = int(value.Get("cached_tokens").Int())
		case "prompt_cache_hit_tokens":
			reads[3] = int(value.Int())
		case "prompt_tokens":
			prompt = int(value.Int())
		case "prompt_cache_miss_tokens":
			miss, hasMiss = int(value.Int()), true
		}
		return true
	})
	gatewayprotocol.MergeAnthropicCacheCreationSnapshot(usage, snapshot)
	for _, tokens := range reads {
		if tokens > 0 {
			usage.CacheReadInputTokens = tokens
			break
		}
	}
	var missValue *int
	if hasMiss {
		missValue = &miss
	}
	gatewayprotocol.NormalizeAnthropicPromptTotal(usage, prompt, missValue)
}

func normalizeAnthropicEventUsageForResponses(event *apicompat.AnthropicStreamEvent, usage domain.ClaudeUsage) {
	normalize := func(dst *apicompat.AnthropicUsage) {
		if dst == nil {
			return
		}
		dst.InputTokens = usage.InputTokens
		dst.OutputTokens = usage.OutputTokens
		dst.CacheReadInputTokens = usage.CacheReadInputTokens
		dst.CacheCreationInputTokens = usage.CacheCreationInputTokens
		dst.CacheCreationInputTokensPresent = true
		dst.CacheCreation = nil
		if dst.OutputTokensDetails == nil && usage.ReasoningTokens != nil {
			dst.OutputTokensDetails = &apicompat.AnthropicOutputTokensDetails{ThinkingTokens: usage.ReasoningTokens}
		}
	}
	normalize(event.Usage)
	if event.Message != nil {
		normalize(&event.Message.Usage)
	}
}

func parseSSEUsagePassthrough(data string, usage *domain.ClaudeUsage) {
	if usage == nil || data == "" || data == "[DONE]" {
		return
	}
	parsed := gjson.Parse(data)
	start := parsed.Get("type").String() == "message_start"
	node := parsed.Get("usage")
	if start {
		node = parsed.Get("message.usage")
	}
	if !node.IsObject() {
		return
	}
	mergeRawAnthropicUsage(node, usage, start)
}

func normalizeAnthropicCompatiblePromptUsage(usageNode gjson.Result, usage *domain.ClaudeUsage) bool {
	if usage == nil || !usageNode.Exists() {
		return false
	}
	promptTokens := usageNode.Get("prompt_tokens")
	promptCacheHitTokens := usageNode.Get("prompt_cache_hit_tokens")
	promptCacheMissTokens := usageNode.Get("prompt_cache_miss_tokens")
	if (!promptTokens.Exists() || promptTokens.Int() <= 0) &&
		!promptCacheHitTokens.Exists() && !promptCacheMissTokens.Exists() && !usage.PromptTotalPresent {
		return false
	}

	cacheReadTokens := usage.CacheReadInputTokens
	for _, path := range []string{"cache_read_input_tokens", "cached_tokens", "prompt_tokens_details.cached_tokens", "prompt_cache_hit_tokens"} {
		if value := usageNode.Get(path); value.Exists() && value.Type != gjson.Null {
			cacheReadTokens = max(int(value.Int()), 0)
			if cacheReadTokens > 0 {
				break
			}
		}
	}

	if cacheReadTokens > 0 || usage.CacheReadInputTokens <= 0 {
		usage.CacheReadInputTokens = cacheReadTokens
	}
	var cacheMissTokens *int
	if promptCacheMissTokens.Exists() && promptCacheMissTokens.Type != gjson.Null {
		value := int(promptCacheMissTokens.Int())
		cacheMissTokens = &value
	}
	gatewayprotocol.NormalizeAnthropicPromptTotal(usage, int(promptTokens.Int()), cacheMissTokens)
	return true
}

// Keep converter snapshots in sync even when a later usage event explicitly
// reduces a cumulative bucket to zero.
func syncAnthropicResponsesUsage(state *apicompat.AnthropicEventToResponsesState, usage domain.ClaudeUsage) {
	state.InputTokens = usage.InputTokens
	state.OutputTokens = usage.OutputTokens
	state.CacheReadInputTokens = usage.CacheReadInputTokens
	state.CacheCreationInputTokens = usage.CacheCreationInputTokens
}
