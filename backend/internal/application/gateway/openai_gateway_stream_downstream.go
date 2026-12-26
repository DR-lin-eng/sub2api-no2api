package gateway

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"
)

func (f *openAIResponsesStream) prepareDownstream() error {
	if f.stageFirstOutput {
		if f.service.responseHeaderFilter != nil {
			f.attemptHeaders = responseheaders.FilterHeaders(f.upstreamHeaders, f.service.responseHeaderFilter)
		} else if requestID := strings.TrimSpace(f.upstreamHeaders.Get("x-request-id")); requestID != "" {
			f.attemptHeaders = http.Header{"X-Request-Id": []string{requestID}}
		}
		declareOpenAIStreamResponseMetadataTrailers(f.c)
	} else if f.service.responseHeaderFilter != nil {
		responseheaders.WriteFilteredHeaders(f.c.Writer.Header(), f.upstreamHeaders, f.service.responseHeaderFilter)
	}
	if f.stageFirstOutput {
		stageOpenAICodexTurnState(&f.attemptHeaders, f.upstreamHeaders)
	} else {
		f.service.relayOpenAICodexTurnState(f.c, f.account, f.upstreamHeaders)
	}

	// Set SSE response headers
	f.c.Header("Content-Type", "text/event-stream")
	f.c.Header("Cache-Control", "no-cache")
	f.c.Header("Connection", "keep-alive")
	f.c.Header("X-Accel-Buffering", "no")

	// Pass through other headers
	if !f.stageFirstOutput && f.upstreamHeaders.Get("x-request-id") != "" {
		v := f.upstreamHeaders.Get("x-request-id")
		f.c.Header("x-request-id", v)
	}

	maxLine := 0
	if f.service.cfg != nil {
		maxLine = f.service.cfg.Gateway.MaxLineSize
	}
	f.clientMessageWriter = newOpenAIResponsesSSEMessageWriter(f.c.Writer, maxLine)
	f.writer = f.clientMessageWriter
	flusher, ok := f.writer.(http.Flusher)
	if !ok {
		return errors.New("streaming not supported")
	}
	f.flusher = flusher
	f.bufferedWriter = *bufio.NewWriterSize(f.writer, 4*1024)
	if f.stageFirstOutput {
		f.firstOutputStage = *newDefaultOpenAIFirstOutputStage()
	}
	return nil
}

func (f *openAIResponsesStream) closeFirstOutputStage() {
	if !f.stageFirstOutput {
		return
	}
	if err := f.firstOutputStage.Close(); err != nil {
		logger.LegacyPrintf("service.openai_gateway", "OpenAI first-output staging cleanup failed: account=%d model=%s error=%v", f.account.ID, f.originalModel, err)
	}
}

func (f *openAIResponsesStream) applyAttemptHeaders() {
	if !f.stageFirstOutput || len(f.attemptHeaders) == 0 {
		return
	}
	if f.c.Writer.Written() {
		setOpenAIStreamResponseMetadataTrailers(f.c, f.attemptHeaders)
		f.service.noteStagedOpenAICodexTurnStateCommitted(f.c, f.account, f.attemptHeaders)
		return
	}
	for key, values := range f.attemptHeaders {
		for _, value := range values {
			f.c.Writer.Header().Add(key, value)
		}
	}
	f.service.noteStagedOpenAICodexTurnStateCommitted(f.c, f.account, f.attemptHeaders)
	// These headers describe this gateway's SSE stream and are stable across
	// account attempts. Keep them authoritative over upstream values.
	f.c.Header("Content-Type", "text/event-stream")
	f.c.Header("Cache-Control", "no-cache")
	f.c.Header("Connection", "keep-alive")
	f.c.Header("X-Accel-Buffering", "no")
}

func (f *openAIResponsesStream) writePendingString(value string) (int, error) {
	if f.stagingFirstOutput() {
		return f.firstOutputStage.WriteString(value)
	}
	return f.bufferedWriter.WriteString(value)
}

func (f *openAIResponsesStream) pendingBytes() int64 {
	if f.stagingFirstOutput() {
		return f.firstOutputStage.Buffered()
	}
	return int64(f.bufferedWriter.Buffered())
}

func (f *openAIResponsesStream) flushBuffered() error {
	if f.stagingFirstOutput() {
		if err := f.firstOutputStage.CommitTo(f.writer); err != nil {
			return err
		}
	} else {
		if err := f.bufferedWriter.Flush(); err != nil {
			return err
		}
	}
	if f.finishingOutput {
		if err := f.clientMessageWriter.Finish(); err != nil {
			return err
		}
	}
	f.flusher.Flush()
	return nil
}

func (f *openAIResponsesStream) handlePendingWriteError(err error) {
	if f.stagingFirstOutput() {
		message := "OpenAI first-output staging failed"
		if errors.Is(err, errOpenAIFirstOutputStageLimit) {
			message = "OpenAI first-output staging limit exceeded"
		}
		logger.LegacyPrintf("service.openai_gateway", "%s: account=%d model=%s error=%v", message, f.account.ID, f.originalModel, err)
		failoverErr := f.service.newOpenAIStreamFailoverError(f.c, f.account, false, f.upstreamRequestID, nil, message)
		failoverErr.SafeToFailoverAfterWrite = true
		f.earlyErr = failoverErr
		_ = f.upstreamBody.Close()
		return
	}
	f.clientDisconnected = true
	logger.LegacyPrintf("service.openai_gateway", "Client disconnected during streaming, continuing to drain upstream for billing")
}

func (f *openAIResponsesStream) completeGuardedEvent(queueDrained bool) {
	completedCommitEvent := f.event.completesFirstOutput
	completedVisibleEvent := f.event.startsVisibleOutput
	completedTTFTEvent := f.event.startsTTFT
	completedLocalFirstEventTTFT := f.event.startsLocalFirstEventTTFT
	completedControlOutput := f.event.completesControlOutput
	shouldFlush := f.event.shouldFlush || (queueDrained && f.clientOutputStarted)
	f.event.inProgress = false
	pendingBeforeFlush := f.pendingBytes()
	if !f.clientDisconnected {
		if completedCommitEvent && !completedControlOutput {
			f.applyAttemptHeaders()
		}
		if shouldFlush {
			if err := f.flushBuffered(); err != nil {
				f.clientDisconnected = true
				logger.LegacyPrintf("service.openai_gateway", "Client disconnected during streaming flush, continuing to drain upstream for billing")
			} else {
				if completedControlOutput {
					recordOpenAIStreamControlOutput(f.c, int(pendingBeforeFlush))
					recordOpenAIRequestFirstEventDelivered(f.c)
					if f.stageFirstOutput && f.firstOutputStage.closed {
						if err := f.firstOutputStage.Close(); err != nil {
							logger.LegacyPrintf("service.openai_gateway", "OpenAI control-output staging cleanup failed: account=%d model=%s error=%v", f.account.ID, f.originalModel, err)
						}
						f.firstOutputStage = *newDefaultOpenAIFirstOutputStage()
					}
				} else {
					recordOpenAIStreamSemanticOutput(f.c, int(pendingBeforeFlush))
					f.clientOutputStarted = true
				}
				f.lastDownstreamWriteAt = time.Now()
			}
		}
	}
	if completedCommitEvent && !completedControlOutput && !f.firstOutputProgressObserved {
		f.scanGuard.Store(false)
		f.firstOutputProgressObserved = true
		f.stopFirstOutputTimer()
	}
	if completedVisibleEvent {
		f.visibleOutputObserved = true
	}
	if completedTTFTEvent {
		ms := int(time.Since(f.startTime).Milliseconds())
		if completedLocalFirstEventTTFT {
			if f.localFirstEventTTFTMs == nil {
				f.localFirstEventTTFTMs = &ms
			}
		} else if f.firstTokenMs == nil {
			f.firstTokenMs = &ms
		}
	}
	f.event = openAIResponsesSSEEvent{}
}

func (f *openAIResponsesStream) stagingFirstOutput() bool {
	return f.stageFirstOutput && !f.firstOutputStage.closed
}

func (f *openAIResponsesStream) sendErrorEvent(reason string) {
	if f.errorEventSent || f.clientDisconnected {
		return
	}
	f.errorEventSent = true
	payload := `{"type":"error","sequence_number":0,"error":{"type":"upstream_error","message":` + strconv.Quote(reason) + `,"code":` + strconv.Quote(reason) + `}}`
	if err := f.flushBuffered(); err != nil {
		f.clientDisconnected = true
		return
	}
	if _, err := f.writePendingString("data: " + payload + "\n\n"); err != nil {
		f.clientDisconnected = true
		return
	}
	if err := f.flushBuffered(); err != nil {
		f.clientDisconnected = true
		return
	}
	f.clientOutputStarted = true
	f.lastDownstreamWriteAt = time.Now()
}

func (f *openAIResponsesStream) flushPending(disconnectMessage string) {
	if f.clientDisconnected || f.pendingBytes() == 0 {
		return
	}
	if err := f.flushBuffered(); err != nil {
		f.clientDisconnected = true
		logger.LegacyPrintf("service.openai_gateway", "%s", disconnectMessage)
		return
	}
	f.clientOutputStarted = true
	f.lastDownstreamWriteAt = time.Now()
}

func (f *openAIResponsesStream) resultWithUsage() *openaiStreamingResult {
	if f.localFirstEventTTFTMs != nil && f.successfulTerminalEvent {
		f.firstTokenMs = f.localFirstEventTTFTMs
	}
	return &openaiStreamingResult{
		usage:            f.usage,
		firstTokenMs:     f.firstTokenMs,
		responseID:       f.responseID,
		imageCount:       f.imageCounter.BillableCount(),
		imageOutputSizes: f.imageCounter.Sizes(),
		searchCount:      f.searchCount,
	}
}

func (f *openAIResponsesStream) finalize() (*openaiStreamingResult, error) {
	f.finishingOutput = true
	if f.stageFirstOutput && f.event.inProgress {
		// EOF dispatches the final SSE event even without a trailing blank line.
		f.completeGuardedEvent(true)
	}
	if f.sawTerminalEvent && !f.sawFailedEvent {
		f.service.clearOpenAIProxyStreamDisconnect(f.account, f.startTime)
	}
	if !f.sawTerminalEvent && !openAIStreamClientOutputStarted(f.c, f.clientOutputStarted) && !f.event.shouldFlush && !f.sawOutputProgressEvent {
		return f.resultWithUsage(), f.service.newOpenAIStreamFailoverError(
			f.c,
			f.account,
			false,
			f.upstreamRequestID,
			nil,
			"OpenAI stream ended before a terminal event",
		)
	}
	f.flushPending("Client disconnected during final flush, returning collected usage")
	if !f.sawTerminalEvent {
		if openAIStreamClientOutputStarted(f.c, f.clientOutputStarted) && !f.clientDisconnected {
			f.service.recordOpenAIProxyStreamDisconnect(f.account, errors.New("stream ended before terminal event"), f.upstreamRequestID, f.startTime)
			writeOpenAIResponsesStreamReadFailure(f.c, ErrOpenAIUpstreamStreamTruncated)
		}
		return f.resultWithUsage(), fmt.Errorf("stream usage incomplete: missing terminal event")
	}
	if f.sawFailedEvent {
		return f.resultWithUsage(), fmt.Errorf("upstream response failed: %s", f.failedMessage)
	}
	return f.resultWithUsage(), nil
}

func (f *openAIResponsesStream) handleScanErr(scanErr error) (*openaiStreamingResult, error, bool) {
	if errors.Is(scanErr, errOpenAISSEPanic) {
		return f.resultWithUsage(), errOpenAISSEPanic, true
	}
	if scanErr == nil {
		return nil, nil, false
	}
	f.finishingOutput = true
	if errors.Is(scanErr, errOpenAIFirstOutputScannerLimit) && !f.firstOutputProgressObserved {
		logger.LegacyPrintf("service.openai_gateway", "SSE token exceeded guarded first-output limit: account=%d limit=%d error=%v", f.account.ID, openAIFirstOutputStageMaxBytes+openAIFirstOutputScannerFramingAllowance, scanErr)
		failoverErr := f.service.newOpenAIStreamFailoverError(
			f.c, f.account, false, f.upstreamRequestID, nil,
			"OpenAI SSE line exceeds guarded first-output limit",
		)
		failoverErr.SafeToFailoverAfterWrite = true
		return f.resultWithUsage(), failoverErr, true
	}
	if errors.Is(scanErr, bufio.ErrTooLong) && f.stageFirstOutput && !f.firstOutputProgressObserved {
		logger.LegacyPrintf("service.openai_gateway", "SSE line too long before first output: account=%d max_size=%d error=%v", f.account.ID, f.maxLineSize, scanErr)
		failoverErr := f.service.newOpenAIStreamFailoverError(
			f.c, f.account, false, f.upstreamRequestID, nil,
			"OpenAI SSE line exceeds guarded first-output limit",
		)
		failoverErr.SafeToFailoverAfterWrite = true
		return f.resultWithUsage(), failoverErr, true
	}
	if f.sawTerminalEvent {
		if !f.sawFailedEvent {
			f.service.clearOpenAIProxyStreamDisconnect(f.account, f.startTime)
			logger.LegacyPrintf("service.openai_gateway", "Upstream scan ended after terminal event: %v", scanErr)
		}
		result, err := f.finalize()
		return result, err, true
	}
	// 客户端断开/取消请求时，上游读取往往会返回 context canceled。
	// /v1/responses 的 SSE 事件必须符合 OpenAI 协议；这里不注入自定义 error event，避免下游 SDK 解析失败。
	if errors.Is(scanErr, context.Canceled) ||
		(errors.Is(scanErr, context.DeadlineExceeded) &&
			(f.ctx.Err() != nil || openAIStreamClientOutputStarted(f.c, f.clientOutputStarted) || f.event.shouldFlush || f.sawOutputProgressEvent)) {
		if f.event.shouldFlush {
			f.flushPending("Client disconnected during canceled stream flush, returning collected usage")
		}
		return f.resultWithUsage(), fmt.Errorf("stream usage incomplete: %w", scanErr), true
	}
	if errors.Is(scanErr, bufio.ErrTooLong) {
		logger.LegacyPrintf("service.openai_gateway", "SSE line too long: account=%d max_size=%d error=%v", f.account.ID, f.maxLineSize, scanErr)
		f.sendErrorEvent("response_too_large")
		return f.resultWithUsage(), scanErr, true
	}
	if !openAIStreamClientOutputStarted(f.c, f.clientOutputStarted) && !f.event.shouldFlush && !f.sawOutputProgressEvent {
		msg := "OpenAI stream disconnected before completion"
		if errText := strings.TrimSpace(scanErr.Error()); errText != "" {
			msg += ": " + errText
		}
		// req/v3's experimental client used to impose a 120-second total
		// timeout on the whole HTTP exchange. A body-read timeout with a
		// live parent request is an upstream transport failure, not a client
		// disconnect. Retry it only when the immutable request passed the
		// replay-safety gate; the outer handler/bridge owns the bounded
		// same-account and account failover budgets.
		if (f.ctx == nil || f.ctx.Err() == nil) &&
			isOpenAITransportTimeout(scanErr) &&
			!accounttransport.IsOpenAIStreamResponseHeaderTimeout(scanErr) &&
			openAIStreamReplaySafe(f.c) {
			markOpenAITransportTimeoutPending(f.c)
			return f.resultWithUsage(), f.service.newRetryableOpenAIStreamFailoverError(f.c, f.account, false, f.upstreamRequestID, nil, msg), true
		}
		return f.resultWithUsage(), f.service.newOpenAIStreamFailoverError(f.c, f.account, false, f.upstreamRequestID, nil, msg), true
	}
	// 客户端已断开时，上游出错仅影响体验，不影响计费；返回已收集 usage
	if f.clientDisconnected {
		return f.resultWithUsage(), fmt.Errorf("stream usage incomplete after disconnect: %w", scanErr), true
	}
	f.service.recordOpenAIProxyStreamDisconnect(f.account, scanErr, f.upstreamRequestID, f.startTime)
	if !f.sawFailedEvent {
		f.service.recordOpenAIStreamReadErrorAfterOutput(f.c, f.account, false, f.upstreamRequestID, scanErr)
	}
	if f.stageFirstOutput && f.event.inProgress {
		f.completeGuardedEvent(true)
	} else {
		f.flushPending("Client disconnected during failed stream flush, returning collected usage")
	}
	if f.clientDisconnected {
		return f.resultWithUsage(), fmt.Errorf("stream usage incomplete after disconnect: %w", scanErr), true
	}
	writeOpenAIResponsesStreamReadFailure(f.c, scanErr)
	return f.resultWithUsage(), fmt.Errorf("stream read error: %w", scanErr), true
}
