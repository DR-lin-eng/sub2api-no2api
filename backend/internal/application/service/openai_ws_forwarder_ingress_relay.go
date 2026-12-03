package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaitiming"
	"github.com/tidwall/gjson"
)

type openAIWSIngressRelay struct {
	*openAIWSIngressSession
	turn                   int
	lease                  *openAIWSConnLease
	payload                openAIWSClientPayload
	startedAt              time.Time
	stream                 bool
	previousResponseID     string
	previousResponseIDKind string
	promptCacheKey         string
	storeDisabled          bool
	hasFunctionCallOutput  bool
	// allowPrevResponseRecovery permits hiding previous_response_not_found
	// from the client so the session can replay the turn once with full input.
	allowPrevResponseRecovery bool
	// terminateOnRelayedError ends the turn after a relayed
	// previous_response_not_found, which upstream sends without a terminal event.
	terminateOnRelayedError bool

	responseID            string
	usage                 OpenAIUsage
	imageCounter          *openAIImageOutputCounter
	replayCollector       openAIWSToolCallReplayCollector
	modelObserver         upstreamResponseModelObserver
	timing                openaitiming.Collector
	firstTokenMs          *int
	localFirstEventTTFTMs *int
	eventCount            int
	tokenEventCount       int
	terminalEventCount    int
	firstEventType        string
	lastEventType         string
	responseTurnState     string
	needModelReplace      bool
	mappedModel           string
	mappedModelBytes      []byte

	wroteDownstream         bool
	clientDisconnected      bool
	rateLimitsPreambleOpen  bool
	rateLimitsPreamble      [][]byte
	rateLimitsPreambleBytes int
	bufferSemanticPreamble  bool
	semanticPreamble        [][]byte
	semanticPreambleBytes   int
}

func (p *openAIWSIngressPooledSession) sendAndRelay() (*OpenAIForwardResult, error) {
	relay := openAIWSIngressRelay{openAIWSIngressSession: p.openAIWSIngressSession, turn: p.turn, lease: p.lease, payload: p.current}
	relay.allowPrevResponseRecovery = !p.previousResponseRecoveryTried &&
		p.replayInputComplete &&
		!p.hasCurrentOrReplayFunctionCallOutput(p.current.payloadRaw)
	if err := relay.sendRequest(); err != nil {
		return nil, err
	}
	relay.prepareResponse()
	return relay.readResponse()
}

func (r *openAIWSIngressRelay) sendRequest() error {
	if r.lease == nil {
		return errors.New("upstream websocket lease is nil")
	}
	if err := r.service.admitOpenAIOAuthGatewayModelRequest(withOpenAIOAuthGatewayTurnKey(r.ctx, r.turn), r.account); err != nil {
		mappedErr := openAIOAuthGatewayRateLimitWSFailover(err, r.turn, r.payload.payloadRaw)
		if _, currentTurn := OpenAIWSCurrentTurnRetryPayload(mappedErr); currentTurn {
			return wrapOpenAIWSIngressTurnError("account_rate_limit", mappedErr, false)
		}
		return mappedErr
	}
	r.startedAt = time.Now()
	r.service.notifyOpenAIUsageActivity(r.account)
	upstreamPayload, err := normalizeOpenAIWSCodexStringInput(r.account, r.payload.payloadRaw)
	if err != nil {
		return wrapOpenAIWSIngressTurnError("normalize_input", err, false)
	}
	if err := r.lease.WriteJSONWithContextTimeout(r.ctx, json.RawMessage(upstreamPayload), r.service.openAIWSWriteTimeout()); err != nil {
		return wrapOpenAIWSIngressTurnError(
			"write_upstream",
			fmt.Errorf("write upstream websocket request: %w", err),
			false,
		)
	}
	if r.debug {
		logOpenAIWSModeDebug(
			"ingress_ws_turn_request_sent account_id=%d turn=%d conn_id=%s payload_bytes=%d",
			r.account.ID,
			r.turn,
			truncateOpenAIWSLogValue(r.lease.ConnID(), openAIWSIDValueMaxLen),
			r.payload.payloadBytes,
		)
	}

	return nil
}

func (r *openAIWSIngressRelay) prepareResponse() {
	r.imageCounter = newOpenAIImageOutputCounter()
	r.stream = openAIWSPayloadBoolFromRaw(r.payload.payloadRaw, "stream", true)
	r.previousResponseID = openAIWSPayloadStringFromRaw(r.payload.payloadRaw, "previous_response_id")
	r.previousResponseIDKind = ClassifyOpenAIPreviousResponseIDKind(r.previousResponseID)
	r.promptCacheKey = openAIWSPayloadStringFromRaw(r.payload.payloadRaw, "prompt_cache_key")
	r.storeDisabled = r.service.isOpenAIWSStoreDisabledInRequestRaw(r.payload.payloadRaw, r.account)
	r.hasFunctionCallOutput = openAIWSRawPayloadHasToolCallOutput(r.payload.payloadRaw)

	r.rateLimitsPreambleOpen = r.account.BypassesLocalOpenAI429SchedulingBlocks()
	r.rateLimitsPreamble = make([][]byte, 0, 2)
	// The attempt keeps Codex control frames private until the first semantic output or terminal event.
	r.bufferSemanticPreamble = r.account.IsOpenAIOAuth()
	r.semanticPreamble = make([][]byte, 0, 4)
	if r.payload.originalModel != "" {
		r.mappedModel = strings.TrimSpace(gjson.GetBytes(r.payload.payloadRaw, "model").String())
		if r.mappedModel == "" {
			r.mappedModel = normalizeOpenAIModelForUpstream(r.account, r.account.GetMappedModel(r.payload.originalModel))
		}
		r.needModelReplace = r.mappedModel != "" && r.mappedModel != r.payload.originalModel
		if r.needModelReplace {
			r.mappedModelBytes = []byte(r.mappedModel)
		}
	}
}

func (r *openAIWSIngressRelay) readResponse() (*OpenAIForwardResult, error) {
	for {
		upstreamMessage, readErr := r.lease.ReadMessageWithContextTimeout(r.ctx, r.service.openAIWSReadTimeout())
		if readErr != nil {
			r.lease.MarkBroken()
			return nil, wrapOpenAIWSIngressTurnError(
				"read_upstream",
				fmt.Errorf("read upstream websocket event: %w", readErr),
				r.wroteDownstream,
			)
		}

		result, err := r.relayEvent(upstreamMessage)
		if err != nil || result != nil {
			return result, err
		}
	}
}

func (r *openAIWSIngressRelay) relayEvent(upstreamMessage []byte) (*OpenAIForwardResult, error) {
	if normalized, changed := normalizeCompletedImageGenerationStatus(upstreamMessage); changed {
		upstreamMessage = normalized
	}

	eventType, eventResponseID, _ := parseOpenAIWSEventEnvelope(upstreamMessage)
	r.service.observeCodexEncryptedContentPayload(r.ctx, r.c, r.account, r.mappedModel, upstreamMessage, "ws_ingress")
	MarkOpenAIVerificationRecommendation(r.c, upstreamMessage, http.StatusOK)
	if eventType == "codex.response.metadata" {
		metadataHeaders := make(http.Header)
		r.responseTurnState = captureOpenAICodexTurnStateMetadata(metadataHeaders, upstreamMessage)
	}
	r.modelObserver.ObserveOpenAI(upstreamMessage, eventType)
	r.timing.Observe(upstreamMessage, eventType)
	if r.responseID == "" && eventResponseID != "" {
		r.responseID = eventResponseID
	}
	if eventType != "" {
		r.eventCount++
		if r.firstEventType == "" {
			r.firstEventType = eventType
		}
		r.lastEventType = eventType
	}
	if r.firstTokenMs == nil && r.localFirstEventTTFTMs == nil && isOpenAILocalFirstEventType(eventType) {
		ms := int(time.Since(r.startedAt).Milliseconds())
		r.localFirstEventTTFTMs = &ms
	}
	if r.rateLimitsPreambleOpen && isOpenAIWSRateLimitsPreamble(eventType) {
		if r.rateLimitsPreambleBytes+len(upstreamMessage) <= openAIStreamPreOutputBufferLimit {
			buffered := append([]byte(nil), upstreamMessage...)
			r.rateLimitsPreamble = append(r.rateLimitsPreamble, buffered)
			r.rateLimitsPreambleBytes += len(buffered)
			return nil, nil
		}
		r.discardRateLimitsPreamble("buffer_limit")
		if r.debug {
			logOpenAIWSModeDebug(
				"ingress_ws_rate_limits_preamble_drop account_id=%d turn=%d conn_id=%s bytes=%d limit=%d",
				r.account.ID,
				r.turn,
				truncateOpenAIWSLogValue(r.lease.ConnID(), openAIWSIDValueMaxLen),
				len(upstreamMessage),
				openAIStreamPreOutputBufferLimit,
			)
		}
		return nil, nil
	}
	isTerminalEvent := isOpenAIWSTerminalEvent(eventType)
	if r.bufferSemanticPreamble && !r.wroteDownstream && eventType != "error" && !isTerminalEvent &&
		!openAIStreamDataStartsClientOutput(string(upstreamMessage), eventType) {
		if r.semanticPreambleBytes+len(upstreamMessage) <= openAIStreamPreOutputBufferLimit {
			buffered := append([]byte(nil), upstreamMessage...)
			if r.needModelReplace && len(r.mappedModelBytes) > 0 && openAIWSEventMayContainModel(eventType) && bytes.Contains(buffered, r.mappedModelBytes) {
				buffered = replaceOpenAIWSMessageModel(buffered, r.mappedModel, r.payload.originalModel)
			}
			r.semanticPreamble = append(r.semanticPreamble, buffered)
			r.semanticPreambleBytes += len(buffered)
			r.replayCollector.AddEvent(eventType, buffered)
			return nil, nil
		}
		if err := r.flushSemanticPreamble("buffer_limit"); err != nil {
			return nil, err
		}
	}
	if openAIWSEventShouldParseUsage(eventType) {
		parseOpenAIWSResponseUsageFromCompletedEvent(upstreamMessage, &r.usage)
	}
	if eventType == "error" || eventType == "response.failed" {
		markOpenAICyberPolicyEvent(r.c, upstreamMessage, http.StatusOK, &r.usage)
	}

	if err := r.handleUpstreamErrorEvent(eventType, upstreamMessage); err != nil {
		return nil, err
	}
	if err := r.flushRateLimitsPreamble(eventType); err != nil {
		return nil, err
	}
	if err := r.flushSemanticPreamble(eventType); err != nil {
		return nil, err
	}
	r.rateLimitsPreambleOpen = false
	isTokenEvent := isOpenAIWSTokenEvent(eventType)
	isTTFTEvent := isOpenAIWSTTFTEvent(eventType, r.visibleOutputTTFT)
	if isTokenEvent {
		r.tokenEventCount++
	}
	if isTerminalEvent {
		r.terminalEventCount++
	}
	isLocalFirstEventTTFT := isOpenAILocalFirstEventType(eventType)
	if isTTFTEvent && (r.firstTokenMs == nil || isLocalFirstEventTTFT) {
		ms := int(time.Since(r.startedAt).Milliseconds())
		if isLocalFirstEventTTFT {
			if r.localFirstEventTTFTMs == nil {
				r.localFirstEventTTFTMs = &ms
			}
		} else if r.firstTokenMs == nil {
			r.firstTokenMs = &ms
		}
	}

	r.imageCounter.AddSSEData(upstreamMessage)

	if !r.clientDisconnected {
		if r.needModelReplace && len(r.mappedModelBytes) > 0 && openAIWSEventMayContainModel(eventType) && bytes.Contains(upstreamMessage, r.mappedModelBytes) {
			upstreamMessage = replaceOpenAIWSMessageModel(upstreamMessage, r.mappedModel, r.payload.originalModel)
		}
		if openAIWSEventMayContainToolCalls(eventType) && openAIWSMessageLikelyContainsToolCalls(upstreamMessage) {
			if corrected, changed := r.service.toolCorrector.CorrectToolCallsInSSEBytes(upstreamMessage); changed {
				upstreamMessage = corrected
			}
		}
		r.replayCollector.AddEvent(eventType, upstreamMessage)
		// Only rewrite the downstream copy. Account health and retry
		// classification below must continue to inspect the original code.
		clientMessage := upstreamMessage
		if eventType == "error" || eventType == "response.failed" {
			if rewritten, changed := sanitizeOpenAICapacityShedErrorCodeForClient(clientMessage); changed {
				clientMessage = rewritten
			}
		}
		if err := r.writeDownstreamMessage(clientMessage); err != nil {
			return nil, err
		}
	}

	if isTerminalEvent || r.terminateOnRelayedError {
		return r.completeResponse(upstreamMessage), nil
	}
	return nil, nil
}

func (r *openAIWSIngressRelay) handleUpstreamErrorEvent(eventType string, upstreamMessage []byte) error {
	if eventType == "error" {
		canonicalModel := canonicalOpenAIAccountSchedulingModel(r.account, r.payload.originalModel)
		r.service.handleOpenAIWSErrorEventTransientFailure(r.ctx, r.account, canonicalModel, r.lease.HandshakeHeaders(), upstreamMessage)
		errCodeRaw, errTypeRaw, errMsgRaw := parseOpenAIWSErrorEventFields(upstreamMessage)
		r.service.persistOpenAIWSRateLimitSignal(r.ctx, r.account, r.lease.HandshakeHeaders(), upstreamMessage, errCodeRaw, errTypeRaw, errMsgRaw)
		fallbackReason, _ := classifyOpenAIWSErrorEventFromRaw(errCodeRaw, errTypeRaw, errMsgRaw)
		if fallbackReason == "invalid_encrypted_content" {
			r.service.markCodexContinuationExternalOnInvalidEncryptedContent(r.ctx, r.c)
		}
		errCode, errType, errMessage := summarizeOpenAIWSErrorEventFieldsFromRaw(errCodeRaw, errTypeRaw, errMsgRaw)
		recoverablePrevNotFound := fallbackReason == openAIWSIngressStagePreviousResponseNotFound &&
			r.previousResponseID != "" &&
			r.allowPrevResponseRecovery &&
			!r.hasFunctionCallOutput &&
			r.service.openAIWSIngressPreviousResponseRecoveryEnabled() &&
			!codexContinuationRecoveryForbidden(r.c) &&
			!r.wroteDownstream
		if recoverablePrevNotFound {
			// 可恢复场景使用非 error 关键字日志，避免被 LegacyPrintf 误判为 ERROR 级别。
			logOpenAIWSModeInfo(
				"ingress_ws_prev_response_recoverable account_id=%d turn=%d conn_id=%s idx=%d reason=%s code=%s type=%s message=%s previous_response_id=%s previous_response_id_kind=%s response_id=%s store_disabled=%v has_prompt_cache_key=%v",
				r.account.ID,
				r.turn,
				truncateOpenAIWSLogValue(r.lease.ConnID(), openAIWSIDValueMaxLen),
				r.eventCount,
				truncateOpenAIWSLogValue(fallbackReason, openAIWSLogValueMaxLen),
				errCode,
				errType,
				errMessage,
				truncateOpenAIWSLogValue(r.previousResponseID, openAIWSIDValueMaxLen),
				normalizeOpenAIWSLogValue(r.previousResponseIDKind),
				truncateOpenAIWSLogValue(r.responseID, openAIWSIDValueMaxLen),
				r.storeDisabled,
				r.promptCacheKey != "",
			)
		} else {
			logOpenAIWSModeInfo(
				"ingress_ws_error_event account_id=%d turn=%d conn_id=%s idx=%d fallback_reason=%s err_code=%s err_type=%s err_message=%s previous_response_id=%s previous_response_id_kind=%s response_id=%s store_disabled=%v has_prompt_cache_key=%v",
				r.account.ID,
				r.turn,
				truncateOpenAIWSLogValue(r.lease.ConnID(), openAIWSIDValueMaxLen),
				r.eventCount,
				truncateOpenAIWSLogValue(fallbackReason, openAIWSLogValueMaxLen),
				errCode,
				errType,
				errMessage,
				truncateOpenAIWSLogValue(r.previousResponseID, openAIWSIDValueMaxLen),
				normalizeOpenAIWSLogValue(r.previousResponseIDKind),
				truncateOpenAIWSLogValue(r.responseID, openAIWSIDValueMaxLen),
				r.storeDisabled,
				r.promptCacheKey != "",
			)
		}
		// previous_response_not_found 在 ingress 模式支持单次恢复重试：
		// 不把该 error 直接下发客户端，而是由上层去掉 previous_response_id 后重放当前 turn。
		if recoverablePrevNotFound {
			r.lease.MarkBroken()
			errMsg := strings.TrimSpace(errMsgRaw)
			if errMsg == "" {
				errMsg = "previous response not found"
			}
			return wrapOpenAIWSIngressTurnError(
				openAIWSIngressStagePreviousResponseNotFound,
				errors.New(errMsg),
				false,
			)
		}
		if fallbackReason == openAIWSIngressStagePreviousResponseNotFound {
			r.terminateOnRelayedError = true
		}
		if !r.wroteDownstream && (isOpenAIWSOverloadError(errCodeRaw, errTypeRaw, errMsgRaw) || isOpenAIWSOverloadPayload(upstreamMessage)) {
			r.discardRateLimitsPreamble("503_overload_error")
			r.discardSemanticPreamble("503_overload_error")
			r.lease.MarkBroken()
			return newOpenAIWSOverloadFailoverError(
				r.lease.HandshakeHeaders(), upstreamMessage, errMsgRaw,
			)
		}
		if !r.wroteDownstream && isOpenAIWSRateLimitError(errCodeRaw, errTypeRaw, errMsgRaw) {
			r.discardRateLimitsPreamble("429_error")
			r.lease.MarkBroken()
			return &UpstreamFailoverError{
				StatusCode:      http.StatusTooManyRequests,
				ResponseBody:    append([]byte(nil), upstreamMessage...),
				ResponseHeaders: cloneHeader(r.lease.HandshakeHeaders()),
			}
		}
	}
	if eventType == "response.failed" && !r.wroteDownstream && isOpenAIWSOverloadPayload(upstreamMessage) {
		canonicalModel := canonicalOpenAIAccountSchedulingModel(r.account, r.payload.originalModel)
		r.service.handleOpenAIWSTerminalTransientFailure(r.ctx, r.account, canonicalModel, r.lease.HandshakeHeaders(), upstreamMessage)
		r.discardRateLimitsPreamble("503_overload_response_failed")
		r.discardSemanticPreamble("503_overload_response_failed")
		r.lease.MarkBroken()
		return newOpenAIWSOverloadFailoverError(
			r.lease.HandshakeHeaders(), upstreamMessage,
			strings.TrimSpace(gjson.GetBytes(upstreamMessage, "response.error.message").String()),
		)
	}

	if eventType == "response.failed" && r.account.BypassesLocalOpenAI429SchedulingBlocks() &&
		!r.wroteDownstream && openAIWSPayloadStatusCode(upstreamMessage) == http.StatusTooManyRequests {
		canonicalModel := canonicalOpenAIAccountSchedulingModel(r.account, r.payload.originalModel)
		r.service.handleOpenAIWSTerminalTransientFailure(r.ctx, r.account, canonicalModel, r.lease.HandshakeHeaders(), upstreamMessage)
		r.discardRateLimitsPreamble("429_response_failed")
		r.lease.MarkBroken()
		return &UpstreamFailoverError{
			StatusCode:      http.StatusTooManyRequests,
			ResponseBody:    append([]byte(nil), upstreamMessage...),
			ResponseHeaders: cloneHeader(r.lease.HandshakeHeaders()),
		}
	}

	return nil
}

func (r *openAIWSIngressRelay) completeResponse(upstreamMessage []byte) *OpenAIForwardResult {
	canonicalModel := canonicalOpenAIAccountSchedulingModel(r.account, r.payload.originalModel)
	terminalEvent := "error"
	if !r.terminateOnRelayedError {
		terminalEvent = r.service.handleOpenAIWSTerminalTransientFailure(r.ctx, r.account, canonicalModel, r.lease.HandshakeHeaders(), upstreamMessage)
	}
	if r.localFirstEventTTFTMs != nil &&
		(terminalEvent == "response.completed" || terminalEvent == "response.done") {
		r.firstTokenMs = r.localFirstEventTTFTMs
	}
	if terminalEvent == "response.completed" || terminalEvent == "response.done" {
		r.service.observeOpenAICodexTurnState(r.ctx, r.c, r.account, r.mappedModel, r.responseTurnState)
	}
	// 客户端已断连时，上游连接的 session 状态不可信，标记 broken 避免回池复用。
	if r.clientDisconnected {
		r.lease.MarkBroken()
	}
	firstTokenMsValue := -1
	if r.firstTokenMs != nil {
		firstTokenMsValue = *r.firstTokenMs
	}
	if r.debug {
		logOpenAIWSModeDebug(
			"ingress_ws_turn_completed account_id=%d turn=%d conn_id=%s response_id=%s duration_ms=%d events=%d token_events=%d terminal_events=%d first_event=%s last_event=%s first_token_ms=%d client_disconnected=%v",
			r.account.ID,
			r.turn,
			truncateOpenAIWSLogValue(r.lease.ConnID(), openAIWSIDValueMaxLen),
			truncateOpenAIWSLogValue(r.responseID, openAIWSIDValueMaxLen),
			time.Since(r.startedAt).Milliseconds(),
			r.eventCount,
			r.tokenEventCount,
			r.terminalEventCount,
			truncateOpenAIWSLogValue(r.firstEventType, openAIWSLogValueMaxLen),
			truncateOpenAIWSLogValue(r.lastEventType, openAIWSLogValueMaxLen),
			firstTokenMsValue,
			r.clientDisconnected,
		)
	}
	imageCount := r.imageCounter.Count()
	result := &OpenAIForwardResult{
		RequestID:                     r.responseID,
		Usage:                         r.usage,
		Model:                         r.payload.originalModel,
		UpstreamModel:                 r.mappedModel,
		UpstreamResponseModel:         r.modelObserver.Model(),
		OpenAITiming:                  r.timing.Snapshot(),
		UpstreamResponseModelConflict: r.modelObserver.Conflict(),
		ServiceTier:                   extractOpenAIServiceTierFromBody(r.payload.payloadRaw),
		ReasoningEffort:               ApplyThinkingEnabledFallback(extractOpenAIReasoningEffortFromBody(r.payload.payloadRaw, r.mappedModel, r.payload.originalModel), r.payload.payloadRaw, r.mappedModel),
		RequestedReasoningEffort:      r.payload.requestedReasoningEffort,
		Stream:                        r.stream,
		OpenAIWSMode:                  true,
		UpstreamTerminalEvent:         terminalEvent,
		ResponseHeaders:               r.lease.HandshakeHeaders(),
		Duration:                      time.Since(r.startedAt),
		FirstTokenMs:                  r.firstTokenMs,
	}
	if !r.terminateOnRelayedError {
		result.wsReplayOutputsComplete = r.replayCollector.ReplayComplete()
		if replayInput := r.replayCollector.Items(); len(replayInput) > 0 {
			result.wsReplayInput = replayInput
			result.wsReplayInputExists = true
		}
	}
	if imageCount > 0 {
		result.ImageCount = imageCount
		result.ImageSize = r.payload.imageSizeTier
		result.ImageInputSize = r.payload.imageInputSize
		result.ImageOutputSizes = r.imageCounter.Sizes()
		result.BillingModel = r.payload.imageBillingModel
	}
	return result
}

func (r *openAIWSIngressRelay) writeDownstreamMessage(message []byte) error {
	if r.clientDisconnected {
		return nil
	}
	if err := r.writeClientMessage(message); err != nil {
		if isOpenAIWSClientDisconnectError(err) {
			r.clientDisconnected = true
			closeStatus, closeReason := summarizeOpenAIWSReadCloseError(err)
			logOpenAIWSModeInfo(
				"ingress_ws_client_disconnected_drain account_id=%d turn=%d conn_id=%s close_status=%s close_reason=%s",
				r.account.ID,
				r.turn,
				truncateOpenAIWSLogValue(r.lease.ConnID(), openAIWSIDValueMaxLen),
				closeStatus,
				truncateOpenAIWSLogValue(closeReason, openAIWSHeaderValueMaxLen),
			)
			return nil
		}
		return wrapOpenAIWSIngressTurnError(
			"write_client",
			fmt.Errorf("write client websocket event: %w", err),
			r.wroteDownstream,
		)
	}
	r.wroteDownstream = true
	return nil
}

func (r *openAIWSIngressRelay) flushRateLimitsPreamble(reason string) error {
	if len(r.rateLimitsPreamble) == 0 {
		return nil
	}
	for _, buffered := range r.rateLimitsPreamble {
		if err := r.writeDownstreamMessage(buffered); err != nil {
			return err
		}
	}
	if r.debug {
		logOpenAIWSModeDebug(
			"ingress_ws_rate_limits_preamble_flush account_id=%d turn=%d conn_id=%s reason=%s frames=%d bytes=%d",
			r.account.ID,
			r.turn,
			truncateOpenAIWSLogValue(r.lease.ConnID(), openAIWSIDValueMaxLen),
			truncateOpenAIWSLogValue(reason, openAIWSLogValueMaxLen),
			len(r.rateLimitsPreamble),
			r.rateLimitsPreambleBytes,
		)
	}
	r.rateLimitsPreamble = r.rateLimitsPreamble[:0]
	r.rateLimitsPreambleBytes = 0
	return nil
}

func (r *openAIWSIngressRelay) discardRateLimitsPreamble(reason string) {
	if r.debug && len(r.rateLimitsPreamble) > 0 {
		logOpenAIWSModeDebug(
			"ingress_ws_rate_limits_preamble_discard account_id=%d turn=%d conn_id=%s reason=%s frames=%d bytes=%d",
			r.account.ID,
			r.turn,
			truncateOpenAIWSLogValue(r.lease.ConnID(), openAIWSIDValueMaxLen),
			truncateOpenAIWSLogValue(reason, openAIWSLogValueMaxLen),
			len(r.rateLimitsPreamble),
			r.rateLimitsPreambleBytes,
		)
	}
	r.rateLimitsPreamble = r.rateLimitsPreamble[:0]
	r.rateLimitsPreambleBytes = 0
}

func (r *openAIWSIngressRelay) flushSemanticPreamble(reason string) error {
	if len(r.semanticPreamble) == 0 {
		return nil
	}
	for _, buffered := range r.semanticPreamble {
		if err := r.writeDownstreamMessage(buffered); err != nil {
			return err
		}
	}
	if r.debug {
		logOpenAIWSModeDebug(
			"ingress_ws_semantic_preamble_flush account_id=%d turn=%d conn_id=%s reason=%s frames=%d bytes=%d",
			r.account.ID,
			r.turn,
			truncateOpenAIWSLogValue(r.lease.ConnID(), openAIWSIDValueMaxLen),
			truncateOpenAIWSLogValue(reason, openAIWSLogValueMaxLen),
			len(r.semanticPreamble),
			r.semanticPreambleBytes,
		)
	}
	r.semanticPreamble = r.semanticPreamble[:0]
	r.semanticPreambleBytes = 0
	return nil
}

func (r *openAIWSIngressRelay) discardSemanticPreamble(reason string) {
	if r.debug && len(r.semanticPreamble) > 0 {
		logOpenAIWSModeDebug(
			"ingress_ws_semantic_preamble_discard account_id=%d turn=%d conn_id=%s reason=%s frames=%d bytes=%d",
			r.account.ID,
			r.turn,
			truncateOpenAIWSLogValue(r.lease.ConnID(), openAIWSIDValueMaxLen),
			truncateOpenAIWSLogValue(reason, openAIWSLogValueMaxLen),
			len(r.semanticPreamble),
			r.semanticPreambleBytes,
		)
	}
	r.semanticPreamble = r.semanticPreamble[:0]
	r.semanticPreambleBytes = 0
}
