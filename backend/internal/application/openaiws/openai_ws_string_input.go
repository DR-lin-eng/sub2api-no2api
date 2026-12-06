package openaiws

import (
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// The native Codex upstream requires list input. Transform only the outgoing
// frame so comparisons and HTTP bridge replay keep the original client input.
func NormalizeOpenAIWSCodexStringInput(account *domain.Account, payload []byte) ([]byte, error) {
	if !account.IsOpenAIOAuth() {
		return payload, nil
	}
	input := gjson.Get(gatewayprotocol.RequestJSONReadOnlyString(payload), "input")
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
