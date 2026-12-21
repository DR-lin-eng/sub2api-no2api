package gateway

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	clientidentity "github.com/DR-lin-eng/sub2api-no2api/internal/application/clientidentity"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

func (s *OpenAIGatewayService) buildUpstreamRequest(ctx context.Context, c *gin.Context, account *domain.Account, body []byte, token string, isStream bool, promptCacheKey string, isCodexCLI bool) (*http.Request, error) {
	return s.buildUpstreamRequestWithFingerprint(ctx, c, account, body, token, isStream, promptCacheKey, isCodexCLI, nil)
}

func (s *OpenAIGatewayService) buildUpstreamRequestWithFingerprint(ctx context.Context, c *gin.Context, account *domain.Account, body []byte, token string, isStream bool, promptCacheKey string, isCodexCLI bool, fingerprintIDs *codexFingerprintIDs) (*http.Request, error) {
	// A Gin context can be reused across account failover attempts. The caller's
	// explicit plan is the source of truth for this attempt, including nil when
	// the selected account has convergence disabled.
	stageCodexFingerprintIDs(c, fingerprintIDs)
	// Determine target URL based on account type
	var targetURL string
	var workspaceRouting *openAIWorkspaceRouting
	useOfficialCodexEndpoint := false
	switch account.Type {
	case domain.AccountTypeOAuth, domain.AccountTypeSetupToken:
		if account.Type == domain.AccountTypeSetupToken && !account.IsOpenAI() {
			return nil, fmt.Errorf("unsupported setup-token inference platform")
		}
		// OAuth accounts use ChatGPT internal API
		var err error
		targetURL, useOfficialCodexEndpoint, err = s.openAIOAuthCodexTargetURLWithContext(ctx, account)
		if err != nil {
			return nil, err
		}
	case domain.AccountTypeAPIKey:
		// API Key accounts use Platform API or custom base URL
		baseURL := account.GetOpenAIBaseURL()
		if account.UsesNativeCNResponses() && account.IsAdaptiveAPIProtocol() {
			baseURL = account.GetCNProtocolBaseURL(domain.APIProtocolResponses)
		}
		if baseURL == "" {
			targetURL = appsettings.OpenaiPlatformAPIURL
		} else {
			validatedURL, err := s.ValidateUpstreamBaseURL(baseURL)
			if err != nil {
				return nil, err
			}
			targetURL = BuildOpenAIResponsesURLForPlatform(account.Platform, validatedURL)
		}
	default:
		targetURL = appsettings.OpenaiPlatformAPIURL
	}
	targetURL = AppendOpenAIResponsesRequestPathSuffix(targetURL, gatewayprotocol.OpenAIResponsesRequestPathSuffix(c))
	if account.IsOpenAIOAuth() {
		var routingErr error
		workspaceRouting, routingErr = s.resolveOpenAIWorkspaceRouting(ctx, account, token)
		if routingErr != nil {
			return nil, newOpenAIWorkspaceRoutingFailoverError(routingErr)
		}
		if workspaceRouting != nil {
			var urlErr error
			targetURL, urlErr = applyOpenAIWorkspaceRoutingURL(targetURL, workspaceRouting, true)
			if urlErr != nil {
				return nil, newOpenAIWorkspaceRoutingFailoverError(urlErr)
			}
		}
	}

	if endpoint, ok := ctx.Value(openAIImagesNativeEndpointContextKey{}).(string); ok {
		target, parseErr := url.Parse(targetURL)
		if parseErr != nil || !strings.HasSuffix(target.Path, "/responses") {
			return nil, fmt.Errorf("native Images requires a Codex Responses endpoint")
		}
		target.Path = strings.TrimSuffix(target.Path, "/responses") + endpoint
		targetURL = target.String()
	}

	body = NormalizeNativeCNResponsesRequestBody(account, body)
	body = normalizeDeepSeekResponsesRequestBody(account, body)
	if account.Platform == domain.PlatformOpenAI {
		if sanitized, changed, sanitizeErr := sanitizeOpenAIResponsesRequestAccessPrograms(c, body); sanitizeErr != nil {
			return nil, sanitizeErr
		} else if changed {
			body = sanitized
		}
	}
	outboundBody := body
	var codexSessionIDs *codexOutboundSessionIDs
	distillation := s.IsDistillationGroupRequest(c, account)
	if distillation {
		outboundBody = stripDistillationCacheFields(outboundBody)
	}
	if account.IsOpenAIOAuth() && (fingerprintIDs == nil || fingerprintIDs.mode == domain.CodexFingerprintOff) {
		if distillation {
			if sessionID, enabled := s.DistillationSessionID(ctx, c, account); enabled {
				codexSessionIDs = &codexOutboundSessionIDs{sessionID: sessionID, threadID: sessionID, clientRequestID: sessionID}
			}
		} else {
			codexSessionIDs = resolveCodexOutboundSessionIDs(c, account, outboundBody, promptCacheKey)
		}
		var rewriteErr error
		outboundBody, rewriteErr = rewriteCodexOutboundSessionMetadata(outboundBody, account, codexSessionIDs, c)
		if rewriteErr != nil {
			return nil, rewriteErr
		}
	}
	outboundModel := gatewayprotocol.OpenAIRequestBodyField(c, outboundBody, "model").String()
	s.observeCodexEncryptedContentPayload(ctx, c, account, outboundModel, outboundBody, "http_request")

	outboundBody, err := stripMappedGPT55LiteBody(account, outboundBody)
	if err != nil {
		return nil, err
	}
	req, err := newOpenAIHTTPUpstreamRequest(ctx, http.MethodPost, targetURL, account, outboundBody)
	if err != nil {
		return nil, err
	}
	requestCtx := accounttransport.WithHTTPUpstreamProfile(req.Context(), accounttransport.OpenAIHTTPUpstreamProfile(ctx, account, isStream))
	requestCtx = withOpenAIWorkspaceRoutingRedirectPolicy(requestCtx, workspaceRouting)
	req = req.WithContext(requestCtx)
	req = req.WithContext(accounttransport.WithHTTPUpstreamTLSProfile(req.Context(), s.resolveTLSProfile(account)))

	// Build authentication for this request. Agent Identity signs a fresh
	// assertion here; OAuth/PAT/API-key keep their existing Bearer behavior.
	authHeaders, err := s.buildOpenAIAuthenticationHeaders(ctx, account, token)
	if err != nil {
		return nil, fmt.Errorf("build openai authentication headers: %w", err)
	}
	for key, values := range authHeaders {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}

	// Set headers specific to OAuth accounts (ChatGPT internal API)
	if account.Type == domain.AccountTypeOAuth || account.UsesOpenAICodexProtocol() {
		// Required: set Host for ChatGPT API (must use req.Host, not Header.Set)
		if useOfficialCodexEndpoint && isOfficialChatGPTCodexURL(targetURL) {
			req.Host = "chatgpt.com"
		}
		if err := resolveAndSetOpenAIChatGPTAccountHeaders(ctx, s.accountRepo, req.Header, account); err != nil {
			return nil, fmt.Errorf("resolve chatgpt account headers: %w", err)
		}
	}

	// Whitelist passthrough headers
	for key, values := range c.Request.Header {
		lowerKey := strings.ToLower(key)
		if openaiAllowedHeaders[lowerKey] {
			for _, v := range values {
				req.Header.Add(key, v)
			}
		}
	}
	// This namespace signal is consumed only while constructing the request
	// root. Keep an explicit deletion even though it is not in the whitelist.
	if account.IsOpenAIOAuth() && s.CodexSimulationRequestEnabled(c) {
		req.Header.Del(CodexProjectIDHeader)
	}
	// A turn-state minted by another account is incompatible with this
	// attempt's outbound identity. Unknown and same-account values pass through.
	s.guardOpenAICodexTurnStateEcho(c, account, req.Header)
	stageOpenAICodexTurnStateModel(c, outboundModel)
	s.applyConfiguredCodexTurnStateReplay(c, account, req.Header)
	if account.Type == domain.AccountTypeOAuth || account.UsesOpenAICodexProtocol() {
		compatMessagesBridge := isOpenAICompatMessagesBridgeContext(c) || isOpenAICompatMessagesBridgeBodyForRequest(c, body)
		// 清除客户端透传的 session 头，后续用隔离后的值重新设置，防止跨用户会话碰撞。
		clientConversationID := strings.TrimSpace(req.Header.Get("conversation_id"))
		req.Header.Del("conversation_id")
		req.Header.Del("session_id")

		if compatMessagesBridge {
			req.Header.Del("OpenAI-Beta")
			req.Header.Del("originator")
		} else {
			stripOpenAILegacyResponsesBeta(req.Header)
			req.Header.Set("originator", resolveOpenAIUpstreamOriginator(c, isCodexCLI))
		}
		apiKeyID := gatewayprotocol.GetAPIKeyIDFromContext(c)
		if gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) {
			req.Header.Set("accept", "application/json")
			if req.Header.Get("version") == "" {
				req.Header.Set("version", appsettings.CodexCLIVersion)
			}
			compactSession := resolveOpenAICompactSessionID(c)
			req.Header.Set("session_id", isolateOpenAISessionID(apiKeyID, compactSession))
		} else {
			req.Header.Set("accept", "text/event-stream")
		}
		if promptCacheKey != "" && !distillation {
			isolated := isolateOpenAISessionID(apiKeyID, promptCacheKey)
			req.Header.Set("session_id", isolated)
			if !compatMessagesBridge || clientConversationID != "" {
				req.Header.Set("conversation_id", isolated)
			}
		}
		if distillation && codexSessionIDs != nil {
			apiKeyID := gatewayprotocol.GetAPIKeyIDFromContext(c)
			for _, name := range []string{"session-id", "session_id", "thread-id", "thread_id", "x-client-request-id", "conversation_id"} {
				req.Header.Del(name)
			}
			req.Header.Set("session-id", codexSessionIDs.sessionID)
			req.Header.Set("thread-id", codexSessionIDs.threadID)
			req.Header.Set("x-client-request-id", codexSessionIDs.clientRequestID)
			req.Header.Set("session_id", isolateOpenAISessionID(apiKeyID, codexSessionIDs.sessionID))
			req.Header.Set("conversation_id", isolateOpenAISessionID(apiKeyID, codexSessionIDs.sessionID))
		} else {
			applyResolvedCodexOutboundSessionHeaders(c, account, req.Header, fingerprintIDs, codexSessionIDs)
		}
	} else if gatewayprotocol.InternalIsOpenAIResponsesCompactPath(c) {
		// compact 上游是 unary JSON 协议：API-key 账号也显式声明 Accept，
		// 避免 OpenAI 兼容网关按 SSE 返回（#3777 期望行为 4）。
		req.Header.Set("accept", "application/json")
	}

	// Apply custom User-Agent if configured
	customUA := account.GetOpenAIUserAgent()
	if customUA != "" {
		req.Header.Set("user-agent", customUA)
	}

	// 若开启 ForceCodexCLI，则强制将上游 User-Agent 伪装为 Codex CLI。
	// 用于网关未透传/改写 User-Agent 时，仍能命中 Codex 侧识别逻辑。
	if s.cfg != nil && s.cfg.Gateway.ForceCodexCLI {
		req.Header.Set("user-agent", appsettings.CodexCLIUserAgent)
	}
	applyStagedCodexFingerprintHeaders(c, account, req.Header)

	// OAuth requests leave through one paired identity. Explicit account UAs
	// retain their engine version and independent application build number.
	if account.Type == domain.AccountTypeOAuth {
		clientidentity.EnforceCodexIdentityHeadersWithUA(req.Header, s.codexIdentityOverrideUA(account))
	}

	// Ensure required headers exist
	if req.Header.Get("content-type") == "" {
		req.Header.Set("content-type", "application/json")
	}

	// 账号级请求头覆写（仅 openai api_key 账号启用时生效；OAuth 路径 no-op）
	account.ApplyHeaderOverridesWithContext(ctx, req.Header)
	applyOpenCodeSessionHeader(c, account, targetURL, req.Header, body, openCodeSessionHintBody(promptCacheKey))
	applyOpenAICodexBetaFeatures(c, account, req.Header)
	applyOpenAICodexRoutingHint(ctx, account, "http", req.Header, outboundModel,
		gatewayprotocol.OpenAIRequestBodyField(c, outboundBody, "service_tier").String(), "not_applicable")
	applyCodexSimulationProfileHeaders(req.Header, fingerprintIDs)
	applyOpenAICodexSemanticRequestHeaders(req.Header, c, account, outboundBody)
	applyOpenAIWorkspaceRoutingHeader(req.Header, workspaceRouting)
	normalizeOpenAICodexHTTPProtocolHeaders(req, c, account)
	stripMappedGPT55LiteHeader(req, account, outboundBody)
	s.applyOpenAILocationHeader(req.Context(), req.Header, account)
	req = req.WithContext(withOpenAIProofIdentity(req.Context(), newOpenAIProofIdentityFromHeaders(account, fingerprintIDs, req.Header)))

	return req, nil
}
