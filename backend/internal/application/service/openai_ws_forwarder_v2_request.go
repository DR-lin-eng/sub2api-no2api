package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// openAIWSForwardAttempt owns routing and the outbound payload for one pool lease.
type openAIWSForwardAttempt struct {
	service            *OpenAIGatewayService
	ctx                context.Context
	c                  *gin.Context
	account            *Account
	decision           OpenAIWSProtocolDecision
	stream             bool
	isCodexCLI         bool
	originalModel      string
	mappedModel        string
	startTime          time.Time
	fingerprintIDs     *codexFingerprintIDs
	allowAuthRecovery  bool
	visibleOutputTTFT  bool
	firstOutputTimeout time.Duration
	reasoningEffort    string

	url                string
	host               string
	path               string
	headers            http.Header
	sessionResolution  openAIWSSessionHeaderResolution
	turnState          string
	stateStore         OpenAIWSStateStore
	groupID            int64
	sessionHash        string
	preferredConnID    string
	forcePreferredConn bool
	forceNewConn       bool
	storeDisabled      bool
	connID             string

	payload                map[string]any
	payloadJSON            []byte
	previousResponseID     string
	previousResponseIDKind string
	promptCacheKey         string
	prewarmContinuation    bool
	debug                  bool
}

func (a *openAIWSForwardAttempt) resolvePayloadJSON() []byte {
	if a.payloadJSON == nil {
		a.payloadJSON = payloadAsJSONBytes(a.payload)
	}
	return a.payloadJSON
}

func (a *openAIWSForwardAttempt) resolvePayloadBytes() int { return len(a.resolvePayloadJSON()) }

func (a *openAIWSForwardAttempt) prepare(reqBody map[string]any, token string, attempt int, lastFailureReason string) error {
	wsURL, err := a.service.buildOpenAIResponsesWSURLWithContext(a.ctx, a.account, token)
	if err != nil {
		return wrapOpenAIWSFallback("build_ws_url", err)
	}
	wsHost := "-"
	wsPath := "-"
	if parsed, parseErr := url.Parse(wsURL); parseErr == nil && parsed != nil {
		if h := strings.TrimSpace(parsed.Host); h != "" {
			wsHost = normalizeOpenAIWSLogValue(h)
		}
		if p := strings.TrimSpace(parsed.Path); p != "" {
			wsPath = normalizeOpenAIWSLogValue(p)
		}
	}
	logOpenAIWSModeDebug(
		"dial_target account_id=%d account_type=%s ws_host=%s ws_path=%s",
		a.account.ID,
		a.account.Type,
		wsHost,
		wsPath,
	)

	payload := a.service.buildOpenAIWSCreatePayload(reqBody, a.account)
	if a.account.Platform == PlatformOpenAI {
		sanitizeOpenAIResponsesAccessProgramsMap(payload)
	}
	if a.service.IsDistillationGroupRequest(a.c, a.account) {
		var cleaned map[string]any
		if err := json.Unmarshal(stripDistillationCacheFields(payloadAsJSONBytes(payload)), &cleaned); err == nil {
			payload = cleaned
		}
	}
	reasoningEffort := ""
	if effort := extractOpenAIReasoningEffort(reqBody, a.mappedModel, a.originalModel); effort != nil {
		reasoningEffort = strings.TrimSpace(*effort)
	}
	firstOutputTimeout := time.Duration(0)
	if a.account.Platform == PlatformOpenAI {
		firstOutputTimeout = a.service.openAIFirstOutputTimeoutWithContext(a.ctx, reasoningEffort)
	}
	payloadStrategy, removedKeys := "full", []string(nil)
	// A resend after a closed prewarm continuation is the first full request the
	// upstream sees, so it keeps optional fields such as include.
	if !openAIWSCodexPrewarmContinuationAbandoned(a.ctx) {
		payloadStrategy, removedKeys = applyOpenAIWSRetryPayloadStrategy(payload, attempt)
	}
	previousResponseID := openAIWSPayloadString(payload, "previous_response_id")
	previousResponseIDKind := ClassifyOpenAIPreviousResponseIDKind(previousResponseID)
	promptCacheKey := openAIWSPayloadString(payload, "prompt_cache_key")
	if a.account.IsOpenAIOAuth() && (a.fingerprintIDs == nil || a.fingerprintIDs.mode == codexFingerprintOff) {
		ids := resolveCodexOutboundSessionIDs(a.c, a.account, payloadAsJSONBytes(payload), promptCacheKey)
		sanitizeOpenAICodexClientMetadataPayload(payload, a.account, ids)
		if metadata, ok := payload["client_metadata"].(map[string]any); ok {
			stageCodexMetadataProjection(metadata, a.account, ids, nil, a.c)
		}
	}
	_, hasTools := payload["tools"]
	debugEnabled := isOpenAIWSModeDebugEnabled()

	a.payload = payload
	streamValue := "-"
	if raw, ok := payload["stream"]; ok {
		streamValue = normalizeOpenAIWSLogValue(strings.TrimSpace(fmt.Sprintf("%v", raw)))
	}
	turnState := ""
	turnMetadata := ""
	if a.c != nil && a.c.Request != nil {
		turnState = strings.TrimSpace(a.c.GetHeader(openAIWSTurnStateHeader))
		turnMetadata = strings.TrimSpace(a.c.GetHeader(openAIWSTurnMetadataHeader))
	}
	turnMetadata = rewriteCodexTurnMetadataValue(turnMetadata, a.fingerprintIDs)
	setOpenAIWSTurnMetadata(payload, turnMetadata)
	payloadEventType := openAIWSPayloadString(payload, "type")
	if payloadEventType == "" {
		payloadEventType = "response.create"
	}
	if a.service.shouldEmitOpenAIWSPayloadSchema(attempt) {
		logOpenAIWSModeInfo(
			"[debug] payload_schema account_id=%d attempt=%d event=%s payload_keys=%s payload_bytes=%d payload_key_sizes=%s input_summary=%s stream=%s payload_strategy=%s removed_keys=%s has_previous_response_id=%v has_prompt_cache_key=%v has_tools=%v",
			a.account.ID,
			attempt,
			payloadEventType,
			normalizeOpenAIWSLogValue(strings.Join(sortedKeys(payload), ",")),
			a.resolvePayloadBytes(),
			normalizeOpenAIWSLogValue(summarizeOpenAIWSPayloadKeySizes(payload, openAIWSPayloadKeySizeTopN)),
			normalizeOpenAIWSLogValue(summarizeOpenAIWSInput(payload["input"])),
			streamValue,
			normalizeOpenAIWSLogValue(payloadStrategy),
			normalizeOpenAIWSLogValue(strings.Join(removedKeys, ",")),
			previousResponseID != "",
			promptCacheKey != "",
			hasTools,
		)
	}

	stateStore := a.service.getOpenAIWSStateStore()
	groupID := getOpenAIGroupIDFromContext(a.c)
	sessionHash := a.service.GenerateSessionHash(a.c, nil)
	if sessionHash == "" {
		var legacySessionHash string
		sessionHash, legacySessionHash = openAIWSSessionHashesFromID(promptCacheKey)
		attachOpenAILegacySessionHashToGin(a.c, legacySessionHash)
	}
	if turnState == "" && stateStore != nil && sessionHash != "" {
		savedTurnState, ok, stateErr := stateStore.GetSessionTurnState(a.ctx, groupID, sessionHash)
		logOpenAIWSSessionTurnStateWarn("get", groupID, sessionHash, stateErr)
		if stateErr == nil && ok {
			turnState = savedTurnState
		}
	}
	replayModel := openAIWSPayloadString(payload, "model")
	stageOpenAICodexTurnStateModel(a.c, replayModel)
	turnState = a.service.resolveCodexTurnStateReplay(a.c, a.account, replayModel, turnState)
	preferredConnID := ""
	if stateStore != nil && previousResponseID != "" {
		if connID, ok := stateStore.GetResponseConn(previousResponseID); ok {
			preferredConnID = connID
		}
	}
	forcePreferredConn := codexContinuationRequiresExactConnection(a.c)
	if forcePreferredConn {
		preferredConnID = a.service.codexContinuationPreferredConnection(a.c, stateStore, previousResponseID)
		if preferredConnID == "" {
			return newCodexContinuationTerminalError(
				"Codex incremental continuation requires its original upstream WebSocket connection",
				nil,
			)
		}
	}
	storeDisabled := a.service.isOpenAIWSStoreDisabledInRequest(reqBody, a.account)
	if !forcePreferredConn && stateStore != nil && storeDisabled && previousResponseID == "" && sessionHash != "" {
		if connID, ok := stateStore.GetSessionConn(groupID, sessionHash); ok {
			preferredConnID = connID
		}
	}
	storeDisabledConnMode := a.service.openAIWSStoreDisabledConnMode()
	forceNewConnByPolicy := shouldForceNewConnOnStoreDisabled(storeDisabledConnMode, lastFailureReason)
	forceNewConn := forceNewConnByPolicy && storeDisabled && previousResponseID == "" && sessionHash != "" && preferredConnID == ""
	// All payload mutations above are complete. Share one immutable snapshot
	// throughout header projection instead of encoding the full input per reader.
	headerPayload := a.resolvePayloadJSON()
	syncOpenAIResponsesInstructionsEcho(a.c, headerPayload)
	stageCodexOutboundSessionBody(a.c, headerPayload)
	wsHeaders, sessionResolution, buildHdrErr := a.service.buildOpenAIWSHeaders(
		a.ctx,
		a.c,
		a.account,
		token,
		a.decision,
		a.isCodexCLI,
		turnState,
		turnMetadata,
		promptCacheKey,
		openAIWSPayloadString(payload, "model"),
		openAIWSPayloadString(payload, "service_tier"),
	)
	if buildHdrErr != nil {
		return fmt.Errorf("build ws headers: %w", buildHdrErr)
	}
	if a.service.CodexSimulationRequestEnabled(a.c) {
		wsHeaders.Del(CodexProjectIDHeader)
	}
	stageCodexFingerprintIDs(a.c, a.fingerprintIDs)
	applyCodexOutboundSessionHeaders(a.c, a.account, headerPayload, promptCacheKey, wsHeaders, a.fingerprintIDs)
	applyCodexFingerprintWSHeaders(wsHeaders, a.fingerprintIDs)
	applyOpenAIResponsesLiteWebSocketHeader(wsHeaders, headerPayload)
	applyOpenAICodexSemanticRequestHeaders(wsHeaders, a.c, a.account, headerPayload)
	logOpenAIWSModeDebug(
		"acquire_start account_id=%d account_type=%s transport=%s preferred_conn_id=%s has_previous_response_id=%v session_hash=%s has_turn_state=%v turn_state_len=%d has_turn_metadata=%v turn_metadata_len=%d store_disabled=%v store_disabled_conn_mode=%s retry_last_reason=%s force_new_conn=%v header_user_agent=%s header_openai_beta=%s header_originator=%s header_accept_language=%s header_session_id=%s header_conversation_id=%s session_id_source=%s conversation_id_source=%s has_prompt_cache_key=%v has_chatgpt_account_id=%v has_authorization=%v has_session_id=%v has_conversation_id=%v proxy_enabled=%v",
		a.account.ID,
		a.account.Type,
		normalizeOpenAIWSLogValue(string(a.decision.Transport)),
		truncateOpenAIWSLogValue(preferredConnID, openAIWSIDValueMaxLen),
		previousResponseID != "",
		truncateOpenAIWSLogValue(sessionHash, 12),
		turnState != "",
		len(turnState),
		turnMetadata != "",
		len(turnMetadata),
		storeDisabled,
		normalizeOpenAIWSLogValue(storeDisabledConnMode),
		truncateOpenAIWSLogValue(lastFailureReason, openAIWSLogValueMaxLen),
		forceNewConn,
		openAIWSHeaderValueForLog(wsHeaders, "user-agent"),
		openAIWSHeaderValueForLog(wsHeaders, "openai-beta"),
		openAIWSHeaderValueForLog(wsHeaders, "originator"),
		openAIWSHeaderValueForLog(wsHeaders, "accept-language"),
		openAIWSHeaderValueForLog(wsHeaders, "session_id"),
		openAIWSHeaderValueForLog(wsHeaders, "conversation_id"),
		normalizeOpenAIWSLogValue(sessionResolution.SessionSource),
		normalizeOpenAIWSLogValue(sessionResolution.ConversationSource),
		promptCacheKey != "",
		hasOpenAIWSHeader(wsHeaders, "chatgpt-account-id"),
		hasOpenAIWSHeader(wsHeaders, "authorization"),
		hasOpenAIWSHeader(wsHeaders, "session_id"),
		hasOpenAIWSHeader(wsHeaders, "conversation_id"),
		a.account.ProxyID != nil && a.account.Proxy != nil,
	)

	a.url, a.host, a.path = wsURL, wsHost, wsPath
	a.headers, a.sessionResolution = wsHeaders, sessionResolution
	a.turnState, a.stateStore = turnState, stateStore
	a.groupID, a.sessionHash = groupID, sessionHash
	a.preferredConnID, a.forcePreferredConn, a.forceNewConn = preferredConnID, forcePreferredConn, forceNewConn
	a.storeDisabled = storeDisabled
	a.previousResponseID, a.previousResponseIDKind, a.promptCacheKey = previousResponseID, previousResponseIDKind, promptCacheKey
	a.reasoningEffort, a.firstOutputTimeout = reasoningEffort, firstOutputTimeout
	a.debug = debugEnabled
	return nil
}

func (a *openAIWSForwardAttempt) acquire(acquireCtx context.Context, agentTaskRecoveryTried *bool) (*openAIWSConnLease, error) {
	service := a.service
	lease, err := service.getOpenAIWSConnPool().Acquire(acquireCtx, openAIWSAcquireRequest{
		Account:      a.account,
		WSURL:        a.url,
		Headers:      a.headers,
		TLSProfile:   service.resolveTLSProfile(a.account),
		ProofFactory: service.newOpenAIWSProofFactory(a.account, a.url, a.fingerprintIDs, a.headers),
		HandshakeObserver: func(dialCtx context.Context, headers http.Header) {
			service.captureIntegrityState(dialCtx, headers)
		},
		PreferredConnID:    a.preferredConnID,
		ForceNewConn:       a.forceNewConn,
		ForcePreferredConn: a.forcePreferredConn,
		EgressRoute:        a.account.EgressRoute(),
		ProxyURL: func() string {
			if a.account.ProxyID != nil && a.account.Proxy != nil {
				return a.account.Proxy.URL()
			}
			return ""
		}(),
	})
	if err != nil {
		if a.forcePreferredConn {
			if a.ctx != nil && a.ctx.Err() != nil {
				return nil, a.ctx.Err()
			}
			return nil, newCodexContinuationTerminalError(
				"Codex incremental continuation could not reacquire its original upstream WebSocket connection",
				err,
			)
		}
		var agentDialErr *openAIWSDialError
		if service.isAgentIdentityAccount(a.ctx, a.account) && errors.As(err, &agentDialErr) && isAgentIdentityTaskInvalidWSDialError(agentDialErr) && agentTaskRecoveryTried != nil && !*agentTaskRecoveryTried {
			*agentTaskRecoveryTried = true
			if recoveryErr := service.recoverAgentIdentityTask(a.ctx, a.account, a.account.GetCredential("task_id")); recoveryErr != nil {
				return nil, fmt.Errorf("agent identity task recovery failed: %w", recoveryErr)
			}
			return nil, &agentIdentityTaskRecoveredError{}
		}
		service.handleOpenAIWSDialTransientFailure(a.ctx, a.account, a.mappedModel, err)
		dialStatus, dialClass, dialCloseStatus, dialCloseReason, dialRespServer, dialRespVia, dialRespCFRay, dialRespReqID := summarizeOpenAIWSDialError(err)
		logOpenAIWSModeInfo(
			"acquire_fail account_id=%d account_type=%s transport=%s reason=%s dial_status=%d dial_class=%s dial_close_status=%s dial_close_reason=%s dial_resp_server=%s dial_resp_via=%s dial_resp_cf_ray=%s dial_resp_x_request_id=%s cause=%s preferred_conn_id=%s force_new_conn=%v ws_host=%s ws_path=%s proxy_enabled=%v",
			a.account.ID,
			a.account.Type,
			normalizeOpenAIWSLogValue(string(a.decision.Transport)),
			normalizeOpenAIWSLogValue(classifyOpenAIWSAcquireError(err)),
			dialStatus,
			dialClass,
			dialCloseStatus,
			truncateOpenAIWSLogValue(dialCloseReason, openAIWSHeaderValueMaxLen),
			dialRespServer,
			dialRespVia,
			dialRespCFRay,
			dialRespReqID,
			truncateOpenAIWSLogValue(err.Error(), openAIWSLogValueMaxLen),
			truncateOpenAIWSLogValue(a.preferredConnID, openAIWSIDValueMaxLen),
			a.forceNewConn,
			a.host,
			a.path,
			a.account.ProxyID != nil && a.account.Proxy != nil,
		)
		var dialErr *openAIWSDialError
		if errors.As(err, &dialErr) && dialErr != nil && dialErr.StatusCode == http.StatusTooManyRequests {
			service.persistOpenAIWSRateLimitSignal(a.ctx, a.account, dialErr.ResponseHeaders, nil, "rate_limit_exceeded", "rate_limit_error", strings.TrimSpace(err.Error()))
		}
		if a.account.IsCodexPrewarmContinuationEnabled() && dialErr != nil && shouldFailoverOpenAIWSPreOutputFailure(dialErr.StatusCode, dialErr.ResponseBody) {
			return nil, newOpenAIWSPreOutputFailoverError(
				dialErr.StatusCode,
				dialErr.ResponseHeaders,
				dialErr.ResponseBody,
				dialErr.Error(),
			)
		}
		return nil, wrapOpenAIWSFallback(classifyOpenAIWSAcquireError(err), err)
	}

	return lease, nil
}

func (a *openAIWSForwardAttempt) observeHandshake(lease *openAIWSConnLease) {
	a.connID = strings.TrimSpace(lease.ConnID())
	logOpenAIWSModeDebug(
		"connected account_id=%d account_type=%s transport=%s conn_id=%s conn_reused=%v conn_pick_ms=%d queue_wait_ms=%d has_previous_response_id=%v",
		a.account.ID,
		a.account.Type,
		normalizeOpenAIWSLogValue(string(a.decision.Transport)),
		a.connID,
		lease.Reused(),
		lease.ConnPickDuration().Milliseconds(),
		lease.QueueWaitDuration().Milliseconds(),
		a.previousResponseID != "",
	)
	if a.previousResponseID != "" {
		logOpenAIWSModeInfo(
			"continuation_probe account_id=%d account_type=%s conn_id=%s previous_response_id=%s previous_response_id_kind=%s preferred_conn_id=%s conn_reused=%v store_disabled=%v session_hash=%s header_session_id=%s header_conversation_id=%s session_id_source=%s conversation_id_source=%s has_turn_state=%v turn_state_len=%d has_prompt_cache_key=%v",
			a.account.ID,
			a.account.Type,
			truncateOpenAIWSLogValue(a.connID, openAIWSIDValueMaxLen),
			truncateOpenAIWSLogValue(a.previousResponseID, openAIWSIDValueMaxLen),
			normalizeOpenAIWSLogValue(a.previousResponseIDKind),
			truncateOpenAIWSLogValue(a.preferredConnID, openAIWSIDValueMaxLen),
			lease.Reused(),
			a.storeDisabled,
			truncateOpenAIWSLogValue(a.sessionHash, 12),
			openAIWSHeaderValueForLog(a.headers, "session_id"),
			openAIWSHeaderValueForLog(a.headers, "conversation_id"),
			normalizeOpenAIWSLogValue(a.sessionResolution.SessionSource),
			normalizeOpenAIWSLogValue(a.sessionResolution.ConversationSource),
			a.turnState != "",
			len(a.turnState),
			a.promptCacheKey != "",
		)
	}
	if a.c != nil {
		SetOpsLatencyMs(a.c, OpsOpenAIWSConnPickMsKey, lease.ConnPickDuration().Milliseconds())
		SetOpsLatencyMs(a.c, OpsOpenAIWSQueueWaitMsKey, lease.QueueWaitDuration().Milliseconds())
		a.c.Set(OpsOpenAIWSConnReusedKey, lease.Reused())
		if a.connID != "" {
			a.c.Set(OpsOpenAIWSConnIDKey, a.connID)
		}
	}

	handshakeTurnState := strings.TrimSpace(lease.HandshakeHeader(openAIWSTurnStateHeader))
	logOpenAIWSModeDebug(
		"handshake account_id=%d conn_id=%s has_turn_state=%v turn_state_len=%d",
		a.account.ID,
		a.connID,
		handshakeTurnState != "",
		len(handshakeTurnState),
	)
	observedTurnState := handshakeTurnState
	if lease.Reused() {
		observedTurnState = ""
	}
	a.service.observeOpenAICodexTurnState(a.ctx, a.c, a.account, a.mappedModel, observedTurnState)
	if handshakeTurnState != "" {
		if a.stateStore != nil && a.sessionHash != "" {
			stateErr := a.stateStore.BindSessionTurnState(a.ctx, a.groupID, a.sessionHash, handshakeTurnState, a.service.openAIWSSessionStickyTTL())
			logOpenAIWSSessionTurnStateWarn("set", a.groupID, a.sessionHash, stateErr)
		}
		if a.c != nil {
			a.c.Header(http.CanonicalHeaderKey(openAIWSTurnStateHeader), handshakeTurnState)
		}
	}
}

func (a *openAIWSForwardAttempt) sendRequest(lease *openAIWSConnLease, reqBody map[string]any) error {
	if err := a.service.performOpenAIWSGeneratePrewarm(
		a.ctx,
		lease,
		a.decision,
		a.payload,
		a.previousResponseID,
		reqBody,
		a.account,
		a.stateStore,
		a.groupID,
		&openAIWSPrewarmFirstOutputGuard{
			c:               a.c,
			startedAt:       a.startTime,
			timeout:         a.firstOutputTimeout,
			originalModel:   a.originalModel,
			reasoningEffort: a.reasoningEffort,
		},
	); err != nil {
		return err
	}
	// Account-level prewarm continuation mutates the business payload after the
	// warmup response ID is known. Refresh derived log/size fields before write.
	a.prewarmContinuation = a.previousResponseID == ""
	a.previousResponseID = openAIWSPayloadString(a.payload, "previous_response_id")
	a.prewarmContinuation = a.prewarmContinuation && a.previousResponseID != "" && a.account.IsCodexPrewarmContinuationEnabled()
	a.payloadJSON = nil

	a.service.scheduleOpenAILenovoAttribution(a.account)
	if err := lease.WriteJSONWithContextTimeout(a.ctx, a.payload, a.service.openAIWSWriteTimeout()); err != nil {
		lease.MarkBroken()
		logOpenAIWSModeInfo(
			"write_request_fail account_id=%d conn_id=%s cause=%s payload_bytes=%d",
			a.account.ID,
			a.connID,
			truncateOpenAIWSLogValue(err.Error(), openAIWSLogValueMaxLen),
			a.resolvePayloadBytes(),
		)
		return wrapOpenAIWSFallback("write_request", err)
	}
	if a.debug {
		logOpenAIWSModeDebug(
			"write_request_sent account_id=%d conn_id=%s stream=%v payload_bytes=%d previous_response_id=%s",
			a.account.ID,
			a.connID,
			a.stream,
			a.resolvePayloadBytes(),
			truncateOpenAIWSLogValue(a.previousResponseID, openAIWSIDValueMaxLen),
		)
	}

	a.payloadJSON = nil
	a.payload = nil
	return nil
}
