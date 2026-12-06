//go:build unit

package scheduler

import (
	"context"
	"net/http"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

// updateExtraSpyRepo 记录 UpdateExtra 是否被调用,用于验证影子 codex_* 快照守卫。
type updateExtraSpyRepo struct {
	*testutil.SparkShadowRepoStub
	updateExtraCalled bool
}

func (r *updateExtraSpyRepo) UpdateExtra(_ context.Context, _ int64, _ map[string]any) error {
	r.updateExtraCalled = true
	return nil
}

// TestPersistOpenAICodexSnapshot_SkipsShadow 验证外审第7轮 P1:影子 codex_* 仅由 QueryUsage
// (/wham/usage bengalfox)更新,不能被 429 路径的 x-codex-* 全局头快照污染。
func TestPersistOpenAICodexSnapshot_SkipsShadow(t *testing.T) {
	headers := http.Header{}
	headers.Set("x-codex-primary-used-percent", "50")
	parentID := int64(1)

	t.Run("shadow_skipped", func(t *testing.T) {
		spy := &updateExtraSpyRepo{SparkShadowRepoStub: testutil.NewSparkShadowRepoStub()}
		s := &RateLimitService{accountRepo: spy}
		shadow := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, ParentAccountID: &parentID}
		s.PersistOpenAICodexSnapshot(context.Background(), shadow, headers)
		require.False(t, spy.updateExtraCalled, "影子不应写 codex_* 头快照")
	})

	t.Run("normal_account_writes", func(t *testing.T) {
		spy := &updateExtraSpyRepo{SparkShadowRepoStub: testutil.NewSparkShadowRepoStub()}
		s := &RateLimitService{accountRepo: spy}
		normal := &domain.Account{ID: 9, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
		s.PersistOpenAICodexSnapshot(context.Background(), normal, headers)
		require.True(t, spy.updateExtraCalled, "普通账号应写 codex_* 头快照(反向对照)")
	})
}
