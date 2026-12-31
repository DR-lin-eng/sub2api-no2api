package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/content"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

func (h *OpenAIGatewayHandler) recoverResponsesPanic(c *gin.Context, streamStarted *bool) {
	recovered := recover()
	if recovered == nil {
		return
	}

	started := false
	if streamStarted != nil {
		started = *streamStarted
	}
	wroteFallback := h.ensureForwardErrorResponse(c, started)
	requestLogger(c, "handler.openai_gateway.responses").Error(
		"openai.responses_panic_recovered",
		zap.Bool("fallback_error_response_written", wroteFallback),
		zap.Any("panic", recovered),
		zap.ByteString("stack", debug.Stack()),
	)
}

// recoverAnthropicMessagesPanic recovers from panics in the Anthropic Messages
// handler and returns an Anthropic-formatted error response.
func (h *OpenAIGatewayHandler) recoverAnthropicMessagesPanic(c *gin.Context, streamStarted *bool) {
	recovered := recover()
	if recovered == nil {
		return
	}

	started := streamStarted != nil && *streamStarted
	requestLogger(c, "handler.openai_gateway.messages").Error(
		"openai.messages_panic_recovered",
		zap.Bool("stream_started", started),
		zap.Any("panic", recovered),
		zap.ByteString("stack", debug.Stack()),
	)
	if !started {
		h.anthropicErrorResponse(c, http.StatusInternalServerError, "api_error", "Internal server error")
	}
}

func (h *OpenAIGatewayHandler) ensureResponsesDependencies(c *gin.Context, reqLog *zap.Logger) bool {
	missing := h.missingResponsesDependencies()
	if len(missing) == 0 {
		return true
	}

	if reqLog == nil {
		reqLog = requestLogger(c, "handler.openai_gateway.responses")
	}
	reqLog.Error("openai.handler_dependencies_missing", zap.Strings("missing_dependencies", missing))

	if c != nil && c.Writer != nil && !c.Writer.Written() {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": gin.H{
				"type":    "api_error",
				"message": "Service temporarily unavailable",
			},
		})
	}
	return false
}

func (h *OpenAIGatewayHandler) missingResponsesDependencies() []string {
	missing := make([]string, 0, 5)
	if h == nil {
		return append(missing, "handler")
	}
	if h.gatewayService == nil {
		missing = append(missing, "gatewayService")
	}
	if h.billingCacheService == nil {
		missing = append(missing, "billingCacheService")
	}
	if h.apiKeyService == nil {
		missing = append(missing, "apiKeyService")
	}
	if h.concurrencyHelper == nil || h.concurrencyHelper.concurrencyService == nil {
		missing = append(missing, "concurrencyHelper")
	}
	return missing
}

func getContextInt64(c *gin.Context, key string) (int64, bool) {
	if c == nil || key == "" {
		return 0, false
	}
	v, ok := c.Get(key)
	if !ok {
		return 0, false
	}
	switch t := v.(type) {
	case int64:
		return t, true
	case int:
		return int64(t), true
	case int32:
		return int64(t), true
	case float64:
		return int64(t), true
	default:
		return 0, false
	}
}

func (h *OpenAIGatewayHandler) submitUsageRecordTask(parent context.Context, task appbilling.UsageRecordTask) {
	if task == nil {
		return
	}
	task = wrapUsageRecordTaskContext(parent, task)
	if h.usageRecordWorkerPool != nil {
		if mode := h.usageRecordWorkerPool.SubmitBilling(task); !mode.Dropped() {
			return
		}
		logger.L().With(
			zap.String("component", "handler.openai_gateway.usage"),
		).Warn("openai.usage_record_task_stopped_sync_fallback")
	}
	// 计费任务在池拒绝或停止时同步执行；本项目不允许 drop/sample 造成漏账。
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	defer func() {
		if recovered := recover(); recovered != nil {
			logger.L().With(
				zap.String("component", "handler.openai_gateway.responses"),
				zap.Any("panic", recovered),
			).Error("openai.usage_record_task_panic_recovered")
		}
	}()
	task(ctx)
}

func (h *OpenAIGatewayHandler) submitOpenAIUsageRecordTask(parent context.Context, result *domain.OpenAIForwardResult, task appbilling.UsageRecordTask) {
	if result != nil && (result.ImageCount > 0 || len(result.TurnUsages) > 0) {
		h.submitMandatoryUsageRecordTask(parent, task)
		return
	}
	h.submitUsageRecordTask(parent, task)
}

func (h *OpenAIGatewayHandler) submitMandatoryUsageRecordTask(parent context.Context, task appbilling.UsageRecordTask) {
	if task == nil {
		return
	}
	task = wrapUsageRecordTaskContext(parent, task)
	if h.usageRecordWorkerPool != nil {
		if mode := h.usageRecordWorkerPool.SubmitBilling(task); !mode.Dropped() {
			return
		}
		logger.L().With(
			zap.String("component", "handler.openai_gateway.usage"),
		).Warn("openai.usage_record_task_mandatory_sync_fallback")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	defer func() {
		if recovered := recover(); recovered != nil {
			logger.L().With(
				zap.String("component", "handler.openai_gateway.usage"),
				zap.Any("panic", recovered),
			).Error("openai.usage_record_task_panic_recovered")
		}
	}()
	task(ctx)
}

func (h *OpenAIGatewayHandler) acquireImageGenerationSlot(c *gin.Context, streamStarted bool) (func(), bool) {
	if h == nil || h.cfg == nil || h.imageLimiter == nil {
		return nil, true
	}
	imageConcurrency := h.cfg.Gateway.ImageConcurrency
	wait := strings.TrimSpace(imageConcurrency.OverflowMode) == config.ImageConcurrencyOverflowModeWait
	if tier, ok := gatewaycore.RequestSchedulingTierFromContextOK(c.Request.Context()); ok && tier == domain.RequestSchedulingTierLow {
		wait = false
	}
	release, acquired, queueFull := h.imageLimiter.AcquireWithQueueState(
		c.Request.Context(),
		imageConcurrency.Enabled,
		imageConcurrency.MaxConcurrentRequests,
		wait,
		time.Duration(imageConcurrency.WaitTimeoutSeconds)*time.Second,
		imageConcurrency.MaxWaitingRequests,
	)
	if acquired {
		return release, true
	}
	code := gatewayConcurrencyLimitCode
	if queueFull {
		code = gatewayQueueFullCode
	}
	h.handleStreamingAwareErrorWithCode(c, http.StatusTooManyRequests, "rate_limit_error", code, "Image generation concurrency limit exceeded, please retry later", streamStarted, false)
	return nil, false
}

// handleConcurrencyError handles concurrency-related acquire errors.
func (h *OpenAIGatewayHandler) handleConcurrencyError(c *gin.Context, err error, slotType string, streamStarted bool) {
	status, errType, code, message := concurrencyErrorResponseWithCode(err, slotType)
	h.handleStreamingAwareErrorWithCode(c, status, errType, code, message, streamStarted, false)
}

func copyOpenAIPassthroughFailoverHeaders(dst http.Header, src http.Header) {
	if dst == nil || src == nil {
		return
	}
	for _, key := range []string{"Content-Type", "Cache-Control", "Retry-After"} {
		values := src.Values(key)
		if len(values) == 0 {
			continue
		}
		dst.Del(key)
		for _, value := range values {
			dst.Add(key, value)
		}
	}
}

func (h *OpenAIGatewayHandler) handleFailoverExhausted(c *gin.Context, failoverErr *domain.UpstreamFailoverError, streamStarted bool) {
	if failoverErr == nil {
		h.handleFailoverExhaustedSimple(c, http.StatusBadGateway, streamStarted)
		return
	}
	if failoverErr.Reason == gatewaycore.OpenAIRequestFilteredReason {
		if !ops.IsResponseCommitted(c) {
			ops.MarkResponseCommitted(c)
			h.handleStreamingAwareErrorWithCode(c, 400, "invalid_request_error", "request_filtered", "Request filtered by the upstream gateway", streamStarted || c.Writer.Written(), false)
		}
		return
	}
	if failoverErr.Reason == gatewaycore.OpenAIWorkspaceIPDeniedReason {
		ops.SetOpsUpstreamError(c, failoverErr.StatusCode, gatewaycore.OpenAIWorkspaceIPDeniedMessage, "")
		copyFailoverRetryAfter(c, failoverErr.ResponseHeaders)
		h.handleStreamingAwareErrorWithCode(c, http.StatusForbidden, "permission_error",
			string(gatewaycore.OpenAIWorkspaceIPDeniedReason), gatewaycore.OpenAIWorkspaceIPDeniedMessage, streamStarted, false)
		return
	}
	if failoverErr.Reason == gatewaycore.OpenAIVideoReadToolUnsupportedReason {
		h.videoToolUnsupported(c, streamStarted)
		return
	}
	if failoverErr.Reason == gatewaycore.OpenAIResponsesToolsUnsupportedReason {
		h.handleStreamingAwareError(c, failoverErr.ClientStatusCode, "invalid_request_error", failoverErr.ClientMessage, streamStarted)
		return
	}
	if failoverErr.Reason == domain.OpenAIImagesInsufficientBalanceReason {
		status := failoverErr.ClientStatusCode
		if status <= 0 {
			status = http.StatusPaymentRequired
		}
		message := strings.TrimSpace(failoverErr.ClientMessage)
		if message == "" {
			message = domain.OpenAIImagesInsufficientBalanceMessage
		}
		ops.SetOpsUpstreamError(c, failoverErr.StatusCode, message, "")
		copyFailoverRetryAfter(c, failoverErr.ResponseHeaders)
		if h.applyOpenAIFailoverPassthroughRule(c, failoverErr.StatusCode, failoverErr.ResponseBody, streamStarted) {
			return
		}
		h.handleStreamingAwareErrorWithCode(c, status, "upstream_error", domain.OpenAIImagesInsufficientBalanceCode, message, streamStarted, false)
		return
	}
	if failoverErr.IsOpenAIRequestBodyTooLarge() {
		// An operator-configured passthrough rule wins over the built-in body
		// limit mapping below. Failover on 413 exists because different
		// accounts can front proxies with different body limits, so the
		// switching itself is left intact; what the rule controls is the
		// client-facing response once failover is exhausted. Without this
		// check a 413 rule can never match on the native /responses path,
		// because the body-limit branch returns before the generic rule
		// lookup further down.
		if h.applyOpenAIFailoverPassthroughRule(c, failoverErr.StatusCode, failoverErr.ResponseBody, streamStarted) {
			return
		}
		ops.SetOpsUpstreamError(c, http.StatusRequestEntityTooLarge, gatewayprotocol.OpenAIRequestBodyTooLargeClientMessage, "")
		h.handleStreamingAwareError(
			c,
			http.StatusRequestEntityTooLarge,
			"invalid_request_error",
			gatewayprotocol.OpenAIRequestBodyTooLargeClientMessage,
			streamStarted,
		)
		return
	}
	if failoverErr.IsOpenAIInvalidPromptPolicyError() {
		ops.SetOpsUpstreamError(c, failoverErr.StatusCode, gatewayprotocol.OpenAIInvalidPromptPolicyClientMessage, "")
		h.handleStreamingAwareError(
			c,
			http.StatusBadRequest,
			"invalid_request_error",
			gatewayprotocol.OpenAIInvalidPromptPolicyClientMessage,
			streamStarted,
		)
		return
	}
	if failoverErr.IsOpenAIOAuthGatewayRateLimit() {
		copyFailoverRetryAfter(c, failoverErr.ResponseHeaders)
		status := failoverErr.ClientStatusCode
		if status == 0 {
			status = http.StatusTooManyRequests
		}
		message := strings.TrimSpace(failoverErr.ClientMessage)
		if message == "" {
			message = "OpenAI OAuth account request rate limit exceeded"
		}
		errType := "rate_limit_error"
		if status == http.StatusServiceUnavailable {
			errType = "api_error"
		}
		ops.SetOpsUpstreamError(c, status, message, "")
		h.handleStreamingAwareError(c, status, errType, message, streamStarted)
		return
	}
	// A capacity rejection can arrive as 400, 429, or an in-band failure.
	// Passthrough has already replaced the body, so use the original reason
	// before copying a credential-specific Retry-After or mapping by status.
	if failoverErr.Reason == domain.OpenAICapacityShedReason && inboundIsResponses(c) {
		if !failoverErr.PreserveUpstreamResponse {
			ops.SetOpsUpstreamError(c, failoverErr.StatusCode, upstreamerror.ExtractUpstreamErrorMessage(failoverErr.ResponseBody), "")
			if h.applyOpenAIFailoverPassthroughRule(c, failoverErr.StatusCode, failoverErr.ResponseBody, streamStarted) {
				return
			}
		}
		h.handleStreamingAwareErrorWithCode(c, http.StatusServiceUnavailable, "upstream_error", "server_error",
			gatewayprotocol.OpenAIGenericUpstreamFailureClientMessage, streamStarted, false)
		return
	}
	copyFailoverRetryAfter(c, failoverErr.ResponseHeaders)
	if failoverErr.IsCredentialFailure() {
		status, message := credentialFailoverClientResponse(failoverErr)
		h.handleStreamingAwareError(c, status, "upstream_error", message, streamStarted)
		return
	}
	statusCode := failoverErr.StatusCode
	responseBody := failoverErr.ResponseBody
	if gatewaycore.IsOpenAIGenericUpstreamFailureBody(responseBody) && !failoverErr.PreserveUpstreamResponse {
		// This body is an internal retry sentinel (also used by transport and
		// attempt-budget failures). Never let the final exhausted response expose
		// it as if it were a useful upstream diagnostic.
		ops.SetOpsUpstreamError(c, statusCode, gatewayprotocol.OpenAIGenericUpstreamFailureClientMessage, "")
		h.handleStreamingAwareError(
			c,
			http.StatusBadGateway,
			"upstream_error",
			gatewayprotocol.OpenAIGenericUpstreamFailureClientMessage,
			streamStarted,
		)
		return
	}
	if gatewaycore.StopOpenAICompactSSEKeepaliveCommitted(c) {
		streamStarted = true
	}
	if failoverErr.PreserveUpstreamResponse && !streamStarted && !c.Writer.Written() && !ops.IsResponseCommitted(c) {
		copyOpenAIPassthroughFailoverHeaders(c.Writer.Header(), failoverErr.ResponseHeaders)
		contentType := strings.TrimSpace(c.Writer.Header().Get("Content-Type"))
		if contentType == "" {
			contentType = "application/json"
		}
		ops.SetOpsUpstreamError(c, statusCode, upstreamerror.ExtractUpstreamErrorMessage(responseBody), "")
		c.Data(statusCode, contentType, responseBody)
		return
	}
	if gatewaycore.IsOpenAISilentRefusalErrorBody(responseBody) {
		ops.SetOpsUpstreamError(c, statusCode, gatewaycore.OpenAISilentRefusalClientMessage(), "")
		h.handleStreamingAwareError(c, http.StatusBadGateway, "upstream_error", gatewaycore.OpenAISilentRefusalClientMessage(), streamStarted)
		return
	}
	upstreamMsg := upstreamerror.ExtractUpstreamErrorMessage(responseBody)
	ops.SetOpsUpstreamError(c, statusCode, upstreamMsg, "")

	// 先检查透传规则
	if h.applyOpenAIFailoverPassthroughRule(c, statusCode, responseBody, streamStarted) {
		return
	}

	// 使用默认的错误映射
	if failoverErr.StreamReadErrorCode != "" {
		h.handleStreamingAwareErrorWithCode(c, http.StatusBadGateway, "upstream_error", failoverErr.StreamReadErrorCode, failoverErr.ClientMessage, streamStarted, true)
		return
	}
	status, errType, errMsg := h.mapUpstreamError(statusCode)
	h.handleStreamingAwareError(c, status, errType, errMsg, streamStarted)
}

// applyOpenAIFailoverPassthroughRule applies a configured error passthrough
// rule to an exhausted OpenAI failover. It reports whether a rule matched and
// the client response has been written; callers must return when it does.
//
// Rules are operator opt-in overrides, so they take precedence over the
// gateway's built-in mapping for the same upstream status, including the
// body-too-large branch that otherwise returns a fixed 413.
func (h *OpenAIGatewayHandler) applyOpenAIFailoverPassthroughRule(
	c *gin.Context,
	statusCode int,
	responseBody []byte,
	streamStarted bool,
) bool {
	if h.errorPassthroughService == nil || statusCode <= 0 || len(responseBody) == 0 {
		return false
	}
	rule := h.errorPassthroughService.MatchRule("openai", statusCode, responseBody)
	if rule == nil {
		return false
	}

	respCode := statusCode
	if !rule.PassthroughCode && rule.ResponseCode != nil {
		respCode = *rule.ResponseCode
	}

	msg := upstreamerror.ExtractUpstreamErrorMessage(responseBody)
	if !rule.PassthroughBody && rule.CustomMessage != nil {
		msg = *rule.CustomMessage
	}

	if rule.SkipMonitoring {
		c.Set(ops.OpsSkipPassthroughKey, true)
	}

	h.handleStreamingAwareError(c, respCode, "upstream_error", msg, streamStarted)
	return true
}

func credentialFailoverClientResponse(failoverErr *domain.UpstreamFailoverError) (int, string) {
	if failoverErr != nil && failoverErr.Reason == domain.OpenAIUpstreamAccessStateReason {
		return http.StatusBadGateway, "Upstream access is temporarily unavailable, please retry later"
	}
	if failoverErr != nil && failoverErr.Reason == antigravityupstream.AntigravityCredentialRejectedReason {
		return http.StatusBadGateway, antigravityupstream.AntigravityCredentialRejectedClientMessage
	}
	if failoverErr != nil && failoverErr.IsOpenAIAgentIdentityAuthenticationFailure() {
		return http.StatusServiceUnavailable, gatewaycore.OpenAIAgentIdentityUnavailableClientMessage
	}
	return http.StatusServiceUnavailable, domain.GrokCredentialUnavailableClientMessage
}

func copyFailoverRetryAfter(c *gin.Context, headers http.Header) {
	if c == nil || headers == nil {
		return
	}
	retryAfter := strings.TrimSpace(headers.Get("Retry-After"))
	if retryAfter == "" || len(retryAfter) > 128 || strings.ContainsAny(retryAfter, "\r\n") || !isSafeRetryAfter(retryAfter) {
		return
	}
	c.Header("Retry-After", retryAfter)
}

func isSafeRetryAfter(value string) bool {
	digitsOnly := true
	for _, char := range value {
		if char < '0' || char > '9' {
			digitsOnly = false
			break
		}
	}
	if digitsOnly {
		seconds, err := strconv.ParseUint(value, 10, 32)
		return err == nil && seconds <= uint64((7*24*time.Hour)/time.Second)
	}
	retryAt, err := http.ParseTime(value)
	if err != nil {
		return false
	}
	return !retryAt.After(time.Now().Add(7 * 24 * time.Hour))
}

// handleFailoverExhaustedSimple 简化版本，用于没有响应体的情况
func (h *OpenAIGatewayHandler) handleFailoverExhaustedSimple(c *gin.Context, statusCode int, streamStarted bool) {
	status, errType, errMsg := h.mapUpstreamError(statusCode)
	ops.SetOpsUpstreamError(c, statusCode, errMsg, "")
	h.handleStreamingAwareError(c, status, errType, errMsg, streamStarted)
}

func (h *OpenAIGatewayHandler) mapUpstreamError(statusCode int) (int, string, string) {
	switch statusCode {
	case 401:
		return http.StatusBadGateway, "upstream_error", "Upstream authentication failed, please contact administrator"
	case 403:
		return http.StatusBadGateway, "upstream_error", "Upstream access forbidden, please contact administrator"
	case 429:
		return http.StatusTooManyRequests, "rate_limit_error", "Upstream rate limit exceeded, please retry later"
	case 529:
		return http.StatusServiceUnavailable, "upstream_error", "Upstream service overloaded, please retry later"
	case 500, 502, 503, 504:
		return http.StatusBadGateway, "upstream_error", "Upstream service temporarily unavailable"
	default:
		return http.StatusBadGateway, "upstream_error", "Upstream request failed"
	}
}

// A canceled or expired request that never reached the transport is not a
// failed upstream attempt. Leave account health and retry accounting alone.
func (h *OpenAIGatewayHandler) handleOpenAIDispatchStop(c *gin.Context, err error, streamStarted, anthropic bool) bool {
	if !gatewaycore.IsOpenAIDispatchStopped(err) {
		return false
	}
	if errors.Is(err, context.Canceled) || c.Request.Context().Err() == context.Canceled {
		return true
	}
	const message = "Request expired before dispatch"
	streamStarted = streamStarted || c.Writer.Written()
	if anthropic {
		h.anthropicStreamingAwareError(c, http.StatusRequestTimeout, "timeout_error", message, streamStarted)
	} else {
		h.handleStreamingAwareErrorWithCode(c, http.StatusRequestTimeout, "timeout_error", "request_expired_before_dispatch", message, streamStarted, false)
	}
	return true
}

// handleStreamingAwareError handles errors that may occur after streaming has started
func (h *OpenAIGatewayHandler) handleStreamingAwareError(c *gin.Context, status int, errType, message string, streamStarted bool) {
	h.handleStreamingAwareErrorWithCode(c, status, errType, "", message, streamStarted, false)
}

func (h *OpenAIGatewayHandler) handleStreamingAwareErrorWithCode(
	c *gin.Context,
	status int,
	errType string,
	code string,
	message string,
	streamStarted bool,
	countTowardsSLA bool,
) {
	markOpsLocalBusinessLimited429(c, status)
	// body-signal compact 心跳可能已把响应头提交为 200：先停心跳（建立
	// happens-before，接管 ResponseWriter），并升级为流内错误处理。
	if gatewaycore.StopOpenAICompactSSEKeepaliveCommitted(c) {
		streamStarted = true
	}
	if gatewaycore.OpenAIImagesSSEKeepalivePresent(c) {
		gatewaycore.StopOpenAIImagesJSONKeepaliveCommitted(c)
		streamStarted = true
	}
	if streamStarted {
		setSSEResponseHeaders(c)
		if countTowardsSLA {
			ops.MarkOpsStreamFailure(c, errType, code, message, status)
		} else {
			ops.MarkOpsStreamError(c, errType, message, status)
		}
		// /v1/responses 的严格 SDK（Codex CLI）要求终止事件必须属于
		// response.completed/failed/incomplete/cancelled 集合。
		// 通用 `event: error` 帧不被识别为终止事件，会导致
		// "stream closed before response.completed"。
		if inboundIsResponses(c) {
			if writeResponsesFailedSSEWithCode(c, errType, code, message) {
				return
			}
		}
		if inboundIsOpenAIImages(c) {
			if writeOpenAIImagesProxyErrorSSE(c, errType, code, message) {
				return
			}
		}
		// Stream already started, send error as SSE event then close
		flusher, ok := c.Writer.(http.Flusher)
		if ok {
			errorObject := gin.H{"type": errType, "message": message}
			if code != "" {
				errorObject["code"] = code
			}
			payload, err := json.Marshal(gin.H{"error": errorObject})
			if err != nil {
				payload = []byte(`{"error":{"type":"upstream_error","message":"Upstream request failed"}}`)
			}
			errorEvent := "event: error\ndata: " + string(payload) + "\n\n"
			if _, err := fmt.Fprint(c.Writer, errorEvent); err != nil {
				_ = c.Error(err)
			}
			flusher.Flush()
		}
		return
	}

	// Normal case: return JSON response with proper status code
	if code == "" {
		h.errorResponse(c, status, errType, message)
		return
	}
	c.JSON(status, gin.H{"error": gin.H{
		"type": errType, "code": code, "message": message,
	}})
}

func (h *OpenAIGatewayHandler) ensureOpenAIStreamReadErrorResponse(c *gin.Context, err error, streamStarted bool) bool {
	code, message, ok := gatewaycore.OpenAIUpstreamStreamReadErrorDetails(err)
	if !ok || c == nil || c.Writer == nil || ops.IsResponseCommitted(c) {
		return false
	}
	if c.Writer.Written() {
		streamStarted = true
	}
	h.handleStreamingAwareErrorWithCode(
		c, http.StatusBadGateway, "upstream_error", code, message, streamStarted, true,
	)
	return true
}

func inboundIsOpenAIImages(c *gin.Context) bool {
	endpoint := GetInboundEndpoint(c)
	return endpoint == EndpointImagesGenerations || endpoint == EndpointImagesEdits
}

func writeOpenAIImagesProxyErrorSSE(c *gin.Context, errType, code, message string) bool {
	if c == nil || c.Writer == nil {
		return false
	}
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		return false
	}
	eventName := "proxy_error"
	if strings.TrimSpace(errType) == "upstream_error" {
		eventName = "upstream_error"
	}
	setSSEResponseHeaders(c)
	codeField := ""
	if code != "" {
		codeField = `,"code":` + strconv.Quote(code)
	}
	payload := `{"error":{"type":` + strconv.Quote(errType) + codeField + `,"message":` + strconv.Quote(message) + `}}`
	if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", eventName, payload); err != nil {
		_ = c.Error(err)
		return false
	}
	flusher.Flush()
	return true
}

// ensureForwardErrorResponse 在 Forward 返回错误但尚未写响应时补写统一错误响应。
func (h *OpenAIGatewayHandler) ensureForwardErrorResponse(c *gin.Context, streamStarted bool) bool {
	if c == nil || c.Writer == nil {
		return false
	}
	if c.Request != nil && errors.Is(c.Request.Context().Err(), context.Canceled) {
		failoverClientGone(c)
		return false
	}
	// 先停 compact 心跳再读 Writer 状态，避免与心跳 goroutine 竞争。
	compactKeepaliveCommitted := gatewaycore.StopOpenAICompactSSEKeepaliveCommitted(c)
	if compactKeepaliveCommitted {
		streamStarted = true
	}
	imageKeepalivePresent := gatewaycore.OpenAIImagesJSONKeepalivePresent(c)
	gatewaycore.StopOpenAIImagesJSONKeepaliveCommitted(c)
	imageKeepalivePaddingOnly := false
	imageKeepaliveResponseWritten := false
	if imageKeepalivePresent {
		adjustedSize := gatewaycore.OpenAIImagesJSONKeepaliveAdjustedWrittenSize(c)
		imageKeepalivePaddingOnly = adjustedSize < 0
		imageKeepaliveResponseWritten = adjustedSize >= 0
	}
	compactKeepaliveHasMeaningfulOutput := compactKeepaliveCommitted && gatewaycore.OpenAICompactKeepaliveAdjustedWrittenSize(c) > 0
	if (ops.IsResponseCommitted(c) && (!compactKeepaliveCommitted || compactKeepaliveHasMeaningfulOutput)) ||
		(!compactKeepaliveCommitted && imageKeepaliveResponseWritten) {
		return false
	}
	if c.Writer.Written() && !imageKeepalivePaddingOnly {
		streamStarted = true
	}
	h.handleStreamingAwareError(c, http.StatusBadGateway, "upstream_error", "Upstream request failed", streamStarted)
	return true
}

func shouldLogOpenAIForwardFailureAsWarn(c *gin.Context, wroteFallback bool) bool {
	if wroteFallback {
		return false
	}
	if c == nil || c.Writer == nil {
		return false
	}
	return c.Writer.Written()
}

// openAIForwardErrorAlreadyCommunicated reports whether Forward returned an
// error after it had already written the upstream terminal error response to
// the client.
//
// This matters for Responses streams: upstream may return HTTP 200 with a
// non-retryable `response.failed` event (for example a policy/safety rejection).
// The service layer forwards that terminal event verbatim, then returns an
// error so the caller can log/account for the failed upstream response. The
// handler must not append its generic fallback `response.failed`, otherwise
// strict clients may see the useful upstream message replaced by "Upstream
// request failed" or receive duplicate terminal events.
func openAIForwardErrorAlreadyCommunicated(c *gin.Context, writerSizeBeforeForward int, err error) bool {
	if err == nil || c == nil || c.Writer == nil {
		return false
	}
	// 与快照同口径：排除 compact 心跳字节，避免"仅心跳写出"被误判为
	// 响应已写出（#3887）。
	if gatewaycore.OpenAICompactKeepaliveAdjustedWrittenSize(c) == writerSizeBeforeForward ||
		gatewaycore.OpenAIImagesJSONKeepaliveAdjustedWrittenSize(c) == writerSizeBeforeForward {
		return false
	}

	// cyber_policy 命中时上游原始错误体已透传给客户端（非流式 c.Data 写出 400 body，
	// 流式写出 response.failed 事件），不能再让 ensureForwardErrorResponse 追加
	// fallback —— 否则在已写出的完整响应尾部追加 SSE（responses 端点尾随
	// response.failed、chat 端点尾随 event:error），污染响应体。Size 已变化证明响应确已写出。
	if gatewaycore.GetOpsCyberPolicy(c) != nil {
		return true
	}

	msg := strings.TrimSpace(err.Error())
	for _, prefix := range []string{
		"upstream response failed:",
		"non-streaming openai protocol error:",
	} {
		if strings.HasPrefix(msg, prefix) {
			return true
		}
	}
	return false
}

func openAIForwardMayFailover(c *gin.Context, writerSizeBeforeForward int, failoverErr *domain.UpstreamFailoverError) bool {
	if c == nil || c.Writer == nil {
		return false
	}
	if gatewaycore.OpenAICompactKeepaliveAdjustedWrittenSize(c) == writerSizeBeforeForward {
		return true
	}
	if gatewaycore.OpenAIImagesJSONKeepaliveAdjustedWrittenSize(c) == writerSizeBeforeForward {
		return true
	}
	return failoverErr != nil && failoverErr.SafeToFailoverAfterWrite
}

func openAIRequestAllowsFailoverReplay(c *gin.Context) bool {
	if c == nil || c.Request == nil {
		return false
	}
	return !failoverClientGone(c)
}

func openAIFirstOutputFailoverExhausted(cfg *config.Config, failoverErr *domain.UpstreamFailoverError, switchCount *int) bool {
	if failoverErr == nil || !failoverErr.SafeToFailoverAfterWrite || switchCount == nil {
		return false
	}
	maxSwitches := maxOpenAIFirstOutputTimeoutSwitches
	if cfg != nil && cfg.Gateway.OpenAIFirstOutputTimeoutMaxSwitches > 0 {
		maxSwitches = cfg.Gateway.OpenAIFirstOutputTimeoutMaxSwitches
	}
	if *switchCount >= maxSwitches {
		return true
	}
	*switchCount = *switchCount + 1
	return false
}

// errorResponse returns OpenAI API format error response
func (h *OpenAIGatewayHandler) errorResponse(c *gin.Context, status int, errType, message string) {
	markOpsLocalBusinessLimited429(c, status)
	// body-signal compact 心跳可能已把响应头提交为 200：JSON 错误体会与已
	// 提交的 SSE 流交错，必须降级为 response.failed 终止事件（#3887）。
	if gatewaycore.StopOpenAICompactSSEKeepaliveCommitted(c) {
		ops.MarkOpsStreamError(c, errType, message, status)
		if writeResponsesFailedSSE(c, errType, message) {
			return
		}
	}
	c.JSON(status, gin.H{
		"error": gin.H{
			"type":    errType,
			"message": message,
		},
	})
}

// openAICompactKeepaliveInterval 复用流式 keepalive 配置作为 compact 下游
// 心跳间隔；0 表示禁用（与流式路径语义一致）。
func (h *OpenAIGatewayHandler) openAICompactKeepaliveInterval(c *gin.Context) time.Duration {
	if h != nil && h.gatewayService != nil {
		var ctx context.Context
		if c != nil && c.Request != nil {
			ctx = c.Request.Context()
		}
		return h.gatewayService.OpenAIStreamKeepaliveInterval(ctx)
	}
	if h.cfg == nil || h.cfg.Gateway.StreamKeepaliveInterval <= 0 {
		return 0
	}
	return time.Duration(h.cfg.Gateway.StreamKeepaliveInterval) * time.Second
}

func setOpenAIClientTransportHTTP(c *gin.Context) {
	gatewaycore.SetOpenAIClientTransport(c, gatewaycore.OpenAIClientTransportHTTP)
}

func setOpenAIClientTransportWS(c *gin.Context) {
	gatewaycore.SetOpenAIClientTransport(c, gatewaycore.OpenAIClientTransportWS)
}

func ensureOpenAIPoolModeSessionHash(sessionHash string, account *domain.Account) string {
	if sessionHash != "" || account == nil || !account.IsPoolMode() {
		return sessionHash
	}
	// 为当前请求生成一次性粘性会话键，确保同账号重试不会重新负载均衡到其他账号。
	return "openai-pool-retry-" + uuid.NewString()
}

func openAIWSIngressFallbackSessionSeed(userID, apiKeyID int64, groupID *int64) string {
	gid := int64(0)
	if groupID != nil {
		gid = *groupID
	}
	return fmt.Sprintf("openai_ws_ingress:%d:%d:%d", gid, userID, apiKeyID)
}

func isOpenAIWSUpgradeRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket") {
		return false
	}
	return strings.Contains(strings.ToLower(strings.TrimSpace(r.Header.Get("Connection"))), "upgrade")
}

func closeOpenAIClientWS(conn *coderws.Conn, status coderws.StatusCode, reason string) {
	if conn == nil {
		return
	}
	reason = strings.TrimSpace(reason)
	if len(reason) > 120 {
		reason = reason[:120]
	}
	_ = conn.Close(status, reason)
	_ = conn.CloseNow()
}

func openAIWSNextAttemptMessage(current, retryPayload []byte, retryCurrentTurn bool) ([]byte, bool) {
	if !retryCurrentTurn {
		return append([]byte(nil), current...), true
	}
	if len(retryPayload) == 0 {
		return nil, false
	}
	return append([]byte(nil), retryPayload...), true
}

func closeOpenAIWSFailoverExhausted(c *gin.Context, conn *coderws.Conn, failoverErr *domain.UpstreamFailoverError) {
	finish := func(status int, typ string, closeCode coderws.StatusCode, message string) {
		ops.MarkOpsStreamError(c, typ, message, status)
		closeOpenAIClientWS(conn, closeCode, message)
	}
	switch {
	case failoverErr == nil:
		finish(502, "upstream_error", coderws.StatusInternalError, "upstream websocket proxy failed")
	case failoverErr.Reason == gatewaycore.OpenAIWorkspaceIPDeniedReason:
		finish(403, "permission_error", coderws.StatusPolicyViolation, gatewaycore.OpenAIWorkspaceIPDeniedMessage)
	case failoverErr.Stage == domain.GatewayFailureStageAccountAuth:
		status, message := credentialFailoverClientResponse(failoverErr)
		typ := "api_error"
		if failoverErr.Reason == domain.OpenAIUpstreamAccessStateReason {
			typ = "upstream_error"
		}
		finish(status, typ, coderws.StatusTryAgainLater, message)
	case failoverErr.IsOpenAIInvalidPromptPolicyError():
		finish(400, "invalid_request_error", coderws.StatusPolicyViolation, gatewayprotocol.OpenAIInvalidPromptPolicyClientMessage)
	case failoverErr.IsOpenAIOAuthGatewayRateLimit():
		message := strings.TrimSpace(failoverErr.ClientMessage)
		if message == "" {
			message = "OpenAI OAuth account request rate limit exceeded"
		}
		finish(429, "rate_limit_error", coderws.StatusTryAgainLater, message)
	default:
		switch failoverErr.StatusCode {
		case http.StatusTooManyRequests:
			finish(429, "rate_limit_error", coderws.StatusTryAgainLater, "upstream rate limit exceeded, please retry later")
		case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusUpgradeRequired, http.StatusNotImplemented:
			finish(502, "upstream_error", coderws.StatusInternalError, "upstream websocket handshake rejected")
		case 520, 521, 522, 523, 524, 529, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			finish(failoverErr.StatusCode, "upstream_error", coderws.StatusTryAgainLater, "upstream service temporarily unavailable")
		case http.StatusUnauthorized, http.StatusForbidden:
			finish(failoverErr.StatusCode, "authentication_error", coderws.StatusPolicyViolation, "upstream websocket authentication failed")
		default:
			finish(502, "upstream_error", coderws.StatusInternalError, "upstream websocket proxy failed")
		}
	}
}

func writeContentModerationWSError(ctx context.Context, conn *coderws.Conn, decision *content.ContentModerationDecision) {
	if conn == nil || decision == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	message := strings.TrimSpace(decision.Message)
	if message == "" {
		message = "content moderation blocked this request"
	}
	payload, err := json.Marshal(gin.H{
		"event_id": "evt_content_moderation_blocked",
		"type":     "error",
		"error": gin.H{
			"type":    "invalid_request_error",
			"code":    contentModerationErrorCode(decision),
			"message": message,
		},
	})
	if err != nil {
		payload = []byte(`{"event_id":"evt_content_moderation_blocked","type":"error","error":{"type":"invalid_request_error","code":"content_policy_violation","message":"content moderation blocked this request"}}`)
	}
	writeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_ = conn.Write(writeCtx, coderws.MessageText, payload)
}

// writePreviousResponseNotFoundWSError sends an error frame telling the client
// that previous_response_id could not be resolved to its owning upstream chain.
func writePreviousResponseNotFoundWSError(ctx context.Context, conn *coderws.Conn) {
	if conn == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	payload, err := json.Marshal(gin.H{
		"event_id": "evt_previous_response_not_found",
		"type":     "error",
		"status":   http.StatusBadRequest,
		"error": gin.H{
			"type":    "invalid_request_error",
			"code":    "previous_response_not_found",
			"message": "Previous response not found; reconnect with full input history.",
		},
	})
	if err != nil {
		payload = []byte(`{"event_id":"evt_previous_response_not_found","type":"error","status":400,"error":{"type":"invalid_request_error","code":"previous_response_not_found","message":"Previous response not found; reconnect with full input history."}}`)
	}
	writeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_ = conn.Write(writeCtx, coderws.MessageText, payload)
}

// writeCyberSessionBlockedWSError sends an error frame telling the client this
// session is blocked by the cyber session block (F5a) before closing.
func writeCyberSessionBlockedWSError(ctx context.Context, conn *coderws.Conn) {
	if conn == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	payload, err := json.Marshal(gin.H{
		"event_id": "evt_cyber_session_blocked",
		"type":     "error",
		"error": gin.H{
			"type":    "permission_error",
			"code":    "session_blocked_by_cyber_policy",
			"message": cyberSessionBlockedClientMsg,
		},
	})
	if err != nil {
		payload = []byte(`{"event_id":"evt_cyber_session_blocked","type":"error","error":{"type":"permission_error","code":"session_blocked_by_cyber_policy","message":"This session is blocked by cyber-security policy, please start a new session"}}`)
	}
	writeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_ = conn.Write(writeCtx, coderws.MessageText, payload)
}

// cyberPolicyRecordedKey guards against double-firing recordCyberPolicyIfMarked
// within one request (e.g. in a retry/failover loop).
