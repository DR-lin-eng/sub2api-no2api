package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/upstreamerror"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const openAIStreamFailedAfterOutputKind = "stream_failed_after_output"

func (s *OpenAIGatewayService) recordOpenAIStreamUpstreamError(
	c *gin.Context,
	account *domain.Account,
	passthrough bool,
	upstreamRequestID string,
	kind string,
	payload []byte,
	message string,
) string {
	if account != nil {
		observeCtx := context.Background()
		if c != nil && c.Request != nil {
			observeCtx = c.Request.Context()
		}
		s.observeCodexEncryptedContentPayload(observeCtx, c, account, openAICodexTurnStateModel(c), payload, "upstream_error")
	}
	message = upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(message))
	if message == "" {
		message = "OpenAI upstream response failed"
	}
	statusCode := OpenAIStreamFailureStatus(payload, message)
	detail := ""
	if len(payload) > 0 && s != nil && s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
		maxBytes := s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes
		if maxBytes <= 0 {
			maxBytes = 2048
		}
		detail = ops.TruncateString(string(payload), maxBytes)
	}
	if c != nil {
		ops.InternalSetOpsUpstreamError(c, statusCode, message, detail)
		event := domain.OpsUpstreamErrorEvent{
			Platform:           domain.PlatformOpenAI,
			UpstreamStatusCode: statusCode,
			UpstreamRequestID:  strings.TrimSpace(upstreamRequestID),
			Passthrough:        passthrough,
			Kind:               kind,
			Message:            message,
			Detail:             detail,
		}
		if account != nil {
			event.Platform = account.Platform
			event.AccountID = account.ID
			event.AccountName = account.Name
		}
		ops.AppendOpsUpstreamError(c, event)
	}
	return message
}

func (s *OpenAIGatewayService) newOpenAIStreamFailoverError(
	c *gin.Context,
	account *domain.Account,
	passthrough bool,
	upstreamRequestID string,
	payload []byte,
	message string,
	responseHeaders ...http.Header,
) *domain.UpstreamFailoverError {
	message = upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(message))
	if message == "" {
		message = "OpenAI stream disconnected before completion"
	}
	statusCode := OpenAIStreamFailureStatus(payload, message)
	var headers http.Header
	if len(responseHeaders) > 0 && responseHeaders[0] != nil {
		headers = responseHeaders[0].Clone()
	}
	message = s.recordOpenAIStreamUpstreamError(c, account, passthrough, upstreamRequestID, "failover", payload, message)
	errType := "upstream_error"
	if statusCode == http.StatusTooManyRequests {
		errType = "rate_limit_error"
	}
	body, _ := json.Marshal(gin.H{
		"error": gin.H{
			"type":    errType,
			"message": message,
		},
	})
	failoverErr := &domain.UpstreamFailoverError{
		StatusCode:              statusCode,
		ResponseBody:            body,
		ResponseHeaders:         headers,
		RetryableOnSameAccount:  openAIStreamFailedEventRetryableOnSameAccountWithHeaders(account, headers, payload, message),
		StreamUsageLimitReached: gatewayprotocol.IsOpenAIUsageLimitReachedError(payload),
	}
	if IsOpenAIGenericUpstreamFailureBody(payload) && !openAIResponseFailureReportsUsage(payload) {
		failoverErr.Reason = openAIHTTP200GenericFailureReason
	}
	requestScopedCapacity := gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(payload)
	if requestScopedCapacity {
		failoverErr.Scope = domain.GatewayFailureScopeRequest
		failoverErr.Reason = domain.OpenAICapacityShedReason
		failoverErr.SameAccountRetryDelay = gatewayprotocol.OpenAIRequestScopedRetryDelay(headers, payload)
		failoverErr.UpstreamRetryAfter = gatewayprotocol.OpenAIUpstreamRetryAfterDelay(headers, payload)
	} else if statusCode == http.StatusBadGateway && shouldCountOpenAIStreamBadGatewayFailure(payload, message) &&
		s != nil && s.rateLimitService != nil && account != nil {
		failureCtx := context.Background()
		if c != nil && c.Request != nil {
			failureCtx = c.Request.Context()
		}
		gatewayOptionalRateLimitService(s.rateLimitService).MaybeAutoDisableOpenAIAccountOnFailure(failureCtx, account, statusCode, headers, payload)
	}
	return failoverErr
}

func shouldCountOpenAIStreamBadGatewayFailure(payload []byte, message string) bool {
	if IsOpenAIGenericUpstreamFailureBody(payload) {
		return true
	}
	lower := strings.ToLower(strings.TrimSpace(message))
	return strings.Contains(lower, "stream disconnected before completion") ||
		strings.Contains(lower, "stream ended before a terminal event") ||
		strings.Contains(lower, "upstream connection error")
}

func (s *OpenAIGatewayService) newOpenAIStreamClientError(
	c *gin.Context,
	account *domain.Account,
	upstreamRequestID string,
	statusCode int,
	errType string,
	message string,
) *domain.UpstreamFailoverError {
	message = upstreamerror.SanitizeUpstreamErrorMessage(strings.TrimSpace(message))
	if message == "" {
		message = "OpenAI request failed"
	}
	errType = strings.TrimSpace(errType)
	if errType == "" {
		errType = "invalid_request_error"
	}
	if statusCode < 400 || statusCode >= 500 {
		statusCode = http.StatusBadRequest
	}
	ops.MarkClientRequestError(c)
	message = s.cleanTerminalField(c, account, message)
	fields := []zap.Field{
		zap.String("upstream_request_id", strings.TrimSpace(upstreamRequestID)),
		zap.Int("status_code", statusCode),
		zap.String("error_type", errType),
		zap.String("message", message),
		zap.Bool("retryable_on_same_account", false),
	}
	if c != nil && c.Request != nil {
		if requestID, _ := c.Request.Context().Value(ctxkey.RequestID).(string); strings.TrimSpace(requestID) != "" {
			fields = append(fields, zap.String("request_id", strings.TrimSpace(requestID)))
		}
		if clientRequestID, _ := c.Request.Context().Value(ctxkey.ClientRequestID).(string); strings.TrimSpace(clientRequestID) != "" {
			fields = append(fields, zap.String("client_request_id", strings.TrimSpace(clientRequestID)))
		}
	}
	if account != nil {
		fields = append(fields,
			zap.Int64("account_id", account.ID),
			zap.String("account_platform", account.Platform),
		)
	}
	logger.L().Warn("openai_messages.stream_client_error", fields...)
	body, _ := json.Marshal(gin.H{
		"error": gin.H{
			"type":    errType,
			"message": message,
		},
	})
	return &domain.UpstreamFailoverError{
		StatusCode: statusCode, ResponseBody: body, Scope: domain.GatewayFailureScopeRequest, NextAccountAction: domain.NextAccountStop,
	}
}

func (s *OpenAIGatewayService) newRetryableOpenAIStreamFailoverError(
	c *gin.Context,
	account *domain.Account,
	passthrough bool,
	upstreamRequestID string,
	payload []byte,
	message string,
) *domain.UpstreamFailoverError {
	err := s.newOpenAIStreamFailoverError(c, account, passthrough, upstreamRequestID, payload, message)
	markOpenAIPassthroughTransportRetry(err)
	return err
}
