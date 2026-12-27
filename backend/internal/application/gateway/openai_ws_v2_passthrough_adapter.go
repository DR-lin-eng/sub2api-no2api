package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	openaiwsv2 "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws/v2"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"

	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const openaiWSV2PassthroughModeFields = "ws_mode=passthrough ws_router=v2"

func (s *OpenAIGatewayService) proxyResponsesWebSocketV2Passthrough(
	ctx context.Context,
	c *gin.Context,
	clientConn *coderws.Conn,
	account *domain.Account,
	token string,
	firstClientMessage []byte,
	hooks *openaiws.OpenAIWSIngressHooks,
	wsDecision domain.OpenAIWSProtocolDecision,
) error {
	if s == nil {
		return errors.New("service is nil")
	}
	if clientConn == nil {
		return errors.New("client websocket is nil")
	}
	if account == nil {
		return errors.New("account is nil")
	}
	if err := openaiws.ValidateOpenAIWSBearerToken(account, token); err != nil {
		return err
	}
	if c != nil && account.IsOpenAI() {
		c.Set(openAIOriginalRequestReplaySafeKey, openaiws.OpenAIWSHTTPReplaySafeBody(firstClientMessage))
	}
	originalFirstMessage := firstClientMessage
	var integrityOriginalFirstMessage []byte
	if len(firstClientMessage) <= openAIRequestIntegrityMaxObservedBytes {
		integrityOriginalFirstMessage = append([]byte(nil), firstClientMessage...)
	}
	firstClientMessage = normalizeCodexBootstrapForOpenAIWS(account.ID, 1, firstClientMessage)
	firstClientMessage = s.normalizeOpenAIRequestTimezone(ctx, nil, account, firstClientMessage, "ws")
	visibleOutputTTFT := s.useOpenAIVisibleOutputTTFT(ctx)
	firstClientMessage, firstRequestedReasoningEffort, frameErr := preparePassthroughFirstFrame(c, account, firstClientMessage, hooks)
	if frameErr != nil {
		return frameErr
	}
	fingerprintIDs := resolveCodexFingerprintIDsFromGinContext(account, c)
	requestModel := strings.TrimSpace(gjson.GetBytes(firstClientMessage, "model").String())
	requestPreviousResponseID := strings.TrimSpace(gjson.GetBytes(firstClientMessage, "previous_response_id").String())
	logOpenAIWSV2Passthrough(
		"relay_start account_id=%d model=%s previous_response_id=%s first_message_type=%s first_message_bytes=%d",
		account.ID,
		openaiws.TruncateOpenAIWSLogValue(requestModel, openaiws.OpenAIWSLogValueMaxLen),
		openaiws.TruncateOpenAIWSLogValue(requestPreviousResponseID, openaiws.OpenAIWSIDValueMaxLen),
		openaiwsv2RelayMessageTypeName(coderws.MessageText),
		len(firstClientMessage),
	)

	// Apply OpenAI Fast Policy on the first response.create frame. Subsequent
	// frames are filtered via a wrapping FrameConn below so every client→
	// upstream frame goes through the same policy evaluator/normalize/scope as
	// HTTP entrypoints.
	//
	// We capture the session-level model from the first frame here so the
	// per-frame filter (below) can fall back to it when a follow-up frame
	// omits "model" — Realtime clients are allowed to send response.create
	// without re-stating the model, in which case the upstream uses the model
	// negotiated at session.update time. Without this fallback, an empty
	// model would miss any admin-configured model whitelist and be silently
	// passed through, defeating that policy on every frame after the first.
	initialRequestModel := ""
	if hooks != nil {
		initialRequestModel = strings.TrimSpace(hooks.InitialRequestModel)
	}
	if initialRequestModel == "" {
		initialRequestModel = openAIWSPassthroughRequestModelForFrame(firstClientMessage)
	}
	if hooks != nil && hooks.MapRequestModel != nil {
		mappedModel, mapErr := hooks.MapRequestModel(1, initialRequestModel)
		if mapErr != nil {
			return mapErr
		}
		if mappedModel = strings.TrimSpace(mappedModel); mappedModel != "" {
			firstClientMessage = s.ReplaceModelInBody(firstClientMessage, mappedModel)
		}
	}
	capturedSessionModel := openAIWSPassthroughPolicyModelForFrame(account, firstClientMessage)
	firstClientMessage, frameErr = s.prepareGPT63WS(account, firstClientMessage, capturedSessionModel, hooks)
	if frameErr != nil {
		return openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, frameErr.Error(), frameErr)
	}
	if capturedSessionModel != "" && capturedSessionModel != strings.TrimSpace(gjson.GetBytes(firstClientMessage, "model").String()) {
		firstClientMessage = s.ReplaceModelInBody(firstClientMessage, capturedSessionModel)
	}
	usageMeta := newOpenAIWSPassthroughUsageMeta(initialRequestModel, firstClientMessage)
	updatedFirst, blocked, policyErr := s.ApplyOpenAIFastPolicyToWSResponseCreate(ctx, account, capturedSessionModel, firstClientMessage)
	if policyErr != nil {
		return fmt.Errorf("apply openai fast policy on first ws frame: %w", policyErr)
	}
	if blocked != nil {
		ops.MarkOpsClientBusinessLimited(c, domain.OpsClientBusinessLimitedReasonLocalPolicyDenied)
		// coder/websocket@v1.8.14 Conn.Write is synchronous: it acquires
		// writeFrameMu, writes the entire frame, and Flushes the underlying
		// bufio writer before returning (write.go:42 → write.go:307-311).
		// The subsequent close handshake re-acquires the same writeFrameMu
		// to send the close frame, so the error event is guaranteed to
		// reach the kernel send buffer before any close frame is queued.
		// No explicit flush hop is required here.
		eventBytes := buildOpenAIFastPolicyBlockedWSEvent(blocked)
		if eventBytes != nil {
			writeCtx, cancelWrite := context.WithTimeout(ctx, s.openAIWSWriteTimeout())
			_ = clientConn.Write(writeCtx, coderws.MessageText, eventBytes)
			cancelWrite()
		}
		return openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, blocked.Message, blocked)
	}
	firstClientMessage = updatedFirst
	if account.IsOpenAIOAuth() && s.ensureCodexSimulationRequest(c, firstClientMessage) != nil {
		preparedFirstMessage, prepareErr := s.prepareCodexSimulationAttemptForTurn(ctx, c, account, firstClientMessage, 1)
		if prepareErr != nil {
			var terminalErr *CodexContinuationTerminalError
			if errors.As(prepareErr, &terminalErr) {
				return openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, terminalErr.Message, terminalErr)
			}
			return openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid Codex continuation request", prepareErr)
		}
		firstClientMessage = preparedFirstMessage
		if attempt, ok := codexSimulationAttemptFromGin(c); ok && attempt.fingerprint != nil {
			fingerprintIDs = attempt.fingerprint
		}
	}
	// Header and body projections must consume the same per-attempt plan. The
	// first passthrough frame is prepared before the WS handshake is built, so
	// stage it explicitly for semantic metadata normalization below.
	stageCodexFingerprintIDs(c, fingerprintIDs)
	if fingerprinted, changed, fingerprintErr := applyCodexFingerprintClientMetadataToBody(firstClientMessage, fingerprintIDs, c); fingerprintErr != nil {
		return openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", fingerprintErr)
	} else if changed {
		firstClientMessage = fingerprinted
	}
	if account.IsOpenAIOAuth() && (fingerprintIDs == nil || fingerprintIDs.mode == domain.CodexFingerprintOff) {
		ids := resolveCodexOutboundSessionIDs(c, account, firstClientMessage, "")
		rewritten, rewriteErr := rewriteCodexOutboundSessionMetadata(firstClientMessage, account, ids, c)
		if rewriteErr != nil {
			return openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", rewriteErr)
		}
		firstClientMessage = rewritten
	}
	if prepared, compressionResult := s.prepareOpenAIWSImagePayloadForAccount(account, firstClientMessage); compressionResult.Changed {
		firstClientMessage = prepared
		logOpenAIWSV2Passthrough(
			"image_compression account_id=%d original_bytes=%d prepared_bytes=%d compressed_images=%d skipped_images=%d shadow=%v timed_out=%v",
			account.ID,
			compressionResult.OriginalBytes,
			compressionResult.PreparedBytes,
			compressionResult.CompressedImages,
			compressionResult.SkippedImages,
			compressionResult.ShadowOnly,
			compressionResult.TimedOut,
		)
	}
	s.observeOpenAIRequestIntegrity(ctx, c, account, integrityOriginalFirstMessage, firstClientMessage, "websocket_passthrough")
	if err := s.AdmitOpenAIOAuthGatewayModelRequest(withOpenAIOAuthGatewayTurnKey(ctx, 1), account); err != nil {
		return openAIOAuthGatewayRateLimitWSFailover(err, 1, firstClientMessage)
	}
	s.notifyOpenAIUsageActivity(account)

	// 在 policy filter 之后再提取 service_tier / reasoning_effort 用于
	// usage 上报：filter
	// 命中时 service_tier 已经从 firstClientMessage 中删除，billing 应当
	// 反映上游实际处理的 tier（nil = default），而不是用户最初请求的
	// "priority"。HTTP 入口（line ~2728 extractOpenAIServiceTier(reqBody)）
	// 与 WS ingress（openai_ws_forwarder.go:2991 取自 payload）的语义一致。
	//
	// 多轮 passthrough：OpenAI Realtime / Responses WS 协议允许客户端在
	// 同一连接的不同 response.create 帧上发送不同 service_tier（参考
	// codex-rs/core/src/client.rs build_responses_request 每次重新填值）。
	// 因此使用 atomic.Pointer[string] 在 filter（runClientToUpstream
	// goroutine）和 OnTurnComplete / final result（runUpstreamToClient
	// goroutine）之间同步当前 turn 的 usage metadata。
	firstRequestedReasoningEffort = resolvedWSRequestedEffort(originalFirstMessage, capturedSessionModel, firstRequestedReasoningEffort)
	usageMeta.initFromFirstFrame(firstClientMessage, capturedSessionModel, firstRequestedReasoningEffort)
	promptCacheKey := strings.TrimSpace(gjson.GetBytes(firstClientMessage, "prompt_cache_key").String())

	wsURL, err := s.buildOpenAIResponsesWSURLWithContext(ctx, account, token)
	if err != nil {
		return fmt.Errorf("build ws url: %w", err)
	}
	wsHost := "-"
	wsPath := "-"
	if parsedURL, parseErr := url.Parse(wsURL); parseErr == nil && parsedURL != nil {
		wsHost = openaiws.NormalizeOpenAIWSLogValue(parsedURL.Host)
		wsPath = openaiws.NormalizeOpenAIWSLogValue(parsedURL.Path)
	}
	logOpenAIWSV2Passthrough(
		"relay_dial_start account_id=%d ws_host=%s ws_path=%s proxy_enabled=%v",
		account.ID,
		wsHost,
		wsPath,
		account.ProxyID != nil && account.Proxy != nil,
	)

	isCodexCLI := false
	if c != nil {
		isCodexCLI = openai.IsCodexOfficialClientByHeaders(c.GetHeader("User-Agent"), c.GetHeader("originator"))
	}
	if s.cfg != nil && s.cfg.Gateway.ForceCodexCLI {
		isCodexCLI = true
	}
	turnState := ""
	turnMetadata := ""
	if c != nil {
		turnState = strings.TrimSpace(c.GetHeader(openaiws.OpenAIWSTurnStateHeader))
		turnMetadata = strings.TrimSpace(c.GetHeader(openaiws.OpenAIWSTurnMetadataHeader))
	}
	headers, _, buildHdrErr := s.buildOpenAIWSHeaders(
		ctx,
		c,
		account,
		token,
		wsDecision,
		isCodexCLI,
		turnState,
		turnMetadata,
		promptCacheKey,
		gjson.GetBytes(firstClientMessage, "model").String(),
		gjson.GetBytes(firstClientMessage, "service_tier").String(),
	)
	if buildHdrErr != nil {
		return fmt.Errorf("build ws headers: %w", buildHdrErr)
	}
	stageOpenAICodexTurnStateModel(c, capturedSessionModel)
	s.applyConfiguredCodexTurnStateReplay(c, account, headers)
	if s.CodexSimulationRequestEnabled(c) {
		headers.Del(CodexProjectIDHeader)
	}
	stageCodexOutboundSessionBody(c, firstClientMessage)
	applyCodexOutboundSessionHeaders(c, account, firstClientMessage, promptCacheKey, headers, fingerprintIDs)
	applyCodexFingerprintWSHeaders(headers, fingerprintIDs)
	applyOpenAIResponsesLiteWebSocketHeader(headers, firstClientMessage)
	applyOpenAICodexSemanticRequestHeaders(headers, c, account, firstClientMessage)
	// The compatibility key is only for the managed connection pool. This
	// passthrough path dials upstream directly and must never expose it.
	headers.Del(domain.CodexFingerprintWSKeyHeader)
	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	dialer := s.getOpenAIWSPassthroughDialer()
	if dialer == nil {
		return errors.New("openai ws passthrough dialer is nil")
	}

	agentTaskRecoveryTried := false
	var upstreamConn openaiws.OpenAIWSClientConn
	statusCode := 0
	var handshakeHeaders http.Header
	proofFactory := s.newOpenAIWSProofFactory(account, wsURL, fingerprintIDs, headers)
	for {
		var proofCtx context.Context
		proofCtx, headers, err = proofFactory(ctx, headers)
		if err != nil {
			return fmt.Errorf("refresh ws authentication headers: %w", err)
		}
		if err := checkOpenAIDispatch(proofCtx); err != nil {
			return err
		}
		dialCtx, cancelDial := context.WithTimeout(proofCtx, s.openAIWSDialTimeout())
		upstreamConn, statusCode, handshakeHeaders, err = openaiws.DialOpenAIWSRouteWithProfile(
			dialer,
			dialCtx,
			wsURL,
			headers,
			accounttransport.AccountEgressRoute(account, proxyURL),
			s.resolveTLSProfile(account),
		)
		s.captureIntegrityState(proofCtx, handshakeHeaders)
		cancelDial()
		if err == nil {
			openaiws.ApplyOpenAIWSMessageReadLimit(upstreamConn, s.cfg, account)
			openaiws.RecordOpenAIWSUpstreamMessageLimit(account.ID, handshakeHeaders)
			break
		}
		var handshakeErr *openaiws.OpenAIWSHandshakeError
		responseBody := []byte(nil)
		if errors.As(err, &handshakeErr) && handshakeErr != nil {
			responseBody = handshakeErr.Body
		}
		dialErr := &openaiws.OpenAIWSDialError{StatusCode: statusCode, ResponseHeaders: openaiws.CloneHeader(handshakeHeaders), ResponseBody: responseBody, Err: err}
		if s.isAgentIdentityAccount(ctx, account) && isAgentIdentityTaskInvalidWSDialError(dialErr) && !agentTaskRecoveryTried {
			agentTaskRecoveryTried = true
			if recoveryErr := s.recoverAgentIdentityTask(ctx, account, account.GetCredential("task_id")); recoveryErr != nil {
				return fmt.Errorf("agent identity task recovery failed: %w", recoveryErr)
			}
			continue
		}
		logOpenAIWSV2Passthrough(
			"relay_dial_failed account_id=%d status_code=%d err=%s",
			account.ID,
			statusCode,
			openaiws.TruncateOpenAIWSLogValue(err.Error(), openaiws.OpenAIWSLogValueMaxLen),
		)
		s.handleOpenAIWSDialTransientFailure(ctx, account, capturedSessionModel, dialErr)
		if statusCode == http.StatusTooManyRequests {
			s.persistOpenAIWSRateLimitSignal(ctx, account, handshakeHeaders, nil, "rate_limit_exceeded", "rate_limit_error", strings.TrimSpace(err.Error()))
			return &domain.UpstreamFailoverError{
				StatusCode:      http.StatusTooManyRequests,
				ResponseHeaders: openaiws.CloneHeader(handshakeHeaders),
			}
		}
		return s.mapOpenAIWSPassthroughDialError(err, statusCode, handshakeHeaders)
	}
	defer func() {
		_ = upstreamConn.Close()
	}()
	logOpenAIWSV2Passthrough(
		"relay_dial_ok account_id=%d status_code=%d upstream_request_id=%s",
		account.ID,
		statusCode,
		openaiws.OpenAIWSHeaderValueForLog(handshakeHeaders, "x-request-id"),
	)
	s.observeOpenAICodexTurnState(ctx, c, account, capturedSessionModel, extractOpenAICodexTurnState(handshakeHeaders))

	upstreamFrameConn, ok := upstreamConn.(openaiwsv2.FrameConn)
	if !ok {
		return errors.New("openai ws passthrough upstream connection does not support frame relay")
	}
	relayUpstreamFrameConn := &openAIWSPassthroughFirstOutputFrameConn{
		inner:             upstreamFrameConn,
		activeReadTimeout: s.openAIWSPassthroughIdleTimeout(),
		deadlineChanged:   make(chan struct{}, 1),
		resolveDeadline: func(payload []byte) openAIWSPassthroughFirstOutputDeadline {
			reasoningEffort := ""
			if current := usageMeta.reasoningEffort.Load(); current != nil {
				reasoningEffort = *current
			}
			timeout := s.openAIFirstOutputTimeoutWithContext(ctx, reasoningEffort)
			if timeout <= 0 {
				timeout = s.openAIWSPassthroughIdleTimeout()
			}
			model := openAIWSPassthroughRequestModelForFrame(payload)
			if model == "" {
				model = usageMeta.requestModelForFrame(payload)
			}
			if model == "" {
				model = requestModel
			}
			return openAIWSPassthroughFirstOutputDeadline{
				timeout:         timeout,
				startedAt:       time.Now(),
				requestModel:    model,
				reasoningEffort: reasoningEffort,
			}
		},
	}

	completedTurns := atomic.Int32{}
	var toolHistory openAIWSToolHistory
	if account.IsOpenAI() {
		toolHistory.begin(originalFirstMessage, initialRequestModel)
		defer toolHistory.stop()
	}
	var responseTurnState atomic.Pointer[string]
	// activeHookTurn: -1 means relay closed, 0 means idle, and positive values
	// identify the admitted turn whose AfterTurn callback is still pending.
	activeHookTurn := atomic.Int32{}
	activeHookTurn.Store(1)
	turnHookGate := &openAIWSPassthroughTurnHookGate{}
	finishHookTurn := func(turnNo int, result *domain.OpenAIForwardResult, turnErr error) {
		if turnNo <= 0 || !activeHookTurn.CompareAndSwap(int32(turnNo), 0) {
			return
		}
		if hooks != nil && hooks.AfterTurn != nil {
			hooks.AfterTurn(turnNo, result, turnErr)
		}
	}
	closeActiveHookTurn := func(result *domain.OpenAIForwardResult, turnErr error) {
		turnHookGate.closeAndWait()
		turnNo := activeHookTurn.Swap(-1)
		if turnNo <= 0 {
			return
		}
		if hooks != nil && hooks.AfterTurn != nil {
			hooks.AfterTurn(int(turnNo), result, turnErr)
		}
	}
	turnLifecycle := newOpenAIWSPassthroughTurnLifecycle(true)
	clientFrameConn := &openAIWSClientFrameConn{
		conn:                 clientConn,
		account:              account,
		controlCtx:           ctx,
		interTurnIdleTimeout: s.openAIWSIngressInterTurnIdleTimeout(),
		interTurnStarted:     make(chan struct{}, 1),
		restoreResponseModel: func(payload []byte) []byte {
			if !openAIWSEventMayNeedModelRestore(payload) {
				return payload
			}
			requestModel, upstreamModel := usageMeta.turnModels("")
			return openaiws.ReplaceOpenAIWSMessageModel(payload, upstreamModel, requestModel)
		},
	}
	policyClientConn := &openAIWSPolicyEnforcingFrameConn{
		inner: clientFrameConn,
		// 注意线程安全：filter 仅在 runClientToUpstream 这一条
		// goroutine 中被调用（passthrough_relay.go: ReadFrame loop），
		// capturedSessionModel 的读写都发生在该 goroutine 内，因此无需
		// 加锁/原子化。
		filter: func(msgType coderws.MessageType, payload []byte) (out []byte, blocked *OpenAIFastBlockedError, filterErr error) {
			clientPayload := payload
			if msgType != coderws.MessageText {
				return payload, nil, nil
			}
			if account.Platform == domain.PlatformOpenAI {
				if sanitized, changed, sanitizeErr := sanitizeOpenAIResponsesAccessPrograms(payload); sanitizeErr != nil {
					return payload, nil, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", sanitizeErr)
				} else if changed {
					payload = sanitized
				}
			}
			eventType := strings.TrimSpace(gjson.GetBytes(payload, "type").String())
			isResponseCreate := eventType == "response.create"
			var integrityOriginalPayload []byte
			if len(payload) <= openAIRequestIntegrityMaxObservedBytes {
				integrityOriginalPayload = append([]byte(nil), payload...)
			}
			turnNo := int(completedTurns.Load()) + 1
			if turnNo < 2 {
				turnNo = 2
			}
			if isResponseCreate {
				normalized, _, err := normalizeOpenAIWSInputHints(payload, account)
				if err != nil {
					return payload, nil, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", err)
				}
				payload = normalizeCodexBootstrapForOpenAIWS(account.ID, turnNo, normalized)
				payload = s.normalizeOpenAIRequestTimezone(ctx, nil, account, payload, "ws")
			}
			acceptedTurn := false
			if isResponseCreate {
				if !turnLifecycle.beginResponseCreate(clientFrameConn.markTurnStarted) {
					err := errors.New("overlapping response.create is not supported")
					return payload, nil, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, err.Error(), err)
				}
				defer func() {
					if !acceptedTurn {
						turnLifecycle.cancelResponseCreate()
					}
				}()
				endHookProcessing, ok := turnHookGate.begin()
				if !ok {
					err := errors.New("websocket passthrough turn admission is closed")
					return payload, nil, openaiws.NewOpenAIWSClientCloseError(coderws.StatusGoingAway, "websocket request canceled", err)
				}
				defer endHookProcessing()
				if err := s.AdmitOpenAIOAuthGatewayModelRequest(withOpenAIOAuthGatewayTurnKey(ctx, turnNo), account); err != nil {
					return payload, nil, openAIOAuthGatewayRateLimitWSFailover(err, turnNo, payload)
				}
				s.notifyOpenAIUsageActivity(account)
			}
			var frameRequestedReasoningEffort *string
			var frameReasoningPolicyInput []byte
			if isResponseCreate {
				// Route a repeated composite alias before model-scoped policies run,
				// matching the first frame the handler already rewrote.
				if frameModel := usageMeta.requestModelForFrame(payload); frameModel != "" {
					if routedModel := approuting.CompositeWSFrameModel(ctx, frameModel); routedModel != frameModel {
						payload = s.ReplaceModelInBody(payload, routedModel)
					}
				}
				if isOpenAIResponsesLiteWebSocketPayload(payload) {
					litePayload, _, liteErr := normalizeOpenAIResponsesLitePayloadForAccount(payload, account)
					if liteErr != nil {
						return payload, nil, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, liteErr.Error(), liteErr)
					}
					payload = litePayload
				}
				if account.IsOpenAIOAuth() || officialResponsesKey(account) {
					responsesLite := isOpenAIResponsesLiteHeader(c.GetHeader(gatewayprotocol.ResponsesLiteHeader)) || isOpenAIResponsesLiteWebSocketPayload(payload)
					replayPayload, _, replayErr := normalizeOAuthReplay(payload, account, false, responsesLite, true)
					if replayErr != nil {
						return payload, nil, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", replayErr)
					}
					payload = replayPayload
				}
				frameReasoningPolicyInput = payload
				next, requestedEffort, policyErr := applyOpenAIWSReasoningEffortPolicy(payload, hooks)
				if policyErr != nil {
					return payload, nil, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, policyErr.Error(), policyErr)
				}
				payload = next
				frameRequestedReasoningEffort = requestedEffort
			}
			requestModelForThisFrame := ""
			if isResponseCreate {
				requestModelForThisFrame = approuting.CompositeWSFrameModel(ctx, usageMeta.requestModelForFrame(payload))
				if requestModelForThisFrame == "" {
					requestModelForThisFrame = capturedSessionModel
				}
				if hooks != nil && hooks.BeforeRequest != nil {
					if err := hooks.BeforeRequest(turnNo, payload, requestModelForThisFrame); err != nil {
						return payload, nil, err
					}
				}
				beforeTurnSucceeded := false
				if hooks != nil && hooks.BeforeTurn != nil {
					if err := hooks.BeforeTurn(turnNo); err != nil {
						return payload, nil, err
					}
					beforeTurnSucceeded = true
				}
				if !activeHookTurn.CompareAndSwap(0, int32(turnNo)) {
					err := fmt.Errorf(
						"openai websocket passthrough turn hook overlap: active=%d requested=%d",
						activeHookTurn.Load(),
						turnNo,
					)
					if beforeTurnSucceeded && hooks != nil && hooks.AfterTurn != nil {
						hooks.AfterTurn(turnNo, nil, err)
					}
					return payload, nil, err
				}
				if hooks != nil && hooks.MapRequestModel != nil {
					upstreamModel, err := hooks.MapRequestModel(turnNo, requestModelForThisFrame)
					if err != nil {
						return payload, nil, err
					}
					if upstreamModel = strings.TrimSpace(upstreamModel); upstreamModel != "" {
						payload = s.ReplaceModelInBody(payload, upstreamModel)
					}
				}
			}
			// 在评估策略前先刷新 capturedSessionModel：客户端可能通过
			// session.update 修改 session-level model（Realtime /
			// Responses WS 协议允许），如果不刷新就会出现
			// "首帧 model=gpt-4o（pass）→ session.update 改成 gpt-5.5
			// → 不带 model 的 response.create fallback 到 gpt-4o" 的
			// 绕过路径。这里只看 session.update 事件中的 session.model
			// 字段，response.create 自己的 model 仍然由其本帧字段决定。
			if updated := openAIWSPassthroughPolicyModelFromSessionFrame(account, payload); updated != "" {
				capturedSessionModel = updated
			}
			usageMeta.updateSessionRequestModel(payload)
			if requestModelForThisFrame == "" {
				requestModelForThisFrame = usageMeta.requestModelForFrame(payload)
			}
			// Per-frame model first; if the client omits "model" on a
			// follow-up frame (legal in Realtime), fall back to the
			// session-level model captured from the first frame so the
			// model whitelist still resolves. An empty model would miss
			// any whitelist and silently fall back to pass.
			model := openAIWSPassthroughPolicyModelForFrame(account, payload)
			if model == "" {
				model = capturedSessionModel
			}
			if isResponseCreate {
				checked, effortErr := s.prepareGPT63WS(account, payload, model, hooks)
				if effortErr != nil {
					return payload, nil, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, effortErr.Error(), effortErr)
				}
				payload = checked
			}
			if isResponseCreate && model != "" && model != strings.TrimSpace(gjson.GetBytes(payload, "model").String()) {
				payload = s.ReplaceModelInBody(payload, model)
			}
			out, blocked, policyErr := s.ApplyOpenAIFastPolicyToWSResponseCreate(ctx, account, model, payload)
			if policyErr == nil && blocked == nil && isResponseCreate {
				if s.CodexSimulationRequestEnabled(c) {
					prepared, prepareErr := s.prepareCodexSimulationAttemptForTurn(ctx, c, account, out, turnNo)
					if prepareErr != nil {
						var terminalErr *CodexContinuationTerminalError
						if errors.As(prepareErr, &terminalErr) {
							return payload, nil, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, terminalErr.Message, terminalErr)
						}
						return payload, nil, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid Codex continuation request", prepareErr)
					}
					out = prepared
				}
				turnFingerprintIDs := nextCodexFingerprintTurn(fingerprintIDs)
				if attempt, ok := codexSimulationAttemptFromGin(c); ok && attempt.fingerprint != nil {
					turnFingerprintIDs = attempt.fingerprint
				}
				fingerprinted, changed, fingerprintErr := applyCodexFingerprintClientMetadataToBody(out, turnFingerprintIDs, c)
				if fingerprintErr != nil {
					return payload, nil, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", fingerprintErr)
				}
				if changed {
					out = fingerprinted
				}
				if account.IsOpenAIOAuth() && (turnFingerprintIDs == nil || turnFingerprintIDs.mode == domain.CodexFingerprintOff) {
					ids := resolveCodexOutboundSessionIDs(c, account, out, "")
					rewritten, rewriteErr := rewriteCodexOutboundSessionMetadata(out, account, ids, c)
					if rewriteErr != nil {
						return payload, nil, openaiws.NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, "invalid websocket request payload", rewriteErr)
					}
					out = rewritten
				}
			}
			// 多轮 passthrough usage：仅在成功（non-block / non-err）
			// 的 response.create 帧上更新 usageMeta，使用
			// filter 处理后的 payload，与首帧 policy-after-extract 语义
			// 保持一致（参见上方 extractOpenAIServiceTierFromBody 注释）。
			//   - 非 response.create 帧（response.cancel /
			//     conversation.item.create / session.update 等）不携带
			//     per-response metadata，不应覆盖前一轮值。
			//   - blocked != nil：该帧不会发送上游，usage metadata 应保持
			//     上一轮值。
			//   - policyErr != nil：异常路径，保持上一轮值。
			//   - 不带 service_tier 的 response.create 会让
			//     extractOpenAIServiceTierFromBody 返回 nil；这里有意
			//     覆盖（Store(nil)），因为 OpenAI 上游对该帧实际不传
			//     service_tier 时按 default 处理，billing 应如实反映。
			if policyErr == nil && blocked == nil && isResponseCreate {
				if prepared, compressionResult := s.prepareOpenAIWSImagePayloadForAccount(account, out); compressionResult.Changed {
					out = prepared
				}
				responseTurnState.Store(nil)
				frameRequestedReasoningEffort = resolvedWSRequestedEffort(frameReasoningPolicyInput, model, frameRequestedReasoningEffort)
				usageMeta.updateFromResponseCreate(out, model, requestModelForThisFrame, frameRequestedReasoningEffort)
				if account.IsOpenAI() {
					toolHistory.begin(clientPayload, requestModelForThisFrame)
				}
				acceptedTurn = true
				s.observeOpenAIRequestIntegrity(ctx, c, account, integrityOriginalPayload, out, "websocket_passthrough")
			}
			return out, blocked, policyErr
		},
		onBlock: func(blocked *OpenAIFastBlockedError) {
			ops.MarkOpsClientBusinessLimited(c, domain.OpsClientBusinessLimitedReasonLocalPolicyDenied)
			// See note above on Conn.Write being synchronous w.r.t. flush;
			// no explicit flush is required to ensure the error event lands
			// before the close frame.
			eventBytes := buildOpenAIFastPolicyBlockedWSEvent(blocked)
			if eventBytes == nil {
				return
			}
			writeCtx, cancel := context.WithTimeout(ctx, s.openAIWSWriteTimeout())
			_ = clientConn.Write(writeCtx, coderws.MessageText, eventBytes)
			cancel()
		},
	}
	upstreamFirstMessageSent := false
	firstWriteCtx, cancelFirstWrite := context.WithTimeout(ctx, s.openAIWSWriteTimeout())
	firstWriteErr := relayUpstreamFrameConn.WriteFrame(firstWriteCtx, coderws.MessageText, firstClientMessage)
	cancelFirstWrite()
	if firstWriteErr != nil {
		turnErr := openaiws.WrapOpenAIWSIngressTurnError(
			"write_upstream",
			fmt.Errorf("write first upstream websocket request: %w", firstWriteErr),
			false,
		)
		closeActiveHookTurn(nil, turnErr)
		return turnErr
	}
	upstreamFirstMessageSent = true

	readNextClientFrame := func(readCtx context.Context, conn openaiwsv2.FrameConn) (coderws.MessageType, []byte, error) {
		for {
			msgType, payload, readErr := conn.ReadFrame(readCtx)
			if readErr != nil {
				return msgType, payload, readErr
			}
			if msgType == coderws.MessageText && strings.TrimSpace(gjson.GetBytes(payload, "type").String()) == "response.create" {
				return msgType, payload, nil
			}
			if writeErr := upstreamFrameConn.WriteFrame(readCtx, msgType, payload); writeErr != nil {
				return msgType, payload, writeErr
			}
		}
	}

	// Both callbacks run serially on the upstream reader. Completed turns are
	// settled by finishHookTurn, so the close hook retains only the active turn.
	var turnImages compatImages
	relayResult, relayExit := openaiwsv2.RunEntry(openaiwsv2.EntryInput{
		Ctx:                ctx,
		ClientConn:         policyClientConn,
		UpstreamConn:       relayUpstreamFrameConn,
		FirstClientMessage: firstClientMessage,
		Options: openaiwsv2.RelayOptions{
			WriteTimeout: s.openAIWSWriteTimeout(),
			LegacyTTFT:   !visibleOutputTTFT,
			IsFirstTokenEvent: func(eventType string, message []byte) bool {
				if strings.HasPrefix(strings.TrimSpace(eventType), "codex.") {
					return false
				}
				return openAIStreamDataStartsTTFT(string(message), eventType, visibleOutputTTFT)
			},
			// Passthrough idle is enforced only after a completed turn by
			// clientFrameConn. The relay-wide activity watchdog would also
			// terminate a healthy active upstream turn.
			IdleTimeout:                     0,
			FirstMessageType:                coderws.MessageText,
			FirstMessageSent:                upstreamFirstMessageSent,
			StartClientAfterFirstDownstream: true,
			ReadClientFrame:                 readNextClientFrame,
			OnUsageParseFailure: func(eventType string, usageRaw string) {
				logOpenAIWSV2Passthrough(
					"usage_parse_failed event_type=%s usage_raw=%s",
					openaiws.TruncateOpenAIWSLogValue(eventType, openaiws.OpenAIWSLogValueMaxLen),
					openaiws.TruncateOpenAIWSLogValue(usageRaw, openaiws.OpenAIWSLogValueMaxLen),
				)
			},
			OnTurnComplete: func(turn openaiwsv2.RelayTurnResult) {
				turnNo := int(completedTurns.Add(1))
				turnRequestModel, turnUpstreamModel := usageMeta.turnModels(turn.RequestModel)
				terminalEvent := openaiws.NormalizeOpenAIWSTerminalEvent(turn.TerminalEventType)
				if terminalEvent == "response.completed" || terminalEvent == "response.done" {
					turnState := ""
					if captured := responseTurnState.Swap(nil); captured != nil {
						turnState = *captured
					}
					model := strings.TrimSpace(turnUpstreamModel)
					if model == "" {
						model = capturedSessionModel
					}
					s.observeOpenAICodexTurnState(ctx, c, account, model, turnState)
				}
				turnResult := &domain.OpenAIForwardResult{
					RequestID: turn.RequestID,
					Usage: domain.OpenAIUsage{
						InputTokens:                 turn.Usage.InputTokens,
						ImageInputTokens:            turn.Usage.ImageInputTokens,
						OutputTokens:                turn.Usage.OutputTokens,
						ReasoningTokens:             turn.Usage.ReasoningTokens,
						CacheCreationInputTokens:    turn.Usage.CacheCreationInputTokens,
						CacheCreation30mInputTokens: turn.Usage.CacheCreation30mTokens,
						CacheCreation12hInputTokens: turn.Usage.CacheCreation12hTokens,
						CacheReadInputTokens:        turn.Usage.CacheReadInputTokens,
						ImageOutputTokens:           turn.Usage.ImageOutputTokens,
					},
					Model:                         turnRequestModel,
					UpstreamModel:                 openAIWSDifferentModel(turnRequestModel, turnUpstreamModel),
					UpstreamResponseModel:         turn.ResponseModel,
					UpstreamResponseModelConflict: turn.ResponseModelConflict,
					ServiceTier:                   usageMeta.serviceTier.Load(),
					ReasoningEffort:               usageMeta.reasoningEffort.Load(),
					RequestedReasoningEffort:      usageMeta.requestedReasoningEffort.Load(),
					Stream:                        true,
					OpenAIWSMode:                  true,
					UpstreamTerminalEvent:         terminalEvent,
					ResponseHeaders:               openaiws.CloneHeader(handshakeHeaders),
					Duration:                      turn.Duration,
					FirstTokenMs:                  turn.FirstTokenMs,
					OpenAITiming:                  turn.OpenAITiming,
				}
				logOpenAIWSV2Passthrough(
					"relay_turn_completed account_id=%d turn=%d request_id=%s terminal_event=%s turn_requested_model=%s turn_upstream_model=%s duration_ms=%d first_token_ms=%d input_tokens=%d output_tokens=%d cache_read_tokens=%d",
					account.ID,
					turnNo,
					openaiws.TruncateOpenAIWSLogValue(turnResult.RequestID, openaiws.OpenAIWSIDValueMaxLen),
					openaiws.TruncateOpenAIWSLogValue(turn.TerminalEventType, openaiws.OpenAIWSLogValueMaxLen),
					openaiws.TruncateOpenAIWSLogValue(turnRequestModel, openaiws.OpenAIWSLogValueMaxLen),
					openaiws.TruncateOpenAIWSLogValue(turnUpstreamModel, openaiws.OpenAIWSLogValueMaxLen),
					turnResult.Duration.Milliseconds(),
					openAIWSFirstTokenMsForLog(turnResult.FirstTokenMs),
					turnResult.Usage.InputTokens,
					turnResult.Usage.OutputTokens,
					turnResult.Usage.CacheReadInputTokens,
				)
				turnImages.apply(turnResult)
				turnImages = compatImages{}
				finishHookTurn(turnNo, turnResult, nil)
			},
			BeforeClientWrite: func(msgType coderws.MessageType, payload []byte) {
				if msgType == coderws.MessageText && openAIWSPassthroughIsTerminalOutput(payload) {
					turnLifecycle.beginTerminalWrite()
				}
			},
			AfterClientWrite: func(msgType coderws.MessageType, payload []byte, writeErr error) {
				if msgType == coderws.MessageText && openAIWSPassthroughIsTerminalOutput(payload) {
					turnLifecycle.finishTerminalWrite(writeErr == nil, clientFrameConn.markTurnCompleted)
				}
			},
			BeforeRelayCancel: func(exit openaiwsv2.RelayExit) {
				if context.Cause(ctx) != nil {
					return
				}
				status, reason, ok := openAIWSPassthroughRelayClientClose(exit, int(completedTurns.Load()))
				if !ok {
					return
				}
				_ = clientConn.Close(status, reason)
				_ = clientConn.CloseNow()
			},
			BeforeWriteClient: func(msgType coderws.MessageType, payload []byte, wroteDownstream bool) error {
				if msgType != coderws.MessageText {
					return nil
				}
				eventType, _, _ := openaiws.ParseOpenAIWSEventEnvelope(payload)
				turnImages.observe(gatewayprotocol.RequestJSONReadOnlyString(payload))
				if !wroteDownstream && (eventType == "" || eventType == "error" || eventType == "response.failed") &&
					!isOpenAIWorkspaceIPEvent(account, payload) &&
					toolHistory.isToolTurn() && openAIToolResultRetryAllowed(c, account) && openAIToolResultTransientFailure(payload) {
					if retry := toolHistory.retryPayload(); retry != nil {
						_, mapped := usageMeta.turnModels("")
						failure := s.toolResultFailover(ctx, c, account, handshakeHeaders, payload, mapped)
						return openaiws.NewOpenAIWSCurrentTurnFailoverError(failure, retry)
					}
				}
				if account.IsOpenAI() {
					toolHistory.observe(eventType, payload)
				}
				s.observeCodexEncryptedContentPayload(ctx, c, account, capturedSessionModel, payload, "ws_passthrough")
				if eventType == "codex.response.metadata" {
					metadataHeaders := make(http.Header)
					if state := captureOpenAICodexTurnStateMetadata(metadataHeaders, payload); state != "" {
						captured := state
						responseTurnState.Store(&captured)
					}
				}
				if eventType == "response.incomplete" || gatewayprotocol.IsOpenAIRefusalStreamEvent(eventType, payload) {
					gatewayprotocol.MarkOpenAIUpstreamSafetyEvent(c, 200, payload, "")
				}
				if eventType == "error" || eventType == "response.failed" {
					if isOpenAIWorkspaceIPEvent(account, payload) {
						if !wroteDownstream {
							return newOpenAIWorkspaceIPFailure(nil)
						}
						// Keep the original terminal usage for the relay's billing hook.
						return nil
					}
					if markOpenAIWSV2PassthroughCyberPolicy(c, payload) {
						return nil
					}
				}
				if openaiws.IsOpenAIWSTerminalEvent(eventType) {
					s.handleOpenAIWSTerminalTransientFailure(ctx, account, capturedSessionModel, handshakeHeaders, payload)
				}
				if eventType == "error" {
					s.handleOpenAIWSErrorEventTransientFailure(ctx, account, capturedSessionModel, handshakeHeaders, payload)
				}
				if account.Platform == domain.PlatformOpenAI && !wroteDownstream && openaiws.IsOpenAIWSOverloadPayload(payload) {
					if completedTurns.Load() > 0 {
						return openaiws.NewOpenAIWSClientCloseError(coderws.StatusTryAgainLater, "upstream overloaded; please reconnect", errors.New("later passthrough turn overloaded before output"))
					}
					message := strings.TrimSpace(gjson.GetBytes(payload, "response.error.message").String())
					if message == "" {
						message = strings.TrimSpace(gjson.GetBytes(payload, "error.message").String())
					}
					logOpenAIWSV2Passthrough(
						"relay_overload_failover account_id=%d event_type=%s err_message=%s",
						account.ID,
						openaiws.TruncateOpenAIWSLogValue(eventType, openaiws.OpenAIWSLogValueMaxLen),
						openaiws.TruncateOpenAIWSLogValue(message, openaiws.OpenAIWSLogValueMaxLen),
					)
					return openaiws.NewOpenAIWSOverloadFailoverError(handshakeHeaders, payload, message)
				}
				if wroteDownstream || eventType != "error" {
					return nil
				}
				errCodeRaw, errTypeRaw, errMsgRaw := openaiws.ParseOpenAIWSErrorEventFields(payload)
				if !openaiws.IsOpenAIWSRateLimitError(errCodeRaw, errTypeRaw, errMsgRaw) {
					return nil
				}
				s.persistOpenAIWSRateLimitSignal(ctx, account, handshakeHeaders, payload, errCodeRaw, errTypeRaw, errMsgRaw)
				logOpenAIWSV2Passthrough(
					"relay_rate_limit_failover account_id=%d err_code=%s err_type=%s err_message=%s",
					account.ID,
					openaiws.TruncateOpenAIWSLogValue(errCodeRaw, openaiws.OpenAIWSLogValueMaxLen),
					openaiws.TruncateOpenAIWSLogValue(errTypeRaw, openaiws.OpenAIWSLogValueMaxLen),
					openaiws.TruncateOpenAIWSLogValue(errMsgRaw, openaiws.OpenAIWSLogValueMaxLen),
				)
				if completedTurns.Load() > 0 {
					return openaiws.NewOpenAIWSClientCloseError(coderws.StatusTryAgainLater, "upstream rate limit exceeded; please reconnect", errors.New("later passthrough turn rate limited before output"))
				}
				return &domain.UpstreamFailoverError{
					StatusCode:      http.StatusTooManyRequests,
					ResponseBody:    append([]byte(nil), payload...),
					ResponseHeaders: openaiws.CloneHeader(handshakeHeaders),
				}
			},
			BufferBeforeFirstSemanticOutput: func(msgType coderws.MessageType, payload []byte) bool {
				// Keep API-key passthrough timing unchanged outside a tool
				// continuation. Prior successful turns do not commit this turn.
				if (!account.IsOpenAIOAuth() || completedTurns.Load() > 0) && !toolHistory.isToolTurn() {
					return false
				}
				if msgType != coderws.MessageText {
					return false
				}
				eventType := strings.TrimSpace(gjson.GetBytes(payload, "type").String())
				if eventType == "error" || openaiws.IsOpenAIWSTerminalEvent(eventType) {
					return false
				}
				if openaiws.IsOpenAIWSRateLimitsPreamble(eventType) {
					return true
				}
				return !openAIWSPassthroughStartsSemanticOutput(payload)
			},
			PreOutputBufferLimit: appbilling.OpenAIStreamPreOutputBufferLimit,
			OnTrace: func(event openaiwsv2.RelayTraceEvent) {
				logOpenAIWSV2Passthrough(
					"relay_trace account_id=%d stage=%s direction=%s msg_type=%s bytes=%d graceful=%v wrote_downstream=%v err=%s",
					account.ID,
					openaiws.TruncateOpenAIWSLogValue(event.Stage, openaiws.OpenAIWSLogValueMaxLen),
					openaiws.TruncateOpenAIWSLogValue(event.Direction, openaiws.OpenAIWSLogValueMaxLen),
					openaiws.TruncateOpenAIWSLogValue(event.MessageType, openaiws.OpenAIWSLogValueMaxLen),
					event.PayloadBytes,
					event.Graceful,
					event.WroteDownstream,
					openaiws.TruncateOpenAIWSLogValue(event.Error, openaiws.OpenAIWSLogValueMaxLen),
				)
			},
		},
	})
	if cause := context.Cause(ctx); cause != nil {
		status := coderws.StatusGoingAway
		reason := "websocket request canceled"
		if errors.Is(cause, appscheduler.ErrOpenAIWSIngressLeaseLost) {
			status = coderws.StatusTryAgainLater
			reason = "websocket ingress capacity lease lost; please reconnect"
		}
		_ = clientConn.Close(status, reason)
		_ = clientConn.CloseNow()
		turnErr := openaiws.NewOpenAIWSClientCloseError(status, reason, cause)
		closeActiveHookTurn(nil, turnErr)
		return turnErr
	}

	result := usageMeta.finalResult(&relayResult, handshakeHeaders)
	turnImages.apply(result)
	turnCount := int(completedTurns.Load())
	if relayExit == nil {
		logOpenAIWSV2Passthrough(
			"relay_completed account_id=%d request_id=%s terminal_event=%s duration_ms=%d c2u_frames=%d u2c_frames=%d dropped_frames=%d turns=%d",
			account.ID,
			openaiws.TruncateOpenAIWSLogValue(result.RequestID, openaiws.OpenAIWSIDValueMaxLen),
			openaiws.TruncateOpenAIWSLogValue(relayResult.TerminalEventType, openaiws.OpenAIWSLogValueMaxLen),
			result.Duration.Milliseconds(),
			relayResult.ClientToUpstreamFrames,
			relayResult.UpstreamToClientFrames,
			relayResult.DroppedDownstreamFrames,
			turnCount,
		)
		// Terminal turns have already completed their hook. A graceful client close
		// can still leave the current turn active, so release that turn exactly once.
		closeActiveHookTurn(result, nil)
		return nil
	}
	logOpenAIWSV2Passthrough(
		"relay_failed account_id=%d stage=%s wrote_downstream=%v err=%s duration_ms=%d c2u_frames=%d u2c_frames=%d dropped_frames=%d turns=%d",
		account.ID,
		openaiws.TruncateOpenAIWSLogValue(relayExit.Stage, openaiws.OpenAIWSLogValueMaxLen),
		relayExit.WroteDownstream,
		openaiws.TruncateOpenAIWSLogValue(relayErrorText(relayExit.Err), openaiws.OpenAIWSLogValueMaxLen),
		result.Duration.Milliseconds(),
		relayResult.ClientToUpstreamFrames,
		relayResult.UpstreamToClientFrames,
		relayResult.DroppedDownstreamFrames,
		turnCount,
	)

	turnErr := s.passthroughRelayError(ctx, c, account, handshakeHeaders, turnCount, relayExit)
	closeActiveHookTurn(nil, turnErr)
	return turnErr
}
