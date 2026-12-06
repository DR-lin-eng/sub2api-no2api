package testutil

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func GrokPoolAccount(id int64) domain.Account {
	return domain.Account{
		ID:       id,
		Platform: domain.PlatformGrok,
		Type:     domain.AccountTypeOAuth,
		Status:   domain.StatusActive,
		Credentials: map[string]any{
			"access_token":  "old-token",
			"refresh_token": "refresh-token",
		},
	}
}
