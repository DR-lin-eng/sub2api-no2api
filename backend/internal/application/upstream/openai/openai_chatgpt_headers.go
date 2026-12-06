package openai

import (
	"net/http"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
)

// JWT claims are used only to reject a known contradictory account binding,
// never to authenticate or grant access. Opaque tokens and tokens without an
// account claim retain the existing upstream validation path.
func ValidateOpenAIOAuthRequestPrincipal(account *domain.Account, accessToken string) error {
	if account == nil || !account.IsOpenAIOAuth() || account.IsOpenAIPersonalAccessToken() || account.IsOpenAIAgentIdentity() {
		return nil
	}
	_, accountChanged := OpenAIWorkspaceRoutingAccountID(account, accessToken)
	userChanged := false
	planChanged := false
	if claims, err := openai.DecodeIDToken(strings.TrimSpace(accessToken)); err == nil && claims.OpenAIAuth != nil {
		storedUser := strings.TrimSpace(account.GetCredential("chatgpt_user_id"))
		tokenUser := strings.TrimSpace(claims.OpenAIAuth.UserID)
		if tokenUser == "" {
			tokenUser = strings.TrimSpace(claims.OpenAIAuth.ChatGPTUserID)
		}
		userChanged = storedUser != "" && tokenUser != "" && storedUser != tokenUser
		planChanged = openAIOAuthPlanClassesChanged(gatewayprotocol.OpenAIOAuthAccountPlanClass(account), gatewayprotocol.OpenAIOAuthPlanClass(claims.OpenAIAuth.ChatGPTPlanType))
	}
	if !accountChanged && !userChanged && !planChanged {
		return nil
	}
	return NewOpenAIOAuthPrincipalChangedError()
}

// A refresh may persist a newly selected workspace for subsequent requests,
// but it must not replay an existing turn under a different known principal.
func ValidateOpenAIOAuthRefreshPrincipal(expected, refreshed *domain.Account) error {
	if expected == nil || refreshed == nil || expected.ID != refreshed.ID {
		return NewOpenAIOAuthPrincipalChangedError()
	}
	expectedAccount, currentAccount := strings.TrimSpace(expected.GetChatGPTAccountID()), strings.TrimSpace(refreshed.GetChatGPTAccountID())
	expectedUser, currentUser := strings.TrimSpace(expected.GetChatGPTUserID()), strings.TrimSpace(refreshed.GetChatGPTUserID())
	if (expectedAccount != "" && currentAccount != "" && !strings.EqualFold(expectedAccount, currentAccount)) ||
		(expectedUser != "" && currentUser != "" && expectedUser != currentUser) ||
		openAIOAuthPlanClassesChanged(gatewayprotocol.OpenAIOAuthAccountPlanClass(expected), gatewayprotocol.OpenAIOAuthAccountPlanClass(refreshed)) {
		return NewOpenAIOAuthPrincipalChangedError()
	}
	return ValidateOpenAIOAuthRequestPrincipal(expected, refreshed.GetOpenAIAccessToken())
}

func NewOpenAIOAuthPrincipalChangedError() *domain.UpstreamFailoverError {
	return &domain.UpstreamFailoverError{
		StatusCode:        http.StatusConflict,
		Scope:             domain.GatewayFailureScopeAccount,
		Reason:            domain.GatewayFailureReason("openai_oauth_account_changed"),
		NextAccountAction: domain.NextAccountRetry,
		ClientStatusCode:  http.StatusConflict,
		ClientMessage:     "The selected OpenAI OAuth account no longer matches its access token",
		ResponseBody:      []byte(`{"error":{"code":"account_changed","type":"authentication_error","message":"The selected OpenAI OAuth account no longer matches its access token"}}`),
	}
}
