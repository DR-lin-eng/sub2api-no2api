//go:build unit

package billing

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"

	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestBillingCacheService_CheckRPM_OverrideTakesPrecedenceOverGroup(t *testing.T) {
	override := 2
	// user-group 计数: 1, 2, 3；user 计数: 默认返回 1（远小于 RPMLimit=100，不干扰）
	cache := &testutil.UserRPMCacheStub{UserGroupCounts: []int{1, 2, 3}}
	repo := &testutil.RpmOverrideRepoStub{Override: &override}
	svc := newBillingServiceForRPM(t, cache, repo)

	user := &domain.User{ID: 1, RPMLimit: 100} // 全局上限设高，不干扰 override 测试
	group := &domain.Group{ID: 10, RPMLimit: 100}

	require.NoError(t, svc.CheckRPM(context.Background(), user, group))
	require.NoError(t, svc.CheckRPM(context.Background(), user, group))
	require.ErrorIs(t, svc.CheckRPM(context.Background(), user, group), ErrGroupRPMExceeded)

	require.EqualValues(t, 3, atomic.LoadInt32(&cache.UserGroupCalls), "override 命中分支应走 user-group 计数")
	// 并行设计：前 2 次 override 未超→继续检查 user；第 3 次 override 超了→直接 return，不检查 user
	require.EqualValues(t, 2, atomic.LoadInt32(&cache.UserCalls), "override 超限前 user 计数器应被调用")
	require.EqualValues(t, 3, atomic.LoadInt32(&repo.Calls))
}

func TestBillingCacheService_CheckRPM_UserLimitIsGlobalHardCap(t *testing.T) {
	override := 100 // override 很高
	// user-group 计数: 默认返回 1（远小于 override）；user 计数: 1, 2, 3
	cache := &testutil.UserRPMCacheStub{UserCounts: []int{1, 2, 3}}
	repo := &testutil.RpmOverrideRepoStub{Override: &override}
	svc := newBillingServiceForRPM(t, cache, repo)

	user := &domain.User{ID: 1, RPMLimit: 2} // 全局硬上限=2，应覆盖 override=100
	group := &domain.Group{ID: 10, RPMLimit: 100}

	require.NoError(t, svc.CheckRPM(context.Background(), user, group))
	require.NoError(t, svc.CheckRPM(context.Background(), user, group))
	require.ErrorIs(t, svc.CheckRPM(context.Background(), user, group), ErrUserRPMExceeded, "user 全局硬上限应优先于 override")
}

func TestBillingCacheService_CheckRPM_OverrideZeroSkipsGroupButUserStillApplies(t *testing.T) {
	zero := 0
	// user 计数: 依次返回 1..6
	cache := &testutil.UserRPMCacheStub{UserCounts: []int{1, 2, 3, 4, 5, 6}}
	repo := &testutil.RpmOverrideRepoStub{Override: &zero}
	svc := newBillingServiceForRPM(t, cache, repo)

	user := &domain.User{ID: 1, RPMLimit: 5}
	group := &domain.Group{ID: 10, RPMLimit: 100}

	// override=0 跳过分组计数，但 user.RPMLimit=5 仍生效
	for i := 0; i < 5; i++ {
		require.NoError(t, svc.CheckRPM(context.Background(), user, group), "request %d should pass", i+1)
	}
	require.ErrorIs(t, svc.CheckRPM(context.Background(), user, group), ErrUserRPMExceeded,
		"override=0 跳过分组但 user 全局上限仍应生效")
	require.EqualValues(t, 0, atomic.LoadInt32(&cache.UserGroupCalls), "override=0 不应触发分组计数器")
	require.EqualValues(t, 6, atomic.LoadInt32(&cache.UserCalls), "user 计数器应被调用")
}

func TestBillingCacheService_CheckRPM_OverrideZeroAndUserZeroIsFullyUnlimited(t *testing.T) {
	zero := 0
	cache := &testutil.UserRPMCacheStub{}
	repo := &testutil.RpmOverrideRepoStub{Override: &zero}
	svc := newBillingServiceForRPM(t, cache, repo)

	user := &domain.User{ID: 1, RPMLimit: 0} // user 也不限
	group := &domain.Group{ID: 10, RPMLimit: 100}

	for i := 0; i < 50; i++ {
		require.NoError(t, svc.CheckRPM(context.Background(), user, group))
	}
	require.EqualValues(t, 0, atomic.LoadInt32(&cache.UserGroupCalls), "override=0 不触发分组计数")
	require.EqualValues(t, 0, atomic.LoadInt32(&cache.UserCalls), "user.RPMLimit=0 也不触发用户计数")
}

func TestBillingCacheService_CheckRPM_NilOverrideFallsThroughToGroup(t *testing.T) {
	// user-group 计数: 5, 6；user 计数: 默认 1（不干扰）
	cache := &testutil.UserRPMCacheStub{UserGroupCounts: []int{5, 6}}
	repo := &testutil.RpmOverrideRepoStub{Override: nil}
	svc := newBillingServiceForRPM(t, cache, repo)

	user := &domain.User{ID: 1, RPMLimit: 999} // 全局上限很高，group 先超
	group := &domain.Group{ID: 10, RPMLimit: 5}

	require.NoError(t, svc.CheckRPM(context.Background(), user, group))                      // ug=5, user=1, 都没超
	require.ErrorIs(t, svc.CheckRPM(context.Background(), user, group), ErrGroupRPMExceeded) // ug=6 > 5

	require.EqualValues(t, 2, atomic.LoadInt32(&cache.UserGroupCalls))
	// 并行模式：第 1 次 group 没超 → 继续检查 user；第 2 次 group 超了 → 直接 return，不检查 user
	require.EqualValues(t, 1, atomic.LoadInt32(&cache.UserCalls), "group 未超时 user 也应检查；group 超时直接返回")
}

func TestBillingCacheService_CheckRPM_OverrideLookupErrorFallsThroughToGroup(t *testing.T) {
	cache := &testutil.UserRPMCacheStub{UserGroupCounts: []int{3}}
	repo := &testutil.RpmOverrideRepoStub{Err: errors.New("db down")}
	svc := newBillingServiceForRPM(t, cache, repo)

	user := &domain.User{ID: 1, RPMLimit: 0}
	group := &domain.Group{ID: 10, RPMLimit: 10}

	// override 查询失败后应继续尝试 group 分支（不直接拒绝）
	require.NoError(t, svc.CheckRPM(context.Background(), user, group))
	require.EqualValues(t, 1, atomic.LoadInt32(&cache.UserGroupCalls))
	require.EqualValues(t, 1, atomic.LoadInt32(&repo.Calls))
}

func TestBillingCacheService_CheckRPM_UserLevelFallbackWhenGroupUnlimited(t *testing.T) {
	cache := &testutil.UserRPMCacheStub{UserCounts: []int{1, 2, 3}}
	repo := &testutil.RpmOverrideRepoStub{Override: nil}
	svc := newBillingServiceForRPM(t, cache, repo)

	user := &domain.User{ID: 1, RPMLimit: 2}
	group := &domain.Group{ID: 10, RPMLimit: 0} // 分组未设限

	require.NoError(t, svc.CheckRPM(context.Background(), user, group))
	require.NoError(t, svc.CheckRPM(context.Background(), user, group))
	require.ErrorIs(t, svc.CheckRPM(context.Background(), user, group), ErrUserRPMExceeded)

	require.EqualValues(t, 0, atomic.LoadInt32(&cache.UserGroupCalls), "group 未设限时不应 INCR user-group 键")
	require.EqualValues(t, 3, atomic.LoadInt32(&cache.UserCalls))
}

func TestBillingCacheService_CheckRPM_NoLimitsConfiguredIsNoop(t *testing.T) {
	cache := &testutil.UserRPMCacheStub{}
	repo := &testutil.RpmOverrideRepoStub{Override: nil}
	svc := newBillingServiceForRPM(t, cache, repo)

	user := &domain.User{ID: 1, RPMLimit: 0}
	group := &domain.Group{ID: 10, RPMLimit: 0}

	for i := 0; i < 10; i++ {
		require.NoError(t, svc.CheckRPM(context.Background(), user, group))
	}
	require.EqualValues(t, 0, atomic.LoadInt32(&cache.UserGroupCalls))
	require.EqualValues(t, 0, atomic.LoadInt32(&cache.UserCalls))
}

func TestBillingCacheService_CheckRPM_RedisErrorFailOpen(t *testing.T) {
	cache := &testutil.UserRPMCacheStub{UserGroupErr: errors.New("redis unavailable")}
	repo := &testutil.RpmOverrideRepoStub{Override: nil}
	svc := newBillingServiceForRPM(t, cache, repo)

	user := &domain.User{ID: 1, RPMLimit: 0}
	group := &domain.Group{ID: 10, RPMLimit: 5}

	// Redis 故障时应 fail-open，不拒绝请求
	require.NoError(t, svc.CheckRPM(context.Background(), user, group))
	require.EqualValues(t, 1, atomic.LoadInt32(&cache.UserGroupCalls))
}

func TestBillingCacheService_CheckRPM_NoGroupUsesUserOnly(t *testing.T) {
	cache := &testutil.UserRPMCacheStub{UserCounts: []int{1, 2, 3}}
	repo := &testutil.RpmOverrideRepoStub{}
	svc := newBillingServiceForRPM(t, cache, repo)

	user := &domain.User{ID: 1, RPMLimit: 2}

	// 无 group（纯用户级限流场景），不应查询 rpm_override。
	require.NoError(t, svc.CheckRPM(context.Background(), user, nil))
	require.NoError(t, svc.CheckRPM(context.Background(), user, nil))
	require.ErrorIs(t, svc.CheckRPM(context.Background(), user, nil), ErrUserRPMExceeded)

	require.EqualValues(t, 0, atomic.LoadInt32(&repo.Calls), "无 group 时不应查询 rpm_override")
	require.EqualValues(t, 3, atomic.LoadInt32(&cache.UserCalls))
}

func TestBillingCacheService_CheckRPM_NilUserIsNoop(t *testing.T) {
	cache := &testutil.UserRPMCacheStub{}
	repo := &testutil.RpmOverrideRepoStub{}
	svc := newBillingServiceForRPM(t, cache, repo)

	require.NoError(t, svc.CheckRPM(context.Background(), nil, &domain.Group{ID: 1, RPMLimit: 10}))
	require.EqualValues(t, 0, atomic.LoadInt32(&cache.UserGroupCalls))
	require.EqualValues(t, 0, atomic.LoadInt32(&cache.UserCalls))
	require.EqualValues(t, 0, atomic.LoadInt32(&repo.Calls))
}

func TestBillingCacheService_CheckRPM_SnapshotConfirmedNoOverrideSkipsLookup(t *testing.T) {
	cache := &testutil.UserRPMCacheStub{UserGroupCounts: []int{5, 6}}
	repo := &testutil.RpmOverrideRepoStub{Err: errors.New("must not be queried")}
	svc := newBillingServiceForRPM(t, cache, repo)

	user := &domain.User{ID: 1, UserGroupRPMOverrideGroupID: 10}
	group := &domain.Group{ID: 10, RPMLimit: 5}

	require.NoError(t, svc.CheckRPM(context.Background(), user, group))
	require.ErrorIs(t, svc.CheckRPM(context.Background(), user, group), ErrGroupRPMExceeded)
	require.EqualValues(t, 0, atomic.LoadInt32(&repo.Calls), "snapshot 已确认无 override 时不应查 DB")
}

func TestBillingCacheService_CheckRPM_SnapshotForAnotherGroupStillLooksUp(t *testing.T) {
	override := 0
	cache := &testutil.UserRPMCacheStub{}
	repo := &testutil.RpmOverrideRepoStub{Override: &override}
	svc := newBillingServiceForRPM(t, cache, repo)

	user := &domain.User{ID: 1, UserGroupRPMOverrideGroupID: 10}
	group := &domain.Group{ID: 11, RPMLimit: 5}

	require.NoError(t, svc.CheckRPM(context.Background(), user, group))
	require.EqualValues(t, 1, atomic.LoadInt32(&repo.Calls), "snapshot 只确认了 key 所属分组")
	require.EqualValues(t, 0, atomic.LoadInt32(&cache.UserGroupCalls), "DB override=0 应跳过分组计数")
}

func newBillingServiceForRPM(t *testing.T, cache ports.UserRPMCache, rateRepo ports.UserGroupRateRepository) *BillingCacheService {
	t.Helper()
	// 用 nil BillingCache 走 "无缓存" 分支，避免 CheckBillingEligibility 副作用。
	// 我们只直接测 checkRPM。
	svc := NewBillingCacheService(nil, nil, nil, nil, cache, rateRepo, &config.Config{}, nil)
	t.Cleanup(svc.Stop)
	return svc
}
