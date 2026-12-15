package openai

import (
	"context"
	"errors"
	"strings"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

func openAIOAuthPlanClassesChanged(expected, current string) bool {
	return expected != "" && current != "" && expected != current
}

func validateOpenAIOAuthAccessToken(account *domain.Account, accessToken string) error {
	if err := ValidateOpenAIOAuthRequestPrincipal(account, accessToken); err != nil {
		return err
	}
	if expiresAt := gatewayprotocol.OpenAIOAuthAccessTokenExpiresAt(account, accessToken); expiresAt != nil &&
		!time.Now().Before(*expiresAt) && !account.IsOpenAIPersonalAccessToken() {
		return errors.New("openai access_token is expired after refresh attempt")
	}
	return nil
}

// The token cache contains a bearer, not its owner's metadata. On a rotation
// with incomplete claims, bind that bearer to the current credential row
// before accepting it. Identical tokens and complete bindings need no I/O.
func (p *OpenAITokenProvider) cachedTokenOwner(ctx context.Context, account *domain.Account, token string) (*domain.Account, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if token == account.GetOpenAIAccessToken() || account.IsOpenAIPersonalAccessToken() || account.IsOpenAIAgentIdentity() {
		return account, ValidateOpenAIOAuthRequestPrincipal(account, token)
	}
	expected, actual := openAIExpectedPrincipal(account), openAITokenPrincipal(token)
	if expected.conflicts(actual) {
		return nil, NewOpenAIOAuthPrincipalChangedError()
	}
	if p.accountRepo == nil || (expected.workspace != "" && expected.user != "" &&
		actual.workspace != "" && actual.user != "" && (expected.planClass == "" || actual.planClass != "")) {
		return account, nil
	}
	current, err := p.accountRepo.GetByID(ctx, account.ID)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if err != nil {
		return nil, domain.ErrOAuthRefreshAccountRereadFailed
	}
	if err := ValidateOpenAIOAuthRefreshPrincipal(account, current); err != nil {
		return nil, err
	}
	// Older quota/shadow projections can intentionally carry only a
	// workspace while the bearer lives in the cache. An explicitly removed
	// bearer or a different persisted bearer is not that legacy case.
	persisted := strings.TrimSpace(current.GetOpenAIAccessToken())
	cacheOnly := persisted == "" && strings.TrimSpace(account.GetOpenAIAccessToken()) == "" &&
		expected.workspace != "" && strings.EqualFold(expected.workspace, strings.TrimSpace(current.GetChatGPTAccountID()))
	if !cacheOnly && persisted != strings.TrimSpace(token) {
		return nil, NewOpenAIOAuthPrincipalChangedError()
	}
	if err := ValidateOpenAIOAuthRequestPrincipal(current, token); err != nil {
		return nil, err
	}
	return current, nil
}

func (p *OpenAITokenProvider) validateWaitedToken(ctx context.Context, account *domain.Account, token string) error {
	owner, err := p.cachedTokenOwner(ctx, account, token)
	if err != nil {
		return err
	}
	return validateOpenAIOAuthAccessToken(owner, token)
}

// RefreshIfNeeded rereads the account under the refresh lock. Check that
// snapshot before using its refresh token, even when a forced 401 refresh
// skips the regular expiry check. The coordinator still owns durable rotation.
type openAIRequestRefreshExecutor struct {
	ports.OAuthRefreshExecutor
	expected *domain.Account
}

func (e openAIRequestRefreshExecutor) Refresh(ctx context.Context, current *domain.Account) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := ValidateOpenAIOAuthRefreshPrincipal(e.expected, current); err != nil {
		return nil, err
	}
	return e.OAuthRefreshExecutor.Refresh(ctx, current)
}
