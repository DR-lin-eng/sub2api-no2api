package domain

const OpenAIOAuthGatewayRateLimitReason GatewayFailureReason = "openai_oauth_account_rate_limit"

func (e *UpstreamFailoverError) IsOpenAIOAuthGatewayRateLimit() bool {
	return e != nil && e.Reason == OpenAIOAuthGatewayRateLimitReason
}

type OpenAIOAuthGatewayRateLimitDecision struct {
	Allowed           bool
	Existing          bool
	RetryAfterSeconds int
}
