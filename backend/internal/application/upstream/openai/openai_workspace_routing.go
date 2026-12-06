package openai

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	openaiutil "github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
)

func OpenAIWorkspaceRoutingAccountID(account *domain.Account, accessToken string) (string, bool) {
	stored := ""
	if account != nil {
		stored = strings.TrimSpace(account.GetChatGPTAccountID())
	}
	if claims, err := openaiutil.DecodeIDToken(strings.TrimSpace(accessToken)); err == nil && claims.OpenAIAuth != nil {
		if accountID := strings.TrimSpace(claims.OpenAIAuth.ChatGPTAccountID); accountID != "" {
			return accountID, stored != "" && !strings.EqualFold(stored, accountID)
		}
	}
	return stored, false
}
