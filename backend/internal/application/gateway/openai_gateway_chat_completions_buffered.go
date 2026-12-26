package gateway

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonx"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"

	"github.com/gin-gonic/gin"
)

// handleChatBufferedStreamingResponse reads all Responses SSE events from the
// upstream, finds the terminal event, converts to a Chat Completions JSON
// response, and writes it to the client.
func (s *OpenAIGatewayService) handleChatBufferedStreamingResponse(
	resp *http.Response,
	c *gin.Context,
	account *domain.Account,
	originalModel string,
	billingModel string,
	upstreamModel string,
	startTime time.Time,
) (*domain.OpenAIForwardResult, error) {
	requestID := resp.Header.Get("x-request-id")

	// The typed compatibility response omits the upstream error status.
	var failedFrame string
	finalResponse, usage, acc, err := s.readOpenAICompatBufferedTerminalForAccount(account, resp, "openai chat_completions buffered", requestID, &failedFrame, c)
	if err != nil {
		return nil, s.newOpenAICompatBufferedReadFailoverError(c, account, resp, requestID, err)
	}

	if finalResponse == nil {
		writeChatCompletionsError(c, http.StatusBadGateway, "api_error", "Upstream stream ended without a terminal response event")
		return nil, fmt.Errorf("upstream stream ended without terminal event")
	}
	observer := gatewayprotocol.UpstreamResponseModelObserverFromContext(c)
	if observer == nil {
		observer = gatewayprotocol.BeginUpstreamResponseModelObservation(c)
	}
	observer.Observe(finalResponse.Model, true)
	if strings.TrimSpace(finalResponse.Status) == "failed" {
		payload := []byte(failedFrame)
		markOpenAICyberPolicyEvent(c, payload, http.StatusOK, &usage)
		safeguard := markCompatSafeguard(c, account, payload, &usage, originalModel, billingModel, upstreamModel)
		if policyErr, handled := writeOpenAIUpstreamPolicyErrorForEndpoint(c, http.StatusOK, payload); handled {
			return nil, policyErr
		}

		message := openAICompatFailedResponseMessage(finalResponse)
		accountBlocked := !safeguard && s.applyCompatStreamTerminalAccountError(c, account, payload, upstreamModel)
		if !safeguard && openAIResponseFailureShouldFailover(payload, message) {
			return nil, s.compatStreamFailover(c, account, requestID, payload, message, resp.Header, accountBlocked)
		}
		// response.failed 到达在 HTTP 200 SSE 流上，无真实 HTTP 错误码；统一走语义
		// 状态推断 + body 归一化（与 /v1/responses 路径一致），使按错误码配置的规则可命中。
		if status, errType, errMsg, matched := applyOpenAIStreamFailedErrorPassthroughRule(
			c, account.Platform, payload, message,
		); matched {
			message = s.recordOpenAIStreamUpstreamError(c, account, false, requestID, "http_error", payload, message)
			if errMsg == "" {
				errMsg = message
			}
			ops.MarkResponseCommitted(c)
			writeChatCompletionsError(c, status, errType, errMsg)
			return nil, fmt.Errorf("upstream response failed (passthrough): %s", errMsg)
		}
		if isOpenAIStreamDeterministicClientError(payload, message) {
			_, _, msg := s.markClientTerminal(c, account, payload, message)
			ops.MarkResponseCommitted(c)
			writeChatCompletionsError(c, http.StatusBadRequest, gatewayprotocol.OpenAIUpstreamClientErrorFallbackType, msg)
			return nil, fmt.Errorf("upstream response failed: %s", msg)
		}
		message = s.recordOpenAIStreamUpstreamError(c, account, false, requestID, "http_error", payload, message)
		writeChatCompletionsError(c, http.StatusBadGateway, "upstream_error", message)
		return nil, fmt.Errorf("upstream response failed: %s", message)
	}

	if requiresBillableGrokChatUsage(account, billingModel, upstreamModel, finalResponse.Model) && !hasBillableGrokChatUsage(usage) {
		upstreamRequestID := appsettings.FirstNonEmpty(requestID, resp.Header.Get("xai-request-id"))
		return nil, newGrokMissingUsageFailoverError(c, account, upstreamRequestID)
	}

	// When the terminal event has an empty output array, reconstruct from
	// accumulated delta events so the client receives the full content.
	acc.SupplementResponseOutput(finalResponse)
	gatewayprotocol.MarkOpenAIResponsesStructRefusal(c, finalResponse, requestID)

	chatResp := apicompat.ResponsesToChatCompletions(finalResponse, originalModel)

	if s.responseHeaderFilter != nil {
		responseheaders.WriteFilteredHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
	}
	// 非流式响应必须为标准 JSON。上游被强制流式，其响应头 Content-Type 为
	// text/event-stream，会经 WriteFilteredHeaders 透传进来；而 c.JSON 走 Gin 的
	// writeContentType 仅在头不存在时才设置，无法覆盖。这里显式 Set 强制改回 JSON，
	// 否则下游"看头判流式"的中间层（如 new-api）会把本应聚合的 JSON 当成 SSE 处理。
	c.Writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	c.JSON(http.StatusOK, chatResp)

	return &domain.OpenAIForwardResult{
		ResponseHeaders:               resp.Header,
		RequestID:                     requestID,
		Usage:                         usage,
		Model:                         originalModel,
		BillingModel:                  billingModel,
		UpstreamModel:                 upstreamModel,
		UpstreamResponseModel:         gatewayprotocol.ObservedUpstreamResponseModel(c),
		OpenAITiming:                  observedOpenAITiming(c),
		UpstreamResponseModelConflict: gatewayprotocol.ObservedUpstreamResponseModelConflict(c),
		Stream:                        false,
		SearchCount:                   grokupstream.GrokSearchCountFromResponse(account, finalResponse),
		Duration:                      time.Since(startTime),
	}, nil
}

func (s *OpenAIGatewayService) newOpenAICompatBufferedReadFailoverError(
	c *gin.Context,
	account *domain.Account,
	resp *http.Response,
	requestID string,
	err error,
) error {
	var readErr *openAICompatBufferedReadError
	if !errors.As(err, &readErr) || readErr == nil || errors.Is(readErr.cause, bufio.ErrTooLong) {
		return err
	}
	requestContext := context.Background()
	if c != nil && c.Request != nil {
		requestContext = c.Request.Context()
	}
	if !shouldClassifyOpenAIUpstreamStreamReadError(readErr.cause, requestContext) {
		return err
	}
	classifiedErr := newOpenAIUpstreamStreamReadError(readErr.cause)
	code, message, ok := OpenAIUpstreamStreamReadErrorDetails(classifiedErr)
	if !ok {
		return err
	}
	payload, _ := jsonx.Marshal(gin.H{
		"error": gin.H{
			"type":    "upstream_error",
			"code":    code,
			"message": message,
		},
	})
	var responseHeaders http.Header
	if resp != nil {
		responseHeaders = resp.Header
	}
	failoverErr := s.newOpenAIStreamFailoverError(c, account, false, requestID, payload, message, responseHeaders)
	// Keep the stable code in the replay envelope so exhausted failover and
	// error-passthrough rules can still distinguish transport interruptions.
	failoverErr.ResponseBody = payload
	failoverErr.StreamReadErrorCode = code
	failoverErr.ClientMessage = message
	return failoverErr
}
