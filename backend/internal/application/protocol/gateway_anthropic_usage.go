package protocol

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
)

func MergeAnthropicUsage(dst *domain.ClaudeUsage, src apicompat.AnthropicUsage) {
	if dst == nil {
		return
	}

	cacheReadTokens := max(src.CacheReadInputTokens, 0)
	hasCacheReadTokens := src.CacheReadInputTokensPresent || src.CacheReadInputTokens != 0
	if cacheReadTokens == 0 && (src.CachedTokensPresent || src.CachedTokens != 0) {
		cacheReadTokens = max(src.CachedTokens, 0)
		hasCacheReadTokens = true
	}
	if cacheReadTokens == 0 && src.PromptTokensDetails != nil && (src.PromptTokensDetails.CachedTokensPresent || src.PromptTokensDetails.CachedTokens != 0) {
		cacheReadTokens = max(src.PromptTokensDetails.CachedTokens, 0)
		hasCacheReadTokens = true
	}
	if cacheReadTokens == 0 && src.PromptCacheHitTokens != nil {
		cacheReadTokens = max(*src.PromptCacheHitTokens, 0)
		hasCacheReadTokens = true
	}
	mergeAnthropicCacheCreationUsage(dst, src)

	// Some Anthropic-compatible providers retain OpenAI-style prompt/cache
	// fields. Prefer those authoritative totals or hit/miss buckets over the
	// overloaded input_tokens field. This covers Kimi's changing stream
	// semantics as well as GLM/DeepSeek cache aliases.
	if src.PromptTokens <= 0 && src.PromptCacheHitTokens == nil && src.PromptCacheMissTokens == nil && !dst.PromptTotalPresent {
		// Without an authoritative prompt total or miss bucket, input_tokens is
		// provider-specific: it may already be the uncached bucket, or it may be
		// a total from an earlier event. Do not infer a subtraction merely because
		// a later event contains cache buckets; that would corrupt providers whose
		// stream uses independent input and cache fields.
		if src.InputTokens > 0 {
			dst.InputTokens = src.InputTokens
		}
	}
	if hasCacheReadTokens && (cacheReadTokens > 0 || dst.CacheReadInputTokens <= 0) {
		dst.CacheReadInputTokens = cacheReadTokens
	}
	NormalizeAnthropicPromptTotal(dst, src.PromptTokens, src.PromptCacheMissTokens)
	if src.OutputTokens > 0 {
		dst.OutputTokens = src.OutputTokens
	}
	if details := src.OutputTokensDetails; details != nil && details.ThinkingTokens != nil {
		dst.ReasoningTokens = details.ThinkingTokens
	}
}

func NormalizeAnthropicPromptTotal(usage *domain.ClaudeUsage, promptTokens int, promptCacheMissTokens *int) {
	if promptCacheMissTokens != nil {
		usage.PromptTotalPresent = false
		usage.InputTokens = max(*promptCacheMissTokens, 0)
		return
	}
	if promptTokens > 0 {
		usage.PromptTotalTokens = promptTokens
		usage.PromptTotalPresent = true
	}
	if usage.PromptTotalPresent {
		usage.InputTokens = max(usage.PromptTotalTokens-usage.CacheReadInputTokens-usage.CacheCreationInputTokens, 0)
	}
}

// Values and presence travel together without allocating pointer fields on raw SSE.
type AnthropicCacheCreationSnapshot struct {
	Aggregate, FiveMinutes, OneHour          int  `json:"-" yaml:"-"`
	HasAggregate, HasFiveMinutes, HasOneHour bool `json:"-" yaml:"-"`
}

func MergeAnthropicCacheCreationSnapshot(dst *domain.ClaudeUsage, snapshot AnthropicCacheCreationSnapshot) {
	if snapshot.HasAggregate && (snapshot.Aggregate > 0 || dst.CacheCreationInputTokens <= 0) {
		dst.CacheCreationInputTokens = max(snapshot.Aggregate, 0)
		dst.CacheCreationInputTokensPresent = true
		dst.CacheCreationInputTokensFromDetails = false
	}
	// Preserve this fork's established delta-zero placeholder policy (#6132).
	if snapshot.HasFiveMinutes && (snapshot.FiveMinutes > 0 || dst.CacheCreation5mTokens <= 0) {
		dst.CacheCreation5mTokens = max(snapshot.FiveMinutes, 0)
	}
	if snapshot.HasOneHour && (snapshot.OneHour > 0 || dst.CacheCreation1hTokens <= 0) {
		dst.CacheCreation1hTokens = max(snapshot.OneHour, 0)
	}

	if (!dst.CacheCreationInputTokensPresent || dst.CacheCreationInputTokensFromDetails || dst.CacheCreationInputTokens <= 0) &&
		(snapshot.HasFiveMinutes || snapshot.HasOneHour) {
		dst.CacheCreationInputTokens = max(dst.CacheCreation5mTokens, 0) + max(dst.CacheCreation1hTokens, 0)
		dst.CacheCreationInputTokensFromDetails = true
	}
}

func mergeAnthropicCacheCreationUsage(dst *domain.ClaudeUsage, src apicompat.AnthropicUsage) {
	snapshot := AnthropicCacheCreationSnapshot{Aggregate: src.CacheCreationInputTokens, HasAggregate: src.HasCacheCreationInputTokens()}
	if details := src.CacheCreation; details != nil {
		if details.Ephemeral5mInputTokens != nil {
			snapshot.FiveMinutes, snapshot.HasFiveMinutes = *details.Ephemeral5mInputTokens, true
		}
		if details.Ephemeral1hInputTokens != nil {
			snapshot.OneHour, snapshot.HasOneHour = *details.Ephemeral1hInputTokens, true
		}
	}
	MergeAnthropicCacheCreationSnapshot(dst, snapshot)
}
