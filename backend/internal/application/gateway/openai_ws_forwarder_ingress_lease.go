package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	coderws "github.com/coder/websocket"
	"github.com/tidwall/gjson"
)

func (p *openAIWSIngressPooledSession) preparePool() error {
	service := p.service
	firstPayload := p.current
	firstRoutingFields := gjson.GetManyBytes(firstPayload.payloadRaw, "model", "service_tier")
	wsHeaders, _, buildHdrErr := service.buildOpenAIWSHeaders(
		p.ctx,
		p.c,
		p.account,
		p.token,
		p.decision,
		p.codexCLI,
		p.turnState,
		strings.TrimSpace(p.c.GetHeader(openaiws.OpenAIWSTurnMetadataHeader)),
		firstPayload.promptCacheKey,
		firstRoutingFields[0].String(),
		firstRoutingFields[1].String(),
	)
	if buildHdrErr != nil {
		return fmt.Errorf("build ws headers: %w", buildHdrErr)
	}
	if service.CodexSimulationRequestEnabled(p.c) {
		wsHeaders.Del(CodexProjectIDHeader)
	}
	stageCodexOutboundSessionBody(p.c, firstPayload.payloadRaw)
	stageCodexFingerprintIDs(p.c, p.fingerprintIDs)
	applyCodexOutboundSessionHeaders(p.c, p.account, firstPayload.payloadRaw, firstPayload.promptCacheKey, wsHeaders, p.fingerprintIDs)
	applyCodexFingerprintWSHeaders(wsHeaders, p.fingerprintIDs)
	applyOpenAIResponsesLiteWebSocketHeader(wsHeaders, firstPayload.payloadRaw)
	applyOpenAICodexSemanticRequestHeaders(wsHeaders, p.c, p.account, firstPayload.payloadRaw)
	baseAcquireReq := openaiws.OpenAIWSAcquireRequest{
		Account:      p.account,
		WSURL:        p.url,
		Headers:      wsHeaders,
		TLSProfile:   service.resolveTLSProfile(p.account),
		ProofFactory: service.newOpenAIWSProofFactory(p.account, p.url, p.fingerprintIDs, wsHeaders),
		HandshakeObserver: func(dialCtx context.Context, headers http.Header) {
			service.captureIntegrityState(dialCtx, headers)
		},
		EgressRoute: p.account.EgressRoute(),
		ProxyURL: func() string {
			if p.account.ProxyID != nil && p.account.Proxy != nil {
				return p.account.Proxy.URL()
			}
			return ""
		}(),
		ForceNewConn: false,
	}
	pool := service.getOpenAIWSConnPool()
	if pool == nil {
		return errors.New("openai ws conn pool is nil")
	}

	openaiws.LogOpenAIWSModeInfo(
		"ingress_ws_protocol_confirm account_id=%d account_type=%s transport=%s ws_host=%s ws_path=%s ws_mode=%s store_disabled=%v has_session_hash=%v has_previous_response_id=%v",
		p.account.ID,
		p.account.Type,
		openaiws.NormalizeOpenAIWSLogValue(string(p.decision.Transport)),
		p.host,
		p.path,
		openaiws.NormalizeOpenAIWSLogValue(p.mode),
		p.storeDisabled,
		p.sessionHash != "",
		firstPayload.previousResponseID != "",
	)

	if p.debug {
		openaiws.LogOpenAIWSModeDebug(
			"ingress_ws_start account_id=%d account_type=%s transport=%s ws_host=%s preferred_conn_id=%s has_session_hash=%v has_previous_response_id=%v store_disabled=%v",
			p.account.ID,
			p.account.Type,
			openaiws.NormalizeOpenAIWSLogValue(string(p.decision.Transport)),
			p.host,
			openaiws.TruncateOpenAIWSLogValue(p.preferredConnID, openaiws.OpenAIWSIDValueMaxLen),
			p.sessionHash != "",
			firstPayload.previousResponseID != "",
			p.storeDisabled,
		)
	}
	if firstPayload.previousResponseID != "" {
		firstPreviousResponseIDKind := ClassifyOpenAIPreviousResponseIDKind(firstPayload.previousResponseID)
		openaiws.LogOpenAIWSModeInfo(
			"ingress_ws_continuation_probe account_id=%d turn=%d previous_response_id=%s previous_response_id_kind=%s preferred_conn_id=%s session_hash=%s header_session_id=%s header_conversation_id=%s has_turn_state=%v turn_state_len=%d has_prompt_cache_key=%v store_disabled=%v",
			p.account.ID,
			1,
			openaiws.TruncateOpenAIWSLogValue(firstPayload.previousResponseID, openaiws.OpenAIWSIDValueMaxLen),
			openaiws.NormalizeOpenAIWSLogValue(firstPreviousResponseIDKind),
			openaiws.TruncateOpenAIWSLogValue(p.preferredConnID, openaiws.OpenAIWSIDValueMaxLen),
			openaiws.TruncateOpenAIWSLogValue(p.sessionHash, 12),
			openaiws.OpenAIWSHeaderValueForLog(baseAcquireReq.Headers, "session_id"),
			openaiws.OpenAIWSHeaderValueForLog(baseAcquireReq.Headers, "conversation_id"),
			p.turnState != "",
			len(p.turnState),
			firstPayload.promptCacheKey != "",
			p.storeDisabled,
		)
	}

	acquireTimeout := service.openAIWSAcquireTimeout()
	if acquireTimeout <= 0 {
		acquireTimeout = 30 * time.Second
	}

	p.pool = pool
	p.acquireRequest = baseAcquireReq
	p.acquireTimeout = acquireTimeout
	return nil
}

func (p *openAIWSIngressPooledSession) acquireTurnLease(turn int, preferred string, forcePreferredConn bool) (*openaiws.OpenAIWSConnLease, error) {
	req := openaiws.CloneOpenAIWSAcquireRequest(p.acquireRequest)
	req.PreferredConnID = strings.TrimSpace(preferred)
	req.ForcePreferredConn = forcePreferredConn
	// dedicated 模式下每次获取均新建连接，避免跨会话复用残留上下文。
	req.ForceNewConn = p.dedicated
	acquireCtx, acquireCancel := context.WithTimeout(p.ctx, p.acquireTimeout)
	lease, acquireErr := p.pool.Acquire(acquireCtx, req)
	acquireCancel()
	var dialErr *openaiws.OpenAIWSDialError
	if acquireErr != nil && p.service.isAgentIdentityAccount(p.ctx, p.account) && errors.As(acquireErr, &dialErr) && isAgentIdentityTaskInvalidWSDialError(dialErr) && !p.agentTaskRecoveryTried {
		p.agentTaskRecoveryTried = true
		if recoveryErr := p.service.recoverAgentIdentityTask(p.ctx, p.account, p.account.GetCredential("task_id")); recoveryErr != nil {
			return nil, fmt.Errorf("agent identity task recovery failed: %w", recoveryErr)
		}
		return p.acquireTurnLease(turn, preferred, forcePreferredConn)
	}
	if acquireErr != nil {
		canonicalModel := canonicalOpenAIAccountSchedulingModel(p.account, p.originalModel)
		p.service.handleOpenAIWSDialTransientFailure(p.ctx, p.account, canonicalModel, acquireErr)
		dialStatus, dialClass, dialCloseStatus, dialCloseReason, dialRespServer, dialRespVia, dialRespCFRay, dialRespReqID := openaiws.SummarizeOpenAIWSDialError(acquireErr)
		openaiws.LogOpenAIWSModeInfo(
			"ingress_ws_upstream_acquire_fail account_id=%d turn=%d reason=%s dial_status=%d dial_class=%s dial_close_status=%s dial_close_reason=%s dial_resp_server=%s dial_resp_via=%s dial_resp_cf_ray=%s dial_resp_x_request_id=%s cause=%s preferred_conn_id=%s force_preferred_conn=%v ws_host=%s ws_path=%s proxy_enabled=%v",
			p.account.ID,
			turn,
			openaiws.NormalizeOpenAIWSLogValue(openaiws.ClassifyOpenAIWSAcquireError(acquireErr)),
			dialStatus,
			dialClass,
			dialCloseStatus,
			openaiws.TruncateOpenAIWSLogValue(dialCloseReason, openaiws.OpenAIWSHeaderValueMaxLen),
			dialRespServer,
			dialRespVia,
			dialRespCFRay,
			dialRespReqID,
			openaiws.TruncateOpenAIWSLogValue(acquireErr.Error(), openaiws.OpenAIWSLogValueMaxLen),
			openaiws.TruncateOpenAIWSLogValue(preferred, openaiws.OpenAIWSIDValueMaxLen),
			forcePreferredConn,
			p.host,
			p.path,
			p.account.ProxyID != nil && p.account.Proxy != nil,
		)
		var dialErr *openaiws.OpenAIWSDialError
		if errors.As(acquireErr, &dialErr) && dialErr != nil && dialErr.StatusCode == http.StatusTooManyRequests {
			p.service.persistOpenAIWSRateLimitSignal(p.ctx, p.account, dialErr.ResponseHeaders, nil, "rate_limit_exceeded", "rate_limit_error", strings.TrimSpace(acquireErr.Error()))
			return nil, &domain.UpstreamFailoverError{
				StatusCode:      http.StatusTooManyRequests,
				ResponseHeaders: openaiws.CloneHeader(dialErr.ResponseHeaders),
			}
		}
		if errors.Is(acquireErr, openaiws.ErrOpenAIWSPreferredConnUnavailable) {
			return nil, openaiws.NewOpenAIWSClientCloseError(
				coderws.StatusPolicyViolation,
				"upstream continuation connection is unavailable; please restart the conversation",
				acquireErr,
			)
		}
		if errors.Is(acquireErr, context.DeadlineExceeded) || errors.Is(acquireErr, openaiws.ErrOpenAIWSConnQueueFull) {
			return nil, openaiws.NewOpenAIWSClientCloseError(
				coderws.StatusTryAgainLater,
				"upstream websocket is busy, please retry later",
				acquireErr,
			)
		}
		return nil, acquireErr
	}
	connID := strings.TrimSpace(lease.ConnID())
	handshakeTurnState := strings.TrimSpace(lease.HandshakeHeader(openaiws.OpenAIWSTurnStateHeader))
	observedTurnState := handshakeTurnState
	if lease.Reused() {
		observedTurnState = ""
	}
	p.service.observeOpenAICodexTurnState(p.ctx, p.c, p.account, openAICodexTurnStateModel(p.c), observedTurnState)
	if handshakeTurnState != "" {
		p.turnState = handshakeTurnState
		if p.stateStore != nil && p.sessionHash != "" {
			stateErr := p.stateStore.BindSessionTurnState(p.ctx, p.groupID, p.sessionHash, handshakeTurnState, p.service.OpenAIWSSessionStickyTTL())
			openaiws.LogOpenAIWSSessionTurnStateWarn("set", p.groupID, p.sessionHash, stateErr)
		}
		updatedHeaders := openaiws.CloneHeader(p.acquireRequest.Headers)
		if updatedHeaders == nil {
			updatedHeaders = make(http.Header)
		}
		updatedHeaders.Set(openaiws.OpenAIWSTurnStateHeader, handshakeTurnState)
		p.acquireRequest.Headers = updatedHeaders
	}
	openaiws.LogOpenAIWSModeInfo(
		"ingress_ws_upstream_connected account_id=%d turn=%d conn_id=%s conn_reused=%v conn_pick_ms=%d queue_wait_ms=%d preferred_conn_id=%s",
		p.account.ID,
		turn,
		openaiws.TruncateOpenAIWSLogValue(connID, openaiws.OpenAIWSIDValueMaxLen),
		lease.Reused(),
		lease.ConnPickDuration().Milliseconds(),
		lease.QueueWaitDuration().Milliseconds(),
		openaiws.TruncateOpenAIWSLogValue(preferred, openaiws.OpenAIWSIDValueMaxLen),
	)
	return lease, nil
}

func (p *openAIWSIngressPooledSession) isStrictAffinityTurn(payload []byte) bool {
	if !p.storeDisabled {
		return false
	}
	return strings.TrimSpace(openaiws.OpenAIWSPayloadStringFromRaw(payload, "previous_response_id")) != ""
}

func (p *openAIWSIngressPooledSession) unpinConn(connID string) {
	connID = strings.TrimSpace(connID)
	if connID == "" || p.pinnedConnID != connID {
		return
	}
	p.pool.UnpinConn(p.account.ID, connID)
	p.pinnedConnID = ""
}

func (p *openAIWSIngressPooledSession) pinConn(connID string) {
	if !p.storeDisabled {
		return
	}
	connID = strings.TrimSpace(connID)
	if connID == "" || p.pinnedConnID == connID {
		return
	}
	if p.pinnedConnID != "" {
		p.pool.UnpinConn(p.account.ID, p.pinnedConnID)
		p.pinnedConnID = ""
	}
	if p.pool.PinConn(p.account.ID, connID) {
		p.pinnedConnID = connID
	}
}

func (p *openAIWSIngressPooledSession) releaseLease() {
	if p.lease == nil {
		return
	}
	if !p.lastTurnClean {
		p.lease.MarkBroken()
	}
	p.unpinConn(p.connID)
	p.lease.Release()
	if p.debug {
		openaiws.LogOpenAIWSModeDebug(
			"ingress_ws_upstream_released account_id=%d conn_id=%s",
			p.account.ID,
			openaiws.TruncateOpenAIWSLogValue(p.connID, openaiws.OpenAIWSIDValueMaxLen),
		)
	}
}

func (p *openAIWSIngressPooledSession) resetLease(markBroken bool) {
	if p.lease == nil {
		return
	}
	if markBroken {
		p.lease.MarkBroken()
	}
	p.releaseLease()
	p.lease = nil
	p.connID = ""
	p.preferredConnID = ""
}

func (p *openAIWSIngressPooledSession) handleAcquireFailure(firstClientMessage []byte, forcePreferredConn bool, acquireErr error) error {
	if denied := openAIWSDialWorkspaceIPFailure(p.account, acquireErr); denied != nil {
		return denied
	}
	fallbackReason, canFallback := classifyOpenAIWSDialHTTPFallback(acquireErr)
	if p.turn == 1 && !codexContinuationRecoveryForbidden(p.c) && canFallback {
		p.service.markOpenAIWSFallbackCooling(p.account.ID, fallbackReason)
		p.c.Set("openai_ws_force_http_bridge_fallback", true)
		openaiws.LogOpenAIWSModeInfo(
			"ingress_ws_fallback_http_bridge account_id=%d mode=%s reason=%s",
			p.account.ID,
			openaiws.NormalizeOpenAIWSLogValue(p.mode),
			openaiws.NormalizeOpenAIWSLogValue(fallbackReason),
		)
		return p.service.ProxyResponsesWebSocketFromClient(
			p.ctx,
			p.c,
			p.clientConn,
			p.account,
			p.token,
			firstClientMessage,
			openaiws.SkipFirstOpenAIWSBeforeTurnHook(p.hooks),
		)
	}
	if forcePreferredConn && codexContinuationRequiresExactConnection(p.c) {
		return wrapCodexContinuationIngressError(newCodexContinuationTerminalError(
			"Codex incremental continuation could not reacquire its original upstream WebSocket connection",
			acquireErr,
		))
	}
	return fmt.Errorf("acquire upstream websocket: %w", acquireErr)
}

func (p *openAIWSIngressPooledSession) checkLeaseBeforeTurn(continuation openAIWSIngressTurnContinuation) (retry bool, err error) {
	currentPreviousResponseID := continuation.previousResponseID
	hasFunctionCallOutput := continuation.hasFunctionCallOutput
	forcePreferredConn := continuation.forcePreferredConnection
	shouldPreflightPing := p.turn > 1 && p.lease != nil && p.lease.SupportsIdlePingWithoutReader() && p.turnRetry == 0
	if shouldPreflightPing && openaiws.OpenAIWSIngressPreflightPingIdle > 0 && !p.previous.finishedAt.IsZero() {
		if time.Since(p.previous.finishedAt) < openaiws.OpenAIWSIngressPreflightPingIdle {
			shouldPreflightPing = false
		}
	}
	if shouldPreflightPing {
		if pingErr := p.lease.PingWithTimeout(openaiws.OpenAIWSProbePingTO); pingErr != nil {
			openaiws.LogOpenAIWSModeInfo(
				"ingress_ws_upstream_preflight_ping_fail account_id=%d turn=%d conn_id=%s cause=%s",
				p.account.ID,
				p.turn,
				openaiws.TruncateOpenAIWSLogValue(p.connID, openaiws.OpenAIWSIDValueMaxLen),
				openaiws.TruncateOpenAIWSLogValue(pingErr.Error(), openaiws.OpenAIWSLogValueMaxLen),
			)
			if forcePreferredConn {
				if codexContinuationRecoveryForbidden(p.c) {
					p.resetLease(true)
					return false, wrapCodexContinuationIngressError(newCodexContinuationTerminalError(
						"Codex incremental continuation lost its original upstream WebSocket connection",
						pingErr,
					))
				}
				// 携带 function_call_output 的请求不能丢弃 previous_response_id：
				// 上游 API 需要 response chain 来匹配 tool_result 与之前的 tool_use，
				// 除非 replay input 已经包含与每个 tool_result 匹配的 tool_use 上下文。
				hasFCOutput := hasFunctionCallOutput
				hasReplayToolContext := hasFCOutput &&
					p.replayInputExists &&
					openaiws.OpenAIWSRawItemsHaveToolCallContextForOutputs(p.replayInput)
				if !p.previousResponseRecoveryTried && currentPreviousResponseID != "" && p.replayInputComplete && (!hasFCOutput || hasReplayToolContext) {
					updatedPayload, removed, dropErr := openaiws.DropPreviousResponseIDFromRawPayload(p.current.payloadRaw)
					if dropErr != nil || !removed {
						reason := "not_removed"
						if dropErr != nil {
							reason = "drop_error"
						}
						openaiws.LogOpenAIWSModeInfo(
							"ingress_ws_preflight_ping_recovery_skip account_id=%d turn=%d conn_id=%s reason=%s previous_response_id=%s",
							p.account.ID,
							p.turn,
							openaiws.TruncateOpenAIWSLogValue(p.connID, openaiws.OpenAIWSIDValueMaxLen),
							openaiws.NormalizeOpenAIWSLogValue(reason),
							openaiws.TruncateOpenAIWSLogValue(currentPreviousResponseID, openaiws.OpenAIWSIDValueMaxLen),
						)
					} else {
						updatedWithInput, setInputErr := openaiws.SetOpenAIWSPayloadInputSequence(
							updatedPayload,
							p.replayInput,
							p.replayInputExists,
						)
						if setInputErr != nil {
							openaiws.LogOpenAIWSModeInfo(
								"ingress_ws_preflight_ping_recovery_skip account_id=%d turn=%d conn_id=%s reason=set_full_input_error previous_response_id=%s cause=%s",
								p.account.ID,
								p.turn,
								openaiws.TruncateOpenAIWSLogValue(p.connID, openaiws.OpenAIWSIDValueMaxLen),
								openaiws.TruncateOpenAIWSLogValue(currentPreviousResponseID, openaiws.OpenAIWSIDValueMaxLen),
								openaiws.TruncateOpenAIWSLogValue(setInputErr.Error(), openaiws.OpenAIWSLogValueMaxLen),
							)
						} else {
							openaiws.LogOpenAIWSModeInfo(
								"ingress_ws_preflight_ping_recovery account_id=%d turn=%d conn_id=%s action=drop_previous_response_id_retry previous_response_id=%s has_function_call_output=%v has_replay_tool_context=%v",
								p.account.ID,
								p.turn,
								openaiws.TruncateOpenAIWSLogValue(p.connID, openaiws.OpenAIWSIDValueMaxLen),
								openaiws.TruncateOpenAIWSLogValue(currentPreviousResponseID, openaiws.OpenAIWSIDValueMaxLen),
								hasFCOutput,
								hasReplayToolContext,
							)
							p.previousResponseRecoveryTried = true
							p.current.payloadRaw = updatedWithInput
							p.current.payloadBytes = len(updatedWithInput)
							p.resetLease(true)
							p.skipBeforeTurn = true
							return true, nil
						}
					}
				}
				if hasFCOutput && currentPreviousResponseID != "" {
					reason := "function_call_output_missing_replay_context"
					if hasReplayToolContext {
						reason = "function_call_output_replay_not_applied"
					}
					openaiws.LogOpenAIWSModeInfo(
						"ingress_ws_preflight_ping_recovery_skip account_id=%d turn=%d conn_id=%s reason=%s action=fail_close previous_response_id=%s has_replay_tool_context=%v",
						p.account.ID,
						p.turn,
						openaiws.TruncateOpenAIWSLogValue(p.connID, openaiws.OpenAIWSIDValueMaxLen),
						reason,
						openaiws.TruncateOpenAIWSLogValue(currentPreviousResponseID, openaiws.OpenAIWSIDValueMaxLen),
						hasReplayToolContext,
					)
				}
				p.resetLease(true)
				return false, openaiws.NewOpenAIWSClientCloseError(
					coderws.StatusPolicyViolation,
					"upstream continuation connection is unavailable; please restart the conversation",
					pingErr,
				)
			}
			p.resetLease(true)

			acquiredLease, acquireErr := p.acquireTurnLease(p.turn, p.preferredConnID, forcePreferredConn)
			if acquireErr != nil {
				return false, fmt.Errorf("acquire upstream websocket after preflight ping fail: %w", acquireErr)
			}
			p.lease = acquiredLease
			p.connID = strings.TrimSpace(p.lease.ConnID())
			if p.storeDisabled {
				p.pinConn(p.connID)
			}
		}
	}

	return false, nil
}
