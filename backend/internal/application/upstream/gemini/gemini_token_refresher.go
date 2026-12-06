package gemini

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type GeminiTokenRefresher struct {
	geminiOAuthService *GeminiOAuthService
}

func NewGeminiTokenRefresher(geminiOAuthService *GeminiOAuthService) *GeminiTokenRefresher {
	return &GeminiTokenRefresher{geminiOAuthService: geminiOAuthService}
}

// CacheKey 返回用于分布式锁的缓存键
func (r *GeminiTokenRefresher) CacheKey(account *domain.Account) string {
	return GeminiTokenCacheKey(account)
}

func (r *GeminiTokenRefresher) CanRefresh(account *domain.Account) bool {
	return account.Platform == domain.PlatformGemini && account.Type == domain.AccountTypeOAuth
}

func (r *GeminiTokenRefresher) NeedsRefresh(account *domain.Account, refreshWindow time.Duration) bool {
	if !r.CanRefresh(account) {
		return false
	}
	expiresAt := account.GetCredentialAsTime("expires_at")
	if expiresAt == nil {
		return false
	}
	return time.Until(*expiresAt) < refreshWindow
}

func (r *GeminiTokenRefresher) Refresh(ctx context.Context, account *domain.Account) (map[string]any, error) {
	tokenInfo, err := r.geminiOAuthService.RefreshAccountToken(ctx, account)
	if err != nil {
		return nil, err
	}

	newCredentials := r.geminiOAuthService.BuildAccountCredentials(tokenInfo)
	newCredentials = domain.MergeCredentials(account.Credentials, newCredentials)

	return newCredentials, nil
}
