package service

import (
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// The native Codex upstream requires list input. Transform only the outgoing
// frame so comparisons and HTTP bridge replay keep the original client input.
func normalizeOpenAIWSCodexStringInput(account *Account, payload []byte) ([]byte, error) {
	if !account.IsOpenAIOAuth() {
		return payload, nil
	}
	input := gjson.Get(requestJSONReadOnlyString(payload), "input")
	if input.Type != gjson.String {
		return payload, nil
	}
	if strings.TrimSpace(input.Str) == "" {
		return sjson.SetRawBytes(payload, "input", []byte("[]"))
	}
	return sjson.SetBytes(payload, "input", []map[string]string{{
		"type": "message", "role": "user", "content": input.Str,
	}})
}
