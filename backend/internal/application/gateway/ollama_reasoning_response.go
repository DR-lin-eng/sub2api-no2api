package gateway

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"net/url"
	"strconv"
	"strings"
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
	updated := body
	for i, choice := range gjson.GetBytes(body, "choices").Array() {
		for _, container := range []string{"message", "delta"} {
			object := choice.Get(container)
			if object.Get("reasoning_content").Exists() {
				continue
			}
			reasoning := object.Get("reasoning").String()
			if reasoning == "" {
				reasoning = object.Get("thinking").String()
			}
			if reasoning == "" {
				continue
			}
			if next, err := sjson.SetBytes(updated, "choices."+strconv.Itoa(i)+"."+container+".reasoning_content", reasoning); err == nil {
				updated = next
			}
		}
	}
	return updated
}
