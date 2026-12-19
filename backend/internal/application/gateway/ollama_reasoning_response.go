package gateway

import (
	"net/url"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func normalizeOllamaReasoningResponse(account *domain.Account, model string, body []byte) []byte {
	if account == nil || !strings.HasPrefix(strings.ToLower(model), "deepseek-") {
		return body
	}
	base, err := url.Parse(account.GetOpenAIBaseURL())
	if err != nil || (base.Hostname() != "ollama.com" && base.Hostname() != "www.ollama.com") {
		return body
	}
	if !gjson.ValidBytes(body) {
		return body
	}
	choices := jsonview.ParseRaw(body).Get("choices")
	if !choices.IsArray() {
		return body
	}
	var edits []jsonview.Edit
	choices.ForEach(func(_, choice gjson.Result) bool {
		for _, container := range []string{"message", "delta"} {
			obj := choice.Get(container)
			if !obj.IsObject() || obj.Get("reasoning_content").Exists() {
				continue
			}
			value := obj.Get("reasoning").Str
			if value == "" {
				value = obj.Get("thinking").Str
			}
			if value == "" {
				continue
			}
			if raw, err := sjson.Set(obj.Raw, "reasoning_content", value); err == nil {
				if edit, ok := jsonview.NewEdit(obj, raw); ok {
					edits = append(edits, edit)
				}
			}
		}
		return true
	})
	if out, ok := jsonview.Apply(body, edits); ok {
		return out
	}
	return body
}
