package gateway

import (
	"unsafe"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// openAIRequestBodyFieldView is OpenAIRequestBodyField without the copy. The
// result aliases body and must not outlive the caller's use of it.
func openAIRequestBodyFieldView(c *gin.Context, body []byte, path string) gjson.Result {
	if c == nil {
		return gjson.Get(unsafe.String(unsafe.SliceData(body), len(body)), path)
	}
	return gatewayprotocol.OpenAIRequestBodyIndexFor(c, body).Lookup(path)
}

// openAIRequestBodyInputItemTypeMatches is a pre-check for scans over
// gjson.GetBytes(body, "input"): false means match rejects the "type" of every
// item. Without a request context it returns true and the caller scans.
func openAIRequestBodyInputItemTypeMatches(c *gin.Context, body []byte, match func(string) bool) bool {
	if c == nil {
		return true
	}
	for _, itemType := range gatewayprotocol.OpenAIRequestBodyIndexFor(c, body).InputItemTypes() {
		if match(itemType) {
			return true
		}
	}
	return false
}

// OpenAIRequestBodyMayHaveInputItemType is a cheap pre-check for scans that
// look for one input item type. False means no input item has that exact
// type, whether the caller reads input with gjson.GetBytes, a parsed view or
// an "input.#(type==...)" query. True means the caller must run its own scan:
// bodies whose shape makes those readers disagree are never ruled out.
func OpenAIRequestBodyMayHaveInputItemType(c *gin.Context, body []byte, itemType string) bool {
	if c == nil {
		return true
	}
	index := gatewayprotocol.OpenAIRequestBodyIndexFor(c, body)
	if !index.SingleInputObject() {
		return true
	}
	for _, seen := range index.InputItemTypes() {
		if seen == itemType {
			return true
		}
	}
	return false
}

func sameOpenAIRequestBody(a, b []byte) bool {
	return len(a) == len(b) && unsafe.SliceData(a) == unsafe.SliceData(b)
}

// NormalizeCodexCallOutputBootstrapForRequest is
// apicompat.NormalizeCodexCallOutputBootstrap with the "nothing to normalize"
// answer remembered for the exact body slice, so the handler and Forward do
// not both search an unchanged body.
func NormalizeCodexCallOutputBootstrapForRequest(c *gin.Context, body []byte) ([]byte, string, bool) {
	if c != nil {
		if cached, ok := c.Get(gatewayprotocol.OpenAICodexBootstrapCheckedBodyContextKey); ok {
			if checked, ok := cached.([]byte); ok && sameOpenAIRequestBody(checked, body) {
				return body, "", false
			}
		}
	}
	normalized, kind, changed := apicompat.NormalizeCodexCallOutputBootstrap(body)
	if !changed && c != nil {
		c.Set(gatewayprotocol.OpenAICodexBootstrapCheckedBodyContextKey, body)
	}
	return normalized, kind, changed
}
