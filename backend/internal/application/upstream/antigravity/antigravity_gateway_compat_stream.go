package antigravity

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"

	"github.com/gin-gonic/gin"
)

type antigravityCompatStreamAdapter interface {
	Emit(*apicompat.AnthropicStreamEvent, *gatewayprotocol.AntigravityClientWriter)
	Finalize(*gatewayprotocol.AntigravityClientWriter)
	WriteError(*gatewayprotocol.AntigravityClientWriter, string)
}

type antigravityChatStreamAdapter struct {
	anthropicState *apicompat.AnthropicEventToResponsesState
	chatState      *apicompat.ResponsesEventToChatState
}

func newAntigravityChatStreamAdapter(model string, includeUsage bool) *antigravityChatStreamAdapter {
	anthropicState := apicompat.NewAnthropicEventToResponsesState()
	anthropicState.Model = model
	chatState := apicompat.NewResponsesEventToChatState()
	chatState.Model = model
	chatState.IncludeUsage = includeUsage
	return &antigravityChatStreamAdapter{
		anthropicState: anthropicState,
		chatState:      chatState,
	}
}

func (a *antigravityChatStreamAdapter) Emit(event *apicompat.AnthropicStreamEvent, writer *gatewayprotocol.AntigravityClientWriter) {
	for _, responseEvent := range apicompat.AnthropicEventToResponsesEvents(event, a.anthropicState) {
		a.emitResponseEvent(&responseEvent, writer)
	}
}

func (a *antigravityChatStreamAdapter) Finalize(writer *gatewayprotocol.AntigravityClientWriter) {
	for _, responseEvent := range apicompat.FinalizeAnthropicResponsesStream(a.anthropicState) {
		a.emitResponseEvent(&responseEvent, writer)
	}
	for _, chunk := range apicompat.FinalizeResponsesChatStream(a.chatState) {
		if data, err := apicompat.ChatChunkToSSE(chunk); err == nil {
			writer.Write([]byte(data))
		}
	}
	writer.Write([]byte("data: [DONE]\n\n"))
}

func (a *antigravityChatStreamAdapter) WriteError(writer *gatewayprotocol.AntigravityClientWriter, reason string) {
	writer.Fprintf("data: {\"error\":{\"message\":%q,\"type\":\"upstream_error\"}}\n\n", reason)
}

func (a *antigravityChatStreamAdapter) emitResponseEvent(event *apicompat.ResponsesStreamEvent, writer *gatewayprotocol.AntigravityClientWriter) {
	for _, chunk := range apicompat.ResponsesEventToChatChunks(event, a.chatState) {
		if data, err := apicompat.ChatChunkToSSE(chunk); err == nil {
			writer.Write([]byte(data))
		}
	}
}

type antigravityResponsesStreamAdapter struct {
	anthropicState *apicompat.AnthropicEventToResponsesState
}

func newAntigravityResponsesStreamAdapter(model string) *antigravityResponsesStreamAdapter {
	state := apicompat.NewAnthropicEventToResponsesState()
	state.Model = model
	return &antigravityResponsesStreamAdapter{anthropicState: state}
}

func (a *antigravityResponsesStreamAdapter) Emit(event *apicompat.AnthropicStreamEvent, writer *gatewayprotocol.AntigravityClientWriter) {
	for _, responseEvent := range apicompat.AnthropicEventToResponsesEvents(event, a.anthropicState) {
		a.emitResponseEvent(responseEvent, writer)
	}
}

func (a *antigravityResponsesStreamAdapter) Finalize(writer *gatewayprotocol.AntigravityClientWriter) {
	for _, responseEvent := range apicompat.FinalizeAnthropicResponsesStream(a.anthropicState) {
		a.emitResponseEvent(responseEvent, writer)
	}
}

func (a *antigravityResponsesStreamAdapter) WriteError(writer *gatewayprotocol.AntigravityClientWriter, reason string) {
	writer.Fprintf("event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"upstream_error\",\"message\":%q}}\n\n", reason)
}

func (a *antigravityResponsesStreamAdapter) emitResponseEvent(event apicompat.ResponsesStreamEvent, writer *gatewayprotocol.AntigravityClientWriter) {
	if data, err := apicompat.ResponsesEventToSSE(event); err == nil {
		writer.Write([]byte(data))
	}
}

type antigravityCompatScanEvent = gatewayprotocol.SseLineEvent

func (s *AntigravityGatewayService) handleAntigravityCompatStream(
	c *gin.Context,
	resp *http.Response,
	startTime time.Time,
	originalModel string,
	adapter antigravityCompatStreamAdapter,
	prefix string,
) (*gatewayprotocol.AntigravityStreamResult, error) {
	preContentInterval := time.Duration(0)
	if s.antigravityCompatKeepaliveInterval() > 0 {
		preContentInterval = antigravityCompatPreContentKeepaliveInterval
	}
	return s.handleAntigravityCompatStreamWithKeepaliveInterval(c, resp, startTime, originalModel, adapter, prefix, preContentInterval, antigravityCompatPreContentMaxWait)
}

const (
	antigravityCompatPreContentKeepaliveInterval = 15 * time.Second
	// Comment-only upstream streams must not hold a committed pre-content response forever.
	antigravityCompatPreContentMaxWait = 2 * time.Minute
)

// handleAntigravityCompatStreamWithKeepaliveInterval sends SSE comment pings
// while the upstream has produced no content. A ping commits HTTP 200, so later
// pre-content failures become SSE errors; interval <= 0 keeps failover-only behavior.
func (s *AntigravityGatewayService) handleAntigravityCompatStreamWithKeepaliveInterval(
	c *gin.Context,
	resp *http.Response,
	startTime time.Time,
	originalModel string,
	adapter antigravityCompatStreamAdapter,
	prefix string,
	preContentInterval time.Duration,
	preContentMaxWait time.Duration,
) (*gatewayprotocol.AntigravityStreamResult, error) {
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		return nil, errors.New("streaming not supported")
	}

	writer := gatewayprotocol.NewAntigravityClientWriter(c.Writer, flusher, prefix)
	writer.BeforeFirstWrite = func() {
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		c.Header("X-Accel-Buffering", "no")
		c.Status(http.StatusOK)
	}
	session := newAntigravityCompatStreamSession(originalModel, startTime, adapter, writer)
	session.c = c
	session.preContentKeepaliveInterval = preContentInterval
	events, stopScanner, maxLineSize := s.startAntigravityCompatScanner(resp.Body)
	defer stopScanner()

	timeout := s.antigravityCompatStreamTimeout()
	timeoutTimer, timeoutCh := newAntigravityCompatTimer(timeout)
	if timeoutTimer != nil {
		defer timeoutTimer.Stop()
	}
	keepaliveTicker, keepaliveCh := s.newAntigravityCompatKeepaliveTicker()
	if keepaliveTicker != nil {
		defer keepaliveTicker.Stop()
	}
	var preContentTimer *time.Timer
	var preContentCh, preContentDeadlineCh <-chan time.Time
	var preContentDeadline time.Time
	if preContentInterval > 0 {
		// Measure the pre-content window from the start of body streaming, not
		// the request start, so slow upstream headers do not consume the budget.
		streamStart := time.Now()
		preContentTimer = time.NewTimer(preContentInterval)
		defer preContentTimer.Stop()
		preContentCh = preContentTimer.C
		preContentDeadline = streamStart.Add(preContentMaxWait)
		deadlineTimer := time.NewTimer(time.Until(preContentDeadline))
		defer deadlineTimer.Stop()
		preContentDeadlineCh = deadlineTimer.C
	}
	waitingForContent := func() bool {
		return !session.hasMeaningfulData() && !writer.Disconnected()
	}
	preContentExpired := func(now time.Time) bool {
		return preContentInterval > 0 && waitingForContent() && !now.Before(preContentDeadline)
	}
	preContentTimeout := func() (*gatewayprotocol.AntigravityStreamResult, error) {
		if session.preContentKeepaliveSent {
			writeAntigravityCompatStreamError(c, adapter, writer, "stream_timeout")
			return session.collectResult(false), NewAntigravityCompatCommittedNoContentError("pre-content stream timeout", nil)
		}
		return nil, antigravityCompatEmptyStreamError()
	}

	for {
		select {
		case event, open := <-events:
			if preContentInterval > 0 && waitingForContent() && preContentExpired(time.Now()) {
				return preContentTimeout()
			}
			if !open {
				if waitingForContent() {
					if session.preContentKeepaliveSent {
						writeAntigravityCompatStreamError(c, adapter, writer, "empty_stream")
						return session.collectResult(false), NewAntigravityCompatCommittedNoContentError("empty Antigravity compatibility stream after keepalive", nil)
					}
					return nil, antigravityCompatEmptyStreamError()
				}
				result, finishErr := session.finish()
				if errors.Is(finishErr, errAntigravityCompatUpstreamFailed) {
					if !writer.Disconnected() {
						writeAntigravityCompatStreamError(c, adapter, writer, "upstream_invalid_output")
					}
					return result, NewAntigravityCompatCommittedNoContentError("upstream invalid output after committed stream", finishErr)
				}
				if finishErr != nil {
					return s.handleAntigravityCompatLimitError(c, session, finishErr, prefix)
				}
				return result, nil
			}
			if event.Err != nil {
				return s.handleAntigravityCompatReadError(c, session, event.Err, maxLineSize, prefix)
			}
			resetAntigravityCompatTimer(timeoutTimer, timeout)
			s.ObserveAntigravityGeminiSSELine(c, event.Line)
			if consumeErr := session.consume(event.Line); consumeErr != nil {
				return s.handleAntigravityCompatLimitError(c, session, consumeErr, prefix)
			}

		case <-timeoutCh:
			if writer.Disconnected() {
				return session.collectResult(true), nil
			}
			if !session.hasMeaningfulData() {
				return preContentTimeout()
			}
			logger.LegacyPrintf("service.antigravity_gateway", "Stream data interval timeout (%s)", prefix)
			writeAntigravityCompatStreamError(c, adapter, writer, "stream_timeout")
			return session.collectResult(false), fmt.Errorf("stream data interval timeout")

		case <-keepaliveCh:
			if session.hasMeaningfulData() && !writer.Disconnected() {
				writer.Write([]byte(": ping\n\n"))
			}

		case now := <-preContentCh:
			if preContentExpired(now) {
				return preContentTimeout()
			}
			session.writePreContentKeepalive(now)
			if waitingForContent() {
				preContentTimer.Reset(preContentInterval)
			}

		case <-preContentDeadlineCh:
			if waitingForContent() {
				return preContentTimeout()
			}
		}
	}
}

func (s *AntigravityGatewayService) handleAntigravityCompatLimitError(
	c *gin.Context,
	session *antigravityCompatStreamSession,
	err error,
	prefix string,
) (*gatewayprotocol.AntigravityStreamResult, error) {
	logger.LegacyPrintf("service.antigravity_gateway", "Compatibility stream limit exceeded (%s): %v", prefix, err)
	if session.writer.Disconnected() {
		return session.collectResult(true), nil
	}
	if !session.hasMeaningfulData() && !session.preContentKeepaliveSent {
		return nil, antigravityStreamLimitFailoverError(err)
	}
	writeAntigravityCompatStreamError(c, session.adapter, session.writer, "response_too_large")
	return nil, err
}

func (s *AntigravityGatewayService) startAntigravityCompatScanner(
	body io.Reader,
) (<-chan antigravityCompatScanEvent, func(), int) {
	maxLineSize := appbilling.DefaultMaxLineSize
	if s.settingService != nil && s.settingService.RuntimeConfig() != nil && s.settingService.RuntimeConfig().Gateway.MaxLineSize > 0 {
		maxLineSize = s.settingService.RuntimeConfig().Gateway.MaxLineSize
	}
	scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(body, maxLineSize)
	pump := gatewayprotocol.StartSSELinePump(scanner, scanBuf, false)
	return pump.Events(), pump.Stop, maxLineSize
}

func (s *AntigravityGatewayService) antigravityCompatStreamTimeout() time.Duration {
	if s.settingService == nil || s.settingService.RuntimeConfig() == nil {
		return 0
	}
	return time.Duration(s.settingService.RuntimeConfig().Gateway.StreamDataIntervalTimeout) * time.Second
}

func (s *AntigravityGatewayService) antigravityCompatKeepaliveInterval() time.Duration {
	if s.settingService == nil || s.settingService.RuntimeConfig() == nil {
		return 0
	}
	return time.Duration(s.settingService.RuntimeConfig().Gateway.StreamKeepaliveInterval) * time.Second
}

func (s *AntigravityGatewayService) newAntigravityCompatKeepaliveTicker() (*time.Ticker, <-chan time.Time) {
	interval := s.antigravityCompatKeepaliveInterval()
	if interval <= 0 {
		return nil, nil
	}
	ticker := time.NewTicker(interval)
	return ticker, ticker.C
}

func newAntigravityCompatTimer(timeout time.Duration) (*time.Timer, <-chan time.Time) {
	if timeout <= 0 {
		return nil, nil
	}
	timer := time.NewTimer(timeout)
	return timer, timer.C
}

func resetAntigravityCompatTimer(timer *time.Timer, timeout time.Duration) {
	if timer == nil {
		return
	}
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(timeout)
}

func (s *AntigravityGatewayService) handleAntigravityCompatReadError(
	c *gin.Context,
	session *antigravityCompatStreamSession,
	err error,
	maxLineSize int,
	prefix string,
) (*gatewayprotocol.AntigravityStreamResult, error) {
	if !session.hasMeaningfulData() && !session.writer.Disconnected() {
		if session.preContentKeepaliveSent {
			writeAntigravityCompatStreamError(c, session.adapter, session.writer, "stream_read_error")
			return session.collectResult(false), NewAntigravityCompatCommittedNoContentError("stream read error", err)
		}
		return nil, antigravityCompatEmptyStreamError()
	}
	if disconnect, handled := gatewayprotocol.HandleStreamReadError(err, session.writer.Disconnected(), prefix); handled {
		return session.collectResult(disconnect), nil
	}
	if errors.Is(err, bufio.ErrTooLong) {
		logger.LegacyPrintf("service.antigravity_gateway", "SSE line too long (%s): max_size=%d error=%v", prefix, maxLineSize, err)
		writeAntigravityCompatStreamError(c, session.adapter, session.writer, "response_too_large")
		return session.result(false), err
	}
	writeAntigravityCompatStreamError(c, session.adapter, session.writer, "stream_read_error")
	return nil, fmt.Errorf("stream read error: %w", err)
}

func writeAntigravityCompatStreamError(
	c *gin.Context,
	adapter antigravityCompatStreamAdapter,
	writer *gatewayprotocol.AntigravityClientWriter,
	reason string,
) {
	adapter.WriteError(writer, reason)
	ops.MarkResponseCommitted(c)
}

func antigravityCompatEmptyStreamError() error {
	logger.LegacyPrintf("service.antigravity_gateway", "Empty Antigravity compatibility stream, triggering failover")
	return &domain.UpstreamFailoverError{
		StatusCode:             http.StatusBadGateway,
		ResponseBody:           []byte(`{"error":"empty stream response from upstream"}`),
		RetryableOnSameAccount: true,
	}
}

func (s *AntigravityGatewayService) handleChatCompletionsStreamingFromAntigravity(
	c *gin.Context,
	resp *http.Response,
	startTime time.Time,
	originalModel string,
	includeUsage bool,
) (*gatewayprotocol.AntigravityStreamResult, error) {
	return s.handleAntigravityCompatStream(
		c,
		resp,
		startTime,
		originalModel,
		newAntigravityChatStreamAdapter(originalModel, includeUsage),
		"antigravity chat completions stream",
	)
}

func (s *AntigravityGatewayService) handleResponsesStreamingFromAntigravity(
	c *gin.Context,
	resp *http.Response,
	startTime time.Time,
	originalModel string,
) (*gatewayprotocol.AntigravityStreamResult, error) {
	return s.handleAntigravityCompatStream(
		c,
		resp,
		startTime,
		originalModel,
		newAntigravityResponsesStreamAdapter(originalModel),
		"antigravity responses stream",
	)
}
