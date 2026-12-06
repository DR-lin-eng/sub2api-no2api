//go:build unit

package tokenrefresh

import (
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func openAIRefreshTestAccount() *domain.Account {
	return &domain.Account{
		ID: 154, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive,
		Credentials: map[string]any{
			"access_token": "old-access", "refresh_token": "old-refresh", "_token_version": int64(1),
		},
	}
}
