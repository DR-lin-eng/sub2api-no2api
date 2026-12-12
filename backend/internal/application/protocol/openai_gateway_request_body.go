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
	if rawNormalized == "max" && !usesLegacyOpenAIMaxEffort(model) {
		return "max"
	}
	return normalizeOpenAIReasoningEffort(raw)
}

// New and custom model IDs retain max. Only known older generations use xhigh.
func usesLegacyOpenAIMaxEffort(model string) bool {
	id := strings.TrimSuffix(domain.CanonicalizeOpenAIModelAliasSpelling(model), "-openai-compact")
	if i := strings.LastIndexByte(id, '-'); i >= 0 && (domain.NormalizeMaxReasoningEffort(id[i+1:]) != "" || id[i+1:] == "none") {
		id = id[:i]
	}
	if n := len(id); n > 11 && id[n-11] == '-' && domain.IsKnownCodexModelSuffix(id[n-10:]) {
		id = id[:n-11]
	}
	switch id {
	case "gpt-5", "gpt-5-mini", "gpt-5-nano", "gpt-5-codex", "codex-mini-latest",
		"gpt-5.1", "gpt-5.1-codex", "gpt-5.1-codex-mini",
		"gpt-5.2", "gpt-5.2-codex", "gpt-5.2-pro",
		"gpt-5.3", "gpt-5.3-codex", "gpt-5.3-codex-spark",
		"gpt-5.4", "gpt-5.4-mini", "gpt-5.4-nano", "gpt-5.4-pro", "gpt-5.4-chat-latest",
		"gpt-5.5", "gpt-5.5-pro":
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
