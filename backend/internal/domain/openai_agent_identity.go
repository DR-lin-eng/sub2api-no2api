package domain

import (
	"strings"
	"time"
)

const (
	OpenAIAuthModeAgentIdentity          = "agentIdentity"
	AgentIdentityAuthAPIBaseURL          = "https://auth.openai.com/api/accounts"
	AgentIdentityTaskRegistrationTimeout = 30 * time.Second
	OpenAIAgentIdentityAuthFailureReason = GatewayFailureReason("openai_agent_identity_auth_failed")
)

func (a *Account) IsOpenAIAgentIdentity() bool {
	if a == nil || !a.IsOpenAIOAuth() {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(a.GetCredential(OpenAIAuthModeCredentialKey)), OpenAIAuthModeAgentIdentity)
}

func (e *UpstreamFailoverError) IsOpenAIAgentIdentityAuthenticationFailure() bool {
	return e != nil && e.Reason == OpenAIAgentIdentityAuthFailureReason
}
