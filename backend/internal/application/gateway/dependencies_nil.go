package gateway

import (
	compatrouting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	compatscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	compatgrok "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	compatopenai "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
)

// These adapters preserve the original concrete nil receiver behavior. They
// dispatch to the same implementation without creating a service or state.

func gatewayOptionalCompositeRouteResolver(value GatewayCompositeRouteResolver) GatewayCompositeRouteResolver {
	if value != nil {
		return value
	}
	return (*compatrouting.CompositeRouteResolver)(nil)
}

func gatewayOptionalConcurrencyService(value GatewayConcurrency) GatewayConcurrency {
	if value != nil {
		return value
	}
	return (*compatscheduler.ConcurrencyService)(nil)
}

func gatewayOptionalRateLimitService(value GatewayRateLimitPolicy) GatewayRateLimitPolicy {
	if value != nil {
		return value
	}
	return (*compatscheduler.RateLimitService)(nil)
}

func gatewayOptionalGrokTokenProvider(value GatewayGrokTokenProvider) GatewayGrokTokenProvider {
	if value != nil {
		return value
	}
	return (*compatgrok.GrokTokenProvider)(nil)
}

func gatewayOptionalOpenAITokenProvider(value GatewayOpenAITokenProvider) GatewayOpenAITokenProvider {
	if value != nil {
		return value
	}
	return (*compatopenai.OpenAITokenProvider)(nil)
}
