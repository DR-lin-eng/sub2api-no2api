package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// ProxyResponsesWebSocketFromClient relays Responses turns over a single client WebSocket.
func (s *OpenAIGatewayService) ProxyResponsesWebSocketFromClient(
	ctx context.Context,
	c *gin.Context,
	clientConn *coderws.Conn,
	account *domain.Account,
	token string,
	firstClientMessage []byte,
	hooks *openaiws.OpenAIWSIngressHooks,
) error {
	if s == nil {
		return errors.New("service is nil")
	}
	if c == nil {
		return errors.New("gin context is nil")
	}
	if clientConn == nil {
		return errors.New("client websocket is nil")
	}
	if account == nil {
		return errors.New("account is nil")
	}
	visibleOutputTTFT := s.useOpenAIVisibleOutputTTFT(ctx)
	ctx = withOpenAIVisibleOutputTTFT(ctx, visibleOutputTTFT)
	if err := openaiws.ValidateOpenAIWSBearerToken(account, token); err != nil {
		return err
	}

	// 预取一次 OpenAI Fast Policy settings，绑定到 ctx，让该 WS session
	// 内所有帧的 evaluateOpenAIFastPolicy 调用复用同一份快照，避免每帧
	// 进入 DB / settingRepo。Trade-off 见 withOpenAIFastPolicyContext 注释。
	if s.settingService != nil {
		if settings, err := gatewaySettings(s.settingService).GetOpenAIFastPolicySettings(ctx); err == nil && settings != nil {
			ctx = withOpenAIFastPolicyContext(ctx, settings)
		}
	}

	session := openAIWSIngressSession{
		service: s, ctx: ctx, c: c, clientConn: clientConn, account: account, token: token,
		hooks: hooks, visibleOutputTTFT: visibleOutputTTFT,
		activeTurnMetadata: strings.TrimSpace(c.GetHeader(openaiws.OpenAIWSTurnMetadataHeader)),
		activeWindowID:     strings.TrimSpace(c.GetHeader("x-codex-window-id")),
	}
	if handled, err := session.selectRoute(firstClientMessage); handled {
		return err
	}
	firstPayload, err := session.prepareFirstPayload(firstClientMessage)
	if err != nil {
		return err
	}
	if session.bridgeHTTP {
		return session.relayHTTP(firstPayload)
	}
	upstream := openAIWSIngressPooledSession{openAIWSIngressSession: &session, turn: 1, current: firstPayload}
	if err := upstream.preparePool(); err != nil {
		return err
	}
	return upstream.run(firstClientMessage)
}

// openAIWSIngressSession owns the client socket and the route selected for its lifetime.
type openAIWSIngressSession struct {
	activeTurnMetadata string
	activeWindowID     string
	service            *OpenAIGatewayService
	ctx                context.Context
	c                  *gin.Context
	clientConn         *coderws.Conn
	account            *domain.Account
	token              string
	hooks              *openaiws.OpenAIWSIngressHooks
	visibleOutputTTFT  bool

	decision        domain.OpenAIWSProtocolDecision
	mode            string
	forceHTTPBridge bool
	dedicated       bool
	bridgeHTTP      bool
	url             string
	host            string
	path            string
	debug           bool
	codexCLI        bool
	originalModel   string
	fingerprintIDs  *codexFingerprintIDs

	turnState             string
	stateStore            ports.OpenAIWSStateStore
	groupID               int64
	storeDisabledConnMode string
	sessionHash           string
	preferredConnID       string
	storeDisabled         bool
}

func (u *openAIWSIngressSession) selectRoute(firstClientMessage []byte) (handled bool, err error) {
	wsDecision := u.service.getOpenAIWSProtocolResolver().Resolve(u.account)
	forcedHTTPBridgeFallbackValue, _ := u.c.Get("openai_ws_force_http_bridge_fallback")
	forcedHTTPBridgeFallback, _ := forcedHTTPBridgeFallbackValue.(bool)
	// The bridge retry belongs to this attempt. A subsequent account selected
	// after a failed HTTP attempt must resolve its own transport.
	if forcedHTTPBridgeFallback {
		u.c.Set("openai_ws_force_http_bridge_fallback", false)
	}
	forceHTTPBridge := u.account.Platform == domain.PlatformGrok ||
		forcedHTTPBridgeFallback ||
		u.service.isOpenAIWSFallbackCooling(u.account.ID)
	modeRouterV2Enabled := u.service != nil && u.service.cfg != nil && u.service.isOpenAIWSModeRouterV2Enabled(u.ctx)
	ingressMode := domain.OpenAIWSIngressModeCtxPool
	if modeRouterV2Enabled && !forceHTTPBridge {
		ingressMode = u.account.ResolveOpenAIResponsesWebSocketV2Mode(u.service.cfg.Gateway.OpenAIWS.IngressModeDefault)
		if ingressMode == domain.OpenAIWSIngressModeOff {
			return true, openaiws.NewOpenAIWSClientCloseError(
				coderws.StatusPolicyViolation,
				"websocket mode is disabled for this account",
				nil,
			)
		}
		switch ingressMode {
		case domain.OpenAIWSIngressModePassthrough:
			if u.account.IsOpenAIOAuth() && u.service.codexContinuationModeForRequest(u.ctx, u.c) == appsettings.CodexContinuationEnforce {
				// Enforced continuation needs the managed pool's stable conn_id so
				// an incremental turn can wait for and reacquire the exact socket.
				ingressMode = domain.OpenAIWSIngressModeCtxPool
				openaiws.LogOpenAIWSModeInfo(
					"ingress_ws_passthrough_promoted account_id=%d target_mode=ctx_pool reason=codex_continuation_enforce",
					u.account.ID,
				)
				break
			}
			if wsDecision.Transport != domain.OpenAIUpstreamTransportResponsesWebsocketV2 {
				return true, fmt.Errorf("websocket ingress requires ws_v2 transport, got=%s", wsDecision.Transport)
			}
			if u.service.shouldBridgeOpenAIWSPassthroughFirstMessage(u.account, firstClientMessage) {
				forceHTTPBridge = true
				break
			}
			passthroughErr := u.service.proxyResponsesWebSocketV2Passthrough(
				u.ctx,
				u.c,
				u.clientConn,
				u.account,
				u.token,
				firstClientMessage,
				u.hooks,
				wsDecision,
			)
			if denied := openAIWSDialWorkspaceIPFailure(u.account, passthroughErr); denied != nil {
				return true, denied
			}
			fallbackReason, canFallback := classifyOpenAIWSDialHTTPFallback(passthroughErr)
			if !canFallback || u.ctx.Err() != nil || codexContinuationRecoveryForbidden(u.c) {
				return true, passthroughErr
			}
			u.service.markOpenAIWSFallbackCooling(u.account.ID, fallbackReason)
			u.c.Set("openai_ws_force_http_bridge_fallback", true)
			openaiws.LogOpenAIWSModeInfo(
				"ingress_ws_fallback_http_bridge account_id=%d mode=passthrough reason=%s",
				u.account.ID,
				openaiws.NormalizeOpenAIWSLogValue(fallbackReason),
			)
			return true, u.service.ProxyResponsesWebSocketFromClient(u.ctx, u.c, u.clientConn, u.account, u.token, firstClientMessage, u.hooks)
		case domain.OpenAIWSIngressModeHTTPBridge:
			forceHTTPBridge = true
		case domain.OpenAIWSIngressModeCtxPool, domain.OpenAIWSIngressModeShared, domain.OpenAIWSIngressModeDedicated:
			// continue
		default:
			return true, openaiws.NewOpenAIWSClientCloseError(
				coderws.StatusPolicyViolation,
				"websocket mode only supports ctx_pool/passthrough/http_bridge",
				nil,
			)
		}
	}
	if !forceHTTPBridge && wsDecision.Transport != domain.OpenAIUpstreamTransportResponsesWebsocketV2 {
		return true, fmt.Errorf("websocket ingress requires ws_v2 transport, got=%s", wsDecision.Transport)
	}
	dedicatedMode := modeRouterV2Enabled && ingressMode == domain.OpenAIWSIngressModeDedicated

	wsURL := ""
	wsHost := "-"
	wsPath := "-"
	if forceHTTPBridge {
		wsHost = "xai-http-bridge"
		wsPath = "/v1/responses"
	} else {
		var err error
		wsURL, err = u.service.buildOpenAIResponsesWSURLWithContext(u.ctx, u.account, u.token)
		if err != nil {
			return true, fmt.Errorf("build ws url: %w", err)
		}
		if parsedURL, parseErr := url.Parse(wsURL); parseErr == nil && parsedURL != nil {
			wsHost = openaiws.NormalizeOpenAIWSLogValue(parsedURL.Host)
			wsPath = openaiws.NormalizeOpenAIWSLogValue(parsedURL.Path)
		}
	}
	debugEnabled := openaiws.IsOpenAIWSModeDebugEnabled()
	isCodexCLI := openai.IsCodexOfficialClientByHeaders(u.c.GetHeader("User-Agent"), u.c.GetHeader("originator")) || (u.service.cfg != nil && u.service.cfg.Gateway.ForceCodexCLI)

	u.decision, u.mode = wsDecision, ingressMode
	u.forceHTTPBridge, u.dedicated = forceHTTPBridge, dedicatedMode
	u.url, u.host, u.path = wsURL, wsHost, wsPath
	u.debug, u.codexCLI = debugEnabled, isCodexCLI
	return false, nil
}

func (u *openAIWSIngressSession) prepareFirstPayload(firstClientMessage []byte) (openAIWSClientPayload, error) {
	u.fingerprintIDs = resolveCodexFingerprintIDsFromGinContext(u.account, u.c)
	firstPayload, err := u.parseClientPayload(1, firstClientMessage)
	if err != nil {
		return openAIWSClientPayload{}, err
	}
	u.fingerprintIDs = firstPayload.fingerprintIDs

	u.bridgeHTTP = u.forceHTTPBridge || u.service.shouldBridgeOpenAIWSHTTP(u.account, firstPayload.payloadRaw, firstPayload.previousResponseID)
	u.turnState = strings.TrimSpace(u.c.GetHeader(openaiws.OpenAIWSTurnStateHeader))
	u.stateStore = u.service.getOpenAIWSStateStore()
	u.groupID = openaiws.GetOpenAIGroupIDFromContext(u.c)
	u.storeDisabledConnMode = u.service.openAIWSStoreDisabledConnMode()
	if routeErr := u.refreshRoute(firstPayload); routeErr != nil {
		return openAIWSClientPayload{}, routeErr
	}
	// Session affinity has been derived. Release the original first-frame bytes
	// before a long-lived streaming relay keeps its compressed payload alive.
	firstPayload.rawForHash = nil

	if u.bridgeHTTP && codexContinuationRequiresExactConnection(u.c) {
		return openAIWSClientPayload{}, wrapCodexContinuationIngressError(newCodexContinuationTerminalError(
			"Codex incremental continuation cannot leave its original upstream WebSocket connection",
			nil,
		))
	}

	return firstPayload, nil
}

func (u *openAIWSIngressSession) refreshRoute(payload openAIWSClientPayload) error {
	u.sessionHash = u.service.GenerateSessionHash(u.c, payload.rawForHash)
	u.preferredConnID = ""
	u.storeDisabled = u.service.isOpenAIWSStoreDisabledInRequestRaw(payload.payloadRaw, u.account)
	// Independent HTTP bridges must not inherit another socket's turn state.
	if u.bridgeHTTP {
		return nil
	}
	if u.turnState == "" && u.stateStore != nil && u.sessionHash != "" {
		savedTurnState, ok, stateErr := u.stateStore.GetSessionTurnState(u.ctx, u.groupID, u.sessionHash)
		openaiws.LogOpenAIWSSessionTurnStateWarn("get", u.groupID, u.sessionHash, stateErr)
		if stateErr == nil && ok {
			u.turnState = savedTurnState
		}
	}
	replayModel := strings.TrimSpace(gjson.GetBytes(payload.payloadRaw, "model").String())
	stageOpenAICodexTurnStateModel(u.c, replayModel)
	u.turnState = u.service.resolveCodexTurnStateReplay(u.c, u.account, replayModel, u.turnState)

	if u.stateStore != nil && payload.previousResponseID != "" {
		if connID, ok := u.stateStore.GetResponseConn(payload.previousResponseID); ok {
			u.preferredConnID = connID
		}
	}

	if u.stateStore != nil && u.storeDisabled && payload.previousResponseID == "" && u.sessionHash != "" {
		if connID, ok := u.stateStore.GetSessionConn(u.groupID, u.sessionHash); ok {
			u.preferredConnID = connID
		}
	}
	if codexContinuationRequiresExactConnection(u.c) {
		u.preferredConnID = u.service.codexContinuationPreferredConnection(u.c, u.stateStore, payload.previousResponseID)
		if u.preferredConnID == "" {
			return wrapCodexContinuationIngressError(newCodexContinuationTerminalError(
				"Codex incremental continuation requires its original upstream WebSocket connection",
				nil,
			))
		}
	}
	return nil
}
