package protocol

import (
	"net/http"
	"strings"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// HasPersistentReasoning checks OpenAI fields only. output_config.effort
// belongs to Messages and must never activate this mode.
func HasPersistentReasoning(reasoning, flat gjson.Result) bool {
	if reasoning.Get("experimental.persistent").IsObject() {
		return true
	}
	value := strings.TrimSpace(reasoning.Get("effort").Str)
	if value == "" {
		value = strings.TrimSpace(flat.Str)
	}
	return strings.EqualFold(value, "disabled") || strings.EqualFold(value, "persistent")
}

// ActiveReasoningUpdate skips nested messages, unknown values and historical
// updates. When mapping is pending, track Astra's effective value in the same
// pass without applying an Astra policy to a different model.
func ActiveReasoningUpdate(input gjson.Result, astra bool, pending *bool) (int, gjson.Result) {
	last, settings := -1, gjson.Result{}
	if !input.IsArray() {
		return last, settings
	}
	first := strings.Index(input.Raw, "_update")
	if strings.Contains(input.Raw, "\\u00") {
		first = 0
	}
	if first < 0 {
		return last, settings
	}
	i := -1
	input.ForEach(func(_, item gjson.Result) bool {
		i++
		if item.Index-input.Index+len(item.Raw) <= first || item.Get("type").Str != "configuration_update" {
			return true
		}
		r := item.Get("reasoning")
		value := strings.TrimSpace(r.Get("effort").Str)
		fixed := domain.NormalizeMaxReasoningEffort(value) != "" || strings.EqualFold(value, "none")
		persistent := (astra || pending != nil) && HasPersistentReasoning(r, gjson.Result{})
		if fixed || (astra && persistent) {
			last, settings = i, r
		}
		if pending != nil && (fixed || persistent) {
			*pending = persistent
		}
		return true
	})
	return last, settings
}

// ResponseEffort reads the effective raw value using the existing request
// index when available. It never copies a large input array.
func ResponseEffort(c *gin.Context, body []byte, model string) (string, string) {
	root := jsonview.ParseRaw(body)
	var input, reasoning, flat gjson.Result
	if c != nil {
		index := OpenAIRequestBodyIndexFor(c, body)
		if model == "" {
			model = index.Lookup("model").Str
		}
		input, reasoning, flat = index.Lookup("input"), index.Lookup("reasoning"), index.Lookup("reasoning_effort")
	} else {
		root.ForEach(func(k, v gjson.Result) bool {
			switch k.Str {
			case "model":
				if model == "" {
					model = v.Str
				}
			case "reasoning":
				reasoning = v
			case "reasoning_effort":
				flat = v
			case "input":
				input = v
			}
			return true
		})
	}
	astra := openai.IsGPT63AstraModelSpelling(model)
	if idx, update := ActiveReasoningUpdate(input, astra, nil); idx >= 0 {
		reasoning, flat = update, gjson.Result{}
	}
	if astra && HasPersistentReasoning(reasoning, flat) {
		return "persistent", model
	}
	return appsettings.FirstNonEmpty(reasoning.Get("effort").Str, flat.Str), model
}

// ExtractResponsesReasoningEffortFromBody normalizes the effective effort
// for usage without changing request validation or the forwarded wire value.
func ExtractResponsesReasoningEffortFromBody(body []byte, modelCandidates ...string) *string {
	raw, model := ResponseEffort(nil, body, appsettings.FirstNonEmpty(modelCandidates...))
	if raw == "persistent" && openai.IsGPT63AstraModelSpelling(model) {
		return &raw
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
