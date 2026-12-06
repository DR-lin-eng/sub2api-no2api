package gateway

import (
	"strings"
	"time"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// ensureOpenAIResponseObjectCreatedAt repairs a buffered non-streaming
// response object. Error envelopes and unrelated JSON remain unchanged.
func ensureOpenAIResponseObjectCreatedAt(body []byte) []byte {
	if !gjson.ValidBytes(body) || strings.TrimSpace(gjson.GetBytes(body, "object").String()) != "response" {
		return body
	}
	createdAt := gjson.GetBytes(body, "created_at")
	if createdAt.Exists() && createdAt.Type != gjson.Null {
		return body
	}
	updated, err := sjson.SetBytes(body, "created_at", time.Now().Unix())
	if err != nil {
		return body
	}
	return updated
}
