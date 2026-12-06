package service

import (
	"context"
	"testing"

	appadmin "github.com/DR-lin-eng/sub2api-no2api/internal/application/admin"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

func TestSparkRoutingByModel(t *testing.T) {
	ctx := context.Background()
	sparkModel := "gpt-5.3-codex-spark"
	normalModel := "gpt-5.3-codex"
	sparkCreds := map[string]any{"model_mapping": appadmin.DefaultSparkShadowModelMapping()}

	newScheduler := func(snapshot map[int64]*Account) *appscheduler.DefaultOpenAIAccountScheduler {
		return gatewaycore.NewDefaultOpenAIAccountSchedulerState(newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{schedulerSnapshot: nilcontract.Normalize[GatewaySchedulerSnapshotReader](appscheduler.NewSchedulerSnapshotService(&openAISnapshotCacheStub{accountsByID: snapshot}, nil, nil, nil, nil)), cfg: &config.Config{}}), nil)
	}
	sparkReq := OpenAIAccountScheduleRequest{RequestedModel: sparkModel, Platform: PlatformOpenAI}
	normalReq := OpenAIAccountScheduleRequest{RequestedModel: normalModel, Platform: PlatformOpenAI}

	t.Run("normal_account_with_spark_mapping_accepts_spark", func(t *testing.T) {
		acc := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, Credentials: sparkCreds}
		require.True(t, newScheduler(nil).IsAccountRequestCompatible(ctx, acc, sparkReq),
			"普通账号配了 spark → 可承接 spark（类型门已移除）")
	})

	t.Run("normal_account_without_spark_rejects_spark", func(t *testing.T) {
		acc := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true,
			Credentials: map[string]any{"model_mapping": map[string]any{normalModel: normalModel}}}
		require.False(t, newScheduler(nil).IsAccountRequestCompatible(ctx, acc, sparkReq),
			"普通账号未配 spark → 拒 spark（按配置而非类型）")
	})

	t.Run("shadow_with_spark_mapping_accepts_spark_rejects_non_spark", func(t *testing.T) {
		pid := int64(100)
		parent := &Account{ID: 100, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true}
		shadow := &Account{ID: 200, ParentAccountID: &pid, QuotaDimension: QuotaDimensionSpark,
			Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, Concurrency: 1, Credentials: sparkCreds}
		s := newScheduler(map[int64]*Account{100: parent})
		require.True(t, s.IsAccountRequestCompatible(ctx, shadow, sparkReq), "影子配 spark + 健康母 → 接 spark")
		require.False(t, s.IsAccountRequestCompatible(ctx, shadow, normalReq), "影子（仅 spark mapping）→ 拒非 spark")
	})

	t.Run("empty_model_shadow_is_eligible_under_a2", func(t *testing.T) {
		// 有意的纯 A2 行为(用户裁决 2026-06-30)：空 model 请求不经模型门过滤
		// （isAccountRequestCompatible 的 `req.RequestedModel != ""` 短路），故影子与普通账号
		// 一样成为候选。旧类型门曾在空 model 时排除影子(opt-in)，该 opt-in 已随类型门移除——
		// routing 路径不再有任何类型判断。此测试锁定该决策，防被未来改动静默改回。
		pid := int64(100)
		parent := &Account{ID: 100, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true}
		shadow := &Account{ID: 200, ParentAccountID: &pid, QuotaDimension: QuotaDimensionSpark,
			Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, Concurrency: 1, Credentials: sparkCreds}
		emptyReq := OpenAIAccountScheduleRequest{RequestedModel: "", Platform: PlatformOpenAI}
		s := newScheduler(map[int64]*Account{100: parent})
		require.True(t, s.IsAccountRequestCompatible(ctx, shadow, emptyReq),
			"空 model 时影子可被选中（有意的纯 A2 行为：类型门移除后无 opt-in 排除）")
	})
}
