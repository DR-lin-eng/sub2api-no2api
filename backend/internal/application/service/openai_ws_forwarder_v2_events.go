package service

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func (r *openAIWSResponseRelay) acceptEvent(message []byte) (terminal bool, err error) {
	if normalized, changed := normalizeCompletedImageGenerationStatus(message); changed {
		message = normalized
	}

	eventType, eventResponseID, _ := parseOpenAIWSEventEnvelope(message)
	if eventType == "" {
		return false, nil
	}
	r.service.observeCodexEncryptedContentPayload(r.ctx, r.c, r.account, r.mappedModel, message, "ws")
	MarkOpenAIVerificationRecommendation(r.c, message, http.StatusOK)
	if eventType == "codex.response.metadata" {
		metadataHeaders := make(http.Header)
		r.responseTurnState = captureOpenAICodexTurnStateMetadata(metadataHeaders, message)
	}
	r.modelObserver.ObserveOpenAI(message, eventType)
	r.timing.Observe(message, eventType)
	r.eventCount++
	if r.firstEventType == "" {
		r.firstEventType = eventType
	}
	r.lastEventType = eventType

	if r.responseID == "" && eventResponseID != "" {
		r.responseID = eventResponseID
	}

	isTokenEvent := isOpenAIWSTokenEvent(eventType)
	startsStreamOutput := isTokenEvent || isLegacyOpenAIWSTokenEvent(eventType)
	isTTFTEvent := isOpenAIWSTTFTEvent(eventType, r.visibleOutputTTFT)
	if isTokenEvent {
		r.tokenEventCount++
	}
	if startsStreamOutput {
		r.streamOutputStarted = true
	}
	isTerminalEvent := isOpenAIWSTerminalEvent(eventType)
	if isTerminalEvent {
		r.terminalEventCount++
	}
	if !r.firstOutputComplete && (isTerminalEvent || openAIStreamDataStartsClientOutput(string(message), eventType)) {
		r.firstOutputComplete = true
	}
	isLocalFirstEventTTFT := isOpenAILocalFirstEventType(eventType)
	if isTTFTEvent && (r.firstTokenMs == nil || isLocalFirstEventTTFT) {
		ms := int(time.Since(r.startTime).Milliseconds())
		if isLocalFirstEventTTFT {
			if r.localFirstEventTTFTMs == nil {
				r.localFirstEventTTFTMs = &ms
			}
		} else if r.firstTokenMs == nil {
			r.firstTokenMs = &ms
		}
	}
	if r.debug && shouldLogOpenAIWSEvent(r.eventCount, eventType) {
		logOpenAIWSModeDebug(
			"event_received account_id=%d conn_id=%s idx=%d type=%s bytes=%d token=%v terminal=%v buffered_pending=%d",
			r.account.ID,
			r.connID,
			r.eventCount,
			truncateOpenAIWSLogValue(eventType, openAIWSLogValueMaxLen),
			len(message),
			isTokenEvent,
			isTerminalEvent,
			len(r.bufferedStreamEvents),
		)
	}

	if !r.clientDisconnected {
		if r.needModelReplace && len(r.mappedModelBytes) > 0 && openAIWSEventMayContainModel(eventType) && bytes.Contains(message, r.mappedModelBytes) {
			message = replaceOpenAIWSMessageModel(message, r.mappedModel, r.originalModel)
		}
		if openAIWSEventMayContainToolCalls(eventType) && openAIWSMessageLikelyContainsToolCalls(message) {
			if corrected, changed := r.service.toolCorrector.CorrectToolCallsInSSEBytes(message); changed {
				message = corrected
			}
		}
	}
	if openAIWSEventShouldParseUsage(eventType) {
		parseOpenAIWSResponseUsageFromCompletedEvent(message, r.usage)
	}
	r.imageCounter.AddSSEData(message)
	if err := r.nonStreamResponse.Observe(message, eventType); err != nil {
		r.lease.MarkBroken()
		setOpsUpstreamError(r.c, http.StatusBadGateway, "upstream response too large", "")
		MarkResponseCommitted(r.c)
		openAITooLargeError(r.c)
		return false, err
	}

	if eventType == "error" || eventType == "response.failed" {
		markOpenAICyberPolicyEvent(r.c, message, http.StatusOK, r.usage)
	}

	if eventType == "error" {
		return false, r.handleErrorEvent(message)
	}
	if err := r.checkTerminalFailure(message, eventType); err != nil {
		return false, err
	}
	if r.stream {
		r.sendStreamEvent(message, eventType, startsStreamOutput, isTerminalEvent)
	}
	if isTerminalEvent {
		r.upstreamTerminalEvent = r.service.handleOpenAIWSTerminalTransientFailure(r.ctx, r.account, r.mappedModel, r.lease.HandshakeHeaders(), message)
	}
	return isTerminalEvent, nil
}

func (r *openAIWSResponseRelay) handleErrorEvent(message []byte) error {
	errCodeRaw, errTypeRaw, errMsgRaw := parseOpenAIWSErrorEventFields(message)
	if r.allowAuthRecovery && !r.wroteDownstream && r.service.openAITokenProvider != nil &&
		isOpenAIWSTokenAuthRecoveryCandidate(message, r.account) {
		if refreshErr := r.service.openAITokenProvider.RefreshAfterUnauthorized(r.ctx, r.account); refreshErr == nil {
			r.lease.MarkBroken()
			return &openAIWSAuthRecoveredError{}
		} else if isOpenAIOAuthPrincipalChangedError(refreshErr) {
			r.lease.MarkBroken()
			return refreshErr
		}
	}
	errMsg := strings.TrimSpace(errMsgRaw)
	if errMsg == "" {
		errMsg = "Upstream websocket error"
	}
	fallbackReason, canFallback := classifyOpenAIWSErrorEventFromRaw(errCodeRaw, errTypeRaw, errMsgRaw)
	statusCode := openAIWSErrorHTTPStatusFromRaw(errCodeRaw, errTypeRaw)
	if r.account.IsCodexPrewarmContinuationEnabled() && !r.wroteDownstream && fallbackReason != "upgrade_required" && fallbackReason != "ws_unsupported" &&
		fallbackReason != "ws_connection_limit_reached" && fallbackReason != "previous_response_not_found" &&
		fallbackReason != "invalid_encrypted_content" {
		if failoverErr := r.service.handleOpenAIWSPreOutputFailure(
			r.ctx,
			r.account,
			r.mappedModel,
			statusCode,
			r.lease.HandshakeHeaders(),
			message,
			errMsg,
		); failoverErr != nil {
			r.lease.MarkBroken()
			return failoverErr
		}
	}
	r.service.handleOpenAIWSErrorEventTransientFailure(r.ctx, r.account, r.mappedModel, r.lease.HandshakeHeaders(), message)
	r.service.persistOpenAIWSRateLimitSignal(r.ctx, r.account, r.lease.HandshakeHeaders(), message, errCodeRaw, errTypeRaw, errMsgRaw)
	errCode, errType, errMessage := summarizeOpenAIWSErrorEventFieldsFromRaw(errCodeRaw, errTypeRaw, errMsgRaw)
	logOpenAIWSModeInfo(
		"error_event account_id=%d conn_id=%s idx=%d fallback_reason=%s can_fallback=%v err_code=%s err_type=%s err_message=%s",
		r.account.ID,
		r.connID,
		r.eventCount,
		truncateOpenAIWSLogValue(fallbackReason, openAIWSLogValueMaxLen),
		canFallback,
		errCode,
		errType,
		errMessage,
	)
	if fallbackReason == "previous_response_not_found" {
		logOpenAIWSModeInfo(
			"previous_response_not_found_diag account_id=%d account_type=%s conn_id=%s previous_response_id=%s previous_response_id_kind=%s response_id=%s event_idx=%d req_stream=%v store_disabled=%v conn_reused=%v session_hash=%s header_session_id=%s header_conversation_id=%s session_id_source=%s conversation_id_source=%s has_turn_state=%v turn_state_len=%d has_prompt_cache_key=%v err_code=%s err_type=%s err_message=%s",
			r.account.ID,
			r.account.Type,
			r.connID,
			truncateOpenAIWSLogValue(r.previousResponseID, openAIWSIDValueMaxLen),
			normalizeOpenAIWSLogValue(r.previousResponseIDKind),
			truncateOpenAIWSLogValue(r.responseID, openAIWSIDValueMaxLen),
			r.eventCount,
			r.stream,
			r.storeDisabled,
			r.lease.Reused(),
			truncateOpenAIWSLogValue(r.sessionHash, 12),
			openAIWSHeaderValueForLog(r.headers, "session_id"),
			openAIWSHeaderValueForLog(r.headers, "conversation_id"),
			normalizeOpenAIWSLogValue(r.sessionResolution.SessionSource),
			normalizeOpenAIWSLogValue(r.sessionResolution.ConversationSource),
			r.turnState != "",
			len(r.turnState),
			r.promptCacheKey != "",
			errCode,
			errType,
			errMessage,
		)
	}
	// error 事件后连接不再可复用，避免回池后污染下一请求。
	r.lease.MarkBroken()
	if !r.wroteDownstream && (isOpenAIWSOverloadError(errCodeRaw, errTypeRaw, errMsgRaw) || isOpenAIWSOverloadPayload(message)) {
		return newOpenAIWSOverloadFailoverError(
			r.lease.HandshakeHeaders(), message, errMsg,
		)
	}
	if r.account.BypassesLocalOpenAI429SchedulingBlocks() && !r.wroteDownstream &&
		isOpenAIWSRateLimitError(errCodeRaw, errTypeRaw, errMsgRaw) {
		return &UpstreamFailoverError{
			StatusCode:      http.StatusTooManyRequests,
			ResponseBody:    append([]byte(nil), message...),
			ResponseHeaders: cloneHeader(r.lease.HandshakeHeaders()),
		}
	}
	if !r.wroteDownstream && canFallback {
		return wrapOpenAIWSFallback(fallbackReason, errors.New(errMsg))
	}
	statusCode = openAIWSErrorHTTPStatusFromRaw(errCodeRaw, errTypeRaw)
	if isOpenAIWSOverloadError(errCodeRaw, errTypeRaw, errMsgRaw) {
		statusCode = http.StatusServiceUnavailable
	}
	setOpsUpstreamError(r.c, statusCode, errMsg, "")
	if r.stream && !r.clientDisconnected {
		clientMessage, _ := sanitizeOpenAICapacityShedErrorForClient(message)
		r.flushBufferedStreamEvents("error_event", false)
		r.emitStreamMessage(clientMessage, true)
	}
	if !r.stream {
		MarkResponseCommitted(r.c)
		r.c.JSON(statusCode, gin.H{
			"error": gin.H{
				"type":    "upstream_error",
				"message": errMsg,
			},
		})
	}
	return fmt.Errorf("openai ws error event: %s", errMsg)
}

func (r *openAIWSResponseRelay) checkTerminalFailure(message []byte, eventType string) error {
	if eventType == "response.failed" && r.account.IsCodexPrewarmContinuationEnabled() && !r.wroteDownstream && !r.clientDisconnected {
		errCodeRaw, errTypeRaw, _ := parseOpenAIWSErrorEventFields(message)
		statusCode := openAIWSPayloadStatusCode(message)
		if statusCode == 0 {
			statusCode = openAIWSErrorHTTPStatusFromRaw(errCodeRaw, errTypeRaw)
		}
		if failoverErr := r.service.handleOpenAIWSPreOutputFailure(
			r.ctx,
			r.account,
			r.mappedModel,
			statusCode,
			r.lease.HandshakeHeaders(),
			message,
			extractUpstreamErrorMessage(message),
		); failoverErr != nil {
			r.lease.MarkBroken()
			return failoverErr
		}
	}

	if eventType == "response.failed" && !r.wroteDownstream && !r.clientDisconnected && IsOpenAIGenericUpstreamFailureBody(message) {
		r.service.handleOpenAIWSTerminalTransientFailure(r.ctx, r.account, r.mappedModel, r.lease.HandshakeHeaders(), message)
		r.lease.MarkBroken()
		return newOpenAIUpstreamFailoverError(
			http.StatusBadGateway,
			r.lease.HandshakeHeaders(),
			append([]byte(nil), message...),
			openAIGenericUpstreamFailureMessage,
			false,
		)
	}

	if eventType == "response.failed" && !r.wroteDownstream && !r.clientDisconnected && isOpenAIWSOverloadPayload(message) {
		r.service.handleOpenAIWSTerminalTransientFailure(r.ctx, r.account, r.mappedModel, r.lease.HandshakeHeaders(), message)
		r.lease.MarkBroken()
		return newOpenAIWSOverloadFailoverError(
			r.lease.HandshakeHeaders(), message,
			strings.TrimSpace(gjson.GetBytes(message, "response.error.message").String()),
		)
	}

	if eventType == "response.failed" && r.account.BypassesLocalOpenAI429SchedulingBlocks() &&
		!r.wroteDownstream && !r.clientDisconnected && openAIWSPayloadStatusCode(message) == http.StatusTooManyRequests {
		r.service.handleOpenAIWSTerminalTransientFailure(r.ctx, r.account, r.mappedModel, r.lease.HandshakeHeaders(), message)
		r.lease.MarkBroken()
		return &UpstreamFailoverError{
			StatusCode:      http.StatusTooManyRequests,
			ResponseBody:    append([]byte(nil), message...),
			ResponseHeaders: cloneHeader(r.lease.HandshakeHeaders()),
		}
	}

	return nil
}
