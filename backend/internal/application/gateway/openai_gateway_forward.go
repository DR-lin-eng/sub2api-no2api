package gateway

import (
	"context"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	"github.com/gin-gonic/gin"
)

// Forward forwards request to OpenAI API
func (s *OpenAIGatewayService) Forward(ctx context.Context, c *gin.Context, account *domain.Account, body []byte) (*domain.OpenAIForwardResult, error) {
	if s.invalidEncryptedLineage.Load() != nil {
		body = s.stripKnownInvalidEncrypted(c, account, body, openaiws.InvalidEncryptedScope{})
	}
	if openaivideo.File(ctx) != nil {
		return s.forwardOpenAICodexVideoRead(ctx, c, account, body)
	}
	if err := ensureOllamaPricing(ctx, c, account, body, s.resolver, s.billingService); err != nil {
		return nil, err
	}

	ctx, route, err := s.prepareOpenAIResponsesRoute(ctx, c, account, body)
	if err != nil {
		return nil, err
	}
	if retry, _ := filteredAttempt(ctx); retry {
		_, forced := account.ForcedOpenAIResponsesImageModel(route.clientModel)
		if forced || route.passthrough || route.compact || route.wsDecision.Transport == domain.OpenAIUpstreamTransportResponsesWebsocketV2 || s.OpenAIRequestFilteredHost(account) == "" || shouldForwardDeepSeekCompatViaChatCompletions(c, account, route.body) {
			return nil, requestFilteredFailure()
		}
	}
	if result, err, handled := s.forwardOpenAIResponsesAlternative(ctx, c, account, &route); handled {
		return result, err
	}
	if officialResponsesKey(account) {
		if normalized, changed, normalizeErr := stripOpenAIOAuthReasoningContent(route.body); normalizeErr != nil {
			return nil, normalizeErr
		} else if changed {
			route.body = normalized
			route.view = NewOpenAIRequestView(normalized)
		}
	}
	protocol, err := s.configureOpenAIResponsesProtocol(c, account, &route)
	if err != nil {
		return nil, err
	}
	if c != nil && account != nil && account.IsOpenAI() {
		defer c.Set(openAIToolResultRetryKey, nil)
	}
	if route.passthrough {
		return s.forwardOpenAIResponsesPassthrough(ctx, c, account, &route, protocol)
	}
	payload, err := s.prepareOpenAIResponsesPayload(ctx, c, account, &route, protocol)
	if err != nil {
		return nil, err
	}
	// Only the prepared payload and its replay body are needed during transport.
	route.body = nil
	route.view = openAIRequestView{}
	route.canonicalImageIntentBody = nil
	route.integrityOriginalBody = nil

	defer s.StartOpenAIResponsePreparationKeepalive(ctx, c, account, route.stream)()
	token, _, err := s.openAIInferenceCredential(ctx, account)
	if err != nil {
		return nil, err
	}
	if route.wsDecision.Transport == domain.OpenAIUpstreamTransportResponsesWebsocketV2 &&
		s.shouldBypassOpenAIWSForSize(ctx, c, account, payload.body, payload.canonicalTransportBody) {
		s.markOpenAIWSHTTPRecovery(c, account, payload.body, "ws_request_size_http")
		route.wsDecision = openaiws.OpenAIWSHTTPDecision("ws_request_size_http")
	}
	if route.wsDecision.Transport == domain.OpenAIUpstreamTransportResponsesWebsocketV2 {
		setOpenAIHTTPToolResultRetry(c, account, payload.body)
		result, err, retryHTTP := s.forwardOpenAIResponsesWS(ctx, c, account, &route, protocol, &payload, &token)
		if !retryHTTP {
			return result, err
		}
	}
	return s.forwardOpenAIResponsesHTTP(ctx, c, account, &route, protocol, &payload, token)
}
