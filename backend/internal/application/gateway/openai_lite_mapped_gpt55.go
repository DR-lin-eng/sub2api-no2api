package gateway

import (
	"fmt"
	"net/http"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func isMappedGPT55LiteTarget(account *domain.Account, body []byte) bool {
	return account != nil && account.IsOpenAIOAuth() &&
		strings.TrimSpace(gjson.GetBytes(body, "model").String()) == "gpt-5.5"
}

// stripMappedGPT55LiteBody must run before the outbound body is encoded
// (zstd) into the upstream request.
func stripMappedGPT55LiteBody(account *domain.Account, body []byte) ([]byte, error) {
	if !isOpenAIResponsesLiteWebSocketPayload(body) || !isMappedGPT55LiteTarget(account, body) {
		return body, nil
	}
	stripped, err := sjson.DeleteBytes(body, "client_metadata."+gatewayprotocol.ResponsesLiteWSMetadataKey)
	if err != nil {
		return nil, fmt.Errorf("remove mapped GPT-5.5 Lite metadata: %w", err)
	}
	return stripped, nil
}

// stripMappedGPT55LiteHeader runs at the final upstream request boundary.
func stripMappedGPT55LiteHeader(req *http.Request, account *domain.Account, body []byte) {
	if req == nil || !isOpenAIResponsesLiteHeader(req.Header.Get(gatewayprotocol.ResponsesLiteHeader)) || !isMappedGPT55LiteTarget(account, body) {
		return
	}
	req.Header.Del(gatewayprotocol.ResponsesLiteHeader)
}
