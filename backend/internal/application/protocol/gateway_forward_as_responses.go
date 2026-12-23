package protocol

import (
	"net/http"
	"strings"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/tidwall/gjson"
)

// ExtractResponsesReasoningEffortFromBody reads Responses API reasoning.effort
// and normalizes it for usage logging.
func ExtractResponsesReasoningEffortFromBody(body []byte, modelCandidates ...string) *string {
	raw := strings.TrimSpace(gjson.GetBytes(body, "reasoning.effort").String())
	model := appsettings.FirstNonEmpty(modelCandidates...)
	if model == "" {
		model = strings.TrimSpace(gjson.GetBytes(body, "model").String())
	}
	if openai.IsGPT63AstraModelSpelling(model) {
		if gjson.GetBytes(body, "reasoning.experimental.persistent").IsObject() || strings.EqualFold(raw, "disabled") || strings.EqualFold(raw, "persistent") {
			persistent := "persistent"
			return &persistent
		}
	}
	if raw == "" {
		return nil
	}
	normalized := NormalizeOpenAIReasoningEffortForModel(raw, model)
	if normalized == "" {
		return nil
	}
	return &normalized
}

// mapUpstreamStatusCode maps upstream HTTP status codes to appropriate client-facing codes.
func MapUpstreamStatusCode(code int) int {
	if code >= 500 {
		return http.StatusBadGateway
	}
	return code
}
