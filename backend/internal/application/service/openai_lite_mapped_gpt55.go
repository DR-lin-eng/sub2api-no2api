package service

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Mapped GPT-5.5 Lite compatibility: when an OAuth account sends gpt-5.5
// upstream, the account mapping changes the model, not the upstream
// capability, so Responses Lite markers are removed. Both helpers work on the
// outbound copy only; ingress headers/body stay intact so failover can still
// pick a native Lite account.

func isMappedGPT55LiteTarget(account *Account, body []byte) bool {
	return account != nil && account.IsOpenAIOAuth() &&
		strings.TrimSpace(gjson.GetBytes(body, "model").String()) == "gpt-5.5"
}

// stripMappedGPT55LiteBody must run before the outbound body is encoded
// (zstd) into the upstream request.
func stripMappedGPT55LiteBody(account *Account, body []byte) ([]byte, error) {
	if !isOpenAIResponsesLiteWebSocketPayload(body) || !isMappedGPT55LiteTarget(account, body) {
		return body, nil
	}
	stripped, err := sjson.DeleteBytes(body, "client_metadata."+responsesLiteWSMetadataKey)
	if err != nil {
		return nil, fmt.Errorf("remove mapped GPT-5.5 Lite metadata: %w", err)
	}
	return stripped, nil
}

// stripMappedGPT55LiteHeader runs at the final upstream request boundary.
func stripMappedGPT55LiteHeader(req *http.Request, account *Account, body []byte) {
	if req == nil || !isOpenAIResponsesLiteHeader(req.Header.Get(responsesLiteHeader)) || !isMappedGPT55LiteTarget(account, body) {
		return
	}
	req.Header.Del(responsesLiteHeader)
}
