package protocol

import (
	"encoding/json"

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

func ExtractGeminiUsage(data []byte) *domain.ClaudeUsage {
	usage := gjson.GetBytes(data, "usageMetadata")
	if !usage.IsObject() {
		return nil
	}
	promptField := usage.Get("promptTokenCount")
	candField := usage.Get("candidatesTokenCount")
	cachedField := usage.Get("cachedContentTokenCount")
	thoughtsField := usage.Get("thoughtsTokenCount")
	hasCounter := (promptField.Exists() && promptField.Type != gjson.Null) ||
		(candField.Exists() && candField.Type != gjson.Null) ||
		(cachedField.Exists() && cachedField.Type != gjson.Null) ||
		(thoughtsField.Exists() && thoughtsField.Type != gjson.Null)

	prompt := int(promptField.Int())
	cand := int(candField.Int())
	cached := int(cachedField.Int())
	thoughts := int(thoughtsField.Int())

	// 从 candidatesTokensDetails 提取 IMAGE 模态 token 数
	imageTokens := 0
	candidateDetails := usage.Get("candidatesTokensDetails")
	if candidateDetails.Exists() {
		candidateDetails.ForEach(func(_, detail gjson.Result) bool {
			if detail.Get("modality").String() == "IMAGE" {
				tokenCountField := detail.Get("tokenCount")
				if tokenCountField.Exists() && tokenCountField.Type != gjson.Null {
					hasCounter = true
					imageTokens = int(tokenCountField.Int())
				}
				return false
			}
			return true
		})
	}

	reasoningTokens := apicompat.ReasoningTokensFromUsage(usage)
	if !hasCounter && reasoningTokens == nil {
		return nil
	}

	// 注意：Gemini 的 promptTokenCount 包含 cachedContentTokenCount，
	// 但 Claude 的 input_tokens 不包含 cache_read_input_tokens，需要减去
	return &domain.ClaudeUsage{
		InputTokens:          max(prompt-cached, 0),
		OutputTokens:         cand + thoughts,
		ReasoningTokens:      reasoningTokens,
		CacheReadInputTokens: cached,
		ImageOutputTokens:    imageTokens,
	}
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
