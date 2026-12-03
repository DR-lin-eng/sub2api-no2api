package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaitiming"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"
)

// openAIWSResponseRelay owns the observations and delivery state of the single response
// carried by the lease, including the buffered preamble and bounded disconnect drain.
type openAIWSResponseRelay struct {
	*openAIWSForwardAttempt
	lease               *openAIWSConnLease
	cleanExit           bool
	firstOutputDeadline time.Time
	firstOutputComplete bool

	flusher                      http.Flusher
	clientCanceledAt             func() time.Time
	clientDisconnected           bool
	disconnectDrainStartedAt     time.Time
	wroteDownstream              bool
	streamOutputStarted          bool
	flushBatchSize               int
	flushInterval                time.Duration
	pendingFlushEvents           int
	lastFlushAt                  time.Time
	bufferedStreamEvents         [][]byte
	bufferedStreamEventBytes     int
	bufferedRateLimitsEventBytes int
	bufferedEventCount           int
	flushedBufferedEventCount    int

	usage                 *OpenAIUsage
	imageCounter          *openAIImageOutputCounter
	nonStreamResponse     *openAIWSNonStreamingResponse
	modelObserver         upstreamResponseModelObserver
	timing                openaitiming.Collector
	needModelReplace      bool
	mappedModelBytes      []byte
	responseID            string
	responseTurnState     string
	firstTokenMs          *int
	localFirstEventTTFTMs *int
	eventCount            int
	tokenEventCount       int
	terminalEventCount    int
	firstEventType        string
	lastEventType         string
	upstreamTerminalEvent string
}

func (r *openAIWSResponseRelay) run(reqBody map[string]any) (*OpenAIForwardResult, error) {
	r.firstOutputDeadline = r.startTime.Add(r.firstOutputTimeout)
	r.usage = &OpenAIUsage{}
	r.imageCounter = newOpenAIImageOutputCounter()
	if !r.stream {
		r.nonStreamResponse = newOpenAIWSNonStreamingResponse(r.service.cfg)
	}
	r.needModelReplace = r.originalModel != r.mappedModel
	if r.needModelReplace && r.mappedModel != "" {
		r.mappedModelBytes = []byte(r.mappedModel)
	}
	r.bufferedStreamEvents = make([][]byte, 0, 4)
	if r.stream {
		if r.service.responseHeaderFilter != nil {
			responseheaders.WriteFilteredHeaders(r.c.Writer.Header(), http.Header{}, r.service.responseHeaderFilter)
		}
		r.c.Header("Content-Type", "text/event-stream")
		r.c.Header("Cache-Control", "no-cache")
		r.c.Header("Connection", "keep-alive")
		r.c.Header("X-Accel-Buffering", "no")
		f, ok := r.c.Writer.(http.Flusher)
		if !ok {
			r.lease.MarkBroken()
			return nil, wrapOpenAIWSFallback("streaming_not_supported", errors.New("streaming not supported"))
		}
		r.flusher = f
	}
	// Upstream reads do not end on client cancellation: the pooled reader aborts
	// the socket when its context ends, which would lose the terminal usage. The
	// drain, including a read in flight when the client leaves, is bounded by
	// one read timeout from the moment of cancellation.
	upstreamReadCtx, clientCanceledAt, releaseUpstreamReadCtx := openAIWSDetachedReadContext(r.ctx, r.service.openAIWSReadTimeout())
	defer releaseUpstreamReadCtx()

	r.clientCanceledAt = clientCanceledAt
	r.flushBatchSize = r.service.openAIWSEventFlushBatchSize()
	r.flushInterval = r.service.openAIWSEventFlushInterval()
	r.lastFlushAt = time.Now()
	if err := r.readEvents(upstreamReadCtx); err != nil {
		return nil, err
	}
	return r.finish(reqBody)
}

func (r *openAIWSResponseRelay) clientRequestCanceled() bool {
	return r.ctx != nil && errors.Is(r.ctx.Err(), context.Canceled)
}

func (r *openAIWSResponseRelay) markClientDisconnected(cause string) {
	if r.clientDisconnected {
		return
	}
	r.clientDisconnected = true
	r.disconnectDrainStartedAt = time.Now()
	if canceledAt := r.clientCanceledAt(); !canceledAt.IsZero() && canceledAt.Before(r.disconnectDrainStartedAt) {
		r.disconnectDrainStartedAt = canceledAt
	}
	logOpenAIWSModeInfo(
		"client_disconnected account_id=%d conn_id=%s cause=%s events=%d token_events=%d",
		r.account.ID,
		truncateOpenAIWSLogValue(r.connID, openAIWSIDValueMaxLen),
		cause,
		r.eventCount,
		r.tokenEventCount,
	)
}

func (r *openAIWSResponseRelay) readEvents(upstreamReadCtx context.Context) error {
	readTimeout := r.service.openAIWSReadTimeout()
	var pendingJSONDocuments [][]byte
	parentCtx := r.ctx
readLoop:
	for {
		if r.clientRequestCanceled() {
			r.markClientDisconnected("request_context_canceled")
		}
		var message []byte
		var readErr error
		messageValid := false
		if len(pendingJSONDocuments) > 0 {
			message = pendingJSONDocuments[0]
			pendingJSONDocuments = pendingJSONDocuments[1:]
			// Queued documents were decoded and validated by the classifier.
			messageValid = true
		} else {
			readCtx := upstreamReadCtx
			currentReadTimeout := readTimeout
			if r.clientDisconnected && !r.disconnectDrainStartedAt.IsZero() {
				remaining := readTimeout - time.Since(r.disconnectDrainStartedAt)
				if remaining <= 0 {
					r.lease.MarkBroken()
					break readLoop
				}
				currentReadTimeout = min(currentReadTimeout, remaining)
			}
			var cancelRead context.CancelFunc
			var firstOutputTimer *time.Timer
			if r.firstOutputTimeout > 0 && !r.firstOutputComplete && !r.clientDisconnected {
				remaining := time.Until(r.firstOutputDeadline)
				if remaining <= 0 {
					readErr = context.DeadlineExceeded
				} else {
					// A client that disconnects during this read switches the turn to
					// usage drain, so the first-output deadline must not cancel the read
					// (canceling closes the upstream socket before terminal usage).
					readCtx, cancelRead = context.WithCancel(readCtx)
					firstOutputTimer = time.AfterFunc(remaining, func() {
						if parentCtx == nil || !errors.Is(parentCtx.Err(), context.Canceled) {
							cancelRead()
						}
					})
				}
			}
			if readErr == nil {
				message, readErr = r.lease.ReadMessageWithContextTimeout(readCtx, currentReadTimeout)
			}
			if firstOutputTimer != nil {
				firstOutputTimer.Stop()
			}
			if cancelRead != nil {
				cancelRead()
			}
			if readErr != nil && r.firstOutputTimeout > 0 && !r.firstOutputComplete && r.ctx.Err() == nil && !time.Now().Before(r.firstOutputDeadline) {
				r.lease.MarkBroken()
				return r.service.newOpenAIFirstOutputTimeoutError(
					r.ctx, r.c, r.account, r.startTime, r.originalModel, r.reasoningEffort,
					r.firstOutputTimeout, "websocket_semantic_output", r.lease.HandshakeHeaders(),
				)
			}
			if readErr == nil {
				documents, repaired, valid := prepareOpenAIWSJSONDocuments(message)
				messageValid = valid
				if repaired {
					logOpenAIWSModeInfo(
						"concatenated_json_repaired account_id=%d conn_id=%s documents=%d bytes=%d",
						r.account.ID,
						truncateOpenAIWSLogValue(r.connID, openAIWSIDValueMaxLen),
						len(documents),
						len(message),
					)
					message = documents[0]
					pendingJSONDocuments = append(pendingJSONDocuments, documents[1:]...)
					messageValid = true
				}
			}
		}
		if r.clientRequestCanceled() {
			r.markClientDisconnected("request_context_canceled")
		}
		if readErr == nil && !messageValid {
			eventType, _, _ := parseOpenAIWSEventEnvelope(message)
			if eventType == "" {
				eventType = "unknown"
			}
			r.lease.MarkBroken()
			logOpenAIWSModeInfo(
				"invalid_event_json account_id=%d conn_id=%s event_type=%s bytes=%d wrote_downstream=%v",
				r.account.ID,
				truncateOpenAIWSLogValue(r.connID, openAIWSIDValueMaxLen),
				truncateOpenAIWSLogValue(eventType, openAIWSLogValueMaxLen),
				len(message),
				r.wroteDownstream,
			)
			if !r.wroteDownstream {
				return wrapOpenAIWSFallback("invalid_event_json", errors.New("upstream websocket returned malformed Responses event JSON"))
			}
			return errors.New("upstream websocket returned malformed Responses event JSON after downstream output")
		}
		if readErr != nil {
			r.lease.MarkBroken()
			closeStatus, closeReason := summarizeOpenAIWSReadCloseError(readErr)
			logOpenAIWSModeInfo(
				"read_fail account_id=%d conn_id=%s wrote_downstream=%v close_status=%s close_reason=%s cause=%s events=%d token_events=%d terminal_events=%d buffered_pending=%d buffered_flushed=%d first_event=%s last_event=%s",
				r.account.ID,
				r.connID,
				r.wroteDownstream,
				closeStatus,
				closeReason,
				truncateOpenAIWSLogValue(readErr.Error(), openAIWSLogValueMaxLen),
				r.eventCount,
				r.tokenEventCount,
				r.terminalEventCount,
				len(r.bufferedStreamEvents),
				r.flushedBufferedEventCount,
				truncateOpenAIWSLogValue(r.firstEventType, openAIWSLogValueMaxLen),
				truncateOpenAIWSLogValue(r.lastEventType, openAIWSLogValueMaxLen),
			)
			if r.clientDisconnected {
				break
			}
			if !r.wroteDownstream {
				reason := classifyOpenAIWSReadFallbackReason(readErr)
				if r.prewarmContinuation && reason == "read_event" && r.ctx.Err() == nil {
					reason = openAIWSPrewarmContinuationClosedReason
				}
				return wrapOpenAIWSFallback(reason, readErr)
			}
			setOpsUpstreamError(r.c, 0, sanitizeUpstreamErrorMessage(readErr.Error()), "")
			return fmt.Errorf("openai ws read event: %w", readErr)
		}

		terminal, err := r.acceptEvent(message)
		if err != nil {
			return err
		}
		if terminal {
			// A terminal event must be the final JSON document in its WS message.
			r.cleanExit = len(pendingJSONDocuments) == 0
			break
		}
	}
	return nil
}

// openAIWSDetachedReadContext keeps the request deadline but drops client
// cancellation for upstream WS reads. Once ctx is canceled, the returned
// context ends after drainBudget, and the cancellation time is reported.
func openAIWSDetachedReadContext(ctx context.Context, drainBudget time.Duration) (context.Context, func() time.Time, func()) {
	if ctx == nil {
		return context.Background(), func() time.Time { return time.Time{} }, func() {}
	}
	detached := context.WithoutCancel(ctx)
	var readCtx context.Context
	var cancelRead context.CancelFunc
	if deadline, ok := ctx.Deadline(); ok {
		readCtx, cancelRead = context.WithDeadline(detached, deadline)
	} else {
		readCtx, cancelRead = context.WithCancel(detached)
	}
	var canceledAtNano atomic.Int64
	var timerMu sync.Mutex
	var drainTimer *time.Timer
	stopAfter := context.AfterFunc(ctx, func() {
		canceledAtNano.Store(time.Now().UnixNano())
		if drainBudget <= 0 {
			return
		}
		timerMu.Lock()
		drainTimer = time.AfterFunc(drainBudget, cancelRead)
		timerMu.Unlock()
	})
	canceledAt := func() time.Time {
		if n := canceledAtNano.Load(); n != 0 {
			return time.Unix(0, n)
		}
		return time.Time{}
	}
	release := func() {
		stopAfter()
		timerMu.Lock()
		if drainTimer != nil {
			drainTimer.Stop()
		}
		timerMu.Unlock()
		cancelRead()
	}
	return readCtx, canceledAt, release
}
