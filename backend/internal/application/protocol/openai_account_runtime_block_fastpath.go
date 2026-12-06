package protocol

import (
	"context"
	"net/http"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const (
	OpenAIAccountStateUpdateTimeout       = 5 * time.Second
	OpenAIOAuth429FallbackCooldown        = 5 * time.Second
	OpenAIStopSchedulingBridgeCooldown    = 2 * time.Minute
	OpenAIOAuth429StormWindow             = 10 * time.Second
	OpenAIOAuth429StormThreshold          = 20
	OpenAIOAuth429StormMaxAccountSwitches = 1
)

func OpenAIAccountStateContext(ctx context.Context) (context.Context, context.CancelFunc) {
	base := context.Background()
	if ctx != nil {
		base = context.WithoutCancel(ctx)
	}
	return context.WithTimeout(base, OpenAIAccountStateUpdateTimeout)
}

func IsOpenAIOAuthAccount(account *domain.Account) bool {
	return account != nil && account.Platform == domain.PlatformOpenAI && account.Type == domain.AccountTypeOAuth
}

func IsGrokOAuthAccount(account *domain.Account) bool {
	return account != nil && account.Platform == domain.PlatformGrok && account.Type == domain.AccountTypeOAuth
}

func ShouldCooldownOpenAITransientUpstreamError(statusCode int, responseBody []byte) bool {
	switch statusCode {
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout, 520, 521, 522, 523, 524:
		return true
	case http.StatusBadRequest:
		return IsOpenAITransientProcessingError(statusCode, "", responseBody)
	default:
		return false
	}
}
