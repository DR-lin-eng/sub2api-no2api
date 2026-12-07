package gateway

import (
	"context"
	"fmt"
	"runtime/debug"
	"sync/atomic"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"golang.org/x/sync/semaphore"
)

const openAIStreamScanQueueByteLimit int64 = appbilling.OpenAIStreamPreOutputBufferLimit

func (f *openAIResponsesStream) readResponse() (result *openaiStreamingResult, err error) {
	defer func() {
		if recover() != nil {
			logger.LegacyPrintf("service.openai_gateway", "OpenAI synchronous SSE reader panic: model=%s\n%s", f.originalModel, debug.Stack())
			result, err = f.resultWithUsage(), errOpenAISSEPanic
		}
	}()
	f.maxLineSize = appbilling.DefaultMaxLineSize
	if f.service.cfg != nil && f.service.cfg.Gateway.MaxLineSize > 0 {
		f.maxLineSize = f.service.cfg.Gateway.MaxLineSize
	}
	var scanGuard atomic.Bool
	scanGuard.Store(f.stageFirstOutput)
	f.scanGuard = &scanGuard
	scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(f.upstreamBody, f.maxLineSize)
	if f.stageFirstOutput {
		scanner.Split(openAIFirstOutputDynamicScanLines(f.scanGuard))
	}
	documentScanner := newOpenAISSEJSONDocumentScanner(scanner)

	streamInterval := time.Duration(0)
	if f.service.cfg != nil && f.service.cfg.Gateway.StreamDataIntervalTimeout > 0 {
		streamInterval = time.Duration(f.service.cfg.Gateway.StreamDataIntervalTimeout) * time.Second
	}
	keepaliveInterval := f.service.openAIStreamKeepaliveIntervalWithContext(f.ctx)
	// The synchronous path uses no channel or goroutine.
	if streamInterval <= 0 && keepaliveInterval <= 0 && f.firstOutputTimeout <= 0 {
		f.lastDownstreamWriteAt = openAIStreamLastWriteAt(f.c)
		defer gatewayprotocol.PutSSEScannerBuf64K(scanBuf)
		return f.scanResponse(documentScanner)
	}
	return f.scanResponseWithTimers(documentScanner, scanBuf, streamInterval, keepaliveInterval)
}

func (f *openAIResponsesStream) scanResponse(documentScanner *openAISSEJSONDocumentScanner) (*openaiStreamingResult, error) {
	for documentScanner.Scan() {
		f.processLine(documentScanner.Text(), true, documentScanner.DataValid())
		if f.earlyErr != nil {
			return f.resultWithUsage(), f.earlyErr
		}
		if (f.sawResponseFailedEvent || f.successfulTerminalEvent) && documentScanner.Text() == "" {
			// The terminal event already carries usage; relays may hold the
			// connection open long after it, so do not wait for transport EOF.
			_ = f.upstreamBody.Close()
			return f.finalize()
		}
	}
	if result, err, done := f.handleScanErr(documentScanner.Err()); done {
		return result, err
	}
	return f.finalize()
}

func (f *openAIResponsesStream) scanResponseWithTimers(documentScanner *openAISSEJSONDocumentScanner, scanBuf *gatewayprotocol.SseScannerBuf64K, streamInterval, keepaliveInterval time.Duration) (*openaiStreamingResult, error) {
	// 仅监控上游数据间隔超时，不被下游写入阻塞影响
	var intervalTimer *time.Timer
	if streamInterval > 0 {
		intervalTimer = time.NewTimer(streamInterval)
		defer intervalTimer.Stop()
	}
	var intervalCh <-chan time.Time
	if intervalTimer != nil {
		intervalCh = intervalTimer.C
	}
	// 下游 keepalive 仅用于防止代理空闲断开
	var keepaliveTimer *time.Timer
	if keepaliveInterval > 0 {
		keepaliveTimer = time.NewTimer(openAIStreamKeepaliveDelay(f.c, keepaliveInterval))
		defer keepaliveTimer.Stop()
	}
	var keepaliveCh <-chan time.Time
	if keepaliveTimer != nil {
		keepaliveCh = keepaliveTimer.C
	}
	if f.firstOutputTimeout > 0 {
		remaining := time.Until(f.startTime.Add(f.firstOutputTimeout))
		if remaining <= 0 {
			remaining = time.Nanosecond
		}
		f.firstOutputTimer = time.NewTimer(remaining)
		f.firstOutputCh = f.firstOutputTimer.C
		defer f.firstOutputTimer.Stop()
	}

	f.lastDownstreamWriteAt = openAIStreamLastWriteAt(f.c)
	scanGuard := f.scanGuard

	type scanEvent struct {
		line      string
		err       error
		processed chan struct{}
		weight    int64
		dataValid bool
	}
	// 独立 goroutine 读取上游，避免读取阻塞影响 keepalive/超时处理。
	// Guard 模式逐事件确认；普通流保留 16 槽排空语义。两种模式都受
	// 字节预算限制，避免多条大 SSE 行同时驻留。
	queueBudget := semaphore.NewWeighted(openAIStreamScanQueueByteLimit)
	sendEvent := func(scanCtx context.Context, events chan<- scanEvent, ev scanEvent) bool {
		if scanGuard.Load() {
			ev.processed = make(chan struct{})
		}
		ev.weight = int64(len(ev.line))
		if ev.weight <= 0 {
			ev.weight = 1
		}
		if ev.weight > openAIStreamScanQueueByteLimit {
			ev.weight = openAIStreamScanQueueByteLimit
		}
		if err := queueBudget.Acquire(scanCtx, ev.weight); err != nil {
			return false
		}
		select {
		case events <- ev:
		case <-scanCtx.Done():
			queueBudget.Release(ev.weight)
			return false
		}
		if ev.processed == nil {
			return true
		}
		select {
		case <-ev.processed:
			return true
		case <-scanCtx.Done():
			return false
		}
	}
	finishEvent := func(ev scanEvent) {
		if ev.processed != nil {
			close(ev.processed)
		}
		queueBudget.Release(ev.weight)
	}
	pump := gatewayprotocol.StartSSEStreamPump(gatewayprotocol.SseStreamPumpConfig[*openAISSEJSONDocumentScanner, scanEvent]{
		Source:        documentScanner,
		ScanBuf:       scanBuf,
		QueueSize:     openAIFirstOutputEventQueueSize(f.guardFirstOutput),
		TrackReadTime: streamInterval > 0,
		Event: func(src *openAISSEJSONDocumentScanner) scanEvent {
			return scanEvent{line: src.Text(), dataValid: src.DataValid()}
		},
		ErrEvent: func(err error) scanEvent { return scanEvent{err: err} },
		Send:     sendEvent,
	})
	defer pump.Stop()
	events := pump.Events()

	for {
		select {
		case ev, ok := <-events:
			if !ok {
				if f.stageFirstOutput && f.event.inProgress {
					// EOF dispatches the final SSE event even without a trailing blank
					// line. Do not synthesize extra bytes on the downstream wire.
					f.completeGuardedEvent(true)
				}
				return f.finalize()
			}
			if result, err, done := f.handleScanErr(ev.err); done {
				finishEvent(ev)
				return result, err
			}
			f.processLine(ev.line, len(events) == 0, ev.dataValid)
			finishEvent(ev)
			if f.earlyErr != nil {
				return f.resultWithUsage(), f.earlyErr
			}
			if (f.sawResponseFailedEvent || f.successfulTerminalEvent) && ev.line == "" {
				// Finish at the terminal event boundary, not at transport EOF.
				_ = f.upstreamBody.Close()
				return f.finalize()
			}

		case <-intervalCh:
			lastRead := time.Unix(0, pump.LastReadAt())
			if remaining := streamInterval - time.Since(lastRead); remaining > 0 {
				intervalTimer.Reset(remaining)
				continue
			}
			if f.clientDisconnected {
				return f.resultWithUsage(), fmt.Errorf("stream usage incomplete after timeout")
			}
			logger.LegacyPrintf("service.openai_gateway", "Stream data interval timeout: account=%d model=%s interval=%s", f.account.ID, f.originalModel, streamInterval)
			// 处理流超时，可能标记账户为临时不可调度或错误状态
			if f.service.rateLimitService != nil {
				f.service.rateLimitService.HandleStreamTimeout(f.ctx, f.account, f.originalModel)
			}
			if (f.stageFirstOutput || openAIStreamControlOnlyOutputCommitted(f.c)) &&
				!openAIStreamClientOutputStarted(f.c, f.clientOutputStarted) && !f.event.shouldFlush && !f.sawOutputProgressEvent {
				_ = f.upstreamBody.Close()
				failoverErr := f.service.newOpenAIStreamFailoverError(f.c, f.account, false, f.upstreamRequestID, nil, "OpenAI stream timed out before semantic output", f.upstreamHeaders)
				// Reuse the first-output switch budget even when only keepalives were committed.
				failoverErr.SafeToFailoverAfterWrite = true
				return f.resultWithUsage(), failoverErr
			}
			f.sendErrorEvent("stream_timeout")
			return f.resultWithUsage(), fmt.Errorf("stream data interval timeout")

		case <-f.firstOutputCh:
			if f.firstOutputProgressObserved {
				f.stopFirstOutputTimer()
				continue
			}
			_ = f.upstreamBody.Close()
			for ev := range events {
				finishEvent(ev)
			}
			return f.resultWithUsage(), f.service.newOpenAIFirstOutputTimeoutError(
				f.ctx, f.c, f.account, f.startTime, f.originalModel, f.reasoningEffort,
				f.firstOutputTimeout, "semantic_output", f.upstreamHeaders,
			)

		case <-keepaliveCh:
			keepaliveTimer.Reset(keepaliveInterval)
			if f.clientDisconnected {
				continue
			}
			if f.event.inProgress && (!f.stagingFirstOutput() || f.event.startsClientOutput || f.sawOutputProgressEvent) {
				continue
			}
			if time.Since(f.lastDownstreamWriteAt) < keepaliveInterval {
				continue
			}
			if f.stageFirstOutput {
				// Bypass attempt-local buffered frames. Stable SSE headers may already be
				// committed here; account metadata is delivered later as declared trailers.
				n, err := f.writer.Write([]byte(":\n\n"))
				recordOpenAIStreamKeepaliveBytes(f.c, n)
				if err != nil {
					f.clientDisconnected = true
					logger.LegacyPrintf("service.openai_gateway", "Client disconnected during streaming, continuing to drain upstream for billing")
					continue
				}
				f.flusher.Flush()
				f.lastDownstreamWriteAt = time.Now()
				continue
			}
			if _, err := f.writePendingString(":\n\n"); err != nil {
				f.clientDisconnected = true
				logger.LegacyPrintf("service.openai_gateway", "Client disconnected during streaming, continuing to drain upstream for billing")
				continue
			}
			if err := f.flushBuffered(); err != nil {
				f.clientDisconnected = true
				logger.LegacyPrintf("service.openai_gateway", "Client disconnected during keepalive flush, continuing to drain upstream for billing")
			} else {
				f.lastDownstreamWriteAt = time.Now()
			}
		}
	}
}

func (f *openAIResponsesStream) stopFirstOutputTimer() {
	if f.firstOutputTimer == nil {
		return
	}
	if !f.firstOutputTimer.Stop() {
		select {
		case <-f.firstOutputTimer.C:
		default:
		}
	}
	f.firstOutputTimer = nil
	f.firstOutputCh = nil
}
