package gateway

import (
	"bytes"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// stripEmptyChatToolCallIdentityFromSSELine removes only empty id/name fields
// from follow-up Chat Completions tool-call deltas. Some compatible providers
// repeat these fields as empty strings; clients merge present fields and would
// otherwise overwrite the valid identity from the first delta.
func stripEmptyChatToolCallIdentityFromSSELine(line string) string {
	payload, ok := gatewayprotocol.ExtractOpenAISSEDataLine(line)
	if !ok || strings.TrimSpace(payload) == "" || strings.TrimSpace(payload) == "[DONE]" {
		return line
	}
	rewritten, changed := stripEmptyChatToolCallIdentity([]byte(payload))
	if !changed {
		return line
	}
	prefixLen := len(line) - len(payload)
	if prefixLen < 0 {
		return line
	}
	return line[:prefixLen] + string(rewritten)
}

func stripEmptyChatToolCallIdentity(payload []byte) ([]byte, bool) {
	if len(payload) == 0 {
		return payload, false
	}
	// 热路径快速失败：绝大多数 chunk 没有 tool_calls。
	if !bytes.Contains(payload, []byte("tool_calls")) {
		return payload, false
	}
	if !gjson.ValidBytes(payload) {
		return payload, false
	}
	choices := jsonview.ParseRaw(payload).Get("choices")
	if !choices.Exists() || !choices.IsArray() {
		return payload, false
	}
	var edits []jsonview.Edit
	failed := false
	choices.ForEach(func(_, choice gjson.Result) bool {
		delta := choice.Get("delta")
		if !delta.Exists() || !delta.IsObject() {
			return true
		}
		toolCalls := delta.Get("tool_calls")
		if !toolCalls.Exists() || !toolCalls.IsArray() {
			return true
		}
		toolCalls.ForEach(func(_, tc gjson.Result) bool {
			if !tc.IsObject() {
				return true
			}
			dropID := false
			if id := tc.Get("id"); id.Exists() && id.Type == gjson.String && id.Str == "" {
				dropID = true
			}
			dropName := false
			if name := tc.Get("function.name"); name.Exists() && name.Type == gjson.String && name.Str == "" {
				dropName = true
			}
			if !dropID && !dropName {
				return true
			}
			rewritten := tc.Raw
			if dropID {
				next, err := sjson.Delete(rewritten, "id")
				if err != nil {
					failed = true
					return false
				}
				rewritten = next
			}
			if dropName {
				next, err := sjson.Delete(rewritten, "function.name")
				if err != nil {
					failed = true
					return false
				}
				rewritten = next
			}
			if rewritten != tc.Raw {
				edit, ok := jsonview.NewEdit(tc, rewritten)
				if !ok {
					failed = true
					return false
				}
				edits = append(edits, edit)
			}
			return true
		})
		return !failed
	})
	if failed || len(edits) == 0 {
		return payload, false
	}
	if out, ok := jsonview.Apply(payload, edits); ok {
		return out, true
	}
	return payload, false
}
