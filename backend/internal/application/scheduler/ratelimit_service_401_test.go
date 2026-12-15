//go:build unit

package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestRateLimitService_HandleUpstreamError_OAuth401AutoDeletesWhenEnabled(t *testing.T) {
	repo := &testutil.RateLimitAccountRepoStub{DeleteIDs: []int64{901, 900}, DeleteApplied: true}
	invalidator := &testutil.TokenCacheInvalidatorRecorder{}
	runtimeCleaner := &testutil.Oauth401RuntimeCleanerRecorder{}
	svc := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	svc.SetSettingService(oauth401AutoDeleteSettingService(t, true))
	svc.SetTokenCacheInvalidator(invalidator)
	svc.SetAccountRuntimeBlocker(runtimeCleaner)
	svc.SetAccountRuntimeStateCleaner(runtimeCleaner)
	account := &domain.Account{
		ID:          900,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Credentials: map[string]any{"access_token": "expired", "refresh_token": "rt-900", "_token_version": float64(7)},
	}

	shouldDisable := svc.HandleUpstreamError(context.Background(), account, http.StatusUnauthorized, http.Header{}, []byte(`{"error":{"message":"unauthorized"}}`))

	require.True(t, shouldDisable)
	require.Equal(t, 1, repo.DeleteCalls)
	require.Equal(t, account.Credentials, repo.DeleteExpected)
	require.Zero(t, repo.SetErrorCalls)
	require.Zero(t, repo.TempCalls)
	require.Len(t, invalidator.Accounts, 1)
	require.Equal(t, []int64{901, 900}, runtimeCleaner.DeletedIDs)
	require.False(t, account.Schedulable)
	require.Equal(t, domain.StatusError, account.Status)
}

func TestOpenAIWorkspaceIPDenialNeverDeletesOrDisablesCredentials(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		repo := &testutil.RateLimitAccountRepoStub{DeleteIDs: []int64{900}, DeleteApplied: true}
		invalidator := &testutil.TokenCacheInvalidatorRecorder{}
		svc := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
		svc.SetSettingService(oauth401AutoDeleteSettingService(t, enabled))
		svc.SetTokenCacheInvalidator(invalidator)
		account := &domain.Account{ID: 900, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true}
		body := []byte(`{"error":{"code":"workspace_ip_not_authorized","message":"access denied"}}`)
		ctx := WithOAuth401CleanupAttemptState(t.Context())
		require.False(t, svc.TryAutoDeleteOAuthAccountOnAuthError(ctx, account, 401, body))
		require.False(t, svc.HandleUpstreamError(ctx, account, 401, nil, body))
		require.Zero(t, repo.DeleteCalls)
		require.Zero(t, repo.TempCalls)
		require.Zero(t, repo.SetErrorCalls)
		require.Empty(t, invalidator.Accounts)
		require.True(t, account.Schedulable)
		if enabled {
			require.True(t, svc.TryAutoDeleteOAuthAccountOnAuthError(ctx, account, 401, []byte(`{"error":{"code":"token_revoked"}}`)))
			require.Equal(t, 1, repo.DeleteCalls)
		}
	}
}

func TestRateLimitService_HandleUpstreamError_OAuth401AutoDeleteDefaultsOff(t *testing.T) {
	repo := &testutil.RateLimitAccountRepoStub{DeleteIDs: []int64{905}, DeleteApplied: true}
	svc := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	svc.SetSettingService(oauth401AutoDeleteSettingService(t, false))
	account := &domain.Account{ID: 905, Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true, Credentials: map[string]any{"refresh_token": "rt-905"}}

	shouldDisable := svc.HandleUpstreamError(context.Background(), account, http.StatusUnauthorized, http.Header{}, []byte("unauthorized"))

	require.True(t, shouldDisable)
	require.Zero(t, repo.DeleteCalls)
	require.Equal(t, 1, repo.TempCalls, "the default-off policy must preserve existing OAuth recovery behavior")
}

func TestRateLimitService_HandleUpstreamError_OAuth401AutoDeleteExcludesNonOAuthAccounts(t *testing.T) {
	tests := []struct {
		name        string
		accountType string
		credentials map[string]any
	}{
		{
			name:        "api_key",
			accountType: domain.AccountTypeAPIKey,
			credentials: map[string]any{"api_key": "sk-test"},
		},
		{
			name:        "setup_token",
			accountType: domain.AccountTypeSetupToken,
			credentials: map[string]any{"setup_token": "setup-test"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &testutil.RateLimitAccountRepoStub{DeleteIDs: []int64{906}, DeleteApplied: true}
			svc := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
			svc.SetSettingService(oauth401AutoDeleteSettingService(t, true))
			account := &domain.Account{
				ID:          906,
				Platform:    domain.PlatformOpenAI,
				Type:        tt.accountType,
				Status:      domain.StatusActive,
				Schedulable: true,
				Credentials: tt.credentials,
			}

			shouldDisable := svc.HandleUpstreamError(context.Background(), account, http.StatusUnauthorized, http.Header{}, []byte("unauthorized"))

			require.True(t, shouldDisable)
			require.Zero(t, repo.DeleteCalls, "only direct type=oauth accounts may be auto-deleted")
			require.Equal(t, 1, repo.SetErrorCalls, "excluded account types must retain existing 401 handling")
		})
	}
}

func TestRateLimitService_HandleUpstreamError_OAuth401AutoDeleteCASMissPreservesReauthorizedAccount(t *testing.T) {
	repo := &testutil.RateLimitAccountRepoStub{DeleteApplied: false}
	svc := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	svc.SetSettingService(oauth401AutoDeleteSettingService(t, true))
	account := &domain.Account{ID: 902, Platform: domain.PlatformGemini, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true, Credentials: map[string]any{"refresh_token": "stale"}}

	shouldDisable := svc.HandleUpstreamError(context.Background(), account, http.StatusUnauthorized, http.Header{}, []byte("unauthorized"))

	require.True(t, shouldDisable, "the stale request must fail over")
	require.Equal(t, 1, repo.DeleteCalls)
	require.Zero(t, repo.SetErrorCalls)
	require.Zero(t, repo.TempCalls)
	require.True(t, account.Schedulable, "the concurrently reauthorized account must remain available")
}

func TestRateLimitService_HandleUpstreamError_OAuth401AutoDeletePrecedesBodyClassification(t *testing.T) {
	repo := &testutil.InsufficientBalanceAccountRepoStub{}
	repo.DeleteIDs = []int64{907}
	repo.DeleteApplied = true
	svc := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	svc.SetSettingService(oauth401AutoDeleteSettingService(t, true))
	account := &domain.Account{
		ID:          907,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Credentials: map[string]any{"refresh_token": "rt-907"},
		Extra:       map[string]any{domain.AutoDisableOnUpstreamInsufficientBalanceExtraKey: true},
	}

	shouldDisable := svc.HandleUpstreamError(
		context.Background(),
		account,
		http.StatusUnauthorized,
		http.Header{},
		[]byte(`{"error":{"type":"billing_error","message":"insufficient balance"}}`),
	)

	require.True(t, shouldDisable)
	require.Equal(t, 1, repo.DeleteCalls)
	require.Zero(t, repo.SetSchedulableCalls, "HTTP 401 policy must take precedence over response-body classification")
}

func TestRateLimitService_HandleUpstreamError_OAuth401AutoDeleteFailureFallsBackToCooldown(t *testing.T) {
	repo := &testutil.RateLimitAccountRepoStub{DeleteErr: errors.New("delete unavailable")}
	svc := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	svc.SetSettingService(oauth401AutoDeleteSettingService(t, true))
	account := &domain.Account{ID: 903, Platform: domain.PlatformAntigravity, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true, Credentials: map[string]any{"refresh_token": "rt-903"}}

	shouldDisable := svc.HandleUpstreamError(context.Background(), account, http.StatusUnauthorized, http.Header{}, []byte("unauthorized"))

	require.True(t, shouldDisable)
	require.Equal(t, 1, repo.DeleteCalls)
	require.Equal(t, 1, repo.TempCalls, "a failed delete must retain the existing containment policy")
	require.Zero(t, repo.SetErrorCalls)
}

type openAI403CounterCacheStub struct {
	counts     []int64
	resetCalls []int64
	increments int
	err        error
}

func (s *openAI403CounterCacheStub) IncrementOpenAI403Count(_ context.Context, _ int64, _ int) (int64, error) {
	s.increments++
	if s.err != nil {
		return 0, s.err
	}
	if len(s.counts) == 0 {
		return 1, nil
	}
	count := s.counts[0]
	s.counts = s.counts[1:]
	return count, nil
}

func (s *openAI403CounterCacheStub) ResetOpenAI403Count(_ context.Context, accountID int64) error {
	s.resetCalls = append(s.resetCalls, accountID)
	return nil
}

func TestRateLimitService_HandleUpstreamError_OAuth401SetsTempUnschedulable(t *testing.T) {
	t.Run("gemini", func(t *testing.T) {
		repo := &testutil.RateLimitAccountRepoStub{}
		invalidator := &testutil.TokenCacheInvalidatorRecorder{}
		service := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
		service.SetTokenCacheInvalidator(invalidator)
		account := &domain.Account{
			ID:       100,
			Platform: domain.PlatformGemini,
			Type:     domain.AccountTypeOAuth,
			Credentials: map[string]any{
				"refresh_token":              "rt-100",
				"temp_unschedulable_enabled": true,
				"temp_unschedulable_rules": []any{
					map[string]any{
						"error_code":       401,
						"keywords":         []any{"unauthorized"},
						"duration_minutes": 30,
						"description":      "custom rule",
					},
				},
			},
		}

		shouldDisable := service.HandleUpstreamError(context.Background(), account, 401, http.Header{}, []byte("unauthorized"))

		require.True(t, shouldDisable)
		require.Equal(t, 0, repo.SetErrorCalls)
		require.Equal(t, 1, repo.TempCalls)
		require.Len(t, invalidator.Accounts, 1)
	})

	t.Run("antigravity_401_sets_temp_unschedulable", func(t *testing.T) {
		repo := &testutil.RateLimitAccountRepoStub{}
		invalidator := &testutil.TokenCacheInvalidatorRecorder{}
		service := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
		service.SetTokenCacheInvalidator(invalidator)
		account := &domain.Account{
			ID:       100,
			Platform: domain.PlatformAntigravity,
			Type:     domain.AccountTypeOAuth,
			Status:   domain.StatusActive,
			Credentials: map[string]any{
				"access_token":  "expired-at",
				"refresh_token": "rt-100",
			},
		}

		shouldDisable := service.HandleUpstreamError(context.Background(), account, 401, http.Header{}, []byte("unauthorized"))

		require.True(t, shouldDisable)
		require.Equal(t, 0, repo.SetErrorCalls, "Antigravity OAuth 401 must keep status=active so refresh worker can recover it")
		require.Equal(t, 1, repo.TempCalls)
		require.Equal(t, int64(100), repo.LastTempID)
		require.Contains(t, repo.LastTempReason, "invalid or expired credentials")
		require.Equal(t, 1, repo.UpdateExtraCalls)
		require.Equal(t, true, repo.LastExtraUpdates[gatewayprotocol.AntigravityForceTokenRefreshExtraKey])
		require.Equal(t, "401_invalid", repo.LastExtraUpdates[gatewayprotocol.AntigravityForceTokenRefreshReasonExtraKey])
		require.Equal(t, true, account.Extra[gatewayprotocol.AntigravityForceTokenRefreshExtraKey])
		require.Len(t, invalidator.Accounts, 1)
		require.Equal(t, int64(100), invalidator.Accounts[0].ID)
	})
}

// TestRateLimitService_HandleUpstreamError_SparkShadow401RedirectsToParent 外审第9轮:影子无独立凭据,
// 401(母账号 token 问题)必须重定向到凭据 owner(母账号)——母账号 temp-unschedulable + token cache 失效,
// 影子不得被永久禁用(否则母账号可恢复的 token 问题会把影子永久打死)。
func TestRateLimitService_HandleUpstreamError_SparkShadow401RedirectsToParent(t *testing.T) {
	repo := &testutil.RateLimitAccountRepoStub{}
	repo.AccountsByID = map[int64]*domain.Account{}
	invalidator := &testutil.TokenCacheInvalidatorRecorder{}
	service := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	service.SetTokenCacheInvalidator(invalidator)
	service.SetSettingService(oauth401AutoDeleteSettingService(t, true))

	const parentID = int64(500)
	mother := &domain.Account{
		ID:          parentID,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Credentials: map[string]any{"refresh_token": "rt-mother"},
	}
	repo.AccountsByID[parentID] = mother

	shadowParent := parentID
	shadow := &domain.Account{
		ID:              501,
		Platform:        domain.PlatformOpenAI,
		Type:            domain.AccountTypeOAuth,
		ParentAccountID: &shadowParent,
		QuotaDimension:  domain.QuotaDimensionSpark,
		// 影子不持凭据:GetCredential("refresh_token") == ""
	}

	shouldDisable := service.HandleUpstreamError(context.Background(), shadow, 401, http.Header{}, []byte("unauthorized"))

	require.True(t, shouldDisable)
	require.Equal(t, 0, repo.SetErrorCalls, "spark shadow must not be permanently disabled on a parent-token 401")
	require.Equal(t, 1, repo.TempCalls)
	require.Equal(t, parentID, repo.LastTempID, "temp-unschedulable must target the credential owner (parent)")
	require.Len(t, invalidator.Accounts, 1)
	require.Equal(t, parentID, invalidator.Accounts[0].ID, "token cache invalidation must target the parent")
	require.Zero(t, repo.DeleteCalls, "a shadow 401 cannot prove which parent credential version was used")
}

// TestRateLimitService_HandleUpstreamError_OAuth401InvalidatorError
// OpenAI OAuth 401 缓存失效出错时仍走 temp_unschedulable。
// 注意：401 handler 不再回写 credentials(避免请求开始时的快照整列覆盖 DB
// 把另一个 worker 刚刷新出来的新 refresh_token 回滚为旧值),
// 因此 updateCredentialsCalls 应当为 0。
func TestRateLimitService_HandleUpstreamError_OAuth401InvalidatorError(t *testing.T) {
	repo := &testutil.RateLimitAccountRepoStub{}
	invalidator := &testutil.TokenCacheInvalidatorRecorder{Err: errors.New("boom")}
	service := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	service.SetTokenCacheInvalidator(invalidator)
	account := &domain.Account{
		ID:       101,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"refresh_token": "rt-101",
		},
	}

	shouldDisable := service.HandleUpstreamError(context.Background(), account, 401, http.Header{}, []byte("unauthorized"))

	require.True(t, shouldDisable)
	require.Equal(t, 0, repo.SetErrorCalls)
	require.Equal(t, 1, repo.TempCalls)
	require.Equal(t, 0, repo.UpdateCredentialsCalls)
	require.Len(t, invalidator.Accounts, 1)
}

func TestRateLimitService_HandleUpstreamError_NonOAuth401(t *testing.T) {
	repo := &testutil.RateLimitAccountRepoStub{}
	invalidator := &testutil.TokenCacheInvalidatorRecorder{}
	service := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	service.SetTokenCacheInvalidator(invalidator)
	account := &domain.Account{
		ID:       102,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
	}

	shouldDisable := service.HandleUpstreamError(context.Background(), account, 401, http.Header{}, []byte("unauthorized"))

	require.True(t, shouldDisable)
	require.Equal(t, 1, repo.SetErrorCalls)
	require.Empty(t, invalidator.Accounts)
}

// TestRateLimitService_HandleUpstreamError_OAuth401DoesNotOverwriteCredentials
// 回归测试:确保 401 handler 不再使用请求开始时的 account 快照写回 credentials。
// 原实现会通过 persistAccountCredentials → UpdateCredentials → SetCredentials
// 整列覆盖 credentials JSONB,在另一个 worker 刚刷新完 refresh_token 的窄窗口内
// 会把新 refresh_token 回滚为快照中的旧值,导致下一周期拿 invalid_grant 被错误 disable。
func TestRateLimitService_HandleUpstreamError_OAuth401DoesNotOverwriteCredentials(t *testing.T) {
	repo := &testutil.RateLimitAccountRepoStub{}
	service := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	account := &domain.Account{
		ID:       103,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"access_token":  "token",
			"refresh_token": "rt-103",
		},
	}

	shouldDisable := service.HandleUpstreamError(context.Background(), account, 401, http.Header{}, []byte("unauthorized"))

	require.True(t, shouldDisable)
	require.Equal(t, 0, repo.UpdateCredentialsCalls, "401 handler must not write credentials back from the request-start snapshot")
	require.Equal(t, 0, repo.UpdateExtraCalls, "OpenAI 401 must not set Antigravity force-refresh marker")
	require.Equal(t, 1, repo.TempCalls, "401 handler should still set temp-unschedulable cooldown")
	require.Nil(t, repo.LastCredentials, "no credentials should have been persisted")
}

// 缺少 refresh_token 的 OAuth 账号 401 应直接 SetError 永久禁用，
// 不再走 10 分钟冷却（冷却期内无人能刷新它，结束后还会被选中再 502 一次）。
func TestRateLimitService_HandleUpstreamError_OAuth401NoRefreshTokenSetsError(t *testing.T) {
	t.Run("openai_no_refresh_token", func(t *testing.T) {
		repo := &testutil.RateLimitAccountRepoStub{}
		invalidator := &testutil.TokenCacheInvalidatorRecorder{}
		service := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
		service.SetTokenCacheInvalidator(invalidator)
		account := &domain.Account{
			ID:       2881,
			Platform: domain.PlatformOpenAI,
			Type:     domain.AccountTypeOAuth,
			Credentials: map[string]any{
				"access_token": "expired-at",
				// no refresh_token
			},
		}

		shouldDisable := service.HandleUpstreamError(context.Background(), account, 401, http.Header{}, []byte("unauthorized"))

		require.True(t, shouldDisable)
		require.Equal(t, 1, repo.SetErrorCalls, "AT-only OAuth 401 must SetError")
		require.Equal(t, 0, repo.TempCalls, "AT-only OAuth 401 must NOT temp-unschedule")
		require.Equal(t, 0, repo.UpdateCredentialsCalls, "no point forcing expires_at when refresh is impossible")
		require.Contains(t, repo.LastErrorMsg, "refresh_token missing")
		require.Len(t, invalidator.Accounts, 1, "cache should still be invalidated")
	})

	t.Run("openai_blank_refresh_token_treated_as_missing", func(t *testing.T) {
		repo := &testutil.RateLimitAccountRepoStub{}
		service := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
		account := &domain.Account{
			ID:       2882,
			Platform: domain.PlatformOpenAI,
			Type:     domain.AccountTypeOAuth,
			Credentials: map[string]any{
				"access_token":  "expired-at",
				"refresh_token": "   ",
			},
		}

		shouldDisable := service.HandleUpstreamError(context.Background(), account, 401, http.Header{}, []byte("unauthorized"))

		require.True(t, shouldDisable)
		require.Equal(t, 1, repo.SetErrorCalls)
		require.Equal(t, 0, repo.TempCalls)
	})

	t.Run("antigravity_no_refresh_token_sets_error", func(t *testing.T) {
		repo := &testutil.RateLimitAccountRepoStub{}
		invalidator := &testutil.TokenCacheInvalidatorRecorder{}
		service := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
		service.SetTokenCacheInvalidator(invalidator)
		account := &domain.Account{
			ID:       2883,
			Platform: domain.PlatformAntigravity,
			Type:     domain.AccountTypeOAuth,
			Credentials: map[string]any{
				"access_token": "expired-at",
			},
		}

		shouldDisable := service.HandleUpstreamError(context.Background(), account, 401, http.Header{}, []byte("unauthorized"))

		require.True(t, shouldDisable)
		require.Equal(t, 1, repo.SetErrorCalls, "Antigravity OAuth without refresh_token cannot self-recover")
		require.Equal(t, 0, repo.TempCalls)
		require.Contains(t, repo.LastErrorMsg, "refresh_token missing")
		require.Len(t, invalidator.Accounts, 1)
	})
}

func oauth401AutoDeleteSettingService(t *testing.T, enabled bool) *appsettings.SettingService {
	t.Helper()
	repo := testutil.NewSettingRepositoryStub()
	payload, err := json.Marshal(domain.OAuth401CleanupSettings{Enabled: enabled})
	require.NoError(t, err)
	repo.Data[domain.SettingKeyOAuth401CleanupSettings] = string(payload)
	return appsettings.NewSettingService(repo, &config.Config{})
}
