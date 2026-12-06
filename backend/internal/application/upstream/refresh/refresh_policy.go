package refresh

import (
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func ClaudeProviderRefreshPolicy() domain.ProviderRefreshPolicy {
	return domain.ProviderRefreshPolicy{
		OnRefreshError: domain.ProviderRefreshErrorUseExistingToken,
		OnLockHeld:     domain.ProviderLockHeldWaitForCache,
		FailureTTL:     time.Minute,
	}
}

func OpenAIProviderRefreshPolicy() domain.ProviderRefreshPolicy {
	return domain.ProviderRefreshPolicy{
		OnRefreshError: domain.ProviderRefreshErrorUseExistingToken,
		OnLockHeld:     domain.ProviderLockHeldWaitForCache,
		FailureTTL:     time.Minute,
	}
}
