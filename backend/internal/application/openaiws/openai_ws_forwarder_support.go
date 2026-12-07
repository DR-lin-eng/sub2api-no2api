package openaiws

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/codexsimulation"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const CodexPrewarmContinuationReasoningHeader = "X-CPA-Reasoning"

func ApplyCodexPrewarmContinuationReasoningOverride(c *gin.Context, account *domain.Account, reqBody map[string]any) (bool, error) {
	if c == nil || account == nil || !account.IsCodexPrewarmContinuationEnabled() ||
		!strings.EqualFold(strings.TrimSpace(c.GetHeader(CodexPrewarmContinuationReasoningHeader)), "none") {
		return false, nil
	}
	if reqBody == nil {
		return false, errors.New("apply Codex prewarm continuation reasoning override: request body is nil")
	}

	reasoning, exists := reqBody["reasoning"].(map[string]any)
	if !exists {
		if raw, present := reqBody["reasoning"]; present && raw != nil {
			return false, fmt.Errorf("apply Codex prewarm continuation reasoning override: reasoning must be an object")
		}
		reasoning = make(map[string]any, 1)
		reqBody["reasoning"] = reasoning
	}
	if effort, ok := reasoning["effort"].(string); ok && effort == "none" {
		return false, nil
	}
	reasoning["effort"] = "none"
	return true, nil
}

// openAIWSPrewarmContinuationClosedReason marks a business request that
// continued from a Codex prewarm response and was closed by the upstream before
// any output. Repeating the same prewarm and continuation cannot succeed, so
// the retry loop resends the full request without prewarm instead.
const OpenAIWSPrewarmContinuationClosedReason = "prewarm_continuation_closed"

type openAIWSCodexPrewarmContinuationAbandonedKey struct{}

func WithOpenAIWSCodexPrewarmContinuationAbandoned(ctx context.Context) context.Context {
	return context.WithValue(ctx, openAIWSCodexPrewarmContinuationAbandonedKey{}, true)
}

func OpenAIWSCodexPrewarmContinuationAbandoned(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	abandoned, _ := ctx.Value(openAIWSCodexPrewarmContinuationAbandonedKey{}).(bool)
	return abandoned
}

func HasCodexPrewarmBusinessContinuation(reqBody map[string]any) bool {
	if len(reqBody) == 0 || gatewayprotocol.HasNonEmptyString(reqBody["previous_response_id"]) {
		return gatewayprotocol.HasNonEmptyString(reqBody["previous_response_id"])
	}
	input, ok := reqBody["input"].([]any)
	if !ok {
		return false
	}
	var callIDs map[string]struct{}
	var outputCallIDs map[string]struct{}
	for _, item := range input {
		itemMap, ok := item.(map[string]any)
		if !ok {
			continue
		}
		itemType := strings.TrimSpace(gatewayprotocol.FirstNonEmptyString(itemMap["type"]))
		if itemType == "item_reference" {
			return true
		}
		if gatewayprotocol.IsCodexToolCallContextItemType(itemType) {
			callID := strings.TrimSpace(gatewayprotocol.FirstNonEmptyString(itemMap["call_id"]))
			if callID != "" {
				if callIDs == nil {
					callIDs = make(map[string]struct{})
				}
				callIDs[callID] = struct{}{}
			}
			continue
		}
		if gatewayprotocol.IsCodexToolCallOutputItemType(itemType) {
			callID := strings.TrimSpace(gatewayprotocol.FirstNonEmptyString(itemMap["call_id"]))
			if callID == "" {
				return true
			}
			if outputCallIDs == nil {
				outputCallIDs = make(map[string]struct{})
			}
			outputCallIDs[callID] = struct{}{}
		}
	}
	for callID := range outputCallIDs {
		if _, ok := callIDs[callID]; !ok {
			return true
		}
	}
	for callID := range callIDs {
		if _, ok := outputCallIDs[callID]; !ok {
			return true
		}
	}
	return false
}

// applyCodexPrewarmContinuationPayload turns the business request into a
// continuation from the empty prewarm response. Native agent history keeps its
// structure; text-only user message roles become developer roles, while image
// messages remain user because ChatGPT Codex rejects input_image under
// developer. Top-level instructions stay in place so both WS writes retain the
// same stable fields.
func ApplyCodexPrewarmContinuationPayload(payload map[string]any, previousResponseID string) int {
	if len(payload) == 0 || strings.TrimSpace(previousResponseID) == "" {
		return 0
	}

	rewrittenUserMessages := 0
	if codexsimulation.PrewarmRoleRewriteEnabled() {
		rewrittenUserMessages = rewriteCodexPrewarmContinuationUserRoles(payload)
	}

	payload["previous_response_id"] = strings.TrimSpace(previousResponseID)
	delete(payload, "generate")
	return rewrittenUserMessages
}

// rewriteCodexPrewarmContinuationUserRoles replaces rewritten items with
// copies: the payload shares its input items with the request body that later
// attempts and the HTTP fallback replay with the original roles.
func rewriteCodexPrewarmContinuationUserRoles(payload map[string]any) int {
	if len(payload) == 0 {
		return 0
	}
	switch typed := payload["input"].(type) {
	case nil:
		return 0
	case []any:
		rewritten := 0
		var copied []any
		for i, item := range typed {
			itemMap, ok := item.(map[string]any)
			if !ok || !shouldRewriteCodexPrewarmContinuationMessageRole(itemMap) {
				continue
			}
			if copied == nil {
				copied = append([]any(nil), typed...)
			}
			copied[i] = codexPrewarmContinuationDeveloperMessage(itemMap)
			rewritten++
		}
		if copied != nil {
			payload["input"] = copied
		}
		return rewritten
	case []map[string]any:
		rewritten := 0
		var copied []map[string]any
		for i, item := range typed {
			if !shouldRewriteCodexPrewarmContinuationMessageRole(item) {
				continue
			}
			if copied == nil {
				copied = append([]map[string]any(nil), typed...)
			}
			copied[i] = codexPrewarmContinuationDeveloperMessage(item)
			rewritten++
		}
		if copied != nil {
			payload["input"] = copied
		}
		return rewritten
	case map[string]any:
		if !shouldRewriteCodexPrewarmContinuationMessageRole(typed) {
			return 0
		}
		payload["input"] = codexPrewarmContinuationDeveloperMessage(typed)
		return 1
	case string:
		if typed == "" {
			payload["input"] = []any{}
			return 0
		}
		payload["input"] = []any{map[string]any{
			"type": "message",
			"role": "developer",
			"content": []any{
				map[string]any{
					"type": "input_text",
					"text": typed,
				},
			},
		}}
		return 1
	default:
		return 0
	}
}

func shouldRewriteCodexPrewarmContinuationMessageRole(item map[string]any) bool {
	if item == nil {
		return false
	}
	role, _ := item["role"].(string)
	if !strings.EqualFold(strings.TrimSpace(role), "user") {
		return false
	}
	itemType, _ := item["type"].(string)
	itemType = strings.TrimSpace(itemType)
	if itemType != "" && itemType != "message" {
		return false
	}
	return !gatewayprotocol.HasOpenAIInputImageValue(item["content"])
}

func codexPrewarmContinuationDeveloperMessage(item map[string]any) map[string]any {
	copied := make(map[string]any, len(item))
	for k, v := range item {
		copied[k] = v
	}
	copied["role"] = "developer"
	return copied
}

func PayloadAsJSON(payload map[string]any) string {
	return string(PayloadAsJSONBytes(payload))
}

func PayloadAsJSONBytes(payload map[string]any) []byte {
	if len(payload) == 0 {
		return []byte("{}")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return []byte("{}")
	}
	return body
}

func IsOpenAIWSTerminalEvent(eventType string) bool {
	switch strings.TrimSpace(eventType) {
	case "response.completed", "response.done", "response.failed", "response.incomplete", "response.cancelled", "response.canceled":
		return true
	default:
		return false
	}
}

func NormalizeOpenAIWSTerminalEvent(eventType string) string {
	switch strings.TrimSpace(eventType) {
	case "response.completed":
		return "response.completed"
	case "response.done":
		return "response.done"
	case "response.failed":
		return "response.failed"
	case "response.incomplete":
		return "response.incomplete"
	case "response.cancelled", "response.canceled":
		return "response.cancelled"
	default:
		return ""
	}
}

func OpenAIWSPayloadStatusCode(payload []byte) int {
	if len(payload) == 0 {
		return 0
	}
	status := int(gjson.GetBytes(payload, "response.error.status_code").Int())
	if status == 0 {
		status = int(gjson.GetBytes(payload, "response.error.status").Int())
	}
	if status == 0 {
		status = int(gjson.GetBytes(payload, "error.status_code").Int())
	}
	if status == 0 {
		status = int(gjson.GetBytes(payload, "error.status").Int())
	}
	return status
}

func OpenAIWSPayloadTransientStatus(payload []byte) int {
	status := OpenAIWSPayloadStatusCode(payload)
	if status == 0 {
		// Some upstreams only expose a semantic error code/type. Keep the
		// existing classification for those payloads below.
		return openAIWSPayloadSemanticTransientStatus(payload)
	}
	if gatewayprotocol.ShouldCooldownOpenAITransientUpstreamError(status, payload) {
		return status
	}
	return 0
}

func openAIWSPayloadSemanticTransientStatus(payload []byte) int {
	code := strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "response.error.code").String()))
	errType := strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "response.error.type").String()))
	if code == "" {
		code = strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "error.code").String()))
	}
	if errType == "" {
		errType = strings.ToLower(strings.TrimSpace(gjson.GetBytes(payload, "error.type").String()))
	}
	switch {
	case code == "server_is_overloaded", code == "slow_down":
		return http.StatusServiceUnavailable
	case strings.Contains(code, "server_error"),
		strings.Contains(code, "internal_error"),
		strings.Contains(code, "upstream_error"),
		strings.Contains(errType, "server_error"),
		strings.Contains(errType, "internal_error"),
		strings.Contains(errType, "upstream_error"):
		return http.StatusInternalServerError
	default:
		return 0
	}
}

func ShouldFailoverOpenAIWSPreOutputFailure(statusCode int, payload []byte) bool {
	return statusCode == http.StatusTooManyRequests ||
		gatewayprotocol.ShouldCooldownOpenAITransientUpstreamError(statusCode, payload)
}

func NewOpenAIWSPreOutputFailoverError(statusCode int, headers http.Header, payload []byte, message string) *domain.UpstreamFailoverError {
	if statusCode <= 0 {
		statusCode = http.StatusBadGateway
	}
	body := append([]byte(nil), payload...)
	if len(body) == 0 {
		errType := "upstream_error"
		if statusCode == http.StatusTooManyRequests {
			errType = "rate_limit_error"
		}
		body, _ = json.Marshal(map[string]any{
			"error": map[string]any{
				"type":    errType,
				"message": strings.TrimSpace(message),
			},
		})
	}
	return &domain.UpstreamFailoverError{
		StatusCode:        statusCode,
		ResponseBody:      body,
		ResponseHeaders:   CloneHeader(headers),
		Scope:             domain.GatewayFailureScopeAccount,
		NextAccountAction: domain.NextAccountRetry,
	}
}

func IsOpenAIWSDialTokenExpired(err error) bool {
	var dialErr *OpenAIWSDialError
	if !errors.As(err, &dialErr) || dialErr == nil || dialErr.StatusCode != http.StatusUnauthorized {
		return false
	}
	return gatewayprotocol.ExtractUpstreamErrorCode(dialErr.ResponseBody) == "token_expired"
}

func IsOpenAIWSTokenExpiredEvent(payload []byte) bool {
	return gatewayprotocol.ExtractUpstreamErrorCode(payload) == "token_expired"
}

func IsOpenAIWSTokenEvent(eventType string) bool {
	eventType = strings.TrimSpace(eventType)
	return strings.HasSuffix(eventType, ".delta") ||
		eventType == "response.output_text.done" ||
		eventType == "response.function_call_arguments.done"
}

func ReplaceOpenAIWSMessageModel(message []byte, fromModel, toModel string) []byte {
	if len(message) == 0 {
		return message
	}
	if strings.TrimSpace(fromModel) == "" || strings.TrimSpace(toModel) == "" || fromModel == toModel {
		return message
	}
	if !bytes.Contains(message, []byte(`"model"`)) || !bytes.Contains(message, []byte(fromModel)) {
		return message
	}
	modelValues := gjson.GetManyBytes(message, "model", "response.model")
	replaceModel := modelValues[0].Exists() && modelValues[0].Str == fromModel
	replaceResponseModel := modelValues[1].Exists() && modelValues[1].Str == fromModel
	if !replaceModel && !replaceResponseModel {
		return message
	}
	updated := message
	if replaceModel {
		if next, err := sjson.SetBytes(updated, "model", toModel); err == nil {
			updated = next
		}
	}
	if replaceResponseModel {
		if next, err := sjson.SetBytes(updated, "response.model", toModel); err == nil {
			updated = next
		}
	}
	return updated
}

func PopulateOpenAIUsageFromResponseJSON(body []byte, usage *domain.OpenAIUsage) {
	if usage == nil || len(body) == 0 {
		return
	}
	if parsed, ok := gatewayprotocol.ExtractOpenAIUsageFromJSONBytes(body); ok {
		*usage = parsed
	}
}

func GetOpenAIGroupIDFromContext(c *gin.Context) int64 {
	if c == nil {
		return 0
	}
	value, exists := c.Get("api_key")
	if !exists {
		return 0
	}
	apiKey, ok := value.(*domain.APIKey)
	if !ok || apiKey == nil || apiKey.GroupID == nil {
		return 0
	}
	return *apiKey.GroupID
}

func ClassifyOpenAIWSAcquireError(err error) string {
	if err == nil {
		return "acquire_conn"
	}
	var dialErr *OpenAIWSDialError
	if errors.As(err, &dialErr) {
		switch dialErr.StatusCode {
		case 426:
			return "upgrade_required"
		case 401, 403:
			return "auth_failed"
		case 429:
			return "upstream_rate_limited"
		}
		if dialErr.StatusCode >= 500 {
			return "upstream_5xx"
		}
		return "dial_failed"
	}
	if errors.Is(err, ErrOpenAIWSConnQueueFull) {
		return "conn_queue_full"
	}
	if errors.Is(err, ErrOpenAIWSPreferredConnUnavailable) {
		return "preferred_conn_unavailable"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "acquire_timeout"
	}
	return "acquire_conn"
}

func IsOpenAIWSRateLimitError(codeRaw, errTypeRaw, msgRaw string) bool {
	code := strings.ToLower(strings.TrimSpace(codeRaw))
	errType := strings.ToLower(strings.TrimSpace(errTypeRaw))
	msg := strings.ToLower(strings.TrimSpace(msgRaw))

	if strings.Contains(errType, "rate_limit") || strings.Contains(errType, "usage_limit") {
		return true
	}
	if strings.Contains(code, "rate_limit") || strings.Contains(code, "usage_limit") || strings.Contains(code, "insufficient_quota") {
		return true
	}
	if strings.Contains(msg, "usage limit") && strings.Contains(msg, "reached") {
		return true
	}
	if strings.Contains(msg, "rate limit") && (strings.Contains(msg, "reached") || strings.Contains(msg, "exceeded")) {
		return true
	}
	return false
}

// isOpenAIWSOverloadError is deliberately narrower than the generic 5xx
// classifier.  Codex emits this condition as either a typed error event or a
// response.failed envelope, and some compatible upstreams omit the error code
// while retaining the canonical message.  Only this explicit capacity signal
// is safe to replay before semantic output.
func IsOpenAIWSOverloadError(codeRaw, errTypeRaw, msgRaw string) bool {
	code := strings.ToLower(strings.TrimSpace(codeRaw))
	errType := strings.ToLower(strings.TrimSpace(errTypeRaw))
	msg := strings.ToLower(strings.TrimSpace(msgRaw))
	switch code {
	case "server_is_overloaded", "slow_down":
		return true
	}
	if gatewayprotocol.IsOpenAICapacityShedMessage(msg) {
		return true
	}
	if strings.Contains(errType, "service_unavailable") ||
		strings.Contains(errType, "overload") ||
		strings.Contains(errType, "slow_down") {
		return true
	}
	return false
}

// isOpenAIWSOverloadPayload handles both WS event shapes.  A 503-only
// response.failed envelope is included because a few upstream gateways omit
// the semantic code and message entirely.
func IsOpenAIWSOverloadPayload(payload []byte) bool {
	if len(payload) == 0 {
		return false
	}
	if gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(payload) {
		return true
	}
	if OpenAIWSPayloadStatusCode(payload) == http.StatusServiceUnavailable {
		return true
	}
	code := strings.TrimSpace(gjson.GetBytes(payload, "error.code").String())
	if code == "" {
		code = strings.TrimSpace(gjson.GetBytes(payload, "response.error.code").String())
	}
	errType := strings.TrimSpace(gjson.GetBytes(payload, "error.type").String())
	if errType == "" {
		errType = strings.TrimSpace(gjson.GetBytes(payload, "response.error.type").String())
	}
	msg := strings.TrimSpace(gjson.GetBytes(payload, "error.message").String())
	if msg == "" {
		msg = strings.TrimSpace(gjson.GetBytes(payload, "response.error.message").String())
	}
	return IsOpenAIWSOverloadError(code, errType, msg)
}

// newOpenAIWSOverloadFailoverError keeps the original event body and
// handshake headers.  The HTTP handler can therefore run its normal bounded
// account loop and, when exhausted, return the upstream's useful diagnostics
// instead of a synthetic generic 502.
func NewOpenAIWSOverloadFailoverError(headers http.Header, payload []byte, message string) *domain.UpstreamFailoverError {
	status := OpenAIWSPayloadStatusCode(payload)
	if status < http.StatusInternalServerError || status > 599 {
		status = http.StatusServiceUnavailable
	}
	err := gatewayprotocol.NewOpenAIUpstreamFailoverError(
		status,
		headers,
		append([]byte(nil), payload...),
		message,
		false,
	)
	// A status-only envelope is still request-scoped capacity shedding even
	// though the generic constructor cannot identify it from the body alone.
	if err.Scope != domain.GatewayFailureScopeRequest {
		err.SameAccountRetryDelay = gatewayprotocol.OpenAIRequestScopedRetryDelay(headers, payload)
	}
	err.Scope = domain.GatewayFailureScopeRequest
	err.UpstreamRetryAfter = gatewayprotocol.OpenAIUpstreamRetryAfterDelay(headers, payload)
	err.RetryableOnSameAccount = gatewayprotocol.OpenAICapacityShedAllowsSameAccountRetry(err.UpstreamRetryAfter)
	return err
}

func IsOpenAIWSRateLimitsPreamble(eventType string) bool {
	eventType = strings.ToLower(strings.TrimSpace(eventType))
	return eventType == "codex.rate_limits" ||
		eventType == "rate_limits" ||
		strings.HasPrefix(eventType, "rate_limits.") ||
		eventType == "response.rate_limits" ||
		strings.HasPrefix(eventType, "response.rate_limits.")
}

func ClassifyOpenAIWSErrorEventFromRaw(codeRaw, errTypeRaw, msgRaw string) (string, bool) {
	code := strings.ToLower(strings.TrimSpace(codeRaw))
	errType := strings.ToLower(strings.TrimSpace(errTypeRaw))
	msg := strings.ToLower(strings.TrimSpace(msgRaw))

	switch code {
	case "upgrade_required":
		return "upgrade_required", true
	case "websocket_not_supported", "websocket_unsupported":
		return "ws_unsupported", true
	case "websocket_connection_limit_reached":
		return "ws_connection_limit_reached", true
	case "invalid_encrypted_content":
		return "invalid_encrypted_content", true
	case "previous_response_not_found":
		return "previous_response_not_found", true
	}
	if IsOpenAIWSOverloadError(codeRaw, errTypeRaw, msgRaw) {
		return "upstream_overloaded", true
	}
	if IsOpenAIWSRateLimitError(codeRaw, errTypeRaw, msgRaw) {
		return "upstream_rate_limited", false
	}
	if strings.Contains(msg, "upgrade required") || strings.Contains(msg, "status 426") {
		return "upgrade_required", true
	}
	if strings.Contains(errType, "upgrade") {
		return "upgrade_required", true
	}
	if strings.Contains(msg, "websocket") && strings.Contains(msg, "unsupported") {
		return "ws_unsupported", true
	}
	if strings.Contains(msg, "connection limit") && strings.Contains(msg, "websocket") {
		return "ws_connection_limit_reached", true
	}
	if strings.Contains(msg, "invalid_encrypted_content") ||
		(strings.Contains(msg, "encrypted content") && strings.Contains(msg, "could not be verified")) {
		return "invalid_encrypted_content", true
	}
	if strings.Contains(msg, "previous_response_not_found") ||
		(strings.Contains(msg, "previous response") && strings.Contains(msg, "not found")) {
		return "previous_response_not_found", true
	}
	if strings.EqualFold(strings.TrimSpace(msgRaw), gatewayprotocol.OpenAIGenericUpstreamFailureMessage) &&
		(errType == "" ||
			errType == "upstream_error" ||
			errType == "server_error" ||
			errType == "api_error" ||
			code == "upstream_error") {
		// Compatible WS upstreams may emit the same generic envelope used by the
		// HTTP transport sentinel. It is replay-safe before downstream output.
		return "upstream_error_event", true
	}
	if strings.Contains(errType, "server_error") || strings.Contains(code, "server_error") {
		return "upstream_error_event", true
	}
	return "event_error", false
}

func classifyOpenAIWSErrorEvent(message []byte) (string, bool) {
	if len(message) == 0 {
		return "event_error", false
	}
	return ClassifyOpenAIWSErrorEventFromRaw(ParseOpenAIWSErrorEventFields(message))
}

func OpenAIWSErrorHTTPStatusFromRaw(codeRaw, errTypeRaw string) int {
	code := strings.ToLower(strings.TrimSpace(codeRaw))
	errType := strings.ToLower(strings.TrimSpace(errTypeRaw))
	switch {
	case strings.Contains(errType, "invalid_request"),
		strings.Contains(code, "invalid_request"),
		strings.Contains(code, "bad_request"),
		code == "invalid_encrypted_content",
		code == "previous_response_not_found":
		return http.StatusBadRequest
	case strings.Contains(errType, "authentication"),
		strings.Contains(code, "invalid_api_key"),
		strings.Contains(code, "unauthorized"):
		return http.StatusUnauthorized
	case strings.Contains(errType, "permission"),
		strings.Contains(code, "forbidden"):
		return http.StatusForbidden
	case IsOpenAIWSOverloadError(codeRaw, errTypeRaw, ""):
		return http.StatusServiceUnavailable
	case IsOpenAIWSRateLimitError(codeRaw, errTypeRaw, ""):
		return http.StatusTooManyRequests
	default:
		return http.StatusBadGateway
	}
}

func openAIWSErrorHTTPStatus(message []byte) int {
	if len(message) == 0 {
		return http.StatusBadGateway
	}
	if IsOpenAIWSOverloadPayload(message) {
		return http.StatusServiceUnavailable
	}
	codeRaw, errTypeRaw, _ := ParseOpenAIWSErrorEventFields(message)
	return OpenAIWSErrorHTTPStatusFromRaw(codeRaw, errTypeRaw)
}
