package openai

import (
	"cmp"
	"net/http"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
)

type openAIOAuthPrincipal struct {
	workspace, user, planClass string
}

func openAITokenPrincipal(token string) openAIOAuthPrincipal {
	claims, err := openai.DecodeIDToken(strings.TrimSpace(token))
	if err != nil || claims.OpenAIAuth == nil {
		return openAIOAuthPrincipal{}
	}
	auth := claims.OpenAIAuth
	return openAIOAuthPrincipal{
		workspace: strings.TrimSpace(auth.ChatGPTAccountID),
		// Use the same claim precedence as fillMissingOpenAITokenInfoFromAccessToken.
		user:      cmp.Or(strings.TrimSpace(auth.ChatGPTUserID), strings.TrimSpace(auth.UserID)),
		planClass: gatewayprotocol.OpenAIOAuthPlanClass(auth.ChatGPTPlanType),
	}
}

func openAIStoredPrincipal(account *domain.Account) openAIOAuthPrincipal {
	return openAIOAuthPrincipal{
		workspace: strings.TrimSpace(account.GetChatGPTAccountID()),
		user:      strings.TrimSpace(account.GetChatGPTUserID()),
		planClass: gatewayprotocol.OpenAIOAuthPlanClass(account.GetCredential("plan_type")),
	}
}

// Legacy imports can lack explicit account/user fields. The original token
// can still identify a contradiction when a replacement bearer arrives.
func openAIExpectedPrincipal(account *domain.Account) openAIOAuthPrincipal {
	p := openAIStoredPrincipal(account)
	if p.workspace == "" || p.user == "" || p.planClass == "" {
		token := openAITokenPrincipal(account.GetOpenAIAccessToken())
		p.workspace = cmp.Or(p.workspace, token.workspace)
		p.user = cmp.Or(p.user, token.user)
		p.planClass = cmp.Or(p.planClass, token.planClass)
	}
	return p
}

func (p openAIOAuthPrincipal) conflicts(other openAIOAuthPrincipal) bool {
	return (p.workspace != "" && other.workspace != "" && !strings.EqualFold(p.workspace, other.workspace)) ||
		(p.user != "" && other.user != "" && p.user != other.user) ||
		openAIOAuthPlanClassesChanged(p.planClass, other.planClass)
}

// JWT claims are used only to reject a known contradictory account binding,
// never to authenticate or grant access. Opaque tokens and tokens without an
// account claim retain the existing upstream validation path.
func ValidateOpenAIOAuthRequestPrincipal(account *domain.Account, accessToken string) error {
	if account == nil || !account.UsesOpenAICodexProtocol() || account.IsOpenAIPersonalAccessToken() || account.IsOpenAIAgentIdentity() {
		return nil
	}
	expected := openAIStoredPrincipal(account)
	if accessToken != account.GetOpenAIAccessToken() {
		expected = openAIExpectedPrincipal(account)
	}
	if expected.conflicts(openAITokenPrincipal(accessToken)) {
		return NewOpenAIOAuthPrincipalChangedError()
	}
	return nil
}

// A refresh may persist a newly selected workspace for subsequent requests,
// but it must not replay an existing turn under a different known principal.
func ValidateOpenAIOAuthRefreshPrincipal(expected, refreshed *domain.Account) error {
	if expected == nil || refreshed == nil || expected.ID != refreshed.ID ||
		!refreshed.IsOpenAIOAuth() || refreshed.IsShadow() ||
		expected.IsOpenAIAgentIdentity() != refreshed.IsOpenAIAgentIdentity() ||
		expected.IsOpenAIPersonalAccessToken() != refreshed.IsOpenAIPersonalAccessToken() ||
		expected.IsOpenAISIWC() != refreshed.IsOpenAISIWC() {
		return NewOpenAIOAuthPrincipalChangedError()
	}
	if openAIExpectedPrincipal(expected).conflicts(openAIExpectedPrincipal(refreshed)) {
		return NewOpenAIOAuthPrincipalChangedError()
	}
	return ValidateOpenAIOAuthRequestPrincipal(refreshed, refreshed.GetOpenAIAccessToken())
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
