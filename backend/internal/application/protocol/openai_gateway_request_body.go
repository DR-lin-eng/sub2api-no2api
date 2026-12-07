package protocol

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func NormalizeOpenAIServiceTier(raw string) *string {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return nil
	}
	if value == "fast" {
		value = "priority"
	}
	// Preserve official tier values for request forwarding and returned usage.
	// 真未知值仍返回 nil，由 normalizeResponsesBodyServiceTier 从 body 中删除。
	switch value {
	case "priority", "flex", "auto", "default", "scale", "ultrafast":
		return &value
	default:
		return nil
	}
}

func normalizeOpenAIReasoningEffort(raw string) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return ""
	}

	// Normalize separators for "x-high"/"x_high" variants.
	value = strings.NewReplacer("-", "", "_", "", " ", "").Replace(value)

	switch value {
	case "none", "minimal":
		return ""
	case "low", "medium", "high":
		return value
	case "xhigh", "extrahigh", "max":
		return "xhigh"
	default:
		// Only store known effort levels for now to keep UI consistent.
		return ""
	}
}

func NormalizeOpenAIReasoningEffortForModel(raw, model string) string {
	rawNormalized := strings.ToLower(strings.TrimSpace(raw))
	if (rawNormalized == "none" || rawNormalized == "minimal") && domain.NormalizeKnownOpenAICodexModel(model) == "gpt-6.1-terra" {
		return "none"
	}
	if (rawNormalized == "none" || rawNormalized == "minimal") && IsOpenAIReasoningOnlyModel(model) {
		return "low"
	}
	if rawNormalized == "max" && supportsOpenAIReasoningEffortMax(model) {
		return "max"
	}
	return normalizeOpenAIReasoningEffort(raw)
}

// supportsOpenAIReasoningEffortMax reports model families whose native scale
// has a distinct max level. Other models retain the legacy max -> xhigh
// normalization for compatibility with their upstream contract.
func supportsOpenAIReasoningEffortMax(model string) bool {
	if domain.IsOpenAIGPT56Model(model) || domain.IsOpenAIGPT6Model(model) {
		return true
	}
	normalized := strings.ToLower(domain.LastOpenAIModelSegment(model))
	normalized = strings.ReplaceAll(normalized, "_", "-")
	switch {
	case normalized == "minimax-m4":
		return true
	case strings.HasPrefix(normalized, "deepseek-v4"):
		return true
	case strings.HasPrefix(normalized, "glm-"):
		return true
	case strings.HasPrefix(normalized, "kimi-"), strings.HasPrefix(normalized, "moonshot-"):
		return true
	case normalized == "k3" || strings.HasPrefix(normalized, "k3-") || domain.IsKimiK31Model(normalized):
		return true
	default:
		return false
	}
}

func InternalIsOpenAIResponsesCompactPath(c *gin.Context) bool {
	suffix := strings.TrimSpace(OpenAIResponsesRequestPathSuffix(c))
	return suffix == "/compact" || strings.HasPrefix(suffix, "/compact/")
}

func OpenAIResponsesRequestPathSuffix(c *gin.Context) string {
	suffix, ok := SanitizedUpstreamPathSuffix(RawOpenAIResponsesRequestPathSuffix(c))
	if !ok {
		return ""
	}
	return suffix
}

func RawOpenAIResponsesRequestPathSuffix(c *gin.Context) string {
	if c == nil || c.Request == nil || c.Request.URL == nil {
		return ""
	}
	normalizedPath := strings.TrimRight(strings.TrimSpace(c.Request.URL.Path), "/")
	if normalizedPath == "" {
		return ""
	}
	idx := strings.LastIndex(normalizedPath, "/responses")
	if idx < 0 {
		return ""
	}
	suffix := normalizedPath[idx+len("/responses"):]
	if suffix == "" || suffix == "/" {
		return ""
	}
	if !strings.HasPrefix(suffix, "/") {
		return ""
	}
	return suffix
}

func OpenAIJSONValueMayContainImageInput(value gjson.Result) bool {
	if !value.Exists() {
		return false
	}
	if value.IsArray() {
		found := false
		value.ForEach(func(_, item gjson.Result) bool {
			if OpenAIJSONValueMayContainImageInput(item) {
				found = true
				return false
			}
			return true
		})
		return found
	}
	if value.IsObject() {
		if strings.TrimSpace(value.Get("type").String()) == "input_image" || value.Get("image_url").Exists() {
			return true
		}
		return OpenAIJSONValueMayContainImageInput(value.Get("content"))
	}
	return false
}
