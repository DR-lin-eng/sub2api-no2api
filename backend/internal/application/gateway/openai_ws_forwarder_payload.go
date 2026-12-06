package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	clientidentity "github.com/DR-lin-eng/sub2api-no2api/internal/application/clientidentity"
	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func (s *OpenAIGatewayService) buildOpenAIResponsesWSURL(account *domain.Account) (string, error) {
	return s.buildOpenAIResponsesWSURLWithContext(context.Background(), account)
}

func (s *OpenAIGatewayService) buildOpenAIResponsesWSURLWithContext(ctx context.Context, account *domain.Account, accessTokens ...string) (string, error) {
	if account == nil {
		return "", errors.New("account is nil")
	}
	var targetURL string
	switch account.Type {
	case domain.AccountTypeOAuth:
		var err error
		targetURL, _, err = s.openAIOAuthCodexTargetURLWithContext(ctx, account, accessTokens...)
		if err != nil {
			return "", err
		}
		accessToken := ""
		if len(accessTokens) > 0 {
			accessToken = accessTokens[0]
		}
		routing, routingErr := s.resolveOpenAIWorkspaceRouting(ctx, account, accessToken)
		if routingErr != nil {
			return "", newOpenAIWorkspaceRoutingFailoverError(routingErr)
		}
		if routing != nil {
			var urlErr error
			targetURL, urlErr = applyOpenAIWorkspaceRoutingURL(targetURL, routing, true)
			if urlErr != nil {
				return "", newOpenAIWorkspaceRoutingFailoverError(urlErr)
			}
		}
	case domain.AccountTypeAPIKey:
		baseURL := account.GetOpenAIBaseURL()
		if baseURL == "" {
			targetURL = appsettings.OpenaiPlatformAPIURL
		} else {
			validatedURL, err := s.ValidateUpstreamBaseURL(baseURL)
			if err != nil {
				return "", err
			}
			targetURL = BuildOpenAIResponsesURL(validatedURL)
		}
	default:
		targetURL = appsettings.OpenaiPlatformAPIURL
	}

	parsed, err := url.Parse(strings.TrimSpace(targetURL))
	if err != nil {
		return "", fmt.Errorf("invalid target url: %w", err)
	}
	switch strings.ToLower(parsed.Scheme) {
	case "https":
		parsed.Scheme = "wss"
	case "http":
		parsed.Scheme = "ws"
	case "wss", "ws":
		// 保持不变
	default:
		return "", fmt.Errorf("unsupported scheme for ws: %s", parsed.Scheme)
	}
	return parsed.String(), nil
}

func (s *OpenAIGatewayService) buildOpenAIWSHeaders(
	ctx context.Context,
	c *gin.Context,
	account *domain.Account,
	token string,
	decision domain.OpenAIWSProtocolDecision,
	isCodexCLI bool,
	turnState string,
	turnMetadata string,
	promptCacheKey string,
	routingModel string,
	routingServiceTier string,
) (http.Header, openaiws.OpenAIWSSessionHeaderResolution, error) {
	headers := make(http.Header)
	if account == nil || !account.IsOpenAIAgentIdentity() {
		headers.Set("authorization", "Bearer "+token)
	}

	distillation := s.IsDistillationGroupRequest(c, account)
	sessionResolution := openaiws.ResolveOpenAIWSSessionHeaders(c, promptCacheKey)
	if c != nil && c.Request != nil {
		if v := strings.TrimSpace(c.Request.Header.Get("accept-language")); v != "" {
			headers.Set("accept-language", v)
		}
		for _, value := range c.Request.Header.Values("x-codex-beta-features") {
			if value = strings.TrimSpace(value); value != "" {
				headers.Add("x-codex-beta-features", value)
			}
		}
		for _, name := range [...]string{
			"x-codex-window-id",
			"x-codex-installation-id",
			"x-client-request-id",
			"x-responsesapi-include-timing-metrics",
			gatewayprotocol.ResponsesLiteHeaderKey,
		} {
			if value := c.Request.Header.Get(name); strings.TrimSpace(value) != "" {
				headers.Set(name, value)
			}
		}
	}
	workspaceRouting, routingErr := s.resolveOpenAIWorkspaceRouting(ctx, account, token)
	if routingErr != nil {
		return nil, sessionResolution, newOpenAIWorkspaceRoutingFailoverError(routingErr)
	}
	// OAuth 账号：将 apiKeyID 混入 session 标识符，防止跨用户会话碰撞。
	if account != nil && account.Type == domain.AccountTypeOAuth {
		apiKeyID := gatewayprotocol.GetAPIKeyIDFromContext(c)
		if sessionResolution.SessionID != "" {
			headers.Set("session_id", isolateOpenAISessionID(apiKeyID, sessionResolution.SessionID))
		}
		if sessionResolution.ConversationID != "" {
			headers.Set("conversation_id", isolateOpenAISessionID(apiKeyID, sessionResolution.ConversationID))
		}
	} else {
		if sessionResolution.SessionID != "" {
			headers.Set("session_id", sessionResolution.SessionID)
		}
		if sessionResolution.ConversationID != "" {
			headers.Set("conversation_id", sessionResolution.ConversationID)
		}
	}
	// Official Codex clients send hyphenated session/thread headers on every
	// Responses HTTP/WS request.  Generate them from an isolated request-local
	// projection; the later fingerprint stage remains authoritative when it is
	// enabled for this account.
	if account == nil || account.GetCodexFingerprintMode() == domain.CodexFingerprintOff {
		applyCodexOutboundSessionHeaders(c, account, nil, promptCacheKey, headers, nil)
	}
	if distillation {
		if sessionID, enabled := s.DistillationSessionID(ctx, c, account); enabled {
			sessionResolution.SessionID = sessionID
			sessionResolution.ConversationID = sessionID
			apiKeyID := gatewayprotocol.GetAPIKeyIDFromContext(c)
			for _, name := range []string{"session-id", "session_id", "thread-id", "thread_id", "x-client-request-id", "conversation_id"} {
				headers.Del(name)
			}
			headers.Set("session-id", sessionID)
			headers.Set("thread-id", sessionID)
			headers.Set("x-client-request-id", sessionID)
			headers.Set("session_id", isolateOpenAISessionID(apiKeyID, sessionID))
			headers.Set("conversation_id", isolateOpenAISessionID(apiKeyID, sessionID))
		}
	}
	if state := strings.TrimSpace(turnState); state != "" {
		headers.Set(openaiws.OpenAIWSTurnStateHeader, state)
	}
	if metadata := strings.TrimSpace(turnMetadata); metadata != "" {
		headers.Set(openaiws.OpenAIWSTurnMetadataHeader, metadata)
	}

	if account != nil && account.Type == domain.AccountTypeOAuth {
		if err := resolveAndSetOpenAIChatGPTAccountHeaders(ctx, s.accountRepo, headers, account); err != nil {
			return nil, sessionResolution, fmt.Errorf("resolve chatgpt account headers: %w", err)
		}
		headers.Set("originator", resolveOpenAIUpstreamOriginator(c, isCodexCLI))
	}

	betaValue := openaiws.OpenAIWSBetaV2Value
	if decision.Transport == domain.OpenAIUpstreamTransportResponsesWebsocket {
		betaValue = openaiws.OpenAIWSBetaV1Value
	}
	headers.Set("OpenAI-Beta", betaValue)

	customUA := ""
	if account != nil {
		customUA = account.GetOpenAIUserAgent()
	}
	if strings.TrimSpace(customUA) != "" {
		headers.Set("user-agent", customUA)
	} else if c != nil {
		if ua := strings.TrimSpace(c.GetHeader("User-Agent")); ua != "" {
			headers.Set("user-agent", ua)
		}
	}
	if s != nil && s.cfg != nil && s.cfg.Gateway.ForceCodexCLI {
		headers.Set("user-agent", clientidentity.CodexCanonicalUserAgent())
	}
	// 终态收口：originator 必须与最终 user-agent 首段配套且为官方身份，非官方 UA 整体回退为
	// 默认 Codex CLI 身份（承接原「非 Codex UA 兜底」，并修复其把 codex-tui 等官方 UA 改写为
	// codex_cli_rs 造成的 originator 错配 404），详见 issue #3901。
	if account != nil && account.Type == domain.AccountTypeOAuth {
		clientidentity.EnforceCodexIdentityHeadersWithUA(headers, s.codexIdentityOverrideUA(account))
	}

	// 账号级请求头覆写（仅 openai api_key 账号启用时生效；OAuth 路径 no-op）。
	// 覆盖所有 WS 模式（ctx_pool/dedicated/passthrough）的握手头。
	// 握手头是连接级的：变量按连接作用域解析（不含 request_id），连接池再按上报身份分桶。
	account.ApplyHeaderOverridesWithContext(domain.WithHeaderOverrideConnectionScope(ctx), headers)
	// Codex beta features are session-level. Apply after the client-header copy
	// and account overrides so prewarm and regular handshakes share one bucket,
	// while native compaction requests still force the v2 feature.
	applyOpenAICodexBetaFeatures(c, account, headers)
	setOpenAICodexRoutingHint(headers, account, routingModel, routingServiceTier)
	applyOpenAIResponsesLiteWebSocketHeader(headers, stagedCodexOutboundSessionBody(c))
	applyOpenAICodexSemanticRequestHeaders(headers, c, account, stagedCodexOutboundSessionBody(c))
	applyOpenAIWorkspaceRoutingHeader(headers, workspaceRouting)
	s.applyOpenAILocationHeader(ctx, headers, account)
	logOpenAIRoutingDiagnostics(
		ctx,
		account,
		string(decision.Transport),
		routingModel,
		routingServiceTier,
		strings.TrimSpace(headers.Get(gatewayprotocol.OpenAICodexRoutingHintHeader)) != "",
		"soft_routing_hint",
	)

	return headers, sessionResolution, nil
}

func (s *OpenAIGatewayService) buildOpenAIWSCreatePayload(reqBody map[string]any, account *domain.Account) map[string]any {
	// OpenAI WS Mode 协议：response.create 字段与 HTTP /responses 基本一致。
	// 保留 stream 字段（与 Codex CLI 一致），仅移除 background。
	payload := make(map[string]any, len(reqBody)+1)
	for k, v := range reqBody {
		payload[k] = v
	}

	delete(payload, "background")
	if _, exists := payload["stream"]; !exists {
		payload["stream"] = true
	}
	payload["type"] = "response.create"
	if account.IsOpenAISIWC() {
		delete(payload, "stream")
		payload["store"] = false
	}

	// OAuth 默认保持 store=false，避免误依赖服务端历史。
	if account != nil && account.Type == domain.AccountTypeOAuth && !s.isOpenAIWSStoreRecoveryAllowed(account) {
		payload["store"] = false
	}
	return payload
}

func (s *OpenAIGatewayService) isOpenAIWSStoreRecoveryAllowed(account *domain.Account) bool {
	if account != nil && account.IsOpenAIWSAllowStoreRecoveryEnabled() {
		return true
	}
	if s != nil && s.cfg != nil && s.cfg.Gateway.OpenAIWS.AllowStoreRecovery {
		return true
	}
	return false
}

func (s *OpenAIGatewayService) isOpenAIWSStoreDisabledInRequest(reqBody map[string]any, account *domain.Account) bool {
	if account != nil && account.Type == domain.AccountTypeOAuth && !s.isOpenAIWSStoreRecoveryAllowed(account) {
		return true
	}
	if len(reqBody) == 0 {
		return false
	}
	rawStore, ok := reqBody["store"]
	if !ok {
		return false
	}
	storeEnabled, ok := rawStore.(bool)
	if !ok {
		return false
	}
	return !storeEnabled
}

func (s *OpenAIGatewayService) isOpenAIWSStoreDisabledInRequestRaw(reqBody []byte, account *domain.Account) bool {
	if account != nil && account.Type == domain.AccountTypeOAuth && !s.isOpenAIWSStoreRecoveryAllowed(account) {
		return true
	}
	if len(reqBody) == 0 {
		return false
	}
	storeValue := gjson.GetBytes(reqBody, "store")
	if !storeValue.Exists() {
		return false
	}
	if storeValue.Type != gjson.True && storeValue.Type != gjson.False {
		return false
	}
	return !storeValue.Bool()
}

func (s *OpenAIGatewayService) openAIWSStoreDisabledConnMode() string {
	if s == nil || s.cfg == nil {
		return openaiws.OpenAIWSStoreDisabledConnModeStrict
	}
	mode := strings.ToLower(strings.TrimSpace(s.cfg.Gateway.OpenAIWS.StoreDisabledConnMode))
	switch mode {
	case openaiws.OpenAIWSStoreDisabledConnModeStrict, openaiws.OpenAIWSStoreDisabledConnModeAdaptive, openaiws.OpenAIWSStoreDisabledConnModeOff:
		return mode
	case "":
		// 兼容旧配置：仅配置了布尔开关时按旧语义推导。
		if s.cfg.Gateway.OpenAIWS.StoreDisabledForceNewConn {
			return openaiws.OpenAIWSStoreDisabledConnModeStrict
		}
		return openaiws.OpenAIWSStoreDisabledConnModeOff
	default:
		return openaiws.OpenAIWSStoreDisabledConnModeStrict
	}
}
