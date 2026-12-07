package accounttransport

import (
	"encoding/json"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"strings"
)

// Normalize only already-parsed assistant messages, then splice the array once.
// The cost is linear in the request size even for a long assistant history.
func normalizeOllamaReasoningRequest(body []byte) []byte {
	if !strings.HasPrefix(strings.ToLower(gjson.GetBytes(body, "model").String()), "deepseek-") {
		return body
	}
	messages := gjson.GetBytes(body, "messages")
	if !messages.IsArray() {
		return body
	}
	var updated []json.RawMessage
	changed := false
	messages.ForEach(func(_, message gjson.Result) bool {
		raw := []byte(message.Raw)
		if message.Get("role").String() == "assistant" && message.Get("reasoning_content").Type == gjson.String && message.Get("reasoning_content").String() != "" && message.Get("reasoning").String() == "" && message.Get("thinking").String() == "" {
			if next, err := sjson.SetBytes(raw, "reasoning", message.Get("reasoning_content").String()); err == nil {
				raw = next
				changed = true
			}
		}
		updated = append(updated, raw)
		return true
	})
	if !changed {
		return body
	}
	raw, err := json.Marshal(updated)
	if err != nil {
		return body
	}
	result, err := sjson.SetRawBytes(body, "messages", raw)
	if err != nil {
		return body
	}
	return result
}
