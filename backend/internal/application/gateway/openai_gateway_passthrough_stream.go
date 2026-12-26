package gateway

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

func (s *OpenAIGatewayService) handleStreamingResponsePassthrough(
	ctx context.Context,
	resp *http.Response,
	c *gin.Context,
	account *domain.Account,
	startTime time.Time,
	originalModel string,
	mappedModel string,
	reasoningEfforts ...string,
) (*openaiStreamingResultPassthrough, error) {
	s.adaptOpenAIHTTP200JSONError(resp, !isEventStreamResponse(resp.Header) && openAIHTTPToolResultRequest(c))
	beginOpenAITimingObservation(c)
	visibleOutputTTFT := s.useOpenAIVisibleOutputTTFT(ctx)
	observer := gatewayprotocol.UpstreamResponseModelObserverFromContext(c)
	if observer == nil {
		observer = gatewayprotocol.BeginUpstreamResponseModelObservation(c)
	}
	preservePreOutputForFailover := account != nil && account.Platform == domain.PlatformOpenAI
	var attemptResponseHeaders http.Header
	if preservePreOutputForFailover {
		attemptResponseHeaders = make(http.Header)
		gatewayprotocol.WriteOpenAIPassthroughResponseHeaders(attemptResponseHeaders, resp.Header, s.responseHeaderFilter)
		declareOpenAIStreamResponseMetadataTrailers(c)
	} else {
		gatewayprotocol.WriteOpenAIPassthroughResponseHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
	}

	// SSE headers
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	if v := resp.Header.Get("x-request-id"); v != "" {
		if preservePreOutputForFailover {
			attemptResponseHeaders.Set("x-request-id", v)
		} else {
			c.Header("x-request-id", v)
		}
	}

	maxClientLine := 0
	if s.cfg != nil {
		maxClientLine = s.cfg.Gateway.MaxLineSize
	}
	clientMessages := newOpenAIResponsesSSEMessageWriter(c.Writer, maxClientLine)
	clientMessages.preserveLineWrites = true
	defer func() { _ = clientMessages.Finish() }()
	var w http.ResponseWriter = clientMessages
	flusher, ok := w.(http.Flusher)
	if !ok {
		return nil, errors.New("streaming not supported")
	}

	usage := &domain.OpenAIUsage{}
	imageCounter := gatewayprotocol.NewOpenAIImageOutputCounter()
	var firstTokenMs *int
	// Control-plane Codex events can be the first upstream data. Keep their
	// local timestamp separate until this attempt reaches a non-failed terminal
	// event, so a retryable attempt does not become a successful TTFT sample.
	var localFirstEventTTFTMs *int
	visibleOutputObserved := false
	responseID := ""
	clientDisconnected := false
	sawDone := false
	sawTerminalEvent := false
	var failureRules openAIStreamRuleState
	sawFailedEvent := false
	successfulTerminalEvent := false
	sawResponseFailedEvent := false
	pendingErrorEvent := false
	var upstreamKeepalive openAIUpstreamKeepalive
	responsesSemanticOutputSeen := false
	capacityFailoverSuppressedLogged := false
	failedMessage := ""
	clientOutputStarted := false
	controlEventInProgress := false
	sawOutputProgressEvent := false
	seenUpstreamDataEvent := false
	upstreamRequestID := strings.TrimSpace(resp.Header.Get("x-request-id"))
	reasoningEffort := ""
	if len(reasoningEfforts) > 0 {
		reasoningEffort = strings.TrimSpace(reasoningEfforts[0])
	}
	firstOutputTimeout := time.Duration(0)
	if account != nil && account.Platform == domain.PlatformOpenAI {
		firstOutputTimeout = s.openAIFirstOutputTimeoutWithContext(ctx, reasoningEffort)
	}
	var firstOutputTimer *time.Timer
	var firstOutputCh <-chan time.Time
	if firstOutputTimeout > 0 {
		remaining := time.Until(startTime.Add(firstOutputTimeout))
		if remaining <= 0 {
			remaining = time.Nanosecond
		}
		firstOutputTimer = time.NewTimer(remaining)
		firstOutputCh = firstOutputTimer.C
	}
	stopFirstOutputWatchdog := func() {
		if firstOutputTimer == nil {
			return
		}
		if !firstOutputTimer.Stop() {
			select {
			case <-firstOutputTimer.C:
			default:
			}
		}
		firstOutputTimer = nil
		firstOutputCh = nil
	}
	defer stopFirstOutputWatchdog()

	keepaliveInterval := time.Duration(0)
	keepaliveInterval = s.openAIStreamKeepaliveIntervalWithContext(ctx)
	var keepaliveTimer *time.Timer
	var keepaliveCh <-chan time.Time
	if keepaliveInterval > 0 {
		keepaliveTimer = time.NewTimer(openAIStreamKeepaliveDelay(c, keepaliveInterval))
		keepaliveCh = keepaliveTimer.C
		defer keepaliveTimer.Stop()
	}
	lastDownstreamWriteAt := openAIStreamLastWriteAt(c)
	downstreamEventInProgress := false
	// pendingLines/stage 在首个语义输出前保留前导事件；rate_limits 是可重放
	// 的控制帧，会单独即时下发，不影响其余前导事件的 failover 安全性。
	var preOutputStage *openAIFirstOutputStage
	if preservePreOutputForFailover {
		preOutputStage = newDefaultOpenAIFirstOutputStage()
		defer func() {
			if preOutputStage == nil {
				return
			}
			if err := preOutputStage.Close(); err != nil {
				logger.LegacyPrintf("service.openai_gateway", "OpenAI passthrough first-output staging cleanup failed: account=%d error=%v", account.ID, err)
			}
		}()
	}
	pendingLines := make([]string, 0, 16)
	pendingBytes := 0
	pendingOutputBytes := func() int64 {
		if preOutputStage != nil {
			return preOutputStage.Buffered()
		}
		return int64(pendingBytes)
	}
	turnStateNoted := false
	applyAttemptResponseHeaders := func() {
		if !preservePreOutputForFailover || len(attemptResponseHeaders) == 0 {
			return
		}
		if c.Writer.Written() {
			setOpenAIStreamResponseMetadataTrailers(c, attemptResponseHeaders)
			return
		}
		for key, values := range attemptResponseHeaders {
			c.Writer.Header().Del(key)
			for _, value := range values {
				c.Writer.Header().Add(key, value)
			}
		}
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		c.Header("X-Accel-Buffering", "no")
	}
	noteTurnStateCommitted := func() {
		if turnStateNoted || extractOpenAICodexTurnState(resp.Header) == "" {
			return
		}
		s.noteStagedOpenAICodexTurnStateCommitted(c, account, resp.Header)
		turnStateNoted = true
	}
	// flushPending 表示已写入但未到 SSE 空行边界的脏状态；defer 兜底函数退出前的残留，断连后不再 Flush。
	flushPending := false
	flushPendingOutput := func() {
		if clientDisconnected || !flushPending {
			return
		}
		flusher.Flush()
		lastDownstreamWriteAt = time.Now()
		flushPending = false
	}
	defer func() { _ = clientMessages.Finish(); flushPendingOutput() }()
	writePendingLines := func() bool {
		applyAttemptResponseHeaders()
		if preOutputStage != nil {
			if preOutputStage.Buffered() == 0 {
				return true
			}
			stagedBytes := preOutputStage.Buffered()
			if err := preOutputStage.CommitTo(w); err != nil {
				clientDisconnected = true
				logger.LegacyPrintf("service.openai_gateway", "[OpenAI passthrough] Client disconnected during staged output commit: account=%d error=%v", account.ID, err)
				return false
			}
			preOutputStage = nil
			noteTurnStateCommitted()
			recordOpenAIStreamSemanticOutput(c, int(stagedBytes))
			return true
		}
		pendingEndedEvent := len(pendingLines) == 0 || pendingLines[len(pendingLines)-1] == ""
		for _, pending := range pendingLines {
			if _, err := fmt.Fprintln(w, pending); err != nil {
				clientDisconnected = true
				logger.LegacyPrintf("service.openai_gateway", "[OpenAI passthrough] Client disconnected during streaming, continue draining upstream for usage: account=%d", account.ID)
				return false
			}
		}
		noteTurnStateCommitted()
		pendingLines = pendingLines[:0]
		pendingBytes = 0
		downstreamEventInProgress = !pendingEndedEvent
		return true
	}
	commitPendingOutputProgress := func() {
		if clientDisconnected || clientOutputStarted || !sawOutputProgressEvent || pendingOutputBytes() == 0 {
			return
		}
		if writePendingLines() {
			clientOutputStarted = true
			flushPending = true
			flushPendingOutput()
		}
	}

	maxLineSize := appbilling.DefaultMaxLineSize
	if s.cfg != nil && s.cfg.Gateway.MaxLineSize > 0 {
		maxLineSize = s.cfg.Gateway.MaxLineSize
	}
	scanner, scanBuf := gatewayprotocol.NewPooledSSEScanner(resp.Body, maxLineSize)
	documentScanner := newOpenAISSEJSONDocumentScanner(scanner)
	type passthroughScanEvent struct {
		line      string
		dataValid bool
		err       error
	}
	pump := gatewayprotocol.StartSSEStreamPump(gatewayprotocol.SseStreamPumpConfig[*openAISSEJSONDocumentScanner, passthroughScanEvent]{
		Source:    documentScanner,
		ScanBuf:   scanBuf,
		QueueSize: openAIFirstOutputEventQueueSize(firstOutputTimeout > 0),
		Event: func(src *openAISSEJSONDocumentScanner) passthroughScanEvent {
			return passthroughScanEvent{line: src.Text(), dataValid: src.DataValid()}
		},
		ErrEvent: func(err error) passthroughScanEvent { return passthroughScanEvent{err: err} },
	})
	defer pump.Stop()
	events := pump.Events()

	needModelReplace := strings.TrimSpace(originalModel) != "" && strings.TrimSpace(mappedModel) != "" && strings.TrimSpace(originalModel) != strings.TrimSpace(mappedModel)
	resultWithUsage := func() *openaiStreamingResultPassthrough {
		if localFirstEventTTFTMs != nil && successfulTerminalEvent {
			firstTokenMs = localFirstEventTTFTMs
		}
		return &openaiStreamingResultPassthrough{
			usage:            usage,
			firstTokenMs:     firstTokenMs,
			responseID:       responseID,
			imageCount:       imageCounter.BillableCount(),
			imageOutputSizes: imageCounter.Sizes(),
		}
	}
	var scanErr error
	streamEnded := false
	for !streamEnded {
		var line string
		dataValid := false
		select {
		case event, ok := <-events:
			if !ok {
				streamEnded = true
				continue
			}
			if event.err != nil {
				scanErr = event.err
				streamEnded = true
				continue
			}
			line = event.line
			dataValid = event.dataValid
		case <-firstOutputCh:
			_ = resp.Body.Close()
			pump.Stop()
			return resultWithUsage(), s.newOpenAIFirstOutputTimeoutError(
				ctx, c, account, startTime, originalModel, reasoningEffort,
				firstOutputTimeout, "passthrough_semantic_output", resp.Header,
			)
		case <-keepaliveCh:
			keepaliveTimer.Reset(keepaliveInterval)
			if clientDisconnected || downstreamEventInProgress || time.Since(lastDownstreamWriteAt) < keepaliveInterval {
				continue
			}
			n, writeErr := w.Write([]byte(":\n\n"))
			recordOpenAIStreamKeepaliveBytes(c, n)
			if writeErr != nil {
				clientDisconnected = true
				logger.LegacyPrintf("service.openai_gateway", "[OpenAI passthrough] Client disconnected during keepalive, continue draining upstream for usage: account=%d", account.ID)
				continue
			}
			flusher.Flush()
			lastDownstreamWriteAt = time.Now()
			continue
		}
		staging := preOutputStage != nil && !clientOutputStarted && !controlEventInProgress
		if skip, emit := upstreamKeepalive.consumeLine(line, staging); skip {
			if emit && !clientDisconnected && staging {
				clientDisconnected = writeOpenAILocalKeepalive(c) != nil
				lastDownstreamWriteAt = time.Now()
			}
			continue
		}
		if isOpenAISSEErrorEventLine(line) {
			pendingErrorEvent = true
			continue
		}
		if line == "" {
			pendingErrorEvent = false
		}
		lineStartsClientOutput := false
		lineNeedsFlush := false
		forceFlushFailedEvent := false
		immediateFirstEvent := false
		if data, ok := gatewayprotocol.ExtractOpenAISSEDataLine(line); ok {
			firstUpstreamDataEvent := !seenUpstreamDataEvent
			seenUpstreamDataEvent = true
			dataBytes := []byte(data)
			normalizedData, normalizedPolicyEvent := normalizeOpenAIResponsesErrorEvent(dataBytes)
			if normalizedPolicyEvent {
				dataBytes = normalizedData
				data = string(normalizedData)
				line = "data: " + data
			}
			trimmedData := strings.TrimSpace(data)
			MarkOpenAIVerificationRecommendation(c, dataBytes, http.StatusOK)
			rawEventType := strings.TrimSpace(gjson.GetBytes(dataBytes, "type").String())
			markOpenAITerminalSafety(c, rawEventType, dataBytes, upstreamRequestID)
			markClaudeStreamFailure(c, account, rawEventType, dataBytes, originalModel, mappedModel)
			if !clientOutputStarted && (rawEventType == "error" || rawEventType == "") &&
				!openAIStreamClientOutputStarted(c, false) && GetOpsCyberPolicy(c) == nil && openAIHTTPToolResultRetry(c, account, dataBytes) {
				return resultWithUsage(), s.toolResultFailover(ctx, c, account, resp.Header, dataBytes, mappedModel)
			}
			skip, restoreKeepaliveName := upstreamKeepalive.consumeData(rawEventType, staging)
			if skip {
				continue
			}
			observer.ObserveOpenAI(dataBytes, rawEventType)
			observeOpenAITiming(c, dataBytes, rawEventType)
			if needModelReplace && strings.Contains(data, `"model"`) {
				line = s.replaceModelInSSELine(line, mappedModel, originalModel)
				if replacedData, replaced := gatewayprotocol.ExtractOpenAISSEDataLine(line); replaced {
					dataBytes = []byte(replacedData)
					trimmedData = strings.TrimSpace(replacedData)
				}
			}
			if normalizedData, normalized := normalizeOpenAIResponsesFunctionCallArguments(dataBytes); normalized {
				dataBytes = normalizedData
				trimmedData = strings.TrimSpace(string(normalizedData))
				line = "data: " + string(normalizedData)
			}
			if normalizedData, normalized := normalizeCompletedImageGenerationStatus(dataBytes); normalized {
				dataBytes = normalizedData
				trimmedData = strings.TrimSpace(string(normalizedData))
				line = "data: " + string(normalizedData)
			}
			if trimmedData != "[DONE]" {
				restoredData, restoreErr := restoreOpenAIResponsesNamespacePayload(c, dataBytes)
				if restoreErr != nil {
					return resultWithUsage(), fmt.Errorf("restore OpenAI passthrough namespace response: %w", restoreErr)
				}
				restoredData = RestoreOpenAIResponsesInstructionsEchoInEvent(c, restoredData, gjson.GetBytes(dataBytes, "type").String())
				if !bytes.Equal(restoredData, dataBytes) {
					dataBytes = restoredData
					trimmedData = strings.TrimSpace(string(restoredData))
					line = "data: " + string(restoredData)
				}
			}
			eventType := strings.TrimSpace(gjson.Get(trimmedData, "type").String())
			captureOpenAICodexTurnStateMetadata(resp.Header, dataBytes)
			s.observeCodexEncryptedContentPayload(ctx, c, account, openAICodexTurnStateModel(c), dataBytes, "http_passthrough_sse")
			if openAIStreamDataSignalsOutputProgressTrimmed(trimmedData, eventType) {
				sawOutputProgressEvent = true
			}
			failureEnvelopeMessage := ""
			isFailureEnvelope := eventType == "response.failed"
			if (isFailureEnvelope || eventType == "error") && isOpenAIWorkspaceIPEvent(account, dataBytes) {
				s.ParseSSEUsageBytes(dataBytes, usage)
				dataBytes = openAIWorkspaceIPClientEvent(dataBytes)
				trimmedData = string(dataBytes)
				line = "data: " + trimmedData
				failureEnvelopeMessage, isFailureEnvelope = OpenAIWorkspaceIPDeniedMessage, true
			} else if eventType == "error" {
				failureEnvelopeMessage = extractOpenAISSEErrorMessage(dataBytes)
				isFailureEnvelope = openAIStreamErrorEventShouldFailover(dataBytes, failureEnvelopeMessage) || isOpenAIStreamDeterministicClientError(dataBytes, failureEnvelopeMessage)
				if !isFailureEnvelope {
					failureRules.apply(s, c, account, dataBytes, mappedModel)
				}
			}
			if isFailureEnvelope {
				sawResponseFailedEvent = eventType == "response.failed"
				failedMessage = failureEnvelopeMessage
				if failedMessage == "" {
					failedMessage = extractOpenAISSEErrorMessage(dataBytes)
				}
				// response.failed 自带上游已消耗的 usage（input token 通常已扣）；必须先解析
				// 再打 cyber 标记，否则 mark 记到的是解析前的 0，导致流式 cyber 按 0 token 计费
				// 而漏记真实用量。对齐 WS V2 / Chat 流式路径（均先解析 usage 再 Mark）。
				s.ParseSSEUsageBytes(dataBytes, usage)
				if hit, code, msg := detectOpenAICyberPolicy(dataBytes); hit {
					MarkOpsCyberPolicy(c, CyberPolicyMark{
						Code:            code,
						Message:         msg,
						Body:            ops.TruncateString(string(dataBytes), 4096),
						UpstreamStatus:  http.StatusOK,
						UpstreamInTok:   usage.InputTokens,
						UpstreamOutTok:  usage.OutputTokens,
						ReasoningTokens: usage.ReasoningTokens,
					})
				}
				clientHadSemanticOutput := openAIStreamClientOutputStarted(c, clientOutputStarted)
				if !clientHadSemanticOutput {
					if handledErr, handled := s.handleOpenAIResponseFailedBeforeOutput(
						c, account, true, upstreamRequestID, dataBytes, failedMessage, resp.Header, mappedModel, &failureRules,
					); handled {
						if handledErr != nil {
							return resultWithUsage(), handledErr
						}
						return resultWithUsage(), fmt.Errorf("upstream response failed")
					}
				} else {
					failureRules.apply(s, c, account, dataBytes, mappedModel)
					if !openAIStreamFailureIsExplicitlyRetryable(dataBytes, failedMessage) {
						s.recordOpenAIStreamUpstreamError(c, account, true, upstreamRequestID, openAIStreamFailedAfterOutputKind, dataBytes, failedMessage)
					}
					if openAIStreamFailureIsExplicitlyRetryable(dataBytes, failedMessage) {
						s.applyOpenAICapacityModelCooldownForRequest(c, account, dataBytes, mappedModel)
						s.recordOpenAIStreamUpstreamError(c, account, true, upstreamRequestID, openAIStreamFailedAfterOutputKind, dataBytes, failedMessage)
						if !capacityFailoverSuppressedLogged && gatewayprotocol.IsOpenAIUpstreamCapacityShedEvent(dataBytes) {
							logOpenAICapacityFailoverSuppressed(ctx, account, "passthrough_sse", upstreamRequestID, eventType)
							capacityFailoverSuppressedLogged = true
						}
						accountID := int64(0)
						if account != nil {
							accountID = account.ID
						}
						logger.LegacyPrintf("service.openai_gateway", "OpenAI passthrough response.failed after semantic output; failover skipped: response already committed account=%d request_id=%s", accountID, upstreamRequestID)
					}
				}
				if isOpenAIStreamDeterministicClientError(dataBytes, failedMessage) {
					_, _, failedMessage = s.markClientTerminal(c, account, dataBytes, failedMessage)
				}
				forceFlushFailedEvent = true
				sawFailedEvent = true
				if eventType == "error" {
					sawTerminalEvent = true
				}
			}
			if trimmedData == "[DONE]" {
				sawDone = true
			}
			if openAIStreamEventIsTerminal(trimmedData) {
				sawTerminalEvent = true
				if !isFailureEnvelope && (eventType == "response.completed" || eventType == "response.done" || trimmedData == "[DONE]") {
					successfulTerminalEvent = true
				}
				stopFirstOutputWatchdog()
			}
			if responseID == "" {
				responseID = extractOpenAIResponseIDFromJSONBytes(dataBytes)
			}
			imageCounter.AddSSEData(dataBytes)
			ruleMatchPayload := dataBytes
			if eventType != "error" && eventType != "response.failed" {
				ruleMatchPayload = nil
			}
			if sanitizedData, sanitized := sanitizeOpenAIResponseFailedEventForClient(
				dataBytes,
				eventType,
				openAIStreamClientOutputStarted(c, clientOutputStarted),
			); sanitized {
				dataBytes = sanitizedData
				trimmedData = strings.TrimSpace(string(sanitizedData))
				line = "data: " + string(sanitizedData)
			}
			if account != nil && ruleMatchPayload != nil && openAIStreamClientOutputStarted(c, clientOutputStarted) {
				if message, ok := openAIStreamFailedErrorPassthroughMessage(c, account.Platform, ruleMatchPayload, eventType); ok {
					if rewritten, changed := rewriteOpenAIStreamFailedErrorMessage(dataBytes, message); changed {
						dataBytes = rewritten
						trimmedData = strings.TrimSpace(string(rewritten))
						line = "data: " + string(rewritten)
					}
				}
			}
			line = openAIPolicySSEEventHeader(line, pendingErrorEvent, normalizedPolicyEvent)
			if restoreKeepaliveName {
				line = "event: " + openAIStreamKeepaliveEventType + "\n" + line
			}
			pendingErrorEvent = false
			startsLocalFirstEventTTFT := openAIStreamDataStartsLocalFirstEventTTFT(trimmedData, eventType)
			immediateFirstEvent = firstUpstreamDataEvent && isOpenAIImmediateFirstEventType(eventType)
			if !clientOutputStarted || !visibleOutputObserved {
				lineStartsClientOutput = openAIStreamDataStartsClientOutputTrimmed(trimmedData, eventType)
				lineNeedsFlush = openAIStreamEventNeedsFlushKnownValidity(
					trimmedData,
					eventType,
					lineStartsClientOutput,
					forceFlushFailedEvent,
					dataValid,
				)
				if immediateFirstEvent {
					// The first Codex control event is replay-safe and should not
					// wait behind the semantic-output staging buffer.
					lineNeedsFlush = true
					controlEventInProgress = true
				}
			} else {
				lineNeedsFlush = forceFlushFailedEvent
			}
			if lineStartsClientOutput && !openAIStreamEventTypeIsTerminal(eventType) {
				responsesSemanticOutputSeen = true
			}
			if account != nil && account.Platform == domain.PlatformOpenAI &&
				(eventType == "response.completed" || eventType == "response.done") &&
				!sawFailedEvent && !responsesSemanticOutputSeen &&
				!openAIStreamClientOutputStarted(c, clientOutputStarted) &&
				openAIResponsesCompletedEventIsEmpty(dataBytes, usage) {
				return resultWithUsage(), newOpenAIResponsesEmptyCompletedFailoverError(c, account, upstreamRequestID)
			}
			if !visibleOutputObserved && openAIStreamDataStartsVisibleOutput(trimmedData, eventType) {
				visibleOutputObserved = true
			}
			startsTTFT := openAIStreamDataStartsTTFT(trimmedData, eventType, visibleOutputTTFT)
			if firstTokenMs == nil && startsTTFT {
				ms := int(time.Since(startTime).Milliseconds())
				if startsLocalFirstEventTTFT {
					if localFirstEventTTFTMs == nil {
						localFirstEventTTFTMs = &ms
					}
				} else {
					firstTokenMs = &ms
				}
			}
			if lineStartsClientOutput {
				stopFirstOutputWatchdog()
			}
			s.ParseSSEUsageBytes(dataBytes, usage)
		}

		if !clientDisconnected {
			if !clientOutputStarted && !lineNeedsFlush && !controlEventInProgress {
				if preOutputStage != nil {
					incomingBytes := int64(len(line) + 1)
					if incomingBytes > preOutputStage.limit-preOutputStage.Buffered() {
						stopFirstOutputWatchdog()
						failoverErr := s.newOpenAIStreamFailoverError(
							c, account, true, upstreamRequestID, nil,
							"OpenAI passthrough first-output staging limit exceeded",
							resp.Header,
						)
						failoverErr.SafeToFailoverAfterWrite = true
						return resultWithUsage(), failoverErr
					}
					_, writeErr := preOutputStage.WriteString(line)
					if writeErr == nil {
						_, writeErr = preOutputStage.WriteString("\n")
					}
					if writeErr != nil {
						failoverErr := s.newOpenAIStreamFailoverError(
							c, account, true, upstreamRequestID, nil,
							"OpenAI passthrough first-output staging failed",
							resp.Header,
						)
						failoverErr.SafeToFailoverAfterWrite = true
						return resultWithUsage(), failoverErr
					}
					continue
				}
				pendingLines = append(pendingLines, line)
				pendingBytes += len(line) + 1
				if pendingBytes >= appbilling.OpenAIStreamPreOutputBufferLimit {
					stopFirstOutputWatchdog()
					if writePendingLines() {
						clientOutputStarted = true
						flusher.Flush()
						lastDownstreamWriteAt = time.Now()
					}
				}
				continue
			}
			if !clientOutputStarted && controlEventInProgress && preOutputStage != nil && preOutputStage.Buffered() > 0 {
				stagedBytes := preOutputStage.Buffered()
				completedStage := preOutputStage
				if err := completedStage.CommitTo(w); err != nil {
					clientDisconnected = true
					continue
				}
				preOutputStage = newDefaultOpenAIFirstOutputStage()
				if err := completedStage.Close(); err != nil {
					logger.LegacyPrintf("service.openai_gateway", "OpenAI passthrough control-output staging cleanup failed: account=%d error=%v", account.ID, err)
				}
				recordOpenAIStreamControlOutput(c, int(stagedBytes))
			}
			if !clientOutputStarted && pendingOutputBytes() > 0 {
				if !writePendingLines() {
					continue
				}
			}
			if !controlEventInProgress {
				applyAttemptResponseHeaders()
			}
			if written, err := fmt.Fprintln(w, line); err != nil {
				clientDisconnected = true
				logger.LegacyPrintf("service.openai_gateway", "[OpenAI passthrough] Client disconnected during streaming, continue draining upstream for usage: account=%d", account.ID)
			} else {
				if controlEventInProgress {
					recordOpenAIStreamControlOutput(c, written)
				} else {
					recordOpenAIStreamSemanticOutput(c, written)
					if !clientOutputStarted {
						noteTurnStateCommitted()
					}
				}
				if !controlEventInProgress {
					clientOutputStarted = true
				}
				downstreamEventInProgress = line != ""
				flushPending = true
				if line == "" {
					flushPendingOutput()
					if controlEventInProgress {
						if !clientDisconnected {
							recordOpenAIRequestFirstEventDelivered(c)
						}
						controlEventInProgress = false
						downstreamEventInProgress = false
					}
				}
			}
		}
		if sawResponseFailedEvent && line == "" {
			// A failed response is final. Do not forward later synthetic progress
			// or wait for a relay to close an otherwise still-live connection.
			_ = resp.Body.Close()
			return resultWithUsage(), fmt.Errorf("upstream response failed: %s", failedMessage)
		}
		if successfulTerminalEvent && !sawFailedEvent && line == "" {
			// The terminal event already carries usage; relays may hold the
			// connection open long after it, so do not wait for transport EOF.
			_ = resp.Body.Close()
			pump.Stop()
			streamEnded = true
		}
	}
	if scanErr != nil {
		err := scanErr
		if (sawDone || sawTerminalEvent) && !sawFailedEvent {
			s.clearOpenAIProxyStreamDisconnect(account, startTime)
			return resultWithUsage(), nil
		}
		if sawFailedEvent {
			return resultWithUsage(), fmt.Errorf("upstream response failed: %s", failedMessage)
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return resultWithUsage(), fmt.Errorf("stream usage incomplete: %w", ctxErr)
		}
		if errors.Is(err, context.Canceled) {
			return resultWithUsage(), fmt.Errorf("stream usage incomplete: %w", err)
		}
		if errors.Is(err, bufio.ErrTooLong) {
			logger.LegacyPrintf("service.openai_gateway", "[OpenAI passthrough] SSE line too long: account=%d max_size=%d error=%v", account.ID, maxLineSize, err)
			return resultWithUsage(), err
		}
		if !openAIStreamClientOutputStarted(c, clientOutputStarted) && !sawOutputProgressEvent {
			if gatewayprotocol.ClassifyOpenAITransportError(err).Persistent() {
				return resultWithUsage(), s.handleOpenAIUpstreamTransportError(ctx, c, account, err, true)
			}
			if isOpenAITransportTimeout(err) && isOpenAITransportRetryCandidate(ctx) && !accounttransport.IsOpenAIStreamResponseHeaderTimeout(err) {
				markOpenAITransportTimeoutPending(c)
			}
			msg := "OpenAI stream disconnected before completion"
			if errText := strings.TrimSpace(err.Error()); errText != "" {
				msg += ": " + errText
			}
			return resultWithUsage(),
				s.newRetryableOpenAIStreamFailoverError(c, account, true, upstreamRequestID, nil, msg)
		}
		commitPendingOutputProgress()
		if errors.Is(err, context.DeadlineExceeded) {
			return resultWithUsage(), fmt.Errorf("stream usage incomplete: %w", err)
		}
		if clientDisconnected {
			return resultWithUsage(), fmt.Errorf("stream usage incomplete after disconnect: %w", err)
		}
		s.recordOpenAIProxyStreamDisconnect(account, err, upstreamRequestID, startTime)
		if !sawFailedEvent {
			s.recordOpenAIStreamReadErrorAfterOutput(c, account, true, upstreamRequestID, err)
		}
		logger.LegacyPrintf("service.openai_gateway",
			"[OpenAI passthrough] 流读取异常中断: account=%d request_id=%s err=%v",
			account.ID,
			upstreamRequestID,
			err,
		)
		if finishErr := clientMessages.Finish(); finishErr != nil {
			clientDisconnected = true
			return resultWithUsage(), fmt.Errorf("stream read error: %w", err)
		}
		writeOpenAIResponsesStreamReadFailure(c, err)
		return resultWithUsage(), fmt.Errorf("stream read error: %w", err)
	}
	if sawFailedEvent {
		return resultWithUsage(), fmt.Errorf("upstream response failed: %s", failedMessage)
	}
	if !clientDisconnected && !sawDone && !sawTerminalEvent && ctx.Err() == nil {
		logger.FromContext(ctx).With(
			zap.String("component", "service.openai_gateway"),
			zap.Int64("account_id", account.ID),
			zap.String("upstream_request_id", upstreamRequestID),
		).Info("OpenAI passthrough 上游流在未收到 [DONE] 时结束，疑似断流")
		if !openAIStreamClientOutputStarted(c, clientOutputStarted) && !sawOutputProgressEvent {
			return resultWithUsage(),
				s.newRetryableOpenAIStreamFailoverError(c, account, true, upstreamRequestID, nil, "OpenAI stream ended before a terminal event")
		}
		commitPendingOutputProgress()
		s.recordOpenAIProxyStreamDisconnect(account, errors.New("stream ended before terminal event"), upstreamRequestID, startTime)
		if finishErr := clientMessages.Finish(); finishErr != nil {
			clientDisconnected = true
			return resultWithUsage(), fmt.Errorf("stream usage incomplete after disconnect: %w", finishErr)
		}
		writeOpenAIResponsesStreamReadFailure(c, ErrOpenAIUpstreamStreamTruncated)
		return resultWithUsage(), errors.New("stream usage incomplete: missing terminal event")
	}
	if (sawDone || sawTerminalEvent) && !sawFailedEvent {
		s.clearOpenAIProxyStreamDisconnect(account, startTime)
		s.bindStagedOpenAICodexTurnState(c, account, resp.Header)
	}

	return resultWithUsage(), nil
}
