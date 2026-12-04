package service

import (
	"fmt"
	"strings"
)

func (p *openAIWSIngressPooledSession) prepareTurn() (openAIWSIngressTurnContinuation, error) {
	if p.turn > 1 && !p.skipBeforeTurn && p.hooks != nil && p.hooks.BeforeRequest != nil {
		if err := p.hooks.BeforeRequest(p.turn, p.current.payloadRaw, p.current.originalModel); err != nil {
			return openAIWSIngressTurnContinuation{}, err
		}
	}
	if !p.skipBeforeTurn && p.hooks != nil && p.hooks.BeforeTurn != nil {
		if err := p.hooks.BeforeTurn(p.turn); err != nil {
			return openAIWSIngressTurnContinuation{}, err
		}
	}
	p.skipBeforeTurn = false
	boundaryPayload, contextWindowBoundary, boundaryErr := normalizeOpenAIWSContextWindowBoundary(
		p.current.payloadRaw,
		p.current.clientWindowID,
		p.previous.windowID,
	)
	if boundaryErr != nil {
		return openAIWSIngressTurnContinuation{}, fmt.Errorf("normalize Codex websocket context-window boundary: %w", boundaryErr)
	}
	if contextWindowBoundary.Changed {
		p.current.payloadRaw = boundaryPayload
		p.current.payloadBytes = len(boundaryPayload)
		logOpenAIWSModeInfo(
			"ingress_ws_context_window_changed account_id=%d turn=%d conn_id=%s action=break_previous_response_chain previous_window_id=%s current_window_id=%s previous_response_id_removed=%v",
			p.account.ID,
			p.turn,
			truncateOpenAIWSLogValue(p.connID, openAIWSIDValueMaxLen),
			truncateOpenAIWSLogValue(p.previous.windowID, openAIWSIDValueMaxLen),
			truncateOpenAIWSLogValue(contextWindowBoundary.WindowID, openAIWSIDValueMaxLen),
			contextWindowBoundary.PreviousResponseIDRemoved,
		)
	}
	currentPreviousResponseID := openAIWSPayloadStringFromRaw(p.current.payloadRaw, "previous_response_id")
	expectedPrev := strings.TrimSpace(p.previous.responseID)
	if contextWindowBoundary.Changed {
		// A context-window rollover starts a new Responses root; never infer
		// a continuation anchor from the previous window's response.
		expectedPrev = ""
	}
	toolSignals := ToolContinuationSignals{
		HasFunctionCallOutput: openAIWSRawPayloadHasToolCallOutput(p.current.payloadRaw),
	}
	if toolSignals.HasFunctionCallOutput {
		var currentReqBody map[string]any
		if err := decodeOpenAIRequestObject(p.current.payloadRaw, &currentReqBody); err == nil {
			toolSignals = AnalyzeToolContinuationSignals(currentReqBody)
		}
	}
	hasFunctionCallOutput := toolSignals.HasFunctionCallOutput
	// store=false + function_call_output 场景必须有续链锚点。
	// 若客户端未传 previous_response_id，优先回填上一轮响应 ID，避免上游报 call_id 无法关联。
	if shouldInferIngressFunctionCallOutputPreviousResponseID(
		p.storeDisabled,
		p.turn,
		toolSignals,
		currentPreviousResponseID,
		expectedPrev,
	) {
		updatedPayload, setPrevErr := setPreviousResponseIDToRawPayload(p.current.payloadRaw, expectedPrev)
		if setPrevErr != nil {
			logOpenAIWSModeInfo(
				"ingress_ws_function_call_output_prev_infer_skip account_id=%d turn=%d conn_id=%s reason=set_previous_response_id_error cause=%s expected_previous_response_id=%s",
				p.account.ID,
				p.turn,
				truncateOpenAIWSLogValue(p.connID, openAIWSIDValueMaxLen),
				truncateOpenAIWSLogValue(setPrevErr.Error(), openAIWSLogValueMaxLen),
				truncateOpenAIWSLogValue(expectedPrev, openAIWSIDValueMaxLen),
			)
		} else {
			p.current.payloadRaw = updatedPayload
			p.current.payloadBytes = len(updatedPayload)
			currentPreviousResponseID = expectedPrev
			logOpenAIWSModeInfo(
				"ingress_ws_function_call_output_prev_infer account_id=%d turn=%d conn_id=%s action=set_previous_response_id previous_response_id=%s",
				p.account.ID,
				p.turn,
				truncateOpenAIWSLogValue(p.connID, openAIWSIDValueMaxLen),
				truncateOpenAIWSLogValue(expectedPrev, openAIWSIDValueMaxLen),
			)
		}
	}
	nextReplayInput, nextReplayInputExists, replayInputErr := buildOpenAIWSReplayInputSequence(
		p.previous.replayInput,
		p.previous.replayInputExists,
		p.current.payloadRaw,
		currentPreviousResponseID != "",
	)
	if replayInputErr != nil {
		logOpenAIWSModeInfo(
			"ingress_ws_replay_input_skip account_id=%d turn=%d conn_id=%s reason=build_error cause=%s",
			p.account.ID,
			p.turn,
			truncateOpenAIWSLogValue(p.connID, openAIWSIDValueMaxLen),
			truncateOpenAIWSLogValue(replayInputErr.Error(), openAIWSLogValueMaxLen),
		)
		p.replayInput = nil
		p.replayInputExists = false
	} else {
		p.replayInput = nextReplayInput
		p.replayInputExists = nextReplayInputExists
	}
	// The local replay only stands in for previous_response_id when it holds the
	// whole chain: either no anchor is needed or the anchor is the last turn and
	// every one of its output items was captured.
	p.replayInputComplete = replayInputErr == nil && (currentPreviousResponseID == "" ||
		(p.previous.replayInputComplete && currentPreviousResponseID == expectedPrev))
	replayHasFunctionCallOutput := p.replayInputExists &&
		openAIWSRawItemsHasFunctionCallOutput(p.replayInput)
	hasFunctionCallOutput = hasFunctionCallOutput || replayHasFunctionCallOutput

	currentPreviousResponseID = p.reconcilePreviousResponseID(currentPreviousResponseID, expectedPrev, hasFunctionCallOutput)
	forcePreferredConn := p.isStrictAffinityTurn(p.current.payloadRaw) || codexContinuationRequiresExactConnection(p.c)

	return openAIWSIngressTurnContinuation{
		windowID:           contextWindowBoundary.WindowID,
		previousResponseID: currentPreviousResponseID, expectedResponseID: expectedPrev,
		hasFunctionCallOutput: hasFunctionCallOutput, forcePreferredConnection: forcePreferredConn,
	}, nil
}

func (p *openAIWSIngressPooledSession) reconcilePreviousResponseID(currentPreviousResponseID, expectedPrev string, hasFunctionCallOutput bool) string {
	if p.storeDisabled && p.turn > 1 && currentPreviousResponseID != "" {
		shouldKeepPreviousResponseID := false
		strictReason := ""
		var strictErr error
		if p.previous.strictState != nil {
			shouldKeepPreviousResponseID, strictReason, strictErr = shouldKeepIngressPreviousResponseIDWithStrictState(
				p.previous.strictState,
				p.current.payloadRaw,
				p.previous.responseID,
				hasFunctionCallOutput,
			)
		} else {
			shouldKeepPreviousResponseID, strictReason, strictErr = shouldKeepIngressPreviousResponseID(
				p.previous.payload,
				p.current.payloadRaw,
				p.previous.responseID,
				hasFunctionCallOutput,
			)
		}
		if strictErr != nil {
			logOpenAIWSModeInfo(
				"ingress_ws_prev_response_strict_eval account_id=%d turn=%d conn_id=%s action=keep_previous_response_id reason=%s cause=%s previous_response_id=%s expected_previous_response_id=%s has_function_call_output=%v",
				p.account.ID,
				p.turn,
				truncateOpenAIWSLogValue(p.connID, openAIWSIDValueMaxLen),
				normalizeOpenAIWSLogValue(strictReason),
				truncateOpenAIWSLogValue(strictErr.Error(), openAIWSLogValueMaxLen),
				truncateOpenAIWSLogValue(currentPreviousResponseID, openAIWSIDValueMaxLen),
				truncateOpenAIWSLogValue(expectedPrev, openAIWSIDValueMaxLen),
				hasFunctionCallOutput,
			)
		} else if !shouldKeepPreviousResponseID && !p.previous.replayInputComplete {
			logOpenAIWSModeInfo(
				"ingress_ws_prev_response_strict_eval account_id=%d turn=%d conn_id=%s action=keep_previous_response_id reason=%s drop_reason=incomplete_replay_history previous_response_id=%s expected_previous_response_id=%s has_function_call_output=%v",
				p.account.ID,
				p.turn,
				truncateOpenAIWSLogValue(p.connID, openAIWSIDValueMaxLen),
				normalizeOpenAIWSLogValue(strictReason),
				truncateOpenAIWSLogValue(currentPreviousResponseID, openAIWSIDValueMaxLen),
				truncateOpenAIWSLogValue(expectedPrev, openAIWSIDValueMaxLen),
				hasFunctionCallOutput,
			)
		} else if !shouldKeepPreviousResponseID {
			updatedPayload, removed, dropErr := dropPreviousResponseIDFromRawPayload(p.current.payloadRaw)
			if dropErr != nil || !removed {
				dropReason := "not_removed"
				if dropErr != nil {
					dropReason = "drop_error"
				}
				logOpenAIWSModeInfo(
					"ingress_ws_prev_response_strict_eval account_id=%d turn=%d conn_id=%s action=keep_previous_response_id reason=%s drop_reason=%s previous_response_id=%s expected_previous_response_id=%s has_function_call_output=%v",
					p.account.ID,
					p.turn,
					truncateOpenAIWSLogValue(p.connID, openAIWSIDValueMaxLen),
					normalizeOpenAIWSLogValue(strictReason),
					normalizeOpenAIWSLogValue(dropReason),
					truncateOpenAIWSLogValue(currentPreviousResponseID, openAIWSIDValueMaxLen),
					truncateOpenAIWSLogValue(expectedPrev, openAIWSIDValueMaxLen),
					hasFunctionCallOutput,
				)
			} else {
				updatedWithInput, setInputErr := setOpenAIWSPayloadInputSequence(
					updatedPayload,
					p.replayInput,
					p.replayInputExists,
				)
				if setInputErr != nil {
					logOpenAIWSModeInfo(
						"ingress_ws_prev_response_strict_eval account_id=%d turn=%d conn_id=%s action=keep_previous_response_id reason=%s drop_reason=set_full_input_error previous_response_id=%s expected_previous_response_id=%s cause=%s has_function_call_output=%v",
						p.account.ID,
						p.turn,
						truncateOpenAIWSLogValue(p.connID, openAIWSIDValueMaxLen),
						normalizeOpenAIWSLogValue(strictReason),
						truncateOpenAIWSLogValue(currentPreviousResponseID, openAIWSIDValueMaxLen),
						truncateOpenAIWSLogValue(expectedPrev, openAIWSIDValueMaxLen),
						truncateOpenAIWSLogValue(setInputErr.Error(), openAIWSLogValueMaxLen),
						hasFunctionCallOutput,
					)
				} else {
					p.current.payloadRaw = updatedWithInput
					p.current.payloadBytes = len(updatedWithInput)
					logOpenAIWSModeInfo(
						"ingress_ws_prev_response_strict_eval account_id=%d turn=%d conn_id=%s action=drop_previous_response_id_full_create reason=%s previous_response_id=%s expected_previous_response_id=%s has_function_call_output=%v",
						p.account.ID,
						p.turn,
						truncateOpenAIWSLogValue(p.connID, openAIWSIDValueMaxLen),
						normalizeOpenAIWSLogValue(strictReason),
						truncateOpenAIWSLogValue(currentPreviousResponseID, openAIWSIDValueMaxLen),
						truncateOpenAIWSLogValue(expectedPrev, openAIWSIDValueMaxLen),
						hasFunctionCallOutput,
					)
					currentPreviousResponseID = ""
				}
			}
		}
	}

	return currentPreviousResponseID
}

func (p *openAIWSIngressPooledSession) logTurnContinuation(continuation openAIWSIngressTurnContinuation) {
	connID := p.connID
	currentPreviousResponseID, expectedPrev := continuation.previousResponseID, continuation.expectedResponseID
	if currentPreviousResponseID != "" {
		chainedFromLast := expectedPrev != "" && currentPreviousResponseID == expectedPrev
		currentPreviousResponseIDKind := ClassifyOpenAIPreviousResponseIDKind(currentPreviousResponseID)
		logOpenAIWSModeInfo(
			"ingress_ws_turn_chain account_id=%d turn=%d conn_id=%s previous_response_id=%s previous_response_id_kind=%s last_turn_response_id=%s chained_from_last=%v preferred_conn_id=%s header_session_id=%s header_conversation_id=%s has_turn_state=%v turn_state_len=%d has_prompt_cache_key=%v store_disabled=%v",
			p.account.ID,
			p.turn,
			truncateOpenAIWSLogValue(connID, openAIWSIDValueMaxLen),
			truncateOpenAIWSLogValue(currentPreviousResponseID, openAIWSIDValueMaxLen),
			normalizeOpenAIWSLogValue(currentPreviousResponseIDKind),
			truncateOpenAIWSLogValue(expectedPrev, openAIWSIDValueMaxLen),
			chainedFromLast,
			truncateOpenAIWSLogValue(p.preferredConnID, openAIWSIDValueMaxLen),
			openAIWSHeaderValueForLog(p.acquireRequest.Headers, "session_id"),
			openAIWSHeaderValueForLog(p.acquireRequest.Headers, "conversation_id"),
			p.turnState != "",
			len(p.turnState),
			openAIWSPayloadStringFromRaw(p.current.payloadRaw, "prompt_cache_key") != "",
			p.storeDisabled,
		)
	}
}

func (p *openAIWSIngressPooledSession) hasCurrentOrReplayFunctionCallOutput(payload []byte) bool {
	if openAIWSRawPayloadHasToolCallOutput(payload) {
		return true
	}
	return p.replayInputExists && openAIWSRawItemsHasFunctionCallOutput(p.replayInput)
}

func (p *openAIWSIngressPooledSession) recoverPreviousResponseNotFound(relayErr error, turn int, connID string) bool {
	if codexContinuationRecoveryForbidden(p.c) {
		return false
	}
	if !isOpenAIWSIngressPreviousResponseNotFound(relayErr) {
		return false
	}
	if p.previousResponseRecoveryTried || !p.service.openAIWSIngressPreviousResponseRecoveryEnabled() || !p.replayInputComplete {
		return false
	}
	// 携带 function_call_output 的请求不能丢弃 previous_response_id：
	// 上游 API 需要 response chain 来匹配 tool_result 与之前的 tool_use，
	// 丢弃后会导致 "No tool call found for function call output" 400 错误。
	if p.hasCurrentOrReplayFunctionCallOutput(p.current.payloadRaw) {
		return false
	}
	if p.isStrictAffinityTurn(p.current.payloadRaw) {
		// Layer 2：严格亲和链路命中 previous_response_not_found 时，降级为“去掉 previous_response_id 后重放一次”。
		// 该错误说明续链锚点已失效，继续 strict fail-close 只会直接中断本轮请求。
		logOpenAIWSModeInfo(
			"ingress_ws_prev_response_recovery_layer2 account_id=%d turn=%d conn_id=%s store_disabled_conn_mode=%s action=drop_previous_response_id_retry",
			p.account.ID,
			turn,
			truncateOpenAIWSLogValue(connID, openAIWSIDValueMaxLen),
			normalizeOpenAIWSLogValue(p.storeDisabledConnMode),
		)
	}
	p.previousResponseRecoveryTried = true
	updatedPayload, removed, dropErr := dropPreviousResponseIDFromRawPayload(p.current.payloadRaw)
	if dropErr != nil || !removed {
		reason := "not_removed"
		if dropErr != nil {
			reason = "drop_error"
		}
		logOpenAIWSModeInfo(
			"ingress_ws_prev_response_recovery_skip account_id=%d turn=%d conn_id=%s reason=%s",
			p.account.ID,
			turn,
			truncateOpenAIWSLogValue(connID, openAIWSIDValueMaxLen),
			normalizeOpenAIWSLogValue(reason),
		)
		return false
	}
	updatedWithInput, setInputErr := setOpenAIWSPayloadInputSequence(
		updatedPayload,
		p.replayInput,
		p.replayInputExists,
	)
	if setInputErr != nil {
		logOpenAIWSModeInfo(
			"ingress_ws_prev_response_recovery_skip account_id=%d turn=%d conn_id=%s reason=set_full_input_error cause=%s",
			p.account.ID,
			turn,
			truncateOpenAIWSLogValue(connID, openAIWSIDValueMaxLen),
			truncateOpenAIWSLogValue(setInputErr.Error(), openAIWSLogValueMaxLen),
		)
		return false
	}
	logOpenAIWSModeInfo(
		"ingress_ws_prev_response_recovery account_id=%d turn=%d conn_id=%s action=drop_previous_response_id retry=1",
		p.account.ID,
		turn,
		truncateOpenAIWSLogValue(connID, openAIWSIDValueMaxLen),
	)
	p.current.payloadRaw = updatedWithInput
	p.current.payloadBytes = len(updatedWithInput)
	p.resetLease(true)
	p.skipBeforeTurn = true
	return true
}

func (p *openAIWSIngressPooledSession) retryTurn(relayErr error, turn int, connID string) bool {
	if codexContinuationRecoveryForbidden(p.c) {
		return false
	}
	if !isOpenAIWSIngressTurnRetryable(relayErr) || p.turnRetry >= 1 {
		return false
	}
	if p.isStrictAffinityTurn(p.current.payloadRaw) {
		logOpenAIWSModeInfo(
			"ingress_ws_turn_retry_skip account_id=%d turn=%d conn_id=%s reason=strict_affinity",
			p.account.ID,
			turn,
			truncateOpenAIWSLogValue(connID, openAIWSIDValueMaxLen),
		)
		return false
	}
	p.turnRetry++
	logOpenAIWSModeInfo(
		"ingress_ws_turn_retry account_id=%d turn=%d retry=%d reason=%s conn_id=%s",
		p.account.ID,
		turn,
		p.turnRetry,
		truncateOpenAIWSLogValue(openAIWSIngressTurnRetryReason(relayErr), openAIWSLogValueMaxLen),
		truncateOpenAIWSLogValue(connID, openAIWSIDValueMaxLen),
	)
	p.resetLease(true)
	p.skipBeforeTurn = true
	return true
}
