//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

// TestUpdateAccountModelRateLimitInCache_UpdatesExtraAndCallsCache 测试模型限流后更新缓存
func TestUpdateAccountModelRateLimitInCache_UpdatesExtraAndCallsCache(t *testing.T) {
	cache := &stubSchedulerCache{}
	snapshotService := appscheduler.NewSchedulerSnapshotService(cache, nil, nil, nil, nil)
	svc := antigravityupstream.NewAntigravityGatewayService(nil, nil, snapshotService, nil, nil, nil, nil, nil)

	account := &domain.Account{
		ID:       100,
		Name:     "test-account",
		Platform: domain.PlatformAntigravity,
	}
	modelKey := "claude-sonnet-4-5"
	resetAt := time.Now().Add(30 * time.Second)

	svc.UpdateAccountModelRateLimitInCache(context.Background(), account, modelKey, resetAt)

	// 验证 Extra 字段被正确更新
	require.NotNil(t, account.Extra)
	limits, ok := account.Extra["model_rate_limits"].(map[string]any)
	require.True(t, ok)
	modelLimit, ok := limits[modelKey].(map[string]any)
	require.True(t, ok)
	require.NotEmpty(t, modelLimit["rate_limited_at"])
	require.NotEmpty(t, modelLimit["rate_limit_reset_at"])

	// 验证 cache.SetAccount 被调用
	require.Len(t, cache.setAccountCalls, 1)
	require.Equal(t, account.ID, cache.setAccountCalls[0].ID)
}

// TestUpdateAccountModelRateLimitInCache_PreservesExistingExtra 测试保留已有的 Extra 数据
func TestUpdateAccountModelRateLimitInCache_PreservesExistingExtra(t *testing.T) {
	cache := &stubSchedulerCache{}
	snapshotService := appscheduler.NewSchedulerSnapshotService(cache, nil, nil, nil, nil)
	svc := antigravityupstream.NewAntigravityGatewayService(nil, nil, snapshotService, nil, nil, nil, nil, nil)

	account := &domain.Account{
		ID:       200,
		Name:     "test-account",
		Platform: domain.PlatformAntigravity,
		Extra: map[string]any{
			"existing_key": "existing_value",
			"model_rate_limits": map[string]any{
				"gemini-3-flash": map[string]any{
					"rate_limited_at":     "2024-01-01T00:00:00Z",
					"rate_limit_reset_at": "2024-01-01T00:05:00Z",
				},
			},
		},
	}

	svc.UpdateAccountModelRateLimitInCache(context.Background(), account, "claude-sonnet-4-5", time.Now().Add(30*time.Second))

	// 验证已有数据被保留
	require.Equal(t, "existing_value", account.Extra["existing_key"])
	limits := account.Extra["model_rate_limits"].(map[string]any)
	require.NotNil(t, limits["gemini-3-flash"])
	require.NotNil(t, limits["claude-sonnet-4-5"])
}

// stubSchedulerCache 用于测试的 SchedulerCache 实现
type stubSchedulerCache struct {
	ports.SchedulerCache
	setAccountCalls []*domain.Account
	setAccountErr   error
}

func (s *stubSchedulerCache) SetAccount(ctx context.Context, account *domain.Account) error {
	s.setAccountCalls = append(s.setAccountCalls, account)
	return s.setAccountErr
}
