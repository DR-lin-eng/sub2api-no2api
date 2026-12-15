//go:build unit

package tokenrefresh

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"

	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"

	tokenrefresh "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/refresh"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type tokenCacheInvalidatorStub struct {
	calls       int
	err         error
	ctxErr      error
	lastAccount *domain.Account
}

type tokenRefreshRuntimeBlocker struct {
	blockCalls int
	clearCalls int
}

func (b *tokenRefreshRuntimeBlocker) BlockAccountScheduling(*domain.Account, time.Time, string) {
	b.blockCalls++
}

func (b *tokenRefreshRuntimeBlocker) ClearAccountSchedulingBlock(int64) {
	b.clearCalls++
}

func (s *tokenCacheInvalidatorStub) InvalidateToken(ctx context.Context, account *domain.Account) error {
	s.calls++
	s.ctxErr = ctx.Err()
	s.lastAccount = domain.SnapshotOAuthRefreshAccount(account)
	return s.err
}

type tokenRefreshSchedulerCache struct {
	ports.SchedulerCache
	setAccountCalls int
	ctxErr          error
	lastAccount     *domain.Account
}

func (s *tokenRefreshSchedulerCache) SetAccount(ctx context.Context, account *domain.Account) error {
	s.setAccountCalls++
	s.ctxErr = ctx.Err()
	s.lastAccount = domain.SnapshotOAuthRefreshAccount(account)
	return nil
}

type tempUnschedCacheStub struct {
	deleteCalls int
	setCalls    int
	lastState   *domain.TempUnschedState
}

func (s *tempUnschedCacheStub) SetTempUnsched(ctx context.Context, accountID int64, state *domain.TempUnschedState) error {
	s.setCalls++
	s.lastState = state
	return nil
}

func (s *tempUnschedCacheStub) GetTempUnsched(ctx context.Context, accountID int64) (*domain.TempUnschedState, error) {
	return nil, nil
}

func (s *tempUnschedCacheStub) DeleteTempUnsched(ctx context.Context, accountID int64) error {
	s.deleteCalls++
	return nil
}

func TestTokenRefreshService_RefreshWithRetry_InvalidatesCache(t *testing.T) {
	repo := &testutil.TokenRefreshAccountRepo{}
	invalidator := &tokenCacheInvalidatorStub{}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          1,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, invalidator, nil, cfg, nil)
	account := &domain.Account{
		ID:       5,
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeOAuth,
	}
	refresher := &tokenRefresherStub{
		credentials: map[string]any{
			"access_token": "new-token",
		},
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.NoError(t, err)
	require.Equal(t, 1, repo.UpdateCalls)
	require.Equal(t, 1, repo.UpdateCredentialsCalls)
	require.Equal(t, 0, repo.FullUpdateCalls)
	require.Equal(t, 1, invalidator.calls)
	require.Equal(t, "new-token", account.GetCredential("access_token"))
}

func TestTokenRefreshService_RefreshWithRetry_InvalidatorErrorIgnored(t *testing.T) {
	repo := &testutil.TokenRefreshAccountRepo{}
	invalidator := &tokenCacheInvalidatorStub{err: errors.New("invalidate failed")}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          1,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, invalidator, nil, cfg, nil)
	account := &domain.Account{
		ID:       6,
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeOAuth,
	}
	refresher := &tokenRefresherStub{
		credentials: map[string]any{
			"access_token": "token",
		},
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.NoError(t, err)
	require.Equal(t, 1, repo.UpdateCalls)
	require.Equal(t, 1, invalidator.calls)
}

func TestTokenRefreshService_RefreshWithRetry_NilInvalidator(t *testing.T) {
	repo := &testutil.TokenRefreshAccountRepo{}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          1,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, nil, nil, cfg, nil)
	account := &domain.Account{
		ID:       7,
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeOAuth,
	}
	refresher := &tokenRefresherStub{
		credentials: map[string]any{
			"access_token": "token",
		},
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.NoError(t, err)
	require.Equal(t, 1, repo.UpdateCalls)
}

// TestTokenRefreshService_RefreshWithRetry_Antigravity 测试 Antigravity 平台的缓存失效
func TestTokenRefreshService_RefreshWithRetry_Antigravity(t *testing.T) {
	repo := &testutil.TokenRefreshAccountRepo{}
	invalidator := &tokenCacheInvalidatorStub{}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          1,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, invalidator, nil, cfg, nil)
	account := &domain.Account{
		ID:       8,
		Platform: domain.PlatformAntigravity,
		Type:     domain.AccountTypeOAuth,
	}
	refresher := &tokenRefresherStub{
		credentials: map[string]any{
			"access_token": "ag-token",
		},
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.NoError(t, err)
	require.Equal(t, 1, repo.UpdateCalls)
	require.Equal(t, 1, invalidator.calls) // Antigravity 也应触发缓存失效
}

func TestAntigravityTokenRefresher_NeedsRefresh_ForceRefreshMarker(t *testing.T) {
	refresher := antigravityupstream.NewAntigravityTokenRefresher(nil)
	account := &domain.Account{
		ID:       3675,
		Platform: domain.PlatformAntigravity,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"expires_at": time.Now().Add(time.Hour).Format(time.RFC3339),
		},
		Extra: map[string]any{
			gatewayprotocol.AntigravityForceTokenRefreshExtraKey: true,
		},
	}

	require.True(t, refresher.NeedsRefresh(account, 0), "server-invalidated token must refresh even before expires_at")
}

func TestAntigravityTokenRefresher_NeedsRefresh_NormalExpiryRulesUnchanged(t *testing.T) {
	refresher := antigravityupstream.NewAntigravityTokenRefresher(nil)

	t.Run("normal_unexpired_without_marker_does_not_refresh", func(t *testing.T) {
		account := &domain.Account{
			ID:       3707,
			Platform: domain.PlatformAntigravity,
			Type:     domain.AccountTypeOAuth,
			Credentials: map[string]any{
				"expires_at": time.Now().Add(time.Hour).Format(time.RFC3339),
			},
		}

		require.False(t, refresher.NeedsRefresh(account, 0))
	})

	t.Run("normal_expiring_refreshes", func(t *testing.T) {
		account := &domain.Account{
			ID:       3708,
			Platform: domain.PlatformAntigravity,
			Type:     domain.AccountTypeOAuth,
			Credentials: map[string]any{
				"expires_at": time.Now().Add(5 * time.Minute).Format(time.RFC3339),
			},
		}

		require.True(t, refresher.NeedsRefresh(account, 0))
	})
}

func TestTokenRefreshService_RefreshWithRetry_AntigravityClearsForceRefreshOnSuccess(t *testing.T) {
	repo := &testutil.TokenRefreshAccountRepo{}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          1,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, nil, nil, cfg, nil)
	until := time.Now().Add(10 * time.Minute)
	account := &domain.Account{
		ID:                     3709,
		Platform:               domain.PlatformAntigravity,
		Type:                   domain.AccountTypeOAuth,
		TempUnschedulableUntil: &until,
		Extra: map[string]any{
			gatewayprotocol.AntigravityForceTokenRefreshExtraKey:       true,
			gatewayprotocol.AntigravityForceTokenRefreshReasonExtraKey: "401_invalid",
			"privacy_mode": domain.AntigravityPrivacySet,
		},
	}
	refresher := &tokenRefresherStub{
		credentials: map[string]any{
			"access_token": "new-ag-token",
		},
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.NoError(t, err)
	require.Equal(t, 1, repo.UpdateCredentialsCalls)
	require.Equal(t, 1, repo.UpdateExtraCalls)
	require.Equal(t, false, repo.LastExtraUpdates[gatewayprotocol.AntigravityForceTokenRefreshExtraKey])
	require.Equal(t, "", repo.LastExtraUpdates[gatewayprotocol.AntigravityForceTokenRefreshReasonExtraKey])
	require.Equal(t, false, account.Extra[gatewayprotocol.AntigravityForceTokenRefreshExtraKey])
	require.Equal(t, 1, repo.ClearTempCalls, "successful refresh should restore schedulability")
}

func TestTokenRefreshService_RefreshWithRetry_AntigravityForceRefreshInvalidGrantSetsError(t *testing.T) {
	repo := &testutil.TokenRefreshAccountRepo{}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          3,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, nil, nil, cfg, nil)
	account := &domain.Account{
		ID:       3710,
		Platform: domain.PlatformAntigravity,
		Type:     domain.AccountTypeOAuth,
		Extra: map[string]any{
			gatewayprotocol.AntigravityForceTokenRefreshExtraKey:       true,
			gatewayprotocol.AntigravityForceTokenRefreshReasonExtraKey: "401_invalid",
		},
	}
	refresher := &tokenRefresherStub{
		err: errors.New("invalid_grant: token revoked"),
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.Error(t, err)
	require.Equal(t, 1, repo.SetErrorCalls)
	require.Equal(t, 0, repo.SetTempUnschedCalls)
	require.Equal(t, 1, repo.UpdateExtraCalls)
	require.Equal(t, false, repo.LastExtraUpdates[gatewayprotocol.AntigravityForceTokenRefreshExtraKey])
	require.Contains(t, repo.LastErrorMessage, "non-retryable")
}

// TestTokenRefreshService_RefreshWithRetry_NonOAuthAccount 测试非 OAuth 账号不触发缓存失效
func TestTokenRefreshService_RefreshWithRetry_NonOAuthAccount(t *testing.T) {
	repo := &testutil.TokenRefreshAccountRepo{}
	invalidator := &tokenCacheInvalidatorStub{}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          1,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, invalidator, nil, cfg, nil)
	account := &domain.Account{
		ID:       9,
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeAPIKey, // 非 OAuth
	}
	refresher := &tokenRefresherStub{
		credentials: map[string]any{
			"access_token": "token",
		},
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.NoError(t, err)
	require.Equal(t, 1, repo.UpdateCalls)
	require.Equal(t, 0, invalidator.calls) // 非 OAuth 不触发缓存失效
}

// TestTokenRefreshService_RefreshWithRetry_OtherPlatformOAuth 测试所有 OAuth 平台都触发缓存失效
func TestTokenRefreshService_RefreshWithRetry_OtherPlatformOAuth(t *testing.T) {
	repo := &testutil.TokenRefreshAccountRepo{}
	invalidator := &tokenCacheInvalidatorStub{}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          1,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, invalidator, nil, cfg, nil)
	account := &domain.Account{
		ID:       10,
		Platform: domain.PlatformOpenAI, // OpenAI OAuth 账户
		Type:     domain.AccountTypeOAuth,
	}
	refresher := &tokenRefresherStub{
		credentials: map[string]any{
			"access_token": "token",
		},
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.NoError(t, err)
	require.Equal(t, 1, repo.UpdateCalls)
	require.Equal(t, 1, repo.UpdateCredentialsCalls)
	require.Equal(t, 1, invalidator.calls) // 所有 OAuth 账户刷新后触发缓存失效
}

func TestTokenRefreshService_RefreshWithRetry_UsesCredentialsUpdater(t *testing.T) {
	repo := &testutil.TokenRefreshAccountRepo{}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          1,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, nil, nil, cfg, nil)
	resetAt := time.Now().Add(30 * time.Minute)
	account := &domain.Account{
		ID:               17,
		Platform:         domain.PlatformOpenAI,
		Type:             domain.AccountTypeOAuth,
		RateLimitResetAt: &resetAt,
		Credentials: map[string]any{
			"access_token": "old-token",
		},
	}
	refresher := &tokenRefresherStub{
		credentials: map[string]any{
			"access_token": "new-token",
		},
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.NoError(t, err)
	require.Equal(t, 1, repo.UpdateCredentialsCalls)
	require.Equal(t, 0, repo.FullUpdateCalls)
	require.NotNil(t, account.RateLimitResetAt)
	require.WithinDuration(t, resetAt, *account.RateLimitResetAt, time.Second)
}

// TestTokenRefreshService_RefreshWithRetry_UpdateFailed 测试更新失败的情况
func TestTokenRefreshService_RefreshWithRetry_UpdateFailed(t *testing.T) {
	repo := &testutil.TokenRefreshAccountRepo{UpdateErr: errors.New("update failed")}
	invalidator := &tokenCacheInvalidatorStub{}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          1,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, invalidator, nil, cfg, nil)
	account := &domain.Account{
		ID:       11,
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeOAuth,
	}
	refresher := &tokenRefresherStub{
		credentials: map[string]any{
			"access_token": "token",
		},
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to save credentials")
	require.Equal(t, 1, repo.UpdateCalls)
	require.Equal(t, 0, invalidator.calls) // 更新失败时不应触发缓存失效
}

// TestTokenRefreshService_RefreshWithRetry_RefreshFailed 测试可重试错误耗尽不标记 error
func TestTokenRefreshService_RefreshWithRetry_RefreshFailed(t *testing.T) {
	repo := &testutil.TokenRefreshAccountRepo{}
	invalidator := &tokenCacheInvalidatorStub{}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          2,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, invalidator, nil, cfg, nil)
	account := &domain.Account{
		ID:       12,
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeOAuth,
	}
	refresher := &tokenRefresherStub{
		err: errors.New("refresh failed"),
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.Error(t, err)
	require.Equal(t, 0, repo.UpdateCalls)   // 刷新失败不应更新
	require.Equal(t, 0, invalidator.calls)  // 刷新失败不应触发缓存失效
	require.Equal(t, 0, repo.SetErrorCalls) // 可重试错误耗尽不标记 error，下个周期继续重试
}

func TestOpenAIRefreshWorkspaceDenialDoesNotTripProvider(t *testing.T) {
	for _, reason := range []string{"OPENAI_OAUTH_TOKEN_REFRESH_FAILED", "OPENAI_SIWC_TOKEN_FAILED"} {
		repo := &testutil.TokenRefreshAccountRepo{}
		cfg := &config.Config{TokenRefresh: config.TokenRefreshConfig{MaxRetries: 3}}
		service := NewTokenRefreshService(repo, nil, nil, nil, nil, nil, nil, cfg, nil)
		account := &domain.Account{ID: 12, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
		denied := gatewayprotocol.OpenAIAuthenticatedError(502, reason, "refresh failed", 401, nil, []byte(`{"error":{"code":"workspace_ip_not_authorized"}}`))
		refresher := &tokenRefresherStub{err: denied}
		got := service.RefreshWithRetry(t.Context(), account, refresher, refresher, time.Hour)
		require.ErrorIs(t, got, denied)
		require.Equal(t, 1, refresher.calls)
		require.Zero(t, repo.SetErrorCalls)
		require.Zero(t, repo.SetTempUnschedCalls)
		state := &TokenRefreshProviderState{service: service}
		for range service.providerFailureThreshold() + 1 {
			state.recordResult(got)
		}
		require.False(t, state.isTripped())
		for _, status := range []int{429, 503} {
			for _, code := range []string{"invalid_grant", "invalid_client"} {
				temporary := gatewayprotocol.OpenAIAuthenticatedError(502, reason, "refresh failed", status, nil, []byte(`{"error":"`+code+`"}`))
				require.False(t, isNonRetryableRefreshError(temporary))
				require.False(t, isSharedProviderRefreshError(temporary))
			}
		}
	}
}

func TestOpenAIRefreshRespectsRetryAfterWithoutDisablingAccount(t *testing.T) {
	for _, hint := range []string{"2", "120"} {
		t.Run(hint, func(t *testing.T) {
			repo := &testutil.TokenRefreshAccountRepo{}
			cfg := &config.Config{TokenRefresh: config.TokenRefreshConfig{MaxRetries: 3}}
			service := NewTokenRefreshService(repo, nil, nil, nil, nil, nil, nil, cfg, nil)
			account := &domain.Account{ID: 12, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
			err := gatewayprotocol.OpenAIAuthenticatedError(502, "OPENAI_OAUTH_TOKEN_REFRESH_FAILED", "token refresh failed", 429, http.Header{"Retry-After": {hint}}, nil)
			refresher := &tokenRefresherStub{err: err}
			ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
			defer cancel()
			got := service.RefreshWithRetry(ctx, account, refresher, refresher, time.Hour)
			if hint == "2" {
				require.ErrorIs(t, got, context.DeadlineExceeded)
			} else {
				require.ErrorIs(t, got, err)
			}
			require.Equal(t, 1, refresher.calls)
			require.Zero(t, repo.SetErrorCalls)
			require.Zero(t, repo.UpdateCalls)
		})
	}
}

// TestTokenRefreshService_RefreshWithRetry_AntigravityRefreshFailed 测试 Antigravity 刷新失败不设置错误状态
func TestTokenRefreshService_RefreshWithRetry_AntigravityRefreshFailed(t *testing.T) {
	repo := &testutil.TokenRefreshAccountRepo{}
	invalidator := &tokenCacheInvalidatorStub{}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          1,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, invalidator, nil, cfg, nil)
	account := &domain.Account{
		ID:       13,
		Platform: domain.PlatformAntigravity,
		Type:     domain.AccountTypeOAuth,
	}
	refresher := &tokenRefresherStub{
		err: errors.New("network error"), // 可重试错误
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.Error(t, err)
	require.Equal(t, 0, repo.UpdateCalls)
	require.Equal(t, 0, invalidator.calls)
	require.Equal(t, 0, repo.SetErrorCalls) // Antigravity 可重试错误不设置错误状态
}

// TestTokenRefreshService_RefreshWithRetry_AntigravityNonRetryableError 测试 Antigravity 不可重试错误
func TestTokenRefreshService_RefreshWithRetry_AntigravityNonRetryableError(t *testing.T) {
	repo := &testutil.TokenRefreshAccountRepo{}
	invalidator := &tokenCacheInvalidatorStub{}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          3,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, invalidator, nil, cfg, nil)
	account := &domain.Account{
		ID:       14,
		Platform: domain.PlatformAntigravity,
		Type:     domain.AccountTypeOAuth,
	}
	refresher := &tokenRefresherStub{
		err: errors.New("invalid_grant: token revoked"), // 不可重试错误
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.Error(t, err)
	require.Equal(t, 0, repo.UpdateCalls)
	require.Equal(t, 1, invalidator.calls)
	require.Equal(t, 1, repo.SetErrorCalls) // 不可重试错误应设置错误状态
}

// TestTokenRefreshService_RefreshWithRetry_ClearsTempUnschedulable 测试刷新成功后清除临时不可调度（DB + Redis）
func TestTokenRefreshService_RefreshWithRetry_ClearsTempUnschedulable(t *testing.T) {
	repo := &testutil.TokenRefreshAccountRepo{}
	invalidator := &tokenCacheInvalidatorStub{}
	tempCache := &tempUnschedCacheStub{}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          1,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, invalidator, nil, cfg, tempCache)
	until := time.Now().Add(10 * time.Minute)
	account := &domain.Account{
		ID:                     15,
		Platform:               domain.PlatformGemini,
		Type:                   domain.AccountTypeOAuth,
		TempUnschedulableUntil: &until,
	}
	refresher := &tokenRefresherStub{
		credentials: map[string]any{
			"access_token": "new-token",
		},
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.NoError(t, err)
	require.Equal(t, 1, repo.UpdateCalls)
	require.Equal(t, 1, repo.ClearTempCalls)   // DB 清除
	require.Equal(t, 1, tempCache.deleteCalls) // Redis 缓存也应清除
}

// TestTokenRefreshService_RefreshWithRetry_NonRetryableErrorAllPlatforms 测试所有平台不可重试错误都 SetError
func TestTokenRefreshService_RefreshWithRetry_NonRetryableErrorAllPlatforms(t *testing.T) {
	tests := []struct {
		name     string
		platform string
	}{
		{name: "gemini", platform: domain.PlatformGemini},
		{name: "anthropic", platform: domain.PlatformAnthropic},
		{name: "openai", platform: domain.PlatformOpenAI},
		{name: "antigravity", platform: domain.PlatformAntigravity},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &testutil.TokenRefreshAccountRepo{}
			invalidator := &tokenCacheInvalidatorStub{}
			cfg := &config.Config{
				TokenRefresh: config.TokenRefreshConfig{
					MaxRetries:          3,
					RetryBackoffSeconds: 0,
				},
			}
			service := NewTokenRefreshService(repo, nil, nil, nil, nil, invalidator, nil, cfg, nil)
			account := &domain.Account{
				ID:       16,
				Platform: tt.platform,
				Type:     domain.AccountTypeOAuth,
			}
			refresher := &tokenRefresherStub{
				err: errors.New("invalid_grant: token revoked"),
			}

			err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
			require.Error(t, err)
			require.Equal(t, 1, repo.SetErrorCalls) // 所有平台不可重试错误都应 SetError
		})
	}
}

func TestTokenRefreshService_RefreshWithRetry_NoRefreshTokenDoesNotTempUnschedule(t *testing.T) {
	repo := &testutil.TokenRefreshAccountRepo{}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          2,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, nil, nil, cfg, nil)
	account := &domain.Account{
		ID:       18,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
	}
	refresher := &tokenRefresherStub{
		err: errors.New("no refresh token available"),
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.Error(t, err)
	require.Equal(t, 0, repo.UpdateCalls)
	require.Equal(t, 0, repo.SetTempUnschedCalls, "missing refresh token should not mark the account temp unschedulable")
	require.Equal(t, 1, repo.SetErrorCalls, "missing refresh token should be treated as a non-retryable credential state")
}

// TestIsNonRetryableRefreshError 测试不可重试错误判断
func TestIsNonRetryableRefreshError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{name: "nil_error", err: nil, expected: false},
		{name: "network_error", err: errors.New("network timeout"), expected: false},
		{name: "invalid_grant", err: errors.New("invalid_grant"), expected: true},
		{name: "invalid_client", err: errors.New("invalid_client"), expected: true},
		{name: "invalid_refresh_token", err: errors.New(`OPENAI_OAUTH_TOKEN_REFRESH_FAILED: token refresh failed: status 401, body: {"error":{"code":"invalid_refresh_token"}}`), expected: true},
		{name: "token_expired", err: errors.New(`OPENAI_OAUTH_TOKEN_REFRESH_FAILED: token refresh failed: status 401, body: {"error":{"code":"token_expired"}}`), expected: true},
		{name: "refresh_token_reused", err: errors.New(`OPENAI_OAUTH_TOKEN_REFRESH_FAILED: token refresh failed: status 401, body: {"error":{"code":"refresh_token_reused"}}`), expected: true},
		{name: "app_session_terminated", err: errors.New(`OPENAI_OAUTH_TOKEN_REFRESH_FAILED: token refresh failed: status 401, body: {"error": {"code": "app_session_terminated"}}`), expected: true},
		{name: "unauthorized_client", err: errors.New("unauthorized_client"), expected: true},
		{name: "access_denied", err: errors.New("access_denied"), expected: true},
		{name: "no_refresh_token", err: errors.New("no refresh token available"), expected: true},
		{name: "grok_entitlement_denied", err: errors.New("GROK_OAUTH_ENTITLEMENT_DENIED: subscription required"), expected: true},
		{name: "invalid_scope", err: errors.New("invalid_scope: requested scope is not allowed"), expected: true},
		{name: "invalid_grant_with_desc", err: errors.New("Error: invalid_grant - token revoked"), expected: true},
		{name: "case_insensitive", err: errors.New("INVALID_GRANT"), expected: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isNonRetryableRefreshError(tt.err)
			require.Equal(t, tt.expected, result)
		})
	}
}

// mockTokenCacheForRefreshAPI 用于 Path A 测试的 GeminiTokenCache mock
type mockTokenCacheForRefreshAPI struct {
	lockResult   bool
	lockErr      error
	releaseCalls int
	deleteCalls  int
	deleteCtxErr error
}

func (m *mockTokenCacheForRefreshAPI) GetAccessToken(_ context.Context, _ string) (string, error) {
	return "", errors.New("not cached")
}

func (m *mockTokenCacheForRefreshAPI) SetAccessToken(_ context.Context, _ string, _ string, _ time.Duration) error {
	return nil
}

func (m *mockTokenCacheForRefreshAPI) DeleteAccessToken(ctx context.Context, _ string) error {
	m.deleteCalls++
	m.deleteCtxErr = ctx.Err()
	return nil
}

func (m *mockTokenCacheForRefreshAPI) AcquireRefreshLock(_ context.Context, _ string, _ time.Duration) (bool, error) {
	return m.lockResult, m.lockErr
}

func (m *mockTokenCacheForRefreshAPI) ReleaseRefreshLock(_ context.Context, _ string) error {
	m.releaseCalls++
	return nil
}

// buildPathAService 构建注入了 refreshAPI 的 service（Path A 测试辅助）
func buildPathAService(repo *testutil.TokenRefreshAccountRepo, cache ports.GeminiTokenCache, invalidator ports.TokenCacheInvalidator) (*TokenRefreshService, *tokenRefresherStub) {
	for _, account := range repo.AccountsByID {
		if account != nil && account.Status == "" {
			account.Status = domain.StatusActive
		}
	}
	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          1,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, invalidator, nil, cfg, nil)
	refreshAPI := tokenrefresh.NewOAuthRefreshAPI(repo, cache)
	service.SetRefreshAPI(refreshAPI)

	refresher := &tokenRefresherStub{
		credentials: map[string]any{
			"access_token": "refreshed-token",
		},
	}
	return service, refresher
}

// TestPathA_Success 统一 API 路径正常成功：刷新 + DB 更新 + postRefreshActions
func TestPathA_Success(t *testing.T) {
	account := &domain.Account{
		ID:       100,
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeOAuth,
		Status:   domain.StatusActive,
	}
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	invalidator := &tokenCacheInvalidatorStub{}
	cache := &mockTokenCacheForRefreshAPI{lockResult: true}

	service, refresher := buildPathAService(repo, cache, invalidator)

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.NoError(t, err)
	require.Equal(t, 1, repo.UpdateCalls)   // DB 更新被调用
	require.Equal(t, 1, invalidator.calls)  // 缓存失效被调用
	require.Equal(t, 1, cache.releaseCalls) // 锁被释放
}

func TestPathA_GrokSuccessPersistenceFailureContainsProviderWithoutRetryOrMutation(t *testing.T) {
	account := &domain.Account{
		ID:       110,
		Platform: domain.PlatformGrok,
		Type:     domain.AccountTypeOAuth,
		Status:   domain.StatusActive,
		Credentials: map[string]any{
			"access_token":  "attempted-access",
			"refresh_token": "attempted-refresh",
		},
	}
	repo := &testutil.TokenRefreshAccountRepo{
		ConditionalSuccessErr: errors.New("database unavailable after provider success"),
	}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	cfg := &config.Config{TokenRefresh: config.TokenRefreshConfig{
		MaxRetries:          3,
		RetryBackoffSeconds: 0,
	}}
	svc := NewTokenRefreshService(repo, nil, nil, nil, nil, nil, nil, cfg, nil)
	svc.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, nil))
	refresher := &tokenRefresherStub{credentials: map[string]any{
		"access_token":  "provider-access",
		"refresh_token": "provider-refresh",
	}}

	err := svc.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)

	var containmentErr *tokenrefresh.ProviderCycleContainmentRefreshError
	require.ErrorAs(t, err, &containmentErr)
	require.Equal(t, 1, refresher.calls, "a provider-issued rotated token must never be retried after persistence fails")
	require.Equal(t, 1, repo.ConditionalSuccessCalls)
	require.Zero(t, repo.ConditionalErrorCalls)
	require.Zero(t, repo.ConditionalTempCalls)
	require.Equal(t, domain.StatusActive, account.Status)
	require.Equal(t, "attempted-refresh", account.GetGrokRefreshToken())
}

func TestPathA_GrokSuccessPublishesDurableSchedulingState(t *testing.T) {
	account := &domain.Account{
		ID:          111,
		Platform:    domain.PlatformGrok,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Credentials: map[string]any{
			"access_token":  "attempted-access",
			"refresh_token": "attempted-refresh",
		},
	}
	repo := &testutil.TokenRefreshAccountRepo{
		SnapshotReads:                true,
		MutateSchedulingOnSuccessCAS: true,
	}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	scheduler := &tokenRefreshSchedulerCache{}
	cfg := &config.Config{TokenRefresh: config.TokenRefreshConfig{MaxRetries: 1}}
	svc := NewTokenRefreshService(repo, nil, nil, nil, nil, nil, scheduler, cfg, nil)
	svc.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, nil))
	refresher := &tokenRefresherStub{credentials: map[string]any{
		"access_token":  "provider-access",
		"refresh_token": "provider-refresh",
	}}

	err := svc.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)

	require.NoError(t, err)
	require.Equal(t, domain.StatusDisabled, repo.AccountsByID[account.ID].Status)
	require.False(t, repo.AccountsByID[account.ID].Schedulable)
	require.NotNil(t, repo.AccountsByID[account.ID].RateLimitResetAt)
	require.Equal(t, 1, scheduler.setAccountCalls)
	require.NotNil(t, scheduler.lastAccount)
	require.Equal(t, domain.StatusDisabled, scheduler.lastAccount.Status)
	require.False(t, scheduler.lastAccount.Schedulable)
	require.NotNil(t, scheduler.lastAccount.RateLimitResetAt,
		"post-refresh cache publication must preserve the durable concurrent exclusion state")
}

func TestPathA_GrokCancelAfterSuccessCASUsesDetachedDurableStateAndInvalidatesCache(t *testing.T) {
	account := &domain.Account{
		ID:          112,
		Platform:    domain.PlatformGrok,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Credentials: map[string]any{
			"access_token":  "attempted-access",
			"refresh_token": "attempted-refresh",
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	repo := &testutil.TokenRefreshAccountRepo{
		CancelOnUpdate:               cancel,
		SnapshotReads:                true,
		RespectReadContext:           true,
		MutateSchedulingOnSuccessCAS: true,
	}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	invalidator := &tokenCacheInvalidatorStub{}
	scheduler := &tokenRefreshSchedulerCache{}
	cache := &mockTokenCacheForRefreshAPI{lockResult: true}
	cfg := &config.Config{TokenRefresh: config.TokenRefreshConfig{MaxRetries: 1}}
	svc := NewTokenRefreshService(repo, nil, nil, nil, nil, invalidator, scheduler, cfg, nil)
	svc.SetRefreshAPI(tokenrefresh.NewOAuthRefreshAPI(repo, cache))
	refresher := &tokenRefresherStub{credentials: map[string]any{
		"access_token":  "provider-access",
		"refresh_token": "provider-refresh",
	}}

	err := svc.RefreshWithRetry(ctx, account, refresher, refresher, time.Hour)

	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, 1, repo.ConditionalSuccessCalls)
	require.Equal(t, "provider-refresh", repo.AccountsByID[account.ID].GetGrokRefreshToken())
	require.Equal(t, 1, cache.deleteCalls)
	require.NoError(t, cache.deleteCtxErr)
	require.Equal(t, 1, invalidator.calls, "the pre-rotation access-token cache must be invalidated after committed CAS")
	require.NoError(t, invalidator.ctxErr)
	require.NotNil(t, invalidator.lastAccount)
	require.Equal(t, "provider-refresh", invalidator.lastAccount.GetGrokRefreshToken())
	require.Equal(t, domain.StatusDisabled, invalidator.lastAccount.Status)
	require.Equal(t, 1, scheduler.setAccountCalls)
	require.NoError(t, scheduler.ctxErr)
	require.NotNil(t, scheduler.lastAccount)
	require.Equal(t, domain.StatusDisabled, scheduler.lastAccount.Status)
	require.False(t, scheduler.lastAccount.Schedulable)
	require.NotNil(t, scheduler.lastAccount.RateLimitResetAt)
}

func TestTokenRefreshService_PersistedSuccessCrossingAttemptDeadlineStaysSuccessful(t *testing.T) {
	account := &domain.Account{
		ID:          113,
		Platform:    domain.PlatformGrok,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Credentials: map[string]any{
			"access_token":  "attempted-access",
			"refresh_token": "attempted-refresh",
		},
	}
	repo := &testutil.TokenRefreshAccountRepo{
		SnapshotReads:    true,
		DurableReadDelay: 30 * time.Millisecond,
	}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	scheduler := &tokenRefreshSchedulerCache{}
	svc := &TokenRefreshService{
		accountRepo:            repo,
		refreshAPI:             tokenrefresh.NewOAuthRefreshAPI(repo, nil),
		refreshPolicy:          DefaultBackgroundRefreshPolicy(),
		cfg:                    &config.TokenRefreshConfig{MaxRetries: 1, ProviderFailureThreshold: 1},
		schedulerCache:         scheduler,
		attemptTimeoutOverride: 10 * time.Millisecond,
	}
	refresher := &tokenRefresherStub{credentials: map[string]any{
		"access_token":  "provider-access",
		"refresh_token": "provider-refresh",
	}}
	state := &TokenRefreshProviderState{
		service:  svc,
		rateGate: newTokenRefreshRateGate(10000),
		poolGate: newTokenRefreshConcurrencyGate(1),
	}

	err := svc.RefreshWithRetryWithRateGate(context.Background(), account, refresher, refresher, time.Hour, state)
	state.recordResult(err)

	require.NoError(t, err)
	require.Equal(t, 1, refresher.calls, "durably persisted success must not retry after only the internal attempt deadline elapsed")
	require.Equal(t, 1, repo.ConditionalSuccessCalls)
	require.Zero(t, repo.ConditionalTempCalls)
	require.Zero(t, repo.SetTempUnschedCalls)
	require.False(t, state.isTripped(), "a durable success must not count toward the provider breaker")
	require.Equal(t, "provider-refresh", repo.AccountsByID[account.ID].GetGrokRefreshToken())
	require.Equal(t, 1, scheduler.setAccountCalls)
}

func TestTokenRefreshService_OpenAIRotationSurvivesAttemptDeadline(t *testing.T) {
	for _, unified := range []bool{false, true} {
		name := "fallback"
		if unified {
			name = "unified"
		}
		t.Run(name, func(t *testing.T) {
			account := openAIRefreshTestAccount()
			repo := &testutil.TokenRefreshAccountRepo{SnapshotReads: true, RespectReadContext: true}
			repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
			invalidator := &tokenCacheInvalidatorStub{}
			svc := &TokenRefreshService{
				accountRepo:            repo,
				cfg:                    &config.TokenRefreshConfig{MaxRetries: 3},
				refreshPolicy:          DefaultBackgroundRefreshPolicy(),
				cacheInvalidator:       invalidator,
				attemptTimeoutOverride: 10 * time.Millisecond,
			}
			if unified {
				svc.refreshAPI = tokenrefresh.NewOAuthRefreshAPI(repo, nil)
			}
			executor := &refreshAPIExecutorStub{
				needsRefresh:     true,
				credentials:      map[string]any{"access_token": "rotated-access", "refresh_token": "rotated-refresh"},
				onRefreshContext: func(ctx context.Context) { <-ctx.Done() },
			}

			err := svc.RefreshWithRetry(context.Background(), account, executor, executor, time.Hour)

			require.NoError(t, err)
			require.Equal(t, 1, executor.refreshCalls, "received rotation must not be retried after the attempt deadline")
			require.Equal(t, 1, repo.OpenAISuccessCASCalls)
			require.NoError(t, repo.OpenAIPersistCtxErr)
			require.False(t, repo.OpenAIPersistDeadline.IsZero())
			require.LessOrEqual(t, time.Until(repo.OpenAIPersistDeadline), 10*time.Second)
			require.Equal(t, "rotated-refresh", repo.AccountsByID[account.ID].GetOpenAIRefreshToken())
			require.Equal(t, 1, invalidator.calls)
			require.NoError(t, invalidator.ctxErr)
			require.Zero(t, repo.SetErrorCalls)
			require.Zero(t, repo.SetTempUnschedCalls)
		})
	}
}

func TestTokenRefreshService_OpenAIPersistenceFailureDoesNotRetryUpstream(t *testing.T) {
	for _, unified := range []bool{false, true} {
		for _, expireAttempt := range []bool{false, true} {
			name := fmt.Sprintf("unified=%t/expired=%t", unified, expireAttempt)
			t.Run(name, func(t *testing.T) {
				account := openAIRefreshTestAccount()
				repo := &testutil.TokenRefreshAccountRepo{SnapshotReads: true, RespectReadContext: true, ConditionalSuccessErr: errors.New("database unavailable")}
				repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
				svc := &TokenRefreshService{
					accountRepo:            repo,
					cfg:                    &config.TokenRefreshConfig{MaxRetries: 3},
					refreshPolicy:          DefaultBackgroundRefreshPolicy(),
					attemptTimeoutOverride: 10 * time.Millisecond,
				}
				if unified {
					svc.refreshAPI = tokenrefresh.NewOAuthRefreshAPI(repo, nil)
				}
				executor := &refreshAPIExecutorStub{
					needsRefresh: true,
					credentials:  map[string]any{"access_token": "rotated-access", "refresh_token": "rotated-refresh"},
				}
				if expireAttempt {
					executor.onRefreshContext = func(ctx context.Context) { <-ctx.Done() }
				}

				err := svc.RefreshWithRetry(context.Background(), account, executor, executor, time.Hour)

				var containment *tokenrefresh.ProviderCycleContainmentRefreshError
				require.ErrorAs(t, err, &containment)
				require.Equal(t, 1, executor.refreshCalls, "a failed save must not reuse the consumed refresh token")
				require.Equal(t, 1, repo.OpenAISuccessCASCalls)
				require.NoError(t, repo.OpenAIPersistCtxErr)
				require.Equal(t, "old-refresh", account.GetOpenAIRefreshToken())
				require.Zero(t, repo.SetErrorCalls)
				require.Zero(t, repo.SetTempUnschedCalls)
			})
		}
	}
}

func TestTokenRefreshService_OpenAIParentCancellationStillPersists(t *testing.T) {
	for _, unified := range []bool{false, true} {
		t.Run(fmt.Sprintf("unified=%t", unified), func(t *testing.T) {
			account := openAIRefreshTestAccount()
			repo := &testutil.TokenRefreshAccountRepo{SnapshotReads: true, RespectReadContext: true}
			repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
			invalidator := &tokenCacheInvalidatorStub{}
			svc := &TokenRefreshService{
				accountRepo: repo, cfg: &config.TokenRefreshConfig{MaxRetries: 3},
				refreshPolicy: DefaultBackgroundRefreshPolicy(), cacheInvalidator: invalidator,
			}
			if unified {
				svc.refreshAPI = tokenrefresh.NewOAuthRefreshAPI(repo, nil)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			executor := &refreshAPIExecutorStub{
				needsRefresh: true, onRefresh: cancel,
				credentials: map[string]any{"access_token": "rotated-access", "refresh_token": "rotated-refresh"},
			}

			err := svc.RefreshWithRetry(ctx, account, executor, executor, time.Hour)

			require.ErrorIs(t, err, context.Canceled)
			require.Equal(t, 1, executor.refreshCalls)
			require.Equal(t, 1, repo.OpenAISuccessCASCalls)
			require.NoError(t, repo.OpenAIPersistCtxErr)
			require.Equal(t, "rotated-refresh", repo.AccountsByID[account.ID].GetOpenAIRefreshToken())
			require.Equal(t, 1, invalidator.calls)
			require.NoError(t, invalidator.ctxErr)
		})
	}
}

func TestPathA_ParentCancellationAfterPersistStillSynchronizesCacheState(t *testing.T) {
	account := &domain.Account{
		ID:       109,
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeOAuth,
		Status:   domain.StatusActive,
	}
	ctx, cancel := context.WithCancel(context.Background())
	repo := &testutil.TokenRefreshAccountRepo{CancelOnUpdate: cancel}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	invalidator := &tokenCacheInvalidatorStub{}
	scheduler := &tokenRefreshSchedulerCache{}
	cache := &mockTokenCacheForRefreshAPI{lockResult: true}
	service, refresher := buildPathAService(repo, cache, invalidator)
	service.schedulerCache = scheduler

	err := service.RefreshWithRetry(ctx, account, refresher, refresher, time.Hour)

	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, 1, repo.UpdateCredentialsCalls, "credentials were durably persisted before cancellation")
	require.Equal(t, 1, invalidator.calls)
	require.NoError(t, invalidator.ctxErr, "post-persist invalidation must use bounded cleanup context")
	require.Equal(t, 1, scheduler.setAccountCalls)
	require.NoError(t, scheduler.ctxErr, "scheduler sync must use bounded cleanup context")
}

// TestPathA_LockHeld 锁被其他 worker 持有 → 返回 errRefreshSkipped
func TestPathA_LockHeld(t *testing.T) {
	account := &domain.Account{
		ID:       101,
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeOAuth,
		Status:   domain.StatusActive,
	}
	repo := &testutil.TokenRefreshAccountRepo{}
	invalidator := &tokenCacheInvalidatorStub{}
	cache := &mockTokenCacheForRefreshAPI{lockResult: false} // 锁获取失败（被占）

	service, refresher := buildPathAService(repo, cache, invalidator)

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.ErrorIs(t, err, ErrRefreshSkipped)
	require.Equal(t, 0, repo.UpdateCalls)  // 不应更新 DB
	require.Equal(t, 0, invalidator.calls) // 不应触发缓存失效
}

// TestPathA_AlreadyRefreshed 二次检查发现已被其他路径刷新 → 返回 errRefreshSkipped
func TestPathA_AlreadyRefreshed(t *testing.T) {
	// NeedsRefresh 返回 false → RefreshIfNeeded 返回 {Refreshed: false}
	account := &domain.Account{
		ID:       102,
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeOAuth,
		Status:   domain.StatusActive,
	}
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	invalidator := &tokenCacheInvalidatorStub{}
	cache := &mockTokenCacheForRefreshAPI{lockResult: true}

	service, _ := buildPathAService(repo, cache, invalidator)

	// 使用一个 NeedsRefresh 返回 false 的 stub
	noRefreshNeeded := &tokenRefresherStub{
		credentials: map[string]any{"access_token": "token"},
	}
	// 覆盖 NeedsRefresh 行为 — 我们需要一个新的 stub 类型
	alwaysFreshStub := &alwaysFreshRefresherStub{}

	err := service.RefreshWithRetry(context.Background(), account, noRefreshNeeded, alwaysFreshStub, time.Hour)
	require.ErrorIs(t, err, ErrRefreshSkipped)
	require.Equal(t, 0, repo.UpdateCalls)
	require.Equal(t, 0, invalidator.calls)
}

// alwaysFreshRefresherStub 二次检查时认为不需要刷新（模拟已被其他路径刷新）
type alwaysFreshRefresherStub struct{}

func (r *alwaysFreshRefresherStub) CanRefresh(_ *domain.Account) bool { return true }

func (r *alwaysFreshRefresherStub) NeedsRefresh(_ *domain.Account, _ time.Duration) bool {
	return false
}

func (r *alwaysFreshRefresherStub) Refresh(_ context.Context, _ *domain.Account) (map[string]any, error) {
	return nil, errors.New("should not be called")
}

func (r *alwaysFreshRefresherStub) CacheKey(account *domain.Account) string {
	return "test:fresh:" + account.Platform
}

// TestPathA_NonRetryableError 统一 API 路径返回不可重试错误 → SetError
func TestPathA_NonRetryableError(t *testing.T) {
	account := &domain.Account{
		ID:       103,
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeOAuth,
		Status:   domain.StatusActive,
	}
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	invalidator := &tokenCacheInvalidatorStub{}
	cache := &mockTokenCacheForRefreshAPI{lockResult: true}

	service, _ := buildPathAService(repo, cache, invalidator)

	refresher := &tokenRefresherStub{
		err: errors.New("invalid_grant: token revoked"),
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.Error(t, err)
	require.Equal(t, 1, repo.SetErrorCalls) // 应标记 error 状态
	require.Equal(t, 0, repo.UpdateCalls)   // 不应更新 credentials
	require.Equal(t, 1, invalidator.calls)  // 永久凭证失败后必须失效旧 token 缓存
}

// TestPathA_RetryableErrorExhausted 统一 API 路径可重试错误耗尽 → 不标记 error
func TestPathA_RetryableErrorExhausted(t *testing.T) {
	account := &domain.Account{
		ID:       104,
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeOAuth,
		Status:   domain.StatusActive,
	}
	repo := &testutil.TokenRefreshAccountRepo{}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	invalidator := &tokenCacheInvalidatorStub{}
	cache := &mockTokenCacheForRefreshAPI{lockResult: true}

	cfg := &config.Config{
		TokenRefresh: config.TokenRefreshConfig{
			MaxRetries:          2,
			RetryBackoffSeconds: 0,
		},
	}
	service := NewTokenRefreshService(repo, nil, nil, nil, nil, invalidator, nil, cfg, nil)
	refreshAPI := tokenrefresh.NewOAuthRefreshAPI(repo, cache)
	service.SetRefreshAPI(refreshAPI)

	refresher := &tokenRefresherStub{
		err: errors.New("network timeout"),
	}

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.Error(t, err)
	require.Equal(t, 0, repo.SetErrorCalls) // 可重试错误不标记 error
	require.Equal(t, 0, repo.UpdateCalls)   // 刷新失败不应更新
	require.Equal(t, 0, invalidator.calls)  // 不应触发缓存失效
}

func TestPathA_GrokPermanentFailureCASLetsConcurrentAccountRepairWin(t *testing.T) {
	tests := []struct {
		name      string
		configure func(*testutil.TokenRefreshAccountRepo)
		assert    func(*testing.T, *domain.Account)
	}{
		{
			name: "credential reauthorization",
			configure: func(repo *testutil.TokenRefreshAccountRepo) {
				repo.ReauthorizeOnErrorCAS = true
			},
			assert: func(t *testing.T, account *domain.Account) {
				require.Equal(t, "fresh-refresh", account.GetGrokRefreshToken())
			},
		},
		{
			name: "proxy repair",
			configure: func(repo *testutil.TokenRefreshAccountRepo) {
				repo.RepairProxyOnErrorCAS = true
			},
			assert: func(t *testing.T, account *domain.Account) {
				require.NotNil(t, account.ProxyID)
				require.Equal(t, int64(902), *account.ProxyID)
				require.Equal(t, "attempted-refresh", account.GetGrokRefreshToken(),
					"proxy-only repair must prove the proxy fingerprint independently of credentials")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proxyID := int64(901)
			account := &domain.Account{
				ID:          120,
				Platform:    domain.PlatformGrok,
				Type:        domain.AccountTypeOAuth,
				Status:      domain.StatusActive,
				Schedulable: true,
				ProxyID:     &proxyID,
				Credentials: map[string]any{
					"access_token":   "attempted-access",
					"refresh_token":  "attempted-refresh",
					"_token_version": int64(1),
				},
			}
			repo := &testutil.TokenRefreshAccountRepo{}
			repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
			tt.configure(repo)
			invalidator := &tokenCacheInvalidatorStub{}
			cache := &mockTokenCacheForRefreshAPI{lockResult: true}
			service, _ := buildPathAService(repo, cache, invalidator)
			blocker := &tokenRefreshRuntimeBlocker{}
			service.SetAccountRuntimeBlocker(blocker)
			refresher := &tokenRefresherStub{err: errors.New("invalid_grant: revoked")}

			err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)

			require.ErrorIs(t, err, ErrRefreshSkipped)
			require.Equal(t, 1, repo.ConditionalErrorCalls)
			require.Zero(t, repo.SetErrorCalls)
			require.Zero(t, blocker.blockCalls)
			require.Zero(t, invalidator.calls, "a stale permanent failure must not invalidate newly repaired credentials")
			require.Equal(t, domain.StatusActive, account.Status)
			require.True(t, account.Schedulable)
			tt.assert(t, account)
		})
	}
}

func TestPathA_GrokTransientFailureCASLetsConcurrentAccountRepairWin(t *testing.T) {
	tests := []struct {
		name      string
		configure func(*testutil.TokenRefreshAccountRepo)
		assert    func(*testing.T, *domain.Account)
	}{
		{
			name: "credential reauthorization",
			configure: func(repo *testutil.TokenRefreshAccountRepo) {
				repo.ReauthorizeOnTempCAS = true
			},
			assert: func(t *testing.T, account *domain.Account) {
				require.Equal(t, "fresh-refresh", account.GetGrokRefreshToken())
			},
		},
		{
			name: "proxy repair",
			configure: func(repo *testutil.TokenRefreshAccountRepo) {
				repo.RepairProxyOnTempCAS = true
			},
			assert: func(t *testing.T, account *domain.Account) {
				require.NotNil(t, account.ProxyID)
				require.Equal(t, int64(902), *account.ProxyID)
				require.Equal(t, "attempted-refresh", account.GetGrokRefreshToken(),
					"proxy-only repair must prove the proxy fingerprint independently of credentials")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proxyID := int64(901)
			account := &domain.Account{
				ID:          121,
				Platform:    domain.PlatformGrok,
				Type:        domain.AccountTypeOAuth,
				Status:      domain.StatusActive,
				Schedulable: true,
				ProxyID:     &proxyID,
				Credentials: map[string]any{
					"access_token":   "attempted-access",
					"refresh_token":  "attempted-refresh",
					"_token_version": int64(1),
				},
			}
			repo := &testutil.TokenRefreshAccountRepo{}
			repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
			tt.configure(repo)
			invalidator := &tokenCacheInvalidatorStub{}
			cache := &mockTokenCacheForRefreshAPI{lockResult: true}
			service, _ := buildPathAService(repo, cache, invalidator)
			blocker := &tokenRefreshRuntimeBlocker{}
			service.SetAccountRuntimeBlocker(blocker)
			refresher := &tokenRefresherStub{err: errors.New("temporary provider timeout")}

			err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)

			require.ErrorIs(t, err, ErrRefreshSkipped)
			require.Equal(t, 1, repo.ConditionalTempCalls)
			require.Zero(t, repo.SetTempUnschedCalls)
			require.Zero(t, blocker.blockCalls)
			require.Equal(t, domain.StatusActive, account.Status)
			require.True(t, account.Schedulable)
			require.Nil(t, account.TempUnschedulableUntil)
			tt.assert(t, account)
		})
	}
}

func TestTokenRefreshService_GrokMissingConditionalMutationContractContainsProviderCycle(t *testing.T) {
	tests := []struct {
		name       string
		refreshErr error
	}{
		{name: "permanent failure", refreshErr: errors.New("invalid_grant: revoked")},
		{name: "transient failure", refreshErr: errors.New("temporary provider timeout")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &TokenRefreshService{
				accountRepo:   &testutil.MockAccountRepoForGemini{},
				refreshPolicy: DefaultBackgroundRefreshPolicy(),
				cfg:           &config.TokenRefreshConfig{MaxRetries: 1},
			}
			account := &domain.Account{
				ID:          122,
				Platform:    domain.PlatformGrok,
				Type:        domain.AccountTypeOAuth,
				Status:      domain.StatusActive,
				Schedulable: true,
				Credentials: map[string]any{"refresh_token": "attempted"},
			}
			refresher := &tokenRefresherStub{err: tt.refreshErr}

			err := svc.RefreshWithRetry(context.Background(), account, refresher, nil, time.Hour)

			var providerErr *tokenrefresh.ProviderConfigurationRefreshError
			require.ErrorAs(t, err, &providerErr)
			state := &TokenRefreshProviderState{service: svc}
			state.recordResult(err)
			require.True(t, state.isTripped(), "a missing safety contract must stop the provider cycle")
			require.Equal(t, domain.StatusActive, account.Status)
			require.True(t, account.Schedulable)
		})
	}
}

func TestTokenRefreshService_GrokConditionalMutationErrorsContainProviderCycle(t *testing.T) {
	tests := []struct {
		name             string
		upstreamErr      error
		configureRepo    func(*testutil.TokenRefreshAccountRepo, error)
		expectedCASCalls func(*testutil.TokenRefreshAccountRepo) int
	}{
		{
			name:        "permanent failure",
			upstreamErr: errors.New("invalid_grant: revoked"),
			configureRepo: func(repo *testutil.TokenRefreshAccountRepo, casErr error) {
				repo.ConditionalErrorErr = casErr
			},
			expectedCASCalls: func(repo *testutil.TokenRefreshAccountRepo) int { return repo.ConditionalErrorCalls },
		},
		{
			name:        "transient failure",
			upstreamErr: errors.New("temporary provider timeout"),
			configureRepo: func(repo *testutil.TokenRefreshAccountRepo, casErr error) {
				repo.ConditionalTempErr = casErr
			},
			expectedCASCalls: func(repo *testutil.TokenRefreshAccountRepo) int { return repo.ConditionalTempCalls },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			account := &domain.Account{
				ID:          123,
				Platform:    domain.PlatformGrok,
				Type:        domain.AccountTypeOAuth,
				Status:      domain.StatusActive,
				Schedulable: true,
				Credentials: map[string]any{"refresh_token": "attempted"},
			}
			casErr := errors.New("conditional account mutation unavailable")
			repo := &testutil.TokenRefreshAccountRepo{}
			repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
			tt.configureRepo(repo, casErr)
			invalidator := &tokenCacheInvalidatorStub{}
			blocker := &tokenRefreshRuntimeBlocker{}
			svc := &TokenRefreshService{
				accountRepo:      repo,
				refreshPolicy:    DefaultBackgroundRefreshPolicy(),
				cfg:              &config.TokenRefreshConfig{MaxRetries: 1},
				cacheInvalidator: invalidator,
			}
			svc.SetAccountRuntimeBlocker(blocker)
			refresher := &tokenRefresherStub{err: tt.upstreamErr}

			err := svc.RefreshWithRetry(context.Background(), account, refresher, nil, time.Hour)

			var containmentErr *tokenrefresh.ProviderCycleContainmentRefreshError
			require.ErrorAs(t, err, &containmentErr)
			require.ErrorIs(t, err, casErr)
			require.NotErrorIs(t, err, tt.upstreamErr, "a CAS execution failure must replace the stale upstream classification")
			var permanentErr *accountPermanentRefreshError
			require.False(t, errors.As(err, &permanentErr))
			require.Equal(t, 1, tt.expectedCASCalls(repo))

			state := &TokenRefreshProviderState{service: svc}
			state.recordResult(err)
			require.True(t, state.isTripped(), "an unsafe mutation result must stop the provider cycle immediately")
			require.Zero(t, repo.SetErrorCalls)
			require.Zero(t, repo.SetTempUnschedCalls)
			require.Zero(t, blocker.blockCalls)
			require.Zero(t, invalidator.calls)
			require.Equal(t, domain.StatusActive, account.Status)
			require.True(t, account.Schedulable)
		})
	}
}

// TestPathA_DBUpdateFailed 统一 API 路径 DB 更新失败 → 返回 error，不执行 postRefreshActions
func TestPathA_DBUpdateFailed(t *testing.T) {
	account := &domain.Account{
		ID:       105,
		Platform: domain.PlatformGemini,
		Type:     domain.AccountTypeOAuth,
		Status:   domain.StatusActive,
	}
	repo := &testutil.TokenRefreshAccountRepo{UpdateErr: errors.New("db connection lost")}
	repo.AccountsByID = map[int64]*domain.Account{account.ID: account}
	invalidator := &tokenCacheInvalidatorStub{}
	cache := &mockTokenCacheForRefreshAPI{lockResult: true}

	service, refresher := buildPathAService(repo, cache, invalidator)

	err := service.RefreshWithRetry(context.Background(), account, refresher, refresher, time.Hour)
	require.Error(t, err)
	require.ErrorIs(t, err, domain.ErrOAuthRefreshCredentialPersist)
	require.Equal(t, 1, repo.UpdateCalls)  // DB 更新被尝试
	require.Equal(t, 0, invalidator.calls) // DB 失败时不应触发缓存失效
}

type tokenRefresherStub struct {
	credentials map[string]any
	err         error
	calls       int
}

func (r *tokenRefresherStub) Refresh(ctx context.Context, account *domain.Account) (map[string]any, error) {
	r.calls++
	if r.err != nil {
		return nil, r.err
	}
	return r.credentials, nil
}

func (r *tokenRefresherStub) NeedsRefresh(account *domain.Account, refreshWindowDuration time.Duration) bool {
	return true
}

func (r *tokenRefresherStub) CanRefresh(account *domain.Account) bool {
	return true
}

func (r *tokenRefresherStub) CacheKey(account *domain.Account) string {
	return "test:stub:" + account.Platform
}
