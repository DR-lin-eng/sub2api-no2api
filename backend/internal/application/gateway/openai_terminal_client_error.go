package gateway

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func isOpenAIStreamDeterministicClientErrorCode(code string) bool {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "invalid_request",
		"invalid_request_error",
		"bad_request_error",
		"invalid_argument",
		"invalid_value",
		"invalid_type",
		"invalid_prompt",
		"invalid_json_schema",
		"invalid_encrypted_content",
		"invalid_image",
		"invalid_image_format",
		"invalid_image_url",
		"invalid_base64_image",
		"invalid_file",
		"missing_required_parameter",
		"unknown_parameter",
		"unsupported_value",
		"unsupported_parameter",
		"context_length_exceeded",
		"context_too_large",
		"string_above_max_length",
		"integer_below_min_value",
		"array_above_max_length",
		"previous_response_not_found",
		"thinking_signature_invalid",
		"cyber_policy",
		"content_policy_violation":
		return true
	default:
		return false
	}
}

func isOpenAIStreamNonClientProviderCode(lowerCode string) bool {
	switch lowerCode {
	case "insufficient_quota",
		"billing_hard_limit_reached",
		"usage_limit_reached",
		"quota_exceeded",
		"rate_limit_exceeded",
		"rate_limit_error",
		"model_not_found",
		"model_not_available",
		"unsupported_model",
		"model_not_supported",
		"authentication_error",
		"permission_error",
		"permission_denied",
		"invalid_api_key",
		"token_expired",
		"token_revoked":
		return true
	default:
		return false
	}
}

func isOpenAIStreamGenericServerCodeOrType(lower string) bool {
	switch lower {
	case "server_error",
		"internal_server_error",
		"internal_error",
		"upstream_error",
		"service_unavailable",
		"overloaded_error",
		"api_error":
		return true
	default:
		return false
	}
}

func hasOpenAIStreamProviderOrAuthErrorMarker(combinedLower string) bool {
	if combinedLower == "" {
		return false
	}
	for _, marker := range []string{
		"insufficient_quota",
		"billing_hard_limit",
		"usage_limit",
		"quota_exceeded",
		"rate_limit",
		"model_not_found",
		"model not found",
		"model is not supported",
		"unknown model",
		"unknown provider for model",
		"unauthorized",
		"authentication",
		"invalid_api_key",
		"token_expired",
		"token expired",
		"token_revoked",
		"access denied",
		"forbidden",
		"permission_error",
		"permission_denied",
	} {
		if strings.Contains(combinedLower, marker) {
			return true
		}
	}
	return false
}

func hasOpenAIStreamTransientRetryMarker(combinedLower string) bool {
	if combinedLower == "" {
		return false
	}
	return strings.Contains(combinedLower, "temporary") ||
		strings.Contains(combinedLower, "try again") ||
		strings.Contains(combinedLower, "please retry")
}

// Do not infer a 400 from the event discriminator or arbitrary server messages.
// An explicit non-400 status, retryable overload or account failure wins.
func isOpenAIStreamDeterministicClientError(payload []byte, message string) bool {
	if len(payload) == 0 || !gjson.ValidBytes(payload) {
		return false
	}
	status := openAIStreamUpstreamErrorStatus(payload)
	if status != 0 && status != http.StatusBadRequest {
		return false
	}
	typ, code, _ := terminalErrorFields(payload)
	typ, code = strings.ToLower(typ), strings.ToLower(code)
	if isOpenAIStreamNonClientProviderCode(code) || isOpenAIStreamNonClientProviderCode(typ) || isOpenAIUpstreamAccessStateCode(code) || code == "ip_not_authorized" || code == "invalid_token" || code == "token_invalidated" {
		return false
	}
	lower := strings.ToLower(message)
	if hasOpenAIStreamProviderOrAuthErrorMarker(lower) || gatewayprotocol.IsOpenAITransientProcessingError(400, message, payload) || gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(payload) {
		return false
	}
	if gatewayprotocol.IsOpenAIContextWindowError(message, payload) {
		return true
	}
	if hasOpenAIStreamTransientRetryMarker(lower) || isOpenAIStreamGenericServerCodeOrType(typ) || isOpenAIStreamGenericServerCodeOrType(code) {
		return false
	}
	return strings.Contains(typ, "invalid_request") || typ == "bad_request_error" || typ == "content_policy_violation" || isOpenAIStreamDeterministicClientErrorCode(code) || (status == 400 && typ == "" && code == "")
}

func terminalErrorFields(payload []byte) (string, string, string) {
	root := gjson.Parse(gatewayprotocol.RequestJSONReadOnlyString(payload))
	scalar := func(paths ...string) string {
		for _, path := range paths {
			if v := root.Get(path); v.Type == gjson.String && len(v.Str) <= 256 && strings.TrimSpace(v.Str) != "" {
				return strings.TrimSpace(v.Str)
			}
		}
		return ""
	}
	return scalar("response.error.type", "error.type"), scalar("response.error.code", "error.code", "code"), scalar("response.error.param", "error.param", "param")
}

var sensitiveClientError = regexp.MustCompile(`(?i)(?:bearer|agentassertion)\s+[^\s"']+|sk-[a-z0-9_-]{8,}`)

func (s *OpenAIGatewayService) cleanTerminalField(c *gin.Context, account *domain.Account, value string) string {
	if value == "" {
		return ""
	}
	if account != nil {
		ctx := context.Background()
		if c != nil && c.Request != nil {
			ctx = c.Request.Context()
		}
		value = string(s.redactAgentIdentitySensitiveBody(ctx, account, []byte(value)))
		for _, key := range [...]string{"api_key", "access_token", "refresh_token", "task_id", "agent_runtime_id", "base_url"} {
			secret := account.GetCredential(key)
			if len(secret) < 4 {
				continue
			}
			value = strings.ReplaceAll(value, secret, "[redacted]")
			if key == "base_url" {
				if u, err := url.Parse(secret); err == nil && u.Hostname() != "" {
					value = strings.ReplaceAll(value, u.Hostname(), "[redacted]")
				}
			}
		}
	}
	return ops.TruncateString(sensitiveClientError.ReplaceAllString(upstreamerror.SanitizeUpstreamErrorMessage(value), "[redacted]"), 2048)
}

func (s *OpenAIGatewayService) markClientTerminal(c *gin.Context, account *domain.Account, payload []byte, message string) (code, param, msg string) {
	typ, code, param := terminalErrorFields(payload)
	if code == "" && typ != gatewayprotocol.OpenAIUpstreamClientErrorFallbackType {
		code = typ
	}
	if gatewayprotocol.IsOpenAIContextWindowError(message, payload) && (code == "" || isOpenAIStreamGenericServerCodeOrType(code)) {
		code = "context_length_exceeded"
	}
	msg = s.cleanTerminalField(c, account, message)
	if msg == "" {
		msg = gatewayprotocol.OpenAIUpstreamClientErrorFallbackMessage
	}
	code = s.cleanTerminalField(c, account, code)
	param = s.cleanTerminalField(c, account, param)
	ops.MarkClientRequestError(c)
	if c != nil && c.Writer != nil && (c.Writer.Written() || c.GetBool("ops_stream")) {
		ops.MarkOpsStreamErrorValue(c, ops.OpsStreamError{ErrType: gatewayprotocol.OpenAIUpstreamClientErrorFallbackType, Code: code, Message: msg, IntendedStatus: 400, RequestScoped: true})
	}
	return code, param, msg
}

func (s *OpenAIGatewayService) writeTerminalClientError(resp *http.Response, c *gin.Context, account *domain.Account, payload []byte, message string) error {
	code, param, msg := s.markClientTerminal(c, account, payload, message)
	ops.MarkResponseCommitted(c)
	if openAICompactClientWantsStream(c) && StopOpenAICompactSSEKeepaliveCommitted(c) {
		if code == "" {
			code = gatewayprotocol.OpenAIUpstreamClientErrorFallbackType
		}
		writeOpenAICompactSSEFailureMessage(c, 400, code, msg)
	} else {
		if resp != nil && s.responseHeaderFilter != nil {
			responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
		}
		c.Writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		errBody := gin.H{"type": gatewayprotocol.OpenAIUpstreamClientErrorFallbackType, "message": msg}
		if code != "" {
			errBody["code"] = code
		}
		if param != "" {
			errBody["param"] = param
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": errBody})
	}
	return fmt.Errorf("non-streaming openai protocol error: %s", msg)
}

// Normalize bare errors before converting to the typed compatibility response.
// Keep the original frame for status, param, account policy and redaction.
func normalizeCompatTerminal(event *apicompat.ResponsesStreamEvent, payload string) {
	if event.Type != "error" && event.Type != "response.failed" {
		return
	}
	if event.Response == nil {
		event.Response = &apicompat.ResponsesResponse{}
	}
	event.Response.Status = "failed"
	if event.Response.Error == nil {
		event.Response.Error = &apicompat.ResponsesError{Message: extractOpenAISSEErrorMessage([]byte(payload))}
	}
	event.Type = "response.failed"
}
