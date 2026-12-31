package domain

const (
	OpenAIUpstreamAccessStateReason = GatewayFailureReason("openai_upstream_access_state")
	OpenAICapacityShedReason        = GatewayFailureReason("openai_capacity_shed")
	OpenAIRequestBodyTooLargeReason = GatewayFailureReason("openai_request_body_too_large")
	OpenAIInvalidPromptPolicyReason = GatewayFailureReason("openai_invalid_prompt_policy")
)

// IsOpenAIRequestBodyTooLarge reports whether another account may accept the
// same request even though the selected account rejected its serialized size.
func (e *UpstreamFailoverError) IsOpenAIRequestBodyTooLarge() bool {
	return e != nil && e.Reason == OpenAIRequestBodyTooLargeReason
}

func (e *UpstreamFailoverError) IsOpenAIInvalidPromptPolicyError() bool {
	return e != nil && e.Reason == OpenAIInvalidPromptPolicyReason
}
