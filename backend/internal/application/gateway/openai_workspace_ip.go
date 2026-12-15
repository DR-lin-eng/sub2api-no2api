package gateway

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const OpenAIWorkspaceIPDeniedReason domain.GatewayFailureReason = "ip_not_authorized"
const OpenAIWorkspaceIPDeniedMessage = "The upstream workspace does not authorize this network"
const openAIWorkspaceIPErrorJSON = `{"code":"ip_not_authorized","type":"permission_error","message":"` + OpenAIWorkspaceIPDeniedMessage + `"}`

// Keep the original status for diagnostics. The gateway client authenticated
// successfully and cannot resolve a workspace policy by replacing its API key.
func openAIWorkspaceIPFailure(account *domain.Account, status int, headers http.Header, body []byte) *domain.UpstreamFailoverError {
	if !gatewayprotocol.IsOpenAIWorkspaceIPDenied(account, status, body) {
		return nil
	}
	return newOpenAIWorkspaceIPFailure(headers)
}

func newOpenAIWorkspaceIPFailure(headers http.Header) *domain.UpstreamFailoverError {
	safe := make(http.Header)
	if seconds := gatewayprotocol.OpenAIAuthRetryAfterSeconds(headers); seconds > 0 {
		safe.Set("Retry-After", strconv.Itoa(seconds))
	}
	return &domain.UpstreamFailoverError{
		StatusCode: http.StatusUnauthorized, ResponseHeaders: safe,
		ResponseBody:       []byte(`{"error":` + openAIWorkspaceIPErrorJSON + `}`),
		UpstreamRetryAfter: gatewayprotocol.OpenAIUpstreamRetryAfterDelay(safe, nil),
		Scope:              domain.GatewayFailureScopeRequest, Reason: OpenAIWorkspaceIPDeniedReason,
		NextAccountAction: domain.NextAccountStop,
		ClientStatusCode:  http.StatusForbidden, ClientMessage: OpenAIWorkspaceIPDeniedMessage,
	}
}

func openAIWSDialWorkspaceIPFailure(account *domain.Account, err error) *domain.UpstreamFailoverError {
	var dial *openaiws.OpenAIWSDialError
	if errors.As(err, &dial) && dial != nil {
		return openAIWorkspaceIPFailure(account, dial.StatusCode, dial.ResponseHeaders, dial.ResponseBody)
	}
	return nil
}

// WS events can omit the HTTP status. An explicit contradictory status
// always wins over a semantic error code, including during warmup.
func openAIWSEventStatus(raw []byte) int {
	status := openaiws.OpenAIWSPayloadStatusCode(raw)
	if status == 0 {
		status = int(gjson.GetBytes(raw, "status").Int())
	}
	if status == 0 {
		status = int(gjson.GetBytes(raw, "status_code").Int())
	}
	return status
}

func openAIEventWorkspaceIPFailure(account *domain.Account, raw []byte, headers http.Header) *domain.UpstreamFailoverError {
	if !isOpenAIWorkspaceIPEvent(account, raw) {
		return nil
	}
	return newOpenAIWorkspaceIPFailure(headers)
}

func isOpenAIWorkspaceIPEvent(account *domain.Account, raw []byte) bool {
	if !gatewayprotocol.IsOpenAIOAuthAccount(account) || !gjson.ValidBytes(raw) {
		return false
	}
	status := openAIWSEventStatus(raw)
	if status == 0 {
		status = http.StatusUnauthorized
	}
	if gjson.GetBytes(raw, "response.error").IsObject() {
		raw = []byte(gjson.GetBytes(raw, "response").Raw)
	}
	return gatewayprotocol.IsOpenAIWorkspaceIPDenied(account, status, raw)
}

// After output has started we can only send a terminal event. Rebuild it
// from public fields so upstream network details never reach the client.
// Callers collect usage from the original event before replacing it.
func openAIWorkspaceIPClientEvent(raw []byte) []byte {
	if gjson.GetBytes(raw, "type").Str != "response.failed" {
		return []byte(`{"type":"error","error":` + openAIWorkspaceIPErrorJSON + `}`)
	}
	safe := []byte(`{"type":"response.failed","response":{"object":"response","status":"failed","error":` + openAIWorkspaceIPErrorJSON + `}}`)
	if id := gjson.GetBytes(raw, "response.id"); id.Type == gjson.String {
		if withID, err := sjson.SetBytes(safe, "response.id", id.Str); err == nil {
			return withID
		}
	}
	return safe
}
