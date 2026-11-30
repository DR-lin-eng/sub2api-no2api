package service

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// applyMappedGPT55LiteCompatibility removes Responses Lite markers when an
// OAuth account sends gpt-5.5 upstream: the account mapping changes the model,
// not the upstream capability. It runs at the final upstream request boundary
// and never mutates ingress headers/body, so failover can still pick a native
// Lite account.
func applyMappedGPT55LiteCompatibility(req *http.Request, account *Account, body []byte) error {
	if req == nil || account == nil || !account.IsOpenAIOAuth() {
		return nil
	}
	liteHeader := isOpenAIResponsesLiteHeader(req.Header.Get(responsesLiteHeader))
	liteBody := isOpenAIResponsesLiteWebSocketPayload(body)
	if !liteHeader && !liteBody {
		return nil
	}
	if strings.TrimSpace(gjson.GetBytes(body, "model").String()) != "gpt-5.5" {
		return nil
	}
	if liteBody {
		stripped, err := sjson.DeleteBytes(body, "client_metadata."+responsesLiteWSMetadataKey)
		if err != nil {
			return fmt.Errorf("remove mapped GPT-5.5 Lite metadata: %w", err)
		}
		req.Body = io.NopCloser(bytes.NewReader(stripped))
		req.ContentLength = int64(len(stripped))
		req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(stripped)), nil }
	}
	req.Header.Del(responsesLiteHeader)
	return nil
}
