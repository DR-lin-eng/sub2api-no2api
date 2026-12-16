package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/tidwall/gjson"
)

// openAIWSIngressPooledSession owns the lease, continuation history, and current turn retries.
type openAIWSIngressPooledSession struct {
	*openAIWSIngressSession
	pool                   *openaiws.OpenAIWSConnPool
	acquireRequest         openaiws.OpenAIWSAcquireRequest
	acquireTimeout         time.Duration
	lease                  *openaiws.OpenAIWSConnLease
	connID                 string
	pinnedConnID           string
	agentTaskRecoveryTried bool

	current                       openAIWSClientPayload
	previous                      openAIWSIngressCompletedTurn
	turn                          int
	turnRetry                     int
	previousResponseRecoveryTried bool
	skipBeforeTurn                bool
	lastTurnClean                 bool
	replayInput                   []json.RawMessage
	replayInputExists             bool
	replayInputComplete           bool
	toolHistory                   openAIWSToolHistory
}

type openAIWSIngressCompletedTurn struct {
	finishedAt          time.Time
	responseID          string
	windowID            string
	payload             []byte
	strictState         *openaiws.OpenAIWSIngressPreviousTurnStrictState
	replayInput         []json.RawMessage
	replayInputExists   bool
	replayInputComplete bool
}

type openAIWSIngressTurnContinuation struct {
	windowID                 string
	previousResponseID       string
	expectedResponseID       string
	hasFunctionCallOutput    bool
	forcePreferredConnection bool
}

func (p *openAIWSIngressPooledSession) run(firstClientMessage []byte) (returnErr error) {
	defer p.releaseLease()
	defer p.toolHistory.stop()
	if p.account.IsOpenAI() {
		p.toolHistory.begin(firstClientMessage, p.current.originalModel)
	}
	defer func() {
		var failoverErr *domain.UpstreamFailoverError
		if p.turn > 1 && errors.As(returnErr, &failoverErr) {
			var retryPayload []byte
			if failoverErr.Reason == domain.OpenAICapacityShedReason && openAIToolResultRetryAllowed(p.c, p.account) &&
				openAIToolResultTransientFailure(failoverErr.ResponseBody) {
				retryPayload = p.toolHistory.retryPayload()
			}
			returnErr = openaiws.NewOpenAIWSCurrentTurnFailoverError(returnErr, retryPayload)
		}
	}()

	for {
		continuation, err := p.prepareTurn()
		if err != nil {
			return err
		}
		if p.lease == nil {
			lease, err := p.acquireTurnLease(p.turn, p.preferredConnID, continuation.forcePreferredConnection)
			if err != nil {
				return p.handleAcquireFailure(firstClientMessage, continuation.forcePreferredConnection, err)
			}
			p.lease = lease
			p.connID = strings.TrimSpace(lease.ConnID())
			if p.storeDisabled {
				p.pinConn(p.connID)
			} else {
				p.unpinConn(p.connID)
			}
		}
		if retry, err := p.checkLeaseBeforeTurn(continuation); err != nil {
			return err
		} else if retry {
			continue
		}
		p.logTurnContinuation(continuation)
		result, err := p.sendAndRelay()
		if err != nil {
			retry, terminalErr := p.handleRelayError(err)
			if retry {
				continue
			}
			return terminalErr
		}
		if err := p.completeTurn(result, continuation.windowID); err != nil {
			return err
		}
		if next, err := p.readNextTurn(); !next {
			return err
		}
	}
}

func (p *openAIWSIngressPooledSession) handleRelayError(relayErr error) (retry bool, err error) {
	p.lastTurnClean = false
	if p.recoverPreviousResponseNotFound(relayErr, p.turn, p.connID) {
		return true, nil
	}
	if p.retryTurn(relayErr, p.turn, p.connID) {
		return true, nil
	}
	if codexContinuationRecoveryForbidden(p.c) {
		p.lease.MarkBroken()
		return false, wrapCodexContinuationIngressError(newCodexContinuationTerminalError(
			"Codex incremental continuation lost its original upstream WebSocket connection",
			relayErr,
		))
	}
	finalErr := relayErr
	if unwrapped := errors.Unwrap(relayErr); unwrapped != nil {
		finalErr = unwrapped
	}
	if p.hooks != nil && p.hooks.AfterTurn != nil {
		p.hooks.AfterTurn(p.turn, nil, finalErr)
	}
	p.lease.MarkBroken()
	return false, finalErr
}

func (p *openAIWSIngressPooledSession) completeTurn(result *domain.OpenAIForwardResult, windowID string) error {
	p.turnRetry = 0
	p.previousResponseRecoveryTried = false
	p.previous.finishedAt = time.Now()
	p.lastTurnClean = true
	if p.hooks != nil && p.hooks.AfterTurn != nil {
		p.hooks.AfterTurn(p.turn, result, nil)
	}
	if result == nil {
		return errors.New("websocket turn result is nil")
	}
	responseID := strings.TrimSpace(result.RequestID)
	if p.account.IsOpenAIOAuth() {
		responseID = result.ResponseID
		if responseID == "" || !result.SucceededForScheduling() {
			// The turn was delivered and accounted for, but cannot serve as
			// the parent or replay history of a later tool result.
			p.previous = openAIWSIngressCompletedTurn{finishedAt: p.previous.finishedAt, windowID: windowID}
			return nil
		}
	}
	if result.SucceededForScheduling() {
		p.service.completeCodexSimulationSuccess(p.ctx, p.c, p.account, responseID, p.connID)
	}
	p.previous.responseID = responseID
	if windowID != "" {
		p.previous.windowID = windowID
	}
	p.previous.payload = openaiws.CloneOpenAIWSPayloadBytes(p.current.payloadRaw)
	p.previous.replayInput = openaiws.CloneOpenAIWSRawMessages(p.replayInput)
	p.previous.replayInputExists = p.replayInputExists
	p.previous.replayInputComplete = p.replayInputComplete && result.WsReplayOutputsComplete
	if result.WsReplayInputExists {
		p.previous.replayInput = append(p.previous.replayInput, openaiws.CloneOpenAIWSRawMessages(result.WsReplayInput)...)
		p.previous.replayInputExists = true
	}
	nextStrictState, strictStateErr := openaiws.BuildOpenAIWSIngressPreviousTurnStrictState(p.current.payloadRaw)
	if strictStateErr != nil {
		p.previous.strictState = nil
		openaiws.LogOpenAIWSModeInfo(
			"ingress_ws_prev_response_strict_state_skip account_id=%d turn=%d conn_id=%s reason=build_error cause=%s",
			p.account.ID,
			p.turn,
			openaiws.TruncateOpenAIWSLogValue(p.connID, openaiws.OpenAIWSIDValueMaxLen),
			openaiws.TruncateOpenAIWSLogValue(strictStateErr.Error(), openaiws.OpenAIWSLogValueMaxLen),
		)
	} else {
		p.previous.strictState = nextStrictState
	}

	if responseID != "" && p.stateStore != nil {
		ttl := p.service.openAIWSResponseStickyTTL()
		openaiws.LogOpenAIWSBindResponseAccountWarn(p.groupID, p.account.ID, responseID, p.stateStore.BindResponseAccount(p.ctx, p.groupID, responseID, p.account.ID, ttl))
		p.stateStore.BindResponseConn(responseID, p.connID, ttl)
	}
	if p.stateStore != nil && p.storeDisabled && p.sessionHash != "" {
		p.stateStore.BindSessionConn(p.groupID, p.sessionHash, p.connID, p.service.OpenAIWSSessionStickyTTL())
	}
	if p.connID != "" {
		p.preferredConnID = p.connID
	}

	return nil
}

func (p *openAIWSIngressPooledSession) readNextTurn() (bool, error) {
	nextClientMessage, readErr := p.readClientMessage()
	if readErr != nil {
		if openaiws.IsOpenAIWSClientDisconnectError(readErr) {
			closeStatus, closeReason := openaiws.SummarizeOpenAIWSReadCloseError(readErr)
			openaiws.LogOpenAIWSModeInfo(
				"ingress_ws_client_closed account_id=%d conn_id=%s close_status=%s close_reason=%s",
				p.account.ID,
				openaiws.TruncateOpenAIWSLogValue(p.connID, openaiws.OpenAIWSIDValueMaxLen),
				closeStatus,
				openaiws.TruncateOpenAIWSLogValue(closeReason, openaiws.OpenAIWSHeaderValueMaxLen),
			)
			return false, nil
		}
		return false, fmt.Errorf("read client websocket request: %w", readErr)
	}

	nextPayload, parseErr := p.parseClientPayload(p.turn+1, nextClientMessage)
	if parseErr != nil {
		return false, parseErr
	}
	nextRoutingFields := gjson.GetManyBytes(nextPayload.payloadRaw, "model", "service_tier")
	if nextPayload.promptCacheKey != "" {
		// ingress 会话在整个客户端 WS 生命周期内复用同一上游连接；
		// prompt_cache_key 对握手头的更新仅在未来需要重新建连时生效。
		updatedHeaders, _, updHdrErr := p.service.buildOpenAIWSHeaders(
			p.ctx,
			p.c,
			p.account,
			p.token,
			p.decision,
			p.codexCLI,
			p.turnState,
			strings.TrimSpace(p.c.GetHeader(openaiws.OpenAIWSTurnMetadataHeader)),
			nextPayload.promptCacheKey,
			nextRoutingFields[0].String(),
			nextRoutingFields[1].String(),
		)
		if updHdrErr != nil {
			openaiws.LogOpenAIWSModeInfo("ingress_ws_update_headers_failed account_id=%d err=%v", p.account.ID, updHdrErr)
		} else {
			if p.service.CodexSimulationRequestEnabled(p.c) {
				updatedHeaders.Del(CodexProjectIDHeader)
			}
			stageCodexOutboundSessionBody(p.c, nextPayload.payloadRaw)
			applyCodexOutboundSessionHeaders(p.c, p.account, nextPayload.payloadRaw, nextPayload.promptCacheKey, updatedHeaders, nextPayload.fingerprintIDs)
			applyCodexFullSimulationWSHeaders(updatedHeaders, nextPayload.fingerprintIDs)
			applyOpenAICodexSemanticRequestHeaders(updatedHeaders, p.c, p.account, nextPayload.payloadRaw)
			p.acquireRequest.Headers = updatedHeaders
		}
	}
	setOpenAICodexRoutingHint(p.acquireRequest.Headers, p.account, nextRoutingFields[0].String(), nextRoutingFields[1].String())
	if nextPayload.previousResponseID != "" {
		expectedPrev := strings.TrimSpace(p.previous.responseID)
		chainedFromLast := expectedPrev != "" && nextPayload.previousResponseID == expectedPrev
		nextPreviousResponseIDKind := ClassifyOpenAIPreviousResponseIDKind(nextPayload.previousResponseID)
		openaiws.LogOpenAIWSModeInfo(
			"ingress_ws_next_turn_chain account_id=%d turn=%d next_turn=%d conn_id=%s previous_response_id=%s previous_response_id_kind=%s last_turn_response_id=%s chained_from_last=%v has_prompt_cache_key=%v store_disabled=%v",
			p.account.ID,
			p.turn,
			p.turn+1,
			openaiws.TruncateOpenAIWSLogValue(p.connID, openaiws.OpenAIWSIDValueMaxLen),
			openaiws.TruncateOpenAIWSLogValue(nextPayload.previousResponseID, openaiws.OpenAIWSIDValueMaxLen),
			openaiws.NormalizeOpenAIWSLogValue(nextPreviousResponseIDKind),
			openaiws.TruncateOpenAIWSLogValue(expectedPrev, openaiws.OpenAIWSIDValueMaxLen),
			chainedFromLast,
			nextPayload.promptCacheKey != "",
			p.storeDisabled,
		)
	}
	if codexContinuationRequiresExactConnection(p.c) {
		exactConnID := p.service.codexContinuationPreferredConnection(p.c, p.stateStore, nextPayload.previousResponseID)
		if exactConnID == "" {
			return false, wrapCodexContinuationIngressError(newCodexContinuationTerminalError(
				"Codex incremental continuation requires its original upstream WebSocket connection",
				nil,
			))
		}
		if p.connID != "" && exactConnID != p.connID {
			return false, wrapCodexContinuationIngressError(newCodexContinuationTerminalError(
				"Codex incremental continuation is bound to a different upstream WebSocket connection",
				nil,
			))
		}
		p.preferredConnID = exactConnID
	} else if p.stateStore != nil && nextPayload.previousResponseID != "" {
		if stickyConnID, ok := p.stateStore.GetResponseConn(nextPayload.previousResponseID); ok {
			if p.connID != "" && stickyConnID != "" && stickyConnID != p.connID {
				openaiws.LogOpenAIWSModeInfo(
					"ingress_ws_keep_session_conn account_id=%d turn=%d conn_id=%s sticky_conn_id=%s previous_response_id=%s",
					p.account.ID,
					p.turn,
					openaiws.TruncateOpenAIWSLogValue(p.connID, openaiws.OpenAIWSIDValueMaxLen),
					openaiws.TruncateOpenAIWSLogValue(stickyConnID, openaiws.OpenAIWSIDValueMaxLen),
					openaiws.TruncateOpenAIWSLogValue(nextPayload.previousResponseID, openaiws.OpenAIWSIDValueMaxLen),
				)
			} else {
				p.preferredConnID = stickyConnID
			}
		}
	}

	// The affinity hash is fixed by the first frame. The raw original is unused after parsing.
	nextPayload.rawForHash = nil
	if p.account.IsOpenAI() {
		p.toolHistory.begin(nextClientMessage, nextPayload.originalModel)
	}
	p.current = nextPayload
	p.storeDisabled = p.service.isOpenAIWSStoreDisabledInRequestRaw(p.current.payloadRaw, p.account)
	if !p.storeDisabled {
		p.unpinConn(p.connID)
	}
	p.turn++
	return true, nil
}
