package apicompat

import (
	"bytes"
	"encoding/json"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
)

// Content can be a JSON string or a large array. Skip the failed string
// decode for arrays without changing how the codec handles null or escapes.
func decodeContentString(raw json.RawMessage) (string, bool) {
	start := bytes.TrimLeft(raw, " \t\r\n")
	if len(start) == 0 || (start[0] != '"' && start[0] != 'n') {
		return "", false
	}
	var text string
	err := jsonx.Unmarshal(raw, &text)
	return text, err == nil
}
