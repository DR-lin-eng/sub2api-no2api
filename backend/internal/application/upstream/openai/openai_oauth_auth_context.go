package openai

import (
	"errors"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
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
