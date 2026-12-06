package protocol

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/tidwall/gjson"
)

func ExtractOpenAIUsageFromJSONBytes(body []byte) (domain.OpenAIUsage, bool) {
	if len(body) == 0 || !gjson.ValidBytes(body) {
		return domain.OpenAIUsage{}, false
	}
	if usage, ok := OpenAIUsageFromGJSON(gjson.GetBytes(body, "usage")); ok {
		usage.ServiceTier = NormalizeOpenAIServiceTier(gjson.GetBytes(body, "service_tier").String())
		MergeHostedImageGenToolUsage(gjson.GetBytes(body, "tool_usage.image_gen"), &usage)
		return usage, true
	}
	if usage, ok := OpenAIUsageFromGJSON(gjson.GetBytes(body, "response.usage")); ok {
		usage.ServiceTier = NormalizeOpenAIServiceTier(gjson.GetBytes(body, "response.service_tier").String())
		MergeHostedImageGenToolUsage(gjson.GetBytes(body, "response.tool_usage.image_gen"), &usage)
		return usage, true
	}
	if usage, ok := OpenAIUsageFromGJSON(gjson.GetBytes(body, "data.usage")); ok {
		usage.ServiceTier = NormalizeOpenAIServiceTier(gjson.GetBytes(body, "data.service_tier").String())
		MergeHostedImageGenToolUsage(gjson.GetBytes(body, "data.tool_usage.image_gen"), &usage)
		return usage, true
	}
	if usage, ok := OpenAIUsageFromGJSON(gjson.GetBytes(body, "data.response.usage")); ok {
		usage.ServiceTier = NormalizeOpenAIServiceTier(gjson.GetBytes(body, "data.response.service_tier").String())
		MergeHostedImageGenToolUsage(gjson.GetBytes(body, "data.response.tool_usage.image_gen"), &usage)
		return usage, true
	}
	return domain.OpenAIUsage{}, false
}

func MergeHostedImageGenToolUsage(imageGen gjson.Result, usage *domain.OpenAIUsage) {
	if !imageGen.Exists() || !imageGen.IsObject() {
		return
	}
	if usage.ImageOutputTokens == 0 {
		if v := imageGen.Get("output_tokens_details.image_tokens").Int(); v > 0 {
			usage.ImageOutputTokens = int(v)
		}
	}
	if usage.ImageInputTokens == 0 {
		if v := imageGen.Get("input_tokens_details.image_tokens").Int(); v > 0 {
			usage.ImageInputTokens = int(v)
		}
	}
}

func OpenAIUsageFromGJSON(value gjson.Result) (domain.OpenAIUsage, bool) {
	if !value.Exists() || !value.IsObject() {
		return domain.OpenAIUsage{}, false
	}
	inputTokens := value.Get("input_tokens").Int()
	if inputTokens == 0 {
		inputTokens = value.Get("prompt_tokens").Int()
	}
	outputTokens := value.Get("output_tokens").Int()
	if outputTokens == 0 {
		outputTokens = value.Get("completion_tokens").Int()
	}
	cacheReadTokens := OpenAICacheReadTokensFromUsage(value)
	cacheCreationTokens := OpenAICacheCreationTokensFromUsage(value)
	cache30m, cache12h := OpenAICacheCreationTTLTokensFromUsage(value, cacheCreationTokens)
	imageOutputTokens := value.Get("output_tokens_details.image_tokens").Int()
	if imageOutputTokens == 0 {
		imageOutputTokens = value.Get("completion_tokens_details.image_tokens").Int()
	}
	// 图片输入 token（如 gpt-image-2 的 /v1/images/edits 带图请求），
	// 上游在 input_tokens_details.image_tokens 单独回传，用于图/文输入分价计费。
	// 普通文本请求该字段为 0，走原路径行为不变。
	imageInputTokens := FirstPositiveGJSONInt(
		value.Get("input_tokens_details.image_tokens"),
		value.Get("prompt_tokens_details.image_tokens"),
	)
	return domain.OpenAIUsage{
		ReasoningTokens:             apicompat.ReasoningTokensFromUsage(value),
		InputTokens:                 int(inputTokens),
		ImageInputTokens:            imageInputTokens,
		OutputTokens:                int(outputTokens),
		CacheCreationInputTokens:    cacheCreationTokens,
		CacheReadInputTokens:        cacheReadTokens,
		ImageOutputTokens:           int(imageOutputTokens),
		CacheCreation30mInputTokens: cache30m,
		CacheCreation12hInputTokens: cache12h,
	}, true
}

// openAICacheCreationTTLTokensFromUsage reads the reported 30m/12h write split.
// Missing, partial or inconsistent details keep the aggregate's legacy price;
// request-side TTL hints never prove which lifetime was written.
func OpenAICacheCreationTTLTokensFromUsage(value gjson.Result, aggregate int) (int, int) {
	return apicompat.CacheCreationTTLTokensFromUsage(value, aggregate)
}

func OpenAICacheReadTokensFromUsage(value gjson.Result) int {
	for _, nested := range []gjson.Result{
		value.Get("input_tokens_details.cached_tokens"),
		value.Get("prompt_tokens_details.cached_tokens"),
	} {
		if nested.Exists() {
			return max(int(nested.Int()), 0)
		}
	}

	return FirstPositiveGJSONInt(
		value.Get("cache_read_input_tokens"),
		value.Get("cache_read_tokens"),
		value.Get("cached_tokens"),
		value.Get("prompt_cache_hit_tokens"),
	)
}

func OpenAICacheCreationTokensFromUsage(value gjson.Result) int {
	for _, nested := range []gjson.Result{
		value.Get("input_tokens_details.cache_write_tokens"),
		value.Get("prompt_tokens_details.cache_write_tokens"),
		value.Get("input_tokens_details.cache_creation_tokens"),
		value.Get("prompt_tokens_details.cache_creation_tokens"),
	} {
		if nested.Exists() {
			return max(int(nested.Int()), 0)
		}
	}

	return FirstPositiveGJSONInt(
		value.Get("cache_write_tokens"),
		value.Get("cache_creation_input_tokens"),
		value.Get("cache_write_input_tokens"),
		value.Get("cache_creation_tokens"),
	)
}
