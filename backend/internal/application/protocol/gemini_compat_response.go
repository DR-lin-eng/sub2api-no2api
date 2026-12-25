package protocol

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"

	"github.com/tidwall/gjson"
)

func PickGeminiCollectResult(last map[string]any, lastWithParts map[string]any) map[string]any {
	if lastWithParts != nil {
		return lastWithParts
	}
	if last != nil {
		return last
	}
	return map[string]any{}
}

// GeminiUsageCounters accumulates cumulative fields independently. Corrections
// can lower an earlier value to zero. Missing and null counters are unchanged.
type GeminiUsageCounters struct {
	prompt, candidates, cached, thoughts, images int
	reasoning                                    *int
}

func (c *GeminiUsageCounters) ObserveEnvelope(data []byte) *domain.ClaudeUsage {
	if len(data) < 4096 && !bytes.Contains(data, []byte("usage")) && !bytes.Contains(data, []byte(`\u`)) {
		return nil
	}
	root := gjson.Parse(RequestJSONReadOnlyString(data))
	if inner := root.Get("response"); inner.IsObject() {
		root = inner
	}
	return c.ObserveResponse(root)
}

func (c *GeminiUsageCounters) Observe(data []byte) *domain.ClaudeUsage {
	if len(data) < 4096 && !bytes.Contains(data, []byte("usage")) && !bytes.Contains(data, []byte(`\u`)) {
		return nil
	}
	root := gjson.Parse(RequestJSONReadOnlyString(data))
	if usage := root.Get("usageMetadata"); usage.IsObject() {
		return c.observeUsage(usage)
	}
	if !bytes.Contains(data, []byte("usage_")) && !bytes.Contains(data, []byte(`\u`)) {
		return nil
	}
	return c.observeUsage(root.Get("usage_metadata"))
}

// ObserveResponse also accepts Interactions usage objects in either spelling.
func (c *GeminiUsageCounters) ObserveResponse(root gjson.Result) *domain.ClaudeUsage {
	var usage gjson.Result
	for _, key := range [...]string{"usageMetadata", "usage_metadata", "usage"} {
		if v := root.Get(key); v.IsObject() {
			usage = v
			break
		}
	}
	return c.observeUsage(usage)
}

func (c *GeminiUsageCounters) observeUsage(usage gjson.Result) *domain.ClaudeUsage {
	if !usage.IsObject() {
		return nil
	}
	changed := false
	set := func(target *int, source gjson.Result) bool {
		if source.Type != gjson.Number || source.Num < 0 || source.Num > 2147483647 || source.Num != float64(source.Int()) {
			return false
		}
		*target = int(source.Int())
		changed = true
		return true
	}
	usage.ForEach(func(k, v gjson.Result) bool {
		switch k.Str {
		case "promptTokenCount", "prompt_token_count", "total_input_tokens", "totalInputTokens":
			set(&c.prompt, v)
		case "candidatesTokenCount", "candidates_token_count", "total_output_tokens", "totalOutputTokens":
			set(&c.candidates, v)
		case "cachedContentTokenCount", "cached_content_token_count", "total_cached_tokens", "totalCachedTokens":
			set(&c.cached, v)
		case "thoughtsTokenCount", "thoughts_token_count", "total_thought_tokens", "totalThoughtTokens":
			if set(&c.thoughts, v) {
				n := c.thoughts
				c.reasoning = &n
			}
		case "candidatesTokensDetails", "candidates_tokens_details", "outputTokensByModality", "output_tokens_by_modality":
			if v.IsArray() {
				v.ForEach(func(_, detail gjson.Result) bool {
					if !strings.EqualFold(strings.TrimSpace(detail.Get("modality").Str), "image") {
						return true
					}
					return !set(&c.images, detail.Get("tokenCount")) && !set(&c.images, detail.Get("token_count")) && !set(&c.images, detail.Get("tokens"))
				})
			}
		}
		return true
	})
	if usage.Get("reasoning_tokens").Exists() || usage.Get("output_tokens_details").Exists() || usage.Get("completion_tokens_details").Exists() {
		if r := apicompat.ReasoningTokensFromUsage(usage); r != nil {
			c.reasoning = r
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return &domain.ClaudeUsage{InputTokens: max(c.prompt-c.cached, 0), OutputTokens: c.candidates + c.thoughts, CacheReadInputTokens: c.cached, ImageOutputTokens: c.images, ReasoningTokens: c.reasoning}
}

func ExtractGeminiUsage(data []byte) *domain.ClaudeUsage {
	var counters GeminiUsageCounters
	return counters.Observe(data)
}

func asInt(v any) (int, bool) {
	switch t := v.(type) {
	case float64:
		return int(t), true
	case int:
		return t, true
	case int64:
		return int(t), true
	case json.Number:
		i, err := t.Int64()
		if err != nil {
			return 0, false
		}
		return int(i), true
	default:
		return 0, false
	}
}

func ExtractGeminiFinishReason(geminiResp map[string]any) string {
	if candidates, ok := geminiResp["candidates"].([]any); ok && len(candidates) > 0 {
		if cand, ok := candidates[0].(map[string]any); ok {
			if fr, ok := cand["finishReason"].(string); ok {
				return fr
			}
		}
	}
	return ""
}

func ExtractGeminiParts(geminiResp map[string]any) []map[string]any {
	if candidates, ok := geminiResp["candidates"].([]any); ok && len(candidates) > 0 {
		if cand, ok := candidates[0].(map[string]any); ok {
			if content, ok := cand["content"].(map[string]any); ok {
				if partsAny, ok := content["parts"].([]any); ok && len(partsAny) > 0 {
					out := make([]map[string]any, 0, len(partsAny))
					for _, p := range partsAny {
						pm, ok := p.(map[string]any)
						if !ok {
							continue
						}
						out = append(out, pm)
					}
					return out
				}
			}
		}
	}
	return nil
}
