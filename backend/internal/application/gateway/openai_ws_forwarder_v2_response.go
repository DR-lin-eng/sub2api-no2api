package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/tidwall/gjson"
)

func (r *openAIWSResponseRelay) flushStreamWriter(force bool) {
	if r.clientDisconnected || r.flusher == nil || r.pendingFlushEvents <= 0 {
		return
	}
	if !force && r.flushBatchSize > 1 && r.pendingFlushEvents < r.flushBatchSize {
		if r.flushInterval <= 0 || time.Since(r.lastFlushAt) < r.flushInterval {
			return
		}
	}
	r.flusher.Flush()
	r.pendingFlushEvents = 0
	r.lastFlushAt = time.Now()
}

func (r *openAIWSResponseRelay) emitStreamMessage(message []byte, forceFlush bool) {
	_ = r.messageProjection.Accept(openAIResponsesDeliveryEvent{data: message}, func(ev openAIResponsesDeliveryEvent) error {
		r.emitStreamMessageRaw(ev.data, false)
		return nil
	})
	if forceFlush {
		r.flushStreamWriter(true)
	}
}

func (r *openAIWSResponseRelay) emitStreamMessageRaw(message []byte, forceFlush bool) {
	if r.clientDisconnected {
		return
	}
	frame := make([]byte, 0, len(message)+8)
	frame = append(frame, "data: "...)
	frame = append(frame, message...)
	frame = append(frame, '\n', '\n')
	_, wErr := r.c.Writer.Write(frame)
	if wErr == nil {
		r.wroteDownstream = true
		r.pendingFlushEvents++
		r.flushStreamWriter(forceFlush)
		return
	}
	r.markClientDisconnected("downstream_write_error")
	logger.LegacyPrintf("service.openai_gateway", "[OpenAI WS Mode] client disconnected, continue draining upstream: account=%d", r.account.ID)
}

func (r *openAIWSResponseRelay) flushBufferedStreamEvents(reason string, forceFlush bool) {
	if len(r.bufferedStreamEvents) == 0 {
		return
	}
	flushed := len(r.bufferedStreamEvents)
	for _, buffered := range r.bufferedStreamEvents {
		r.emitStreamMessage(buffered, false)
	}
	r.bufferedStreamEvents = r.bufferedStreamEvents[:0]
	r.bufferedStreamEventBytes = 0
	r.bufferedRateLimitsEventBytes = 0
	r.flushStreamWriter(forceFlush)
	r.flushedBufferedEventCount += flushed
	if r.debug {
		openaiws.LogOpenAIWSModeDebug(
			"buffer_flush account_id=%d conn_id=%s reason=%s flushed=%d total_flushed=%d client_disconnected=%v",
			r.account.ID,
			r.connID,
			openaiws.TruncateOpenAIWSLogValue(reason, openaiws.OpenAIWSLogValueMaxLen),
			flushed,
			r.flushedBufferedEventCount,
			r.clientDisconnected,
		)
	}
}

func (r *openAIWSResponseRelay) sendStreamEvent(message []byte, eventType string, startsStreamOutput, isTerminalEvent bool) {
	// 在首个客户端语义输出前先缓冲事件（如 response.created），
	// 以便上游早期断连时仍可安全回退到 HTTP，不给下游发送半截流。
	shouldBuffer := !r.streamOutputStarted && !startsStreamOutput && !isTerminalEvent
	if shouldBuffer {
		isRateLimitsPreamble := r.account.BypassesLocalOpenAI429SchedulingBlocks() &&
			openaiws.IsOpenAIWSRateLimitsPreamble(eventType)
		if isRateLimitsPreamble && r.bufferedRateLimitsEventBytes+len(message) > appbilling.OpenAIStreamPreOutputBufferLimit {
			if r.debug {
				openaiws.LogOpenAIWSModeDebug(
					"buffer_rate_limits_drop account_id=%d conn_id=%s idx=%d bytes=%d buffered_rate_limits_bytes=%d",
					r.account.ID,
					r.connID,
					r.eventCount,
					len(message),
					r.bufferedRateLimitsEventBytes,
				)
			}
			return
		}
		buffered := make([]byte, len(message))
		copy(buffered, message)
		r.bufferedStreamEvents = append(r.bufferedStreamEvents, buffered)
		r.bufferedStreamEventBytes += len(buffered)
		if isRateLimitsPreamble {
			r.bufferedRateLimitsEventBytes += len(buffered)
		}
		r.bufferedEventCount++
		if r.debug && openaiws.ShouldLogOpenAIWSBufferedEvent(r.bufferedEventCount) {
			openaiws.LogOpenAIWSModeDebug(
				"buffer_enqueue account_id=%d conn_id=%s idx=%d event_idx=%d event_type=%s buffer_size=%d",
				r.account.ID,
				r.connID,
				r.bufferedEventCount,
				r.eventCount,
				openaiws.TruncateOpenAIWSLogValue(eventType, openaiws.OpenAIWSLogValueMaxLen),
				len(r.bufferedStreamEvents),
			)
		}
		if r.bufferedStreamEventBytes-r.bufferedRateLimitsEventBytes >= appbilling.OpenAIStreamPreOutputBufferLimit {
			// The preamble is about to become client-visible. It is no longer
			// safe to replay this attempt on another account.
			r.firstOutputComplete = true
			r.flushBufferedStreamEvents("buffer_limit", true)
		}
	} else {
		// Release the buffered preamble and the event that crossed the
		// semantic-output boundary in one downstream flush. Otherwise a
		// configured event batch can hold the boundary event until later.
		r.flushBufferedStreamEvents(eventType, false)
		if eventType == "response.failed" {
			message, _ = sanitizeOpenAICapacityShedErrorForClient(message)
		}
		r.emitStreamMessage(StripOpenAISafetyReviewDetails(message, eventType), startsStreamOutput || isTerminalEvent)
	}
}

func (r *openAIWSResponseRelay) buildResult(reqBody map[string]any) *domain.OpenAIForwardResult {
	return &domain.OpenAIForwardResult{
		RequestID:                     r.responseID,
		ResponseID:                    r.completedResponseID,
		Usage:                         *r.usage,
		Model:                         r.originalModel,
		UpstreamModel:                 r.mappedModel,
		UpstreamResponseModel:         r.modelObserver.Model(),
		OpenAITiming:                  r.timing.Snapshot(),
		UpstreamResponseModelConflict: r.modelObserver.Conflict(),
		ImageCount:                    r.imageCounter.Count(),
		ImageOutputSizes:              r.imageCounter.Sizes(),
		ServiceTier:                   extractOpenAIServiceTier(reqBody),
		ReasoningEffort:               extractOpenAIReasoningEffort(reqBody, r.mappedModel, r.originalModel),
		Stream:                        r.stream,
		OpenAIWSMode:                  true,
		UpstreamTerminalEvent:         r.upstreamTerminalEvent,
		ResponseHeaders:               r.lease.HandshakeHeaders(),
		Duration:                      time.Since(r.startTime),
		FirstTokenMs:                  r.firstTokenMs,
		ClientDisconnect:              r.clientDisconnected,
	}
}

func (r *openAIWSResponseRelay) finish(reqBody map[string]any) (*domain.OpenAIForwardResult, error) {
	if r.clientDisconnected && r.terminalEventCount == 0 {
		return r.buildResult(reqBody), fmt.Errorf("openai ws stream incomplete after client disconnect: %w", context.Canceled)
	}
	if !r.stream && r.clientDisconnected {
		return r.buildResult(reqBody), nil
	}
	if !r.stream {
		finalResponse := r.nonStreamResponse.FinalResponse()
		if len(finalResponse) == 0 {
			r.lease.MarkBroken()
			openaiws.LogOpenAIWSModeInfo(
				"missing_final_response account_id=%d conn_id=%s events=%d token_events=%d terminal_events=%d wrote_downstream=%v",
				r.account.ID,
				r.connID,
				r.eventCount,
				r.tokenEventCount,
				r.terminalEventCount,
				r.wroteDownstream,
			)
			if !r.wroteDownstream {
				return nil, openaiws.WrapOpenAIWSFallback("missing_final_response", errors.New("no terminal response payload"))
			}
			return nil, errors.New("ws finished without final response")
		}

		if r.needModelReplace {
			finalResponse = r.service.replaceModelInResponseBody(finalResponse, r.mappedModel, r.originalModel)
		}
		finalResponse = r.service.correctToolCallsInResponseBody(finalResponse)
		finalResponse = restoreOpenAIResponsesInstructionsEchoInResponse(r.c, finalResponse)
		openaiws.PopulateOpenAIUsageFromResponseJSON(finalResponse, r.usage)
		if r.responseID == "" {
			r.responseID = strings.TrimSpace(gjson.GetBytes(finalResponse, "id").String())
		}

		finalResponse = filterOpenAIWhitespaceMessagesJSON(finalResponse)
		r.c.Data(http.StatusOK, "application/json", finalResponse)
	} else {
		r.flushStreamWriter(true)
	}

	publish := !r.account.IsOpenAIOAuth() || (r.completedResponseID != "" && !r.clientDisconnected && r.cleanExit)
	if publish && r.responseID != "" && r.stateStore != nil {
		ttl := r.service.openAIWSResponseStickyTTL()
		openaiws.LogOpenAIWSBindResponseAccountWarn(r.groupID, r.account.ID, r.responseID, r.stateStore.BindResponseAccount(r.ctx, r.groupID, r.responseID, r.account.ID, ttl))
		r.stateStore.BindResponseConn(r.responseID, r.lease.ConnID(), ttl)
	}
	if publish && r.stateStore != nil && r.storeDisabled && r.sessionHash != "" {
		r.stateStore.BindSessionConn(r.groupID, r.sessionHash, r.lease.ConnID(), r.service.OpenAIWSSessionStickyTTL())
	}
	if r.localFirstEventTTFTMs != nil &&
		(r.upstreamTerminalEvent == "response.completed" || r.upstreamTerminalEvent == "response.done") {
		r.firstTokenMs = r.localFirstEventTTFTMs
	}
	if publish && (r.upstreamTerminalEvent == "response.completed" || r.upstreamTerminalEvent == "response.done") {
		r.service.observeOpenAICodexTurnState(r.ctx, r.c, r.account, r.mappedModel, r.responseTurnState)
	}
	firstTokenMsValue := -1
	if r.firstTokenMs != nil {
		firstTokenMsValue = *r.firstTokenMs
	}
	openaiws.LogOpenAIWSModeDebug(
		"completed account_id=%d conn_id=%s response_id=%s stream=%v duration_ms=%d events=%d token_events=%d terminal_events=%d buffered_events=%d buffered_flushed=%d first_event=%s last_event=%s first_token_ms=%d wrote_downstream=%v client_disconnected=%v",
		r.account.ID,
		r.connID,
		openaiws.TruncateOpenAIWSLogValue(strings.TrimSpace(r.responseID), openaiws.OpenAIWSIDValueMaxLen),
		r.stream,
		time.Since(r.startTime).Milliseconds(),
		r.eventCount,
		r.tokenEventCount,
		r.terminalEventCount,
		r.bufferedEventCount,
		r.flushedBufferedEventCount,
		openaiws.TruncateOpenAIWSLogValue(r.firstEventType, openaiws.OpenAIWSLogValueMaxLen),
		openaiws.TruncateOpenAIWSLogValue(r.lastEventType, openaiws.OpenAIWSLogValueMaxLen),
		firstTokenMsValue,
		r.wroteDownstream,
		r.clientDisconnected,
	)

	result := r.buildResult(reqBody)
	if publish && result.SucceededForScheduling() {
		r.service.completeCodexSimulationSuccess(r.ctx, r.c, r.account, r.responseID, r.lease.ConnID())
	}
	return result, nil
}
