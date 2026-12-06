package gateway

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

// TestParentHealthSchedulerIntegration 通过 isAccountRequestCompatible 验证「母账号不可调度时影子被
// 调度器拒绝」这一联动在调度器层面端到端生效。
//
// 使用的接缝：defaultOpenAIAccountScheduler.isAccountRequestCompatible，它通过
// s.service.schedulerSnapshot.GetAccount(ctx, parentID) 解析母账号；
// openAISnapshotCacheStub.accountsByID 提供对应的测试桩。
func TestParentHealthSchedulerIntegration(t *testing.T) {
	ctx := context.Background()
	pid := int64(78100)
	sparkModel := "gpt-5.3-codex-spark"

	shadow := &domain.Account{
		ID:              78200,
		ParentAccountID: &pid,
		QuotaDimension:  domain.QuotaDimensionSpark,
		Platform:        domain.PlatformOpenAI,
		Type:            domain.AccountTypeOAuth,
		Status:          domain.StatusActive,
		Schedulable:     true,
		Concurrency:     1,
	}

	req := domain.OpenAIAccountScheduleRequest{
		RequestedModel: sparkModel,
		Platform:       domain.PlatformOpenAI,
	}

	makeScheduler := func(parent *domain.Account) *scheduler.DefaultOpenAIAccountScheduler {
		snapshotCache := &openAISnapshotCacheStub{
			accountsByID: map[int64]*domain.Account{parent.ID: parent},
		}
		snapshotSvc := scheduler.NewSchedulerSnapshotService(snapshotCache, nil, nil, nil, nil)
		svc := &OpenAIGatewayService{
			schedulerSnapshot: nilcontract.Normalize[GatewaySchedulerSnapshotReader](snapshotSvc),
			cfg:               &config.Config{},
		}
		return NewDefaultOpenAIAccountSchedulerState(svc, nil)
	}

	t.Run("unhealthy_parent_status_error_rejects_shadow", func(t *testing.T) {
		unhealthyParent := &domain.Account{
			ID:          78100,
			Platform:    domain.PlatformOpenAI,
			Type:        domain.AccountTypeOAuth,
			Status:      domain.StatusError, // IsActive()==false → IsSchedulable()==false
			Schedulable: true,
		}
		require.False(t, unhealthyParent.IsSchedulable(), "前提：Status=error 的母账号不可调度")
		scheduler := makeScheduler(unhealthyParent)
		require.False(t, scheduler.IsAccountRequestCompatible(ctx, shadow, req),
			"母账号不可调度时，影子账号必须被调度器拒绝")
	})

	t.Run("manual_schedulable_false_parent_does_not_reject_shadow", func(t *testing.T) {
		// F1 决策 A:母账号手动暂停(Schedulable=false)不传播到影子 —— 凭据仍可用,影子应被接受。
		manualPausedParent := &domain.Account{
			ID:          78100,
			Platform:    domain.PlatformOpenAI,
			Type:        domain.AccountTypeOAuth,
			Status:      domain.StatusActive,
			Schedulable: false, // 显式手动暂停
		}
		require.False(t, manualPausedParent.IsSchedulable(), "前提：手动暂停的母账号自身不可调度")
		scheduler := makeScheduler(manualPausedParent)
		require.True(t, scheduler.IsAccountRequestCompatible(ctx, shadow, req),
			"母账号手动暂停不应连坐影子(凭据仍可用)")
	})

	t.Run("global_rate_limited_parent_does_not_reject_shadow", func(t *testing.T) {
		// F1 核心修复:母账号 global 429(RateLimitResetAt)不连坐 spark 影子。
		resetAt := time.Now().Add(1 * time.Hour)
		rateLimitedParent := &domain.Account{
			ID:               78100,
			Platform:         domain.PlatformOpenAI,
			Type:             domain.AccountTypeOAuth,
			Status:           domain.StatusActive,
			Schedulable:      true,
			RateLimitResetAt: &resetAt,
		}
		require.False(t, rateLimitedParent.IsSchedulable(), "前提：global 限流母账号自身不可调度")
		scheduler := makeScheduler(rateLimitedParent)
		require.True(t, scheduler.IsAccountRequestCompatible(ctx, shadow, req),
			"母账号 global 限流不应连坐 spark 影子")
	})

	t.Run("healthy_parent_accepts_shadow_control", func(t *testing.T) {
		healthyParent := &domain.Account{
			ID:          78100,
			Platform:    domain.PlatformOpenAI,
			Type:        domain.AccountTypeOAuth,
			Status:      domain.StatusActive,
			Schedulable: true,
		}
		require.True(t, healthyParent.IsSchedulable(), "前提：健康母账号必须可调度")
		scheduler := makeScheduler(healthyParent)
		require.True(t, scheduler.IsAccountRequestCompatible(ctx, shadow, req),
			"健康母账号时，影子账号必须被调度器接受（对照组）")
	})
}

func TestParentHealthSchedulerFallsBackToRepoWhenSnapshotMissesParent(t *testing.T) {
	ctx := context.Background()
	parentID := int64(79100)
	parent := domain.Account{
		ID:          parentID,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
	}
	shadow := &domain.Account{
		ID:              79200,
		ParentAccountID: &parentID,
		QuotaDimension:  domain.QuotaDimensionSpark,
		Platform:        domain.PlatformOpenAI,
		Type:            domain.AccountTypeOAuth,
		Status:          domain.StatusActive,
		Schedulable:     true,
		Concurrency:     1,
	}

	repo := schedulerTestOpenAIAccountRepo{accounts: []domain.Account{parent}}
	scheduler := NewDefaultOpenAIAccountSchedulerState(&OpenAIGatewayService{
		accountRepo: repo,
		schedulerSnapshot: nilcontract.Normalize[GatewaySchedulerSnapshotReader](scheduler.NewSchedulerSnapshotService(&openAISnapshotCacheStub{}, nil, repo, nil, &config.Config{
			Gateway: config.GatewayConfig{
				Scheduling: config.GatewaySchedulingConfig{
					DbFallbackEnabled: false,
				},
			},
		})),
		cfg: &config.Config{},
	}, nil)

	require.True(t, scheduler.IsAccountRequestCompatible(ctx, shadow, domain.OpenAIAccountScheduleRequest{
		RequestedModel: "gpt-5.3-codex-spark",
		Platform:       domain.PlatformOpenAI,
	}), "快照缺失母账号且调度快照 DB fallback 关闭时，应回退 repo 解析健康母账号")
}
