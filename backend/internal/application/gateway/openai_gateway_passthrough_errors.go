package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func stripOpenAILegacyResponsesBeta(headers http.Header) {
	if headers == nil {
		return
	}

	preserved := make([]string, 0)
	for key, values := range headers {
		if !strings.EqualFold(strings.TrimSpace(key), "OpenAI-Beta") {
			continue
		}
		delete(headers, key)
		for _, value := range values {
			parts := strings.Split(value, ",")
			kept := parts[:0]
			for _, part := range parts {
				part = strings.TrimSpace(part)
				if part == "" || strings.EqualFold(part, "responses=experimental") {
					continue
				}
				kept = append(kept, part)
			}
			if len(kept) > 0 {
				preserved = append(preserved, strings.Join(kept, ", "))
			}
		}
	}
	for _, value := range preserved {
		headers.Add("OpenAI-Beta", value)
	}
}

func shouldFailoverOpenAIPassthroughResponse(account *domain.Account, statusCode int, responseBody []byte) bool {
	if gatewayprotocol.IsClaudeSafeguardForAccount(account, statusCode, responseBody) {
		return false
	}
	if statusCode < http.StatusBadRequest {
		return false
	}
	if _, policy := openAIUpstreamPolicyErrorDetails(responseBody); policy {
		return false
	}
	if statusCode == http.StatusBadRequest && gatewayprotocol.IsOpenAIContextWindowError("", responseBody) {
		return false
	}
	if statusCode == http.StatusBadRequest {
		// Some ChatGPT relays use detail or a plain-text rejection. Do not
		// match arbitrary JSON fields that could echo the caller's input.
		if gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(responseBody) ||
			gatewayprotocol.IsOpenAICapacityShedMessage(gjson.GetBytes(responseBody, "detail").Str) ||
			(!gjson.ValidBytes(responseBody) && gatewayprotocol.IsOpenAICapacityShedMessage(string(responseBody))) {
			return true
		}
	}
	// Providers sometimes return the gateway's generic envelope with HTTP 400.
	// It carries no request-specific remediation and must stay inside the
	// bounded account failover loop instead of being committed as a client 400.
	if IsOpenAIGenericUpstreamFailureBody(responseBody) {
		return true
	}
	if gatewayprotocol.IsOpenAIRequestBodyTooLargeError(statusCode, "", responseBody) {
		return true
	}
	if account != nil && account.IsPoolMode() && account.IsPoolModeRetryableStatus(statusCode) {
		return true
	}
	switch statusCode {
	case http.StatusBadRequest, http.StatusConflict, http.StatusUnprocessableEntity:
		// These normally describe the request itself. Trying every account only
		// multiplies latency and upstream traffic for a deterministic failure.
		return false
	case http.StatusUnauthorized,
		http.StatusPaymentRequired,
		http.StatusForbidden,
		http.StatusNotFound,
		http.StatusRequestTimeout,
		http.StatusTooEarly,
		http.StatusTooManyRequests:
		return true
	default:
		return statusCode >= http.StatusInternalServerError
	}
}

func writeOpenAIPassthroughErrorHeaders(dst, src http.Header) {
	if dst == nil {
		return
	}
	dst.Set("Content-Type", "application/json; charset=utf-8")
	dst.Set("Cache-Control", "no-store")
	dst.Del("Retry-After")
	if src == nil {
		return
	}
	rawRetryAfter := strings.TrimSpace(src.Get("Retry-After"))
	if validOpenAIPassthroughRetryAfter(rawRetryAfter, time.Now()) {
		dst.Set("Retry-After", rawRetryAfter)
	}
}

func validOpenAIPassthroughRetryAfter(raw string, now time.Time) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	delaySeconds := true
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			delaySeconds = false
			break
		}
	}
	if delaySeconds {
		seconds, err := strconv.ParseUint(raw, 10, 64)
		return err == nil && seconds > 0
	}
	parsed, err := http.ParseTime(raw)
	return err == nil && parsed.After(now)
}

func writeSanitizedOpenAIPassthroughError(c *gin.Context, upstreamStatus int, upstreamHeaders http.Header) {
	downstreamStatus, message := sanitizedOpenAIPassthroughErrorStatusAndMessage(upstreamStatus)
	writeOpenAIPassthroughErrorEnvelope(c, downstreamStatus, upstreamHeaders, message)
}

func sanitizedOpenAIPassthroughErrorStatusAndMessage(upstreamStatus int) (int, string) {
	downstreamStatus := upstreamStatus
	message := "Upstream request failed"
	switch upstreamStatus {
	case http.StatusUnauthorized:
		downstreamStatus = http.StatusBadGateway
		message = "Upstream authentication failed"
	case http.StatusForbidden:
		downstreamStatus = http.StatusBadGateway
		message = "Upstream access denied"
	default:
		if upstreamStatus >= http.StatusInternalServerError {
			message = "Upstream service temporarily unavailable"
		}
	}
	return downstreamStatus, message
}

func marshalOpenAIPassthroughErrorEnvelope(message string) []byte {
	body, _ := json.Marshal(gin.H{
		"error": gin.H{
			"type":    "upstream_error",
			"message": message,
		},
	})
	return body
}

// writeOpenAIPassthroughErrorEnvelope 以本地 JSON 信封 + 净化后的头策略写出
// 错误响应；message 由调用方决定（净化通用文案或脱敏后的上游消息）。
func writeOpenAIPassthroughErrorEnvelope(c *gin.Context, downstreamStatus int, upstreamHeaders http.Header, message string) {
	if c == nil {
		return
	}
	if writeOpenAIResponsesErrorAfterKeepalive(c, downstreamStatus, "upstream_error", message) {
		return
	}
	body := marshalOpenAIPassthroughErrorEnvelope(message)
	if writeOpenAICompactSSEBridge(c, downstreamStatus, body) {
		return
	}
	writeOpenAIPassthroughErrorHeaders(c.Writer.Header(), upstreamHeaders)
	c.Data(downstreamStatus, "application/json; charset=utf-8", body)
}

func (s *OpenAIGatewayService) handleFailoverErrorResponsePassthrough(
	ctx context.Context,
	resp *http.Response,
	c *gin.Context,
	account *domain.Account,
	requestBody []byte,
	responseBody []byte,
) error {
	body := s.redactAgentIdentitySensitiveBody(ctx, account, responseBody)
	MarkOpenAIVerificationRecommendation(c, body, resp.StatusCode)
	genericUpstreamFailure := IsOpenAIGenericUpstreamFailureBody(body)
	cyberHit, cyberCode, cyberMsg := detectOpenAICyberPolicy(body)
	if cyberHit {
		MarkOpsCyberPolicy(c, CyberPolicyMark{
			Code:           cyberCode,
			Message:        cyberMsg,
			Body:           ops.TruncateString(string(body), 4096),
			UpstreamStatus: resp.StatusCode,
		})
	}

	upstreamMsg := strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(body))
	upstreamMsg = upstreamerror.SanitizeUpstreamErrorMessage(upstreamMsg)
	upstreamDetail := ""
	if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
		maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
		if maxBytes <= 0 {
			maxBytes = 2048
		}
		upstreamDetail = ops.TruncateString(string(body), maxBytes)
	}
	ops.InternalSetOpsUpstreamError(c, resp.StatusCode, upstreamMsg, upstreamDetail)
	logOpenAIInstructionsRequiredDebug(ctx, c, account, resp.StatusCode, upstreamMsg, requestBody, body)
	shouldDisable := false
	if !cyberHit {
		reqModel, _, _ := extractOpenAIRequestMetaFromBody(requestBody)
		canonicalModel := strings.TrimSpace(reqModel)
		shouldDisable = s.handleOpenAIAccountUpstreamError(ctx, account, resp.StatusCode, resp.Header, body, canonicalModel)
	}
	ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
		Platform:             account.Platform,
		AccountID:            account.ID,
		AccountName:          account.Name,
		UpstreamStatusCode:   resp.StatusCode,
		UpstreamRequestID:    resp.Header.Get("x-request-id"),
		Passthrough:          true,
		Kind:                 "failover",
		Message:              upstreamMsg,
		Detail:               upstreamDetail,
		UpstreamResponseBody: upstreamDetail,
	})
	failoverErr := gatewayprotocol.NewOpenAIUpstreamFailoverError(
		resp.StatusCode,
		resp.Header,
		body,
		upstreamMsg,
		account.IsPoolMode() && account.IsPoolModeRetryableStatus(resp.StatusCode),
	)
	if shouldDisable && account.Platform == domain.PlatformOpenAI && failoverErr.Scope == domain.GatewayFailureScopeRequest {
		failoverErr.RetryableOnSameAccount = false
	}
	_, clientMessage := sanitizedOpenAIPassthroughErrorStatusAndMessage(resp.StatusCode)
	if gatewayprotocol.IsOpenAIContextWindowError(upstreamMsg, body) && upstreamMsg != "" {
		clientMessage = upstreamMsg
	}
	clientHeaders := make(http.Header)
	writeOpenAIPassthroughErrorHeaders(clientHeaders, resp.Header)
	failoverErr.ResponseBody = marshalOpenAIPassthroughErrorEnvelope(clientMessage)
	failoverErr.ResponseHeaders = clientHeaders
	// The generic envelope is an internal retry sentinel, not useful upstream
	// diagnostics. Keep the body for classification/ops, but force the handler
	// to use its local terminal message after all accounts are exhausted.
	failoverErr.PreserveUpstreamResponse = !genericUpstreamFailure
	return failoverErr
}

func (s *OpenAIGatewayService) handleErrorResponsePassthrough(
	ctx context.Context,
	resp *http.Response,
	c *gin.Context,
	account *domain.Account,
	requestBody []byte,
	responseBody []byte,
) error {
	model, _, _ := extractOpenAIRequestMetaFromBody(requestBody)
	s.observeCodexEncryptedContentPayload(ctx, c, account, model, responseBody, "http_failure")
	ops.MarkResponseCommitted(c)
	body := s.redactAgentIdentitySensitiveBody(ctx, account, responseBody)
	MarkOpenAIVerificationRecommendation(c, body, resp.StatusCode)

	if markUpstreamSafety(c, account, resp.StatusCode, body, resp.Header.Get("x-request-id"), model) {
		status := GetOpsCyberPolicy(c).UpstreamStatus
		writeOpenAIPassthroughErrorEnvelope(c, status, resp.Header, GetOpsCyberPolicy(c).Message)
		return fmt.Errorf("upstream safeguard rejection: %d", status)
	}
	if policyErr, handled := writeOpenAIUpstreamPolicyError(c, resp.StatusCode, body); handled {
		return policyErr
	}

	upstreamMsg := strings.TrimSpace(upstreamerror.InternalExtractUpstreamErrorMessage(body))
	upstreamMsg = upstreamerror.SanitizeUpstreamErrorMessage(upstreamMsg)
	upstreamDetail := ""
	if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
		maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
		if maxBytes <= 0 {
			maxBytes = 2048
		}
		upstreamDetail = ops.TruncateString(string(body), maxBytes)
	}
	ops.InternalSetOpsUpstreamError(c, resp.StatusCode, upstreamMsg, upstreamDetail)
	logOpenAIInstructionsRequiredDebug(ctx, c, account, resp.StatusCode, upstreamMsg, requestBody, body)
	// Policy rejections and context overflow do not affect account health.
	contextWindowClientError := resp.StatusCode == http.StatusBadRequest && gatewayprotocol.IsOpenAIContextWindowError(upstreamMsg, body)
	if !contextWindowClientError && gatewayprotocol.GetOpsOpenAISafety(c) == nil {
		reqModel, _, _ := extractOpenAIRequestMetaFromBody(requestBody)
		canonicalModel := strings.TrimSpace(reqModel)
		_ = s.handleOpenAIAccountUpstreamError(ctx, account, resp.StatusCode, resp.Header, body, canonicalModel)
	}
	ops.AppendOpsUpstreamError(c, domain.OpsUpstreamErrorEvent{
		Platform:             account.Platform,
		AccountID:            account.ID,
		AccountName:          account.Name,
		UpstreamStatusCode:   resp.StatusCode,
		UpstreamRequestID:    resp.Header.Get("x-request-id"),
		Passthrough:          true,
		Kind:                 "http_error",
		Message:              upstreamMsg,
		Detail:               upstreamDetail,
		UpstreamResponseBody: upstreamDetail,
	})
	if IsOpenAIGenericUpstreamFailureBody(body) {
		writeOpenAIPassthroughErrorEnvelope(
			c,
			http.StatusBadGateway,
			resp.Header,
			gatewayprotocol.OpenAIGenericUpstreamFailureClientMessage,
		)
		return fmt.Errorf("upstream error: %d (generic failure sanitized)", resp.StatusCode)
	}

	// context-window 超限是确定性请求失败（shouldFailoverOpenAIPassthroughResponse
	// 已保证不切号），其文案对客户端可操作（如触发自动压缩）；在净化信封内保留
	// 脱敏后的上游消息，而不是抹成通用文案。
	if resp.StatusCode == http.StatusBadRequest && isOpenAIStreamDeterministicClientError(body, upstreamMsg) {
		ops.MarkClientRequestError(c)
	}
	if contextWindowClientError {
		writeOpenAIPassthroughErrorHeaders(c.Writer.Header(), resp.Header)
		writeOpenAIUpstreamClientError(c, resp.StatusCode, body, upstreamMsg)
	} else if gatewayprotocol.IsOpenAIContextWindowError(upstreamMsg, body) && upstreamMsg != "" {
		writeOpenAIPassthroughErrorEnvelope(c, resp.StatusCode, resp.Header, upstreamMsg)
	} else {
		writeSanitizedOpenAIPassthroughError(c, resp.StatusCode, resp.Header)
	}

	return fmt.Errorf("upstream error: %d (client response sanitized)", resp.StatusCode)
}

func isOpenAIPassthroughAllowedRequestHeader(lowerKey string, allowTimeoutHeaders bool) bool {
	if lowerKey == "" {
		return false
	}
	if isOpenAIPassthroughTimeoutHeader(lowerKey) {
		return allowTimeoutHeaders
	}
	return openaiPassthroughAllowedHeaders[lowerKey]
}

func isOpenAIPassthroughTimeoutHeader(lowerKey string) bool {
	switch lowerKey {
	case "x-stainless-timeout", "x-stainless-read-timeout", "x-stainless-connect-timeout", "x-request-timeout", "request-timeout", "grpc-timeout":
		return true
	default:
		return false
	}
}

func (s *OpenAIGatewayService) isOpenAIPassthroughTimeoutHeadersAllowed() bool {
	return s != nil && s.cfg != nil && s.cfg.Gateway.OpenAIPassthroughAllowTimeoutHeaders
}

func collectOpenAIPassthroughTimeoutHeaders(h http.Header) []string {
	if h == nil {
		return nil
	}
	var matched []string
	for key, values := range h {
		lowerKey := strings.ToLower(strings.TrimSpace(key))
		if isOpenAIPassthroughTimeoutHeader(lowerKey) {
			entry := lowerKey
			if len(values) > 0 {
				entry = fmt.Sprintf("%s=%s", lowerKey, strings.Join(values, "|"))
			}
			matched = append(matched, entry)
		}
	}
	sort.Strings(matched)
	return matched
}
