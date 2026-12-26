package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaitiming"

	"github.com/tidwall/gjson"
)

type openAIWSIngressRelay struct {
	*openAIWSIngressSession
	turn                   int
	lease                  *openaiws.OpenAIWSConnLease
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
	usage                 domain.OpenAIUsage
	imageCounter          *gatewayprotocol.OpenAIImageOutputCounter
	replayCollector       openAIWSToolCallReplayCollector
	toolHistory           *openAIWSToolHistory
	modelObserver         gatewayprotocol.UpstreamResponseModelObserver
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
	lineage                 openAIInvalidEncryptedTurnTracker
}

func (p *openAIWSIngressPooledSession) sendAndRelay() (*domain.OpenAIForwardResult, error) {
	relay := openAIWSIngressRelay{openAIWSIngressSession: p.openAIWSIngressSession, turn: p.turn, lease: p.lease, payload: p.current}
	relay.lineage = openAIInvalidEncryptedTurnTracker{service: p.service, c: p.c, account: p.account, session: p.sessionHash}
	if p.account.IsOpenAI() {
		relay.toolHistory = &p.toolHistory
	}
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
	if err := r.service.AdmitOpenAIOAuthGatewayModelRequest(withOpenAIOAuthGatewayTurnKey(r.ctx, r.turn), r.account); err != nil {
		mappedErr := openAIOAuthGatewayRateLimitWSFailover(err, r.turn, r.payload.payloadRaw)
		if _, currentTurn := openaiws.OpenAIWSCurrentTurnRetryPayload(mappedErr); currentTurn {
			return openaiws.WrapOpenAIWSIngressTurnError("account_rate_limit", mappedErr, false)
		}
		return mappedErr
	}
	r.startedAt = time.Now()
	upstreamPayload, err := openaiws.NormalizeOpenAIWSCodexStringInput(r.account, r.payload.payloadRaw)
	if err != nil {
		return openaiws.WrapOpenAIWSIngressTurnError("normalize_input", err, false)
	}
	if r.account.IsOpenAI() && r.service.invalidEncryptedLineage.Load() != nil {
		scope := invalidEncryptedScopeForSession(r.c, r.account, r.sessionHash, upstreamPayload)
		upstreamPayload = r.service.stripKnownInvalidEncrypted(r.c, r.account, upstreamPayload, scope)
		r.lineage.scope = scope
	}
	r.lineage.payload = upstreamPayload
	if err := checkOpenAIDispatch(r.ctx); err != nil {
		return err
	}
	r.service.notifyOpenAIUsageActivity(r.account)
	if err := r.lease.WriteJSONWithContextTimeout(r.ctx, json.RawMessage(upstreamPayload), r.service.openAIWSWriteTimeout()); err != nil {
		return openaiws.WrapOpenAIWSIngressTurnError(
			"write_upstream",
			fmt.Errorf("write upstream websocket request: %w", err),
			false,
		)
	}
	if r.debug {
		openaiws.LogOpenAIWSModeDebug(
			"ingress_ws_turn_request_sent account_id=%d turn=%d conn_id=%s payload_bytes=%d",
			r.account.ID,
			r.turn,
			openaiws.TruncateOpenAIWSLogValue(r.lease.ConnID(), openaiws.OpenAIWSIDValueMaxLen),
			r.payload.payloadBytes,
		)
	}

	return nil
}

func (r *openAIWSIngressRelay) prepareResponse() {
	r.imageCounter = gatewayprotocol.NewOpenAIImageOutputCounter()
	r.stream = openaiws.OpenAIWSPayloadBoolFromRaw(r.payload.payloadRaw, "stream", true)
	r.previousResponseID = openaiws.OpenAIWSPayloadStringFromRaw(r.payload.payloadRaw, "previous_response_id")
	r.previousResponseIDKind = ClassifyOpenAIPreviousResponseIDKind(r.previousResponseID)
	r.promptCacheKey = openaiws.OpenAIWSPayloadStringFromRaw(r.payload.payloadRaw, "prompt_cache_key")
	r.storeDisabled = r.service.isOpenAIWSStoreDisabledInRequestRaw(r.payload.payloadRaw, r.account)
	r.hasFunctionCallOutput = openaiws.OpenAIWSRawPayloadHasToolCallOutput(r.payload.payloadRaw)

	r.rateLimitsPreambleOpen = r.account.BypassesLocalOpenAI429SchedulingBlocks()
	r.rateLimitsPreamble = make([][]byte, 0, 2)
	// The attempt keeps Codex control frames private until the first semantic output or terminal event.
	r.bufferSemanticPreamble = r.account.IsOpenAIOAuth() || (r.hasFunctionCallOutput && r.account.IsOpenAI() && openAIToolResultTurn(r.payload.payloadRaw))
	r.semanticPreamble = make([][]byte, 0, 4)
	if r.payload.originalModel != "" {
		r.mappedModel = strings.TrimSpace(gjson.GetBytes(r.payload.payloadRaw, "model").String())
		if r.mappedModel == "" {
			r.mappedModel = domain.NormalizeOpenAIModelForUpstream(r.account, r.account.GetMappedModel(r.payload.originalModel))
		}
		r.needModelReplace = r.mappedModel != "" && r.mappedModel != r.payload.originalModel
		if r.needModelReplace {
			r.mappedModelBytes = []byte(r.mappedModel)
		}
	}
}

func (r *openAIWSIngressRelay) readResponse() (*domain.OpenAIForwardResult, error) {
	defer r.lineage.flush()
	for {
		upstreamMessage, readErr := r.lease.ReadMessageWithContextTimeout(r.ctx, r.service.openAIWSReadTimeout())
		if readErr != nil {
			r.lease.MarkBroken()
			return nil, openaiws.WrapOpenAIWSIngressTurnError(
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

func (r *openAIWSIngressRelay) relayEvent(upstreamMessage []byte) (*domain.OpenAIForwardResult, error) {
	if normalized, changed := normalizeCompletedImageGenerationStatus(upstreamMessage); changed {
		upstreamMessage = normalized
	}

	eventType, eventResponseID, _ := openaiws.ParseOpenAIWSEventEnvelope(upstreamMessage)
	if r.account.IsOpenAI() && (eventType == "error" || eventType == "response.failed") {
		r.lineage.observe(upstreamMessage)
	}
	if !r.wroteDownstream && !r.clientDisconnected && r.hasFunctionCallOutput &&
		(eventType == "error" || eventType == "response.failed" || eventType == "") &&
		!isOpenAIWorkspaceIPEvent(r.account, upstreamMessage) && openAIToolResultRetryAllowed(r.c, r.account) && openAIToolResultTransientFailure(upstreamMessage) &&
		r.toolHistory != nil && r.toolHistory.isToolTurn() &&
		(r.turn > 1 || (openAIOriginalRequestReplaySafe(r.c) && openAICompleteToolResultRequest(r.payload.payloadRaw))) {
		r.lease.MarkBroken()
		return nil, r.service.toolResultFailover(r.ctx, r.c, r.account, r.lease.HandshakeHeaders(), upstreamMessage, r.mappedModel)
	}
	if eventType == "" && openAIResponsesCapacityFailure(upstreamMessage) {
		upstreamMessage, _ = normalizeOpenAIResponsesErrorEvent(upstreamMessage)
		eventType, eventResponseID, _ = openaiws.ParseOpenAIWSEventEnvelope(upstreamMessage)
	}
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
	if r.rateLimitsPreambleOpen && openaiws.IsOpenAIWSRateLimitsPreamble(eventType) {
		if r.rateLimitsPreambleBytes+len(upstreamMessage) <= appbilling.OpenAIStreamPreOutputBufferLimit {
			buffered := append([]byte(nil), upstreamMessage...)
			r.rateLimitsPreamble = append(r.rateLimitsPreamble, buffered)
			r.rateLimitsPreambleBytes += len(buffered)
			return nil, nil
		}
		r.discardRateLimitsPreamble("buffer_limit")
		if r.debug {
			openaiws.LogOpenAIWSModeDebug(
				"ingress_ws_rate_limits_preamble_drop account_id=%d turn=%d conn_id=%s bytes=%d limit=%d",
				r.account.ID,
				r.turn,
				openaiws.TruncateOpenAIWSLogValue(r.lease.ConnID(), openaiws.OpenAIWSIDValueMaxLen),
				len(upstreamMessage),
				appbilling.OpenAIStreamPreOutputBufferLimit,
			)
		}
		return nil, nil
	}
	isTerminalEvent := openaiws.IsOpenAIWSTerminalEvent(eventType)
	if r.bufferSemanticPreamble && !r.wroteDownstream && eventType != "error" && !isTerminalEvent &&
		!openAIStreamDataStartsClientOutput(string(upstreamMessage), eventType) {
		if r.semanticPreambleBytes+len(upstreamMessage) <= appbilling.OpenAIStreamPreOutputBufferLimit {
			buffered := append([]byte(nil), upstreamMessage...)
			if r.needModelReplace && len(r.mappedModelBytes) > 0 && openaiws.OpenAIWSEventMayContainModel(eventType) && bytes.Contains(buffered, r.mappedModelBytes) {
				buffered = openaiws.ReplaceOpenAIWSMessageModel(buffered, r.mappedModel, r.payload.originalModel)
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
	if openaiws.OpenAIWSEventShouldParseUsage(eventType) {
		openaiws.ParseOpenAIWSResponseUsageFromCompletedEvent(upstreamMessage, &r.usage)
	}
	if eventType == "response.incomplete" || gatewayprotocol.IsOpenAIRefusalStreamEvent(eventType, upstreamMessage) {
		gatewayprotocol.MarkOpenAIUpstreamSafetyEvent(r.c, 200, upstreamMessage, "")
	}
	if eventType == "error" || eventType == "response.failed" {
		if isOpenAIWorkspaceIPEvent(r.account, upstreamMessage) {
			if !r.wroteDownstream {
				r.lease.MarkBroken()
				return nil, newOpenAIWorkspaceIPFailure(nil)
			}
			upstreamMessage = openAIWorkspaceIPClientEvent(upstreamMessage)
			r.terminateOnRelayedError = eventType == "error"
		}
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
	isTokenEvent := openaiws.IsOpenAIWSTokenEvent(eventType)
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
		if r.needModelReplace && len(r.mappedModelBytes) > 0 && openaiws.OpenAIWSEventMayContainModel(eventType) && bytes.Contains(upstreamMessage, r.mappedModelBytes) {
			upstreamMessage = openaiws.ReplaceOpenAIWSMessageModel(upstreamMessage, r.mappedModel, r.payload.originalModel)
		}
		if openaiws.OpenAIWSEventMayContainToolCalls(eventType) && openaiws.OpenAIWSMessageLikelyContainsToolCalls(upstreamMessage) {
			if corrected, changed := r.service.toolCorrector.CorrectToolCallsInSSEBytes(upstreamMessage); changed {
				upstreamMessage = corrected
			}
		}
		r.replayCollector.AddEvent(eventType, upstreamMessage)
		if r.toolHistory != nil {
			r.toolHistory.observe(eventType, upstreamMessage)
		}
		// Only rewrite the downstream copy. Account health and retry
		// classification below must continue to inspect the original code.
		clientMessage := upstreamMessage
		if eventType == "error" || eventType == "response.failed" {
			if rewritten, changed := sanitizeOpenAICapacityShedErrorForClient(clientMessage); changed {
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
		errCodeRaw, errTypeRaw, errMsgRaw := openaiws.ParseOpenAIWSErrorEventFields(upstreamMessage)
		r.service.persistOpenAIWSRateLimitSignal(r.ctx, r.account, r.lease.HandshakeHeaders(), upstreamMessage, errCodeRaw, errTypeRaw, errMsgRaw)
		fallbackReason, _ := openaiws.ClassifyOpenAIWSErrorEventFromRaw(errCodeRaw, errTypeRaw, errMsgRaw)
		if fallbackReason == "invalid_encrypted_content" {
			r.service.markCodexContinuationExternalOnInvalidEncryptedContent(r.ctx, r.c)
		}
		errCode, errType, errMessage := openaiws.SummarizeOpenAIWSErrorEventFieldsFromRaw(errCodeRaw, errTypeRaw, errMsgRaw)
		recoverablePrevNotFound := fallbackReason == openaiws.OpenAIWSIngressStagePreviousResponseNotFound &&
			r.previousResponseID != "" &&
			r.allowPrevResponseRecovery &&
			!r.hasFunctionCallOutput &&
			r.service.openAIWSIngressPreviousResponseRecoveryEnabled() &&
			!codexContinuationRecoveryForbidden(r.c) &&
			!r.wroteDownstream
		if recoverablePrevNotFound {
			// 可恢复场景使用非 error 关键字日志，避免被 LegacyPrintf 误判为 ERROR 级别。
			openaiws.LogOpenAIWSModeInfo(
				"ingress_ws_prev_response_recoverable account_id=%d turn=%d conn_id=%s idx=%d reason=%s code=%s type=%s message=%s previous_response_id=%s previous_response_id_kind=%s response_id=%s store_disabled=%v has_prompt_cache_key=%v",
				r.account.ID,
				r.turn,
				openaiws.TruncateOpenAIWSLogValue(r.lease.ConnID(), openaiws.OpenAIWSIDValueMaxLen),
				r.eventCount,
				openaiws.TruncateOpenAIWSLogValue(fallbackReason, openaiws.OpenAIWSLogValueMaxLen),
				errCode,
				errType,
				errMessage,
				openaiws.TruncateOpenAIWSLogValue(r.previousResponseID, openaiws.OpenAIWSIDValueMaxLen),
				openaiws.NormalizeOpenAIWSLogValue(r.previousResponseIDKind),
				openaiws.TruncateOpenAIWSLogValue(r.responseID, openaiws.OpenAIWSIDValueMaxLen),
				r.storeDisabled,
				r.promptCacheKey != "",
			)
		} else {
			openaiws.LogOpenAIWSModeInfo(
				"ingress_ws_error_event account_id=%d turn=%d conn_id=%s idx=%d fallback_reason=%s err_code=%s err_type=%s err_message=%s previous_response_id=%s previous_response_id_kind=%s response_id=%s store_disabled=%v has_prompt_cache_key=%v",
				r.account.ID,
				r.turn,
				openaiws.TruncateOpenAIWSLogValue(r.lease.ConnID(), openaiws.OpenAIWSIDValueMaxLen),
				r.eventCount,
				openaiws.TruncateOpenAIWSLogValue(fallbackReason, openaiws.OpenAIWSLogValueMaxLen),
				errCode,
				errType,
				errMessage,
				openaiws.TruncateOpenAIWSLogValue(r.previousResponseID, openaiws.OpenAIWSIDValueMaxLen),
				openaiws.NormalizeOpenAIWSLogValue(r.previousResponseIDKind),
				openaiws.TruncateOpenAIWSLogValue(r.responseID, openaiws.OpenAIWSIDValueMaxLen),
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
			return openaiws.WrapOpenAIWSIngressTurnError(
				openaiws.OpenAIWSIngressStagePreviousResponseNotFound,
				errors.New(errMsg),
				false,
			)
		}
		if fallbackReason == openaiws.OpenAIWSIngressStagePreviousResponseNotFound {
			r.terminateOnRelayedError = true
		}
		if !r.wroteDownstream && (openaiws.IsOpenAIWSOverloadError(errCodeRaw, errTypeRaw, errMsgRaw) || openaiws.IsOpenAIWSOverloadPayload(upstreamMessage)) {
			r.discardRateLimitsPreamble("503_overload_error")
			r.discardSemanticPreamble("503_overload_error")
			r.lease.MarkBroken()
			return openaiws.NewOpenAIWSOverloadFailoverError(
				r.lease.HandshakeHeaders(), upstreamMessage, errMsgRaw,
			)
		}
		if !r.wroteDownstream && openaiws.IsOpenAIWSRateLimitError(errCodeRaw, errTypeRaw, errMsgRaw) {
			r.discardRateLimitsPreamble("429_error")
			r.lease.MarkBroken()
			return &domain.UpstreamFailoverError{
				StatusCode:      http.StatusTooManyRequests,
				ResponseBody:    append([]byte(nil), upstreamMessage...),
				ResponseHeaders: openaiws.CloneHeader(r.lease.HandshakeHeaders()),
			}
		}
	}
	if eventType == "response.failed" && !r.wroteDownstream && openaiws.IsOpenAIWSOverloadPayload(upstreamMessage) {
		canonicalModel := canonicalOpenAIAccountSchedulingModel(r.account, r.payload.originalModel)
		r.service.handleOpenAIWSTerminalTransientFailure(r.ctx, r.account, canonicalModel, r.lease.HandshakeHeaders(), upstreamMessage)
		r.discardRateLimitsPreamble("503_overload_response_failed")
		r.discardSemanticPreamble("503_overload_response_failed")
		r.lease.MarkBroken()
		return openaiws.NewOpenAIWSOverloadFailoverError(
			r.lease.HandshakeHeaders(), upstreamMessage,
			strings.TrimSpace(gjson.GetBytes(upstreamMessage, "response.error.message").String()),
		)
	}

	if eventType == "response.failed" && r.account.BypassesLocalOpenAI429SchedulingBlocks() &&
		!r.wroteDownstream && openaiws.OpenAIWSPayloadStatusCode(upstreamMessage) == http.StatusTooManyRequests {
		canonicalModel := canonicalOpenAIAccountSchedulingModel(r.account, r.payload.originalModel)
		r.service.handleOpenAIWSTerminalTransientFailure(r.ctx, r.account, canonicalModel, r.lease.HandshakeHeaders(), upstreamMessage)
		r.discardRateLimitsPreamble("429_response_failed")
		r.lease.MarkBroken()
		return &domain.UpstreamFailoverError{
			StatusCode:      http.StatusTooManyRequests,
			ResponseBody:    append([]byte(nil), upstreamMessage...),
			ResponseHeaders: openaiws.CloneHeader(r.lease.HandshakeHeaders()),
		}
	}

	return nil
}

func (r *openAIWSIngressRelay) completeResponse(upstreamMessage []byte) *domain.OpenAIForwardResult {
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
		openaiws.LogOpenAIWSModeDebug(
			"ingress_ws_turn_completed account_id=%d turn=%d conn_id=%s response_id=%s duration_ms=%d events=%d token_events=%d terminal_events=%d first_event=%s last_event=%s first_token_ms=%d client_disconnected=%v",
			r.account.ID,
			r.turn,
			openaiws.TruncateOpenAIWSLogValue(r.lease.ConnID(), openaiws.OpenAIWSIDValueMaxLen),
			openaiws.TruncateOpenAIWSLogValue(r.responseID, openaiws.OpenAIWSIDValueMaxLen),
			time.Since(r.startedAt).Milliseconds(),
			r.eventCount,
			r.tokenEventCount,
			r.terminalEventCount,
			openaiws.TruncateOpenAIWSLogValue(r.firstEventType, openaiws.OpenAIWSLogValueMaxLen),
			openaiws.TruncateOpenAIWSLogValue(r.lastEventType, openaiws.OpenAIWSLogValueMaxLen),
			firstTokenMsValue,
			r.clientDisconnected,
		)
	}
	imageCount := r.imageCounter.Count()
	result := &domain.OpenAIForwardResult{
		RequestID:                     r.responseID,
		Usage:                         r.usage,
		Model:                         r.payload.originalModel,
		UpstreamModel:                 r.mappedModel,
		UpstreamResponseModel:         r.modelObserver.Model(),
		OpenAITiming:                  r.timing.Snapshot(),
		UpstreamResponseModelConflict: r.modelObserver.Conflict(),
		ServiceTier:                   extractOpenAIServiceTierFromBody(r.payload.payloadRaw),
		ReasoningEffort:               gatewayprotocol.ApplyThinkingEnabledFallback(extractOpenAIReasoningEffortFromBody(r.payload.payloadRaw, r.mappedModel, r.payload.originalModel), r.payload.payloadRaw, r.mappedModel),
		RequestedReasoningEffort:      r.payload.requestedReasoningEffort,
		Stream:                        r.stream,
		OpenAIWSMode:                  true,
		UpstreamTerminalEvent:         terminalEvent,
		ResponseHeaders:               r.lease.HandshakeHeaders(),
		Duration:                      time.Since(r.startedAt),
		FirstTokenMs:                  r.firstTokenMs,
	}
	if r.account.IsOpenAIOAuth() && !r.clientDisconnected {
		result.ResponseID = openAIWSCompletedParentID(terminalEvent, gjson.GetBytes(upstreamMessage, "response"))
		if result.ResponseID != "" {
			result.RequestID = result.ResponseID
		}
	}
	if !r.terminateOnRelayedError {
		result.WsReplayOutputsComplete = r.replayCollector.ReplayComplete()
		if replayInput := r.replayCollector.Items(); len(replayInput) > 0 {
			result.WsReplayInput = replayInput
			result.WsReplayInputExists = true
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
		if openaiws.IsOpenAIWSClientDisconnectError(err) {
			r.clientDisconnected = true
			closeStatus, closeReason := openaiws.SummarizeOpenAIWSReadCloseError(err)
			openaiws.LogOpenAIWSModeInfo(
				"ingress_ws_client_disconnected_drain account_id=%d turn=%d conn_id=%s close_status=%s close_reason=%s",
				r.account.ID,
				r.turn,
				openaiws.TruncateOpenAIWSLogValue(r.lease.ConnID(), openaiws.OpenAIWSIDValueMaxLen),
				closeStatus,
				openaiws.TruncateOpenAIWSLogValue(closeReason, openaiws.OpenAIWSHeaderValueMaxLen),
			)
			return nil
		}
		return openaiws.WrapOpenAIWSIngressTurnError(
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
		openaiws.LogOpenAIWSModeDebug(
			"ingress_ws_rate_limits_preamble_flush account_id=%d turn=%d conn_id=%s reason=%s frames=%d bytes=%d",
			r.account.ID,
			r.turn,
			openaiws.TruncateOpenAIWSLogValue(r.lease.ConnID(), openaiws.OpenAIWSIDValueMaxLen),
			openaiws.TruncateOpenAIWSLogValue(reason, openaiws.OpenAIWSLogValueMaxLen),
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
		openaiws.LogOpenAIWSModeDebug(
			"ingress_ws_rate_limits_preamble_discard account_id=%d turn=%d conn_id=%s reason=%s frames=%d bytes=%d",
			r.account.ID,
			r.turn,
			openaiws.TruncateOpenAIWSLogValue(r.lease.ConnID(), openaiws.OpenAIWSIDValueMaxLen),
			openaiws.TruncateOpenAIWSLogValue(reason, openaiws.OpenAIWSLogValueMaxLen),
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
		openaiws.LogOpenAIWSModeDebug(
			"ingress_ws_semantic_preamble_flush account_id=%d turn=%d conn_id=%s reason=%s frames=%d bytes=%d",
			r.account.ID,
			r.turn,
			openaiws.TruncateOpenAIWSLogValue(r.lease.ConnID(), openaiws.OpenAIWSIDValueMaxLen),
			openaiws.TruncateOpenAIWSLogValue(reason, openaiws.OpenAIWSLogValueMaxLen),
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
		openaiws.LogOpenAIWSModeDebug(
			"ingress_ws_semantic_preamble_discard account_id=%d turn=%d conn_id=%s reason=%s frames=%d bytes=%d",
			r.account.ID,
			r.turn,
			openaiws.TruncateOpenAIWSLogValue(r.lease.ConnID(), openaiws.OpenAIWSIDValueMaxLen),
			openaiws.TruncateOpenAIWSLogValue(reason, openaiws.OpenAIWSLogValueMaxLen),
			len(r.semanticPreamble),
			r.semanticPreambleBytes,
		)
	}
	r.semanticPreamble = r.semanticPreamble[:0]
	r.semanticPreambleBytes = 0
}
