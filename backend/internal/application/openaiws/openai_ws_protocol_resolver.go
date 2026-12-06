package openaiws

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

// OpenAIWSProtocolResolver 定义 OpenAI 上游协议决策。
type OpenAIWSProtocolResolver interface {
	Resolve(account *domain.Account) domain.OpenAIWSProtocolDecision
}

type defaultOpenAIWSProtocolResolver struct {
	cfg                 *config.Config
	modeRouterV2Enabled func() bool
}

// NewOpenAIWSProtocolResolver 创建默认协议决策器。
func NewOpenAIWSProtocolResolver(cfg *config.Config) OpenAIWSProtocolResolver {
	return InternalNewOpenAIWSProtocolResolver(cfg, nil)
}

func InternalNewOpenAIWSProtocolResolver(cfg *config.Config, modeRouterV2Enabled func() bool) OpenAIWSProtocolResolver {
	return &defaultOpenAIWSProtocolResolver{
		cfg:                 cfg,
		modeRouterV2Enabled: modeRouterV2Enabled,
	}
}

func (r *defaultOpenAIWSProtocolResolver) isModeRouterV2Enabled() bool {
	if r != nil && r.modeRouterV2Enabled != nil {
		return r.modeRouterV2Enabled()
	}
	return r != nil && r.cfg != nil && r.cfg.Gateway.OpenAIWS.ModeRouterV2Enabled
}

func (r *defaultOpenAIWSProtocolResolver) Resolve(account *domain.Account) domain.OpenAIWSProtocolDecision {
	if account == nil {
		return OpenAIWSHTTPDecision("account_missing")
	}
	if !account.IsOpenAI() {
		return OpenAIWSHTTPDecision("platform_not_openai")
	}
	if account.IsOpenAIWSForceHTTPEnabled() {
		return OpenAIWSHTTPDecision("account_force_http")
	}
	if r == nil || r.cfg == nil {
		return OpenAIWSHTTPDecision("config_missing")
	}

	wsCfg := r.cfg.Gateway.OpenAIWS
	if wsCfg.ForceHTTP {
		return OpenAIWSHTTPDecision("global_force_http")
	}
	if !wsCfg.Enabled {
		return OpenAIWSHTTPDecision("global_disabled")
	}
	if account.IsOpenAIOAuth() {
		if !wsCfg.OAuthEnabled {
			return OpenAIWSHTTPDecision("oauth_disabled")
		}
	} else if account.IsOpenAIApiKey() {
		if !wsCfg.APIKeyEnabled {
			return OpenAIWSHTTPDecision("apikey_disabled")
		}
	} else {
		return OpenAIWSHTTPDecision("unknown_auth_type")
	}
	if account.IsCodexPrewarmContinuationEnabled() {
		if !wsCfg.ResponsesWebsocketsV2 {
			return OpenAIWSHTTPDecision("codex_prewarm_ws_v2_disabled")
		}
		return domain.OpenAIWSProtocolDecision{
			Transport: OpenAIUpstreamTransportResponsesWebsocketV2,
			Reason:    "codex_prewarm_continuation",
		}
	}
	if r.isModeRouterV2Enabled() {
		mode := account.ResolveOpenAIResponsesWebSocketV2Mode(wsCfg.IngressModeDefault)
		switch mode {
		case domain.OpenAIWSIngressModeOff:
			return OpenAIWSHTTPDecision("account_mode_off")
		case domain.OpenAIWSIngressModeCtxPool, domain.OpenAIWSIngressModePassthrough:
			// continue
		case domain.OpenAIWSIngressModeHTTPBridge:
			return OpenAIWSHTTPDecision("ws_v2_mode_http_bridge")
		case domain.OpenAIWSIngressModeShared, domain.OpenAIWSIngressModeDedicated:
			// 历史值兼容：按 ctx_pool 处理。
			mode = domain.OpenAIWSIngressModeCtxPool
		default:
			return OpenAIWSHTTPDecision("account_mode_off")
		}
		if account.Concurrency <= 0 {
			return OpenAIWSHTTPDecision("account_concurrency_invalid")
		}
		if wsCfg.ResponsesWebsocketsV2 {
			return domain.OpenAIWSProtocolDecision{
				Transport: OpenAIUpstreamTransportResponsesWebsocketV2,
				Reason:    "ws_v2_mode_" + mode,
			}
		}
		if wsCfg.ResponsesWebsockets {
			return domain.OpenAIWSProtocolDecision{
				Transport: OpenAIUpstreamTransportResponsesWebsocket,
				Reason:    "ws_v1_mode_" + mode,
			}
		}
		return OpenAIWSHTTPDecision("feature_disabled")
	}
	if !account.IsOpenAIResponsesWebSocketV2Enabled() {
		return OpenAIWSHTTPDecision("account_disabled")
	}
	if wsCfg.ResponsesWebsocketsV2 {
		return domain.OpenAIWSProtocolDecision{
			Transport: OpenAIUpstreamTransportResponsesWebsocketV2,
			Reason:    "ws_v2_enabled",
		}
	}
	if wsCfg.ResponsesWebsockets {
		return domain.OpenAIWSProtocolDecision{
			Transport: OpenAIUpstreamTransportResponsesWebsocket,
			Reason:    "ws_v1_enabled",
		}
	}
	return OpenAIWSHTTPDecision("feature_disabled")
}

func OpenAIWSHTTPDecision(reason string) domain.OpenAIWSProtocolDecision {
	return domain.OpenAIWSProtocolDecision{
		Transport: OpenAIUpstreamTransportHTTPSSE,
		Reason:    reason,
	}
}

const OpenAIUpstreamTransportAny = domain.OpenAIUpstreamTransportAny
const OpenAIUpstreamTransportHTTPSSE = domain.OpenAIUpstreamTransportHTTPSSE
const OpenAIUpstreamTransportResponsesWebsocket = domain.OpenAIUpstreamTransportResponsesWebsocket
const OpenAIUpstreamTransportResponsesWebsocketV2 = domain.OpenAIUpstreamTransportResponsesWebsocketV2
const OpenAIUpstreamTransportResponsesWebsocketV2Ingress = domain.OpenAIUpstreamTransportResponsesWebsocketV2Ingress
