package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/tidwall/gjson"
)

// Upstream keepalive events received while the first-output stage is open
// are not staged (they would only grow the attempt buffer) and their raw
// frame is never forwarded. The local heartbeat owner writes one fixed,
// gateway-generated keepalive event per upstream keepalive instead, so Codex
// idle timers that reset only on parsed SSE events see liveness while the
// attempt's lifecycle events and headers stay private. The bytes are
// recorded as keepalive bytes and stay replay-safe for failover.

func (f *openAIResponsesStream) upstreamKeepaliveStageOpen() bool {
	return f.stagingFirstOutput() && !f.event.inProgress
}

func (f *openAIResponsesStream) finishUpstreamKeepaliveEvent() {
	forward := f.upstreamKeepaliveData
	f.upstreamKeepaliveEventLine = false
	f.upstreamKeepaliveData = false
	if !forward || f.clientDisconnected || !f.stagingFirstOutput() {
		return
	}
	n, err := f.writer.Write(openAIStreamLocalKeepaliveEvent)
	recordOpenAIStreamKeepaliveBytes(f.c, n)
	if err != nil {
		f.clientDisconnected = true
		logger.LegacyPrintf("service.openai_gateway", "Client disconnected during streaming, continuing to drain upstream for billing")
		return
	}
	f.flusher.Flush()
	f.lastDownstreamWriteAt = time.Now()
}

func (f *openAIResponsesStream) processLine(line string, queueDrained, dataValid bool) {
	if f.earlyErr != nil {
		return
	}
	if f.upstreamKeepaliveEventLine || f.upstreamKeepaliveData {
		if line == "" {
			f.finishUpstreamKeepaliveEvent()
			return
		}
		if f.upstreamKeepaliveData {
			// Extra lines of a swallowed keepalive event carry no output.
			return
		}
	} else if line != "" && isOpenAISSEKeepaliveEventLine(line) && f.upstreamKeepaliveStageOpen() {
		f.upstreamKeepaliveEventLine = true
		return
	}
	if isOpenAISSEErrorEventLine(line) {
		f.pendingErrorEvent = true
		return
	}
	// Extract data from SSE line (supports both "data: " and "data:" formats)
	if data, ok := extractOpenAISSEDataLine(line); ok {

		f.processDataLine(line, data, queueDrained, dataValid)
		return
	}

	if line == "" {
		f.pendingErrorEvent = false
	}
	// A blank line dispatches a guarded event from the attempt-local stage.
	if f.stageFirstOutput && line == "" {
		if !f.clientDisconnected {
			if _, err := f.writePendingString("\n"); err != nil {
				f.handlePendingWriteError(err)
			}
		}
		if f.earlyErr == nil {
			f.completeGuardedEvent(queueDrained)
		}
		return
	}
	// Non-guarded streams retain upstream's event-boundary flushing: a keepalive
	// or queue-drain flush must never split an open SSE event.
	shouldFlush := false
	controlOutput := f.event.controlOutput
	if line == "" {
		shouldFlush = f.event.shouldFlush || (queueDrained && f.clientOutputStarted)
		f.event.shouldFlush = false
		f.event.controlOutput = false
	}
	if !f.clientDisconnected {
		if _, err := f.writePendingString(line); err != nil {
			f.handlePendingWriteError(err)
		} else if _, err := f.writePendingString("\n"); err != nil {
			f.handlePendingWriteError(err)
		} else {
			f.event.inProgress = line != ""
			if shouldFlush {
				writtenBytes := f.pendingBytes()
				if err := f.flushBuffered(); err != nil {
					f.clientDisconnected = true
					logger.LegacyPrintf("service.openai_gateway", "Client disconnected during streaming flush, continuing to drain upstream for billing")
				} else {
					if controlOutput {
						recordOpenAIStreamControlOutput(f.c, int(writtenBytes))
					} else {
						recordOpenAIStreamSemanticOutput(f.c, int(writtenBytes))
						f.clientOutputStarted = true
					}
					f.lastDownstreamWriteAt = time.Now()
				}
			}
		}
	}
}

func (f *openAIResponsesStream) processDataLine(line, data string, queueDrained, dataValid bool) {
	firstUpstreamDataEvent := !f.seenUpstreamDataEvent
	f.seenUpstreamDataEvent = true
	dataBytes := []byte(data)
	// A plain text delta carries nothing the per-event normalizers,
	// restorers and accounting observers act on, so it is classified once
	// here and skips them instead of being parsed again by each.
	plainTextDelta, plainTextDeltaValue := false, ""
	if dataValid {
		plainTextDeltaValue, plainTextDelta = openAIResponsesPlainOutputTextDelta(data)
	}
	normalizedPolicyEvent := false
	trimmedData := data
	eventTypeRaw := openAIResponsesOutputTextDeltaEventType
	if !plainTextDelta {
		var normalizedData []byte
		normalizedData, normalizedPolicyEvent = normalizeOpenAIResponsesErrorEvent(dataBytes)
		if normalizedPolicyEvent {
			dataBytes = normalizedData
			data = string(normalizedData)
			line = "data: " + data
		}
		trimmedData = strings.TrimSpace(data)
		MarkOpenAIVerificationRecommendation(f.c, dataBytes, http.StatusOK)
		eventTypeRaw = gjson.GetBytes(dataBytes, "type").String()
		captureOpenAICodexTurnStateMetadata(f.upstreamHeaders, dataBytes)
	}
	eventType := strings.TrimSpace(eventTypeRaw)
	if eventType == openAIStreamKeepaliveEventType && (f.upstreamKeepaliveEventLine || f.upstreamKeepaliveStageOpen()) {
		f.upstreamKeepaliveData = true
		return
	}
	if f.upstreamKeepaliveEventLine {
		// The event name said keepalive but the payload did not; restore
		// the withheld header and process the frame normally.
		f.upstreamKeepaliveEventLine = false
		if !f.clientDisconnected {
			if _, err := f.writePendingString("event: " + openAIStreamKeepaliveEventType + "\n"); err != nil {
				f.handlePendingWriteError(err)
				return
			}
		}
	}
	f.service.observeCodexEncryptedContentPayload(f.ctx, f.c, f.account, openAICodexTurnStateModel(f.c), dataBytes, "http_sse")
	if !plainTextDelta {
		f.modelObserver.ObserveOpenAI(dataBytes, eventTypeRaw)
	}
	observeOpenAITiming(f.c, dataBytes, eventTypeRaw)
	if openAIStreamDataSignalsOutputProgressTrimmed(trimmedData, eventType) {
		f.sawOutputProgressEvent = true
	}
	failureEnvelopeMessage := ""
	isFailureEnvelope := eventType == "response.failed"
	if eventType == "error" {
		failureEnvelopeMessage = extractOpenAISSEErrorMessage(dataBytes)
		isFailureEnvelope = openAIStreamFailureIsExplicitlyRetryable(dataBytes, failureEnvelopeMessage)
	}
	// 初始上游 data 的 type 只解析一次：原始值保持终止事件的精确匹配，规范化值供后续分支复用。
	if openAIStreamEventIsTerminalWithType(data, eventTypeRaw) {
		f.sawTerminalEvent = true
	}
	if f.responseID == "" && !plainTextDelta {
		f.responseID = extractOpenAIResponseIDFromJSONBytes(dataBytes)
	}

	forceFlushFailedEvent := isFailureEnvelope
	if isFailureEnvelope && f.handleFailureEnvelope(dataBytes, eventType, failureEnvelopeMessage) {
		return
	}
	if plainTextDelta {
		f.outputAccumulator.ProcessEvent(&apicompat.ResponsesStreamEvent{Type: eventTypeRaw, Delta: plainTextDeltaValue})
	} else {
		if normalizedData, normalized := normalizeCompletedImageGenerationStatus(dataBytes); normalized {
			dataBytes = normalizedData
			data = string(normalizedData)
			trimmedData = strings.TrimSpace(data)
			line = "data: " + data
		}
		f.imageCounter.AddSSEData(dataBytes)
		if f.countGrokSearch {
			f.searchCount += countGrokNativeSearchCallsInSSEDataDedup(dataBytes, f.searchSeen)
			f.searchCount = grokSearchCountWithTerminalUsage(f.searchCount, dataBytes)
		}

		// Correct Codex tool calls if needed (apply_patch -> edit, etc.)
		if correctedData, corrected := f.service.toolCorrector.CorrectToolCallsInSSEBytes(dataBytes); corrected {
			dataBytes = correctedData
			data = string(correctedData)
			trimmedData = strings.TrimSpace(data)
			line = "data: " + data
			eventType = strings.TrimSpace(gjson.GetBytes(dataBytes, "type").String())
		}
		if imageOutput, ok := extractImageGenerationOutputFromSSEData(dataBytes, &f.seenImages); ok {
			f.imageOutputs = append(f.imageOutputs, imageOutput)
		}
		f.doneItems.Observe(dataBytes)
		if responsesStreamEventMayContributeToOutput(eventType) {
			var streamEvent apicompat.ResponsesStreamEvent
			if err := json.Unmarshal(dataBytes, &streamEvent); err == nil {
				f.outputAccumulator.ProcessEvent(&streamEvent)
			}
		}
		if normalizedData, normalized := normalizeResponsesStreamingTerminalOutput(dataBytes, &f.outputAccumulator, &f.doneItems, f.imageOutputs); normalized {
			dataBytes = normalizedData
			data = string(normalizedData)
			trimmedData = strings.TrimSpace(data)
			line = "data: " + data
			eventType = strings.TrimSpace(gjson.GetBytes(dataBytes, "type").String())
		}
		restoredData, restoreErr := restoreGrokResponsesClientToolPayload(f.c, dataBytes)
		if restoreErr != nil {
			f.earlyErr = fmt.Errorf("restore Grok Responses client tool response: %w", restoreErr)
			return
		}
		restoredData, restoreErr = restoreOpenAIResponsesNamespacePayload(f.c, restoredData)
		if restoreErr != nil {
			f.earlyErr = fmt.Errorf("restore OpenAI namespace response: %w", restoreErr)
			return
		}
		restoredData = restoreOpenAIResponsesInstructionsEchoInEvent(f.c, restoredData, eventType)
		if !bytes.Equal(restoredData, dataBytes) {
			dataBytes = restoredData
			data = string(restoredData)
			trimmedData = strings.TrimSpace(data)
			line = "data: " + data
			eventType = strings.TrimSpace(gjson.GetBytes(dataBytes, "type").String())
		}
		if sanitizedData, sanitized := sanitizeOpenAIResponseFailedEventForClient(
			dataBytes,
			eventType,
			openAIStreamClientOutputStarted(f.c, f.clientOutputStarted),
		); sanitized {
			dataBytes = sanitizedData
			data = string(sanitizedData)
			trimmedData = strings.TrimSpace(data)
			line = "data: " + data
		}
		if stampedData, stamped := f.createdAtStamper.Stamp(dataBytes, eventType); stamped {
			dataBytes = stampedData
			data = string(stampedData)
			trimmedData = strings.TrimSpace(data)
			line = "data: " + data
		}
	}
	// Replace model in response if needed.
	// Fast path: most events do not contain model field values.
	if f.needModelReplace && f.mappedModel != "" && strings.Contains(line, `"model"`) {
		line = f.service.replaceModelInSSELine(line, f.mappedModel, f.originalModel)
	}
	startsClientOutput := false
	if !f.clientOutputStarted || !f.visibleOutputObserved {
		startsClientOutput = openAIStreamDataStartsClientOutputTrimmed(trimmedData, eventType)
	}
	startsVisibleOutput := false
	if !f.visibleOutputObserved {
		startsVisibleOutput = openAIStreamDataStartsVisibleOutput(trimmedData, eventType)
	}
	startsTTFT := false
	startsLocalFirstEventTTFT := false
	immediateFirstEvent := firstUpstreamDataEvent && isOpenAIImmediateFirstEventType(eventType)
	if f.firstTokenMs == nil {
		startsTTFT = openAIStreamDataStartsTTFT(trimmedData, eventType, f.visibleOutputTTFT)
		startsLocalFirstEventTTFT = openAIStreamDataStartsLocalFirstEventTTFT(trimmedData, eventType)
		f.event.controlOutput = f.event.controlOutput || immediateFirstEvent
		if startsLocalFirstEventTTFT && f.localFirstEventTTFTMs == nil {
			// Capture at receipt time even while the guarded SSE stage is
			// waiting for the event boundary. The candidate is promoted only
			// for a successful terminal result below.
			ms := int(time.Since(f.startTime).Milliseconds())
			f.localFirstEventTTFTMs = &ms
		}
	}
	if startsClientOutput && !openAIStreamEventTypeIsTerminal(eventType) {
		f.semanticOutputSeen = true
	}
	if f.account != nil && (f.account.Platform == PlatformOpenAI || f.account.Platform == PlatformGrok) &&
		(eventType == "response.completed" || eventType == "response.done") &&
		!f.sawFailedEvent && !f.semanticOutputSeen &&
		!openAIStreamClientOutputStarted(f.c, f.clientOutputStarted) &&
		openAIResponsesCompletedEventIsEmpty(dataBytes, f.usage) {
		f.earlyErr = newOpenAIResponsesEmptyCompletedFailoverError(f.c, f.account, f.upstreamRequestID)
		return
	}
	terminalEvent := openAIStreamEventIsTerminalWithType(data, eventTypeRaw)
	if terminalEvent && !isFailureEnvelope &&
		(eventType == "response.completed" || eventType == "response.done" || trimmedData == "[DONE]") {
		f.successfulTerminalEvent = true
	}
	eventNeedsFlush := openAIStreamEventNeedsFlushKnownValidity(
		trimmedData,
		eventType,
		startsClientOutput,
		forceFlushFailedEvent,
		dataValid,
	)
	if f.stageFirstOutput {
		f.event.startsClientOutput = f.event.startsClientOutput || startsClientOutput
		f.event.completesFirstOutput = f.event.completesFirstOutput ||
			startsClientOutput || immediateFirstEvent || (terminalEvent && !isFailureEnvelope)
		f.event.completesControlOutput = f.event.completesControlOutput || immediateFirstEvent
		f.event.startsVisibleOutput = f.event.startsVisibleOutput || startsVisibleOutput
		f.event.startsTTFT = f.event.startsTTFT || startsTTFT
		f.event.startsLocalFirstEventTTFT = f.event.startsLocalFirstEventTTFT || startsLocalFirstEventTTFT
		if startsClientOutput {
			f.scanGuard.Store(false)
		}
	}

	line = openAIPolicySSEEventHeader(line, f.pendingErrorEvent, normalizedPolicyEvent)
	f.pendingErrorEvent = false
	// 写入客户端（客户端断开后继续 drain 上游）
	if !f.clientDisconnected {
		shouldFlush := queueDrained && (f.clientOutputStarted || eventNeedsFlush)
		if !f.clientOutputStarted && (startsClientOutput || startsVisibleOutput || immediateFirstEvent) {
			// Delivery and TTFT are separate concerns. Commit the first
			// replay-unsafe semantic event at the 0.1.179 boundary even
			// when the read queue already contains later events.
			shouldFlush = true
		}
		f.event.shouldFlush = f.event.shouldFlush || shouldFlush
		if _, err := f.writePendingString(line); err != nil {
			f.handlePendingWriteError(err)
		} else if _, err := f.writePendingString("\n"); err != nil {
			f.handlePendingWriteError(err)
		} else {
			f.event.inProgress = true
		}
	}

	// Record first token time
	if !f.guardFirstOutput && startsVisibleOutput {
		f.visibleOutputObserved = true
	}
	if !f.guardFirstOutput && f.firstTokenMs == nil && startsTTFT {
		ms := int(time.Since(f.startTime).Milliseconds())
		if startsLocalFirstEventTTFT {
			if f.localFirstEventTTFTMs == nil {
				f.localFirstEventTTFTMs = &ms
			}
		} else {
			f.firstTokenMs = &ms
		}
		f.stopFirstOutputTimer()
	}
	if !plainTextDelta {
		f.service.parseSSEUsageBytes(dataBytes, f.usage)
	}
}

func (f *openAIResponsesStream) handleFailureEnvelope(dataBytes []byte, eventType, failureEnvelopeMessage string) bool {
	f.sawResponseFailedEvent = eventType == "response.failed"
	f.failedMessage = failureEnvelopeMessage
	if f.failedMessage == "" {
		f.failedMessage = extractOpenAISSEErrorMessage(dataBytes)
	}
	// response.failed 自带上游已消耗的 usage（input token 通常已扣）；必须先解析
	// 再打 cyber 标记，否则 mark 记到的是解析前的 0，导致流式 cyber 按 0 token 计费
	// 而漏记真实用量。对齐 WS V2 / Chat 流式路径（均先解析 usage 再 Mark）。
	f.service.parseSSEUsageBytes(dataBytes, f.usage)
	if hit, code, msg := detectOpenAICyberPolicy(dataBytes); hit {
		MarkOpsCyberPolicy(f.c, CyberPolicyMark{
			Code:            code,
			Message:         msg,
			Body:            truncateString(string(dataBytes), 4096),
			UpstreamStatus:  http.StatusOK,
			UpstreamInTok:   f.usage.InputTokens,
			UpstreamOutTok:  f.usage.OutputTokens,
			ReasoningTokens: f.usage.ReasoningTokens,
		})
	}
	clientHadSemanticOutput := openAIStreamClientOutputStarted(f.c, f.clientOutputStarted)
	if !clientHadSemanticOutput {
		if handledErr, handled := f.service.handleOpenAIResponseFailedBeforeOutput(
			f.c, f.account, false, f.upstreamRequestID, dataBytes, f.failedMessage, f.upstreamHeaders, f.mappedModel,
		); handled {
			f.sawFailedEvent = true
			// A type:error envelope is terminal in practice even though it is
			// not part of the Responses terminal-event enum.
			f.sawTerminalEvent = true
			f.earlyErr = handledErr
			return true
		}
	} else if openAIStreamFailureIsExplicitlyRetryable(dataBytes, f.failedMessage) {
		f.service.applyOpenAICapacityModelCooldownForRequest(f.c, f.account, dataBytes, f.mappedModel)
		f.service.recordOpenAIStreamUpstreamError(f.c, f.account, false, f.upstreamRequestID, openAIStreamFailedAfterOutputKind, dataBytes, f.failedMessage)
		if !f.capacityFailoverSuppressedLogged && isOpenAIUpstreamCapacityShedEvent(dataBytes) {
			logOpenAICapacityFailoverSuppressed(f.ctx, f.account, "native_sse", f.upstreamRequestID, eventType)
			f.capacityFailoverSuppressedLogged = true
		}
		accountID := int64(0)
		if f.account != nil {
			accountID = f.account.ID
		}
		logger.LegacyPrintf("service.openai_gateway", "OpenAI response.failed after semantic output; failover skipped: response already committed account=%d request_id=%s", accountID, f.upstreamRequestID)
	}
	f.sawFailedEvent = true
	if eventType == "error" {
		f.sawTerminalEvent = true
	}
	return false
}
