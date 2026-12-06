//go:build unit

package gateway

import (
	"context"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

func TestCalculateWebSearchCostDefaultAndOverride(t *testing.T) {
	t.Parallel()
	s := appbilling.NewBillingServiceWithFallbackPrices(nil, nil)

	// 默认价：官方 $10/1000 次 = 0.01/次
	cost := s.CalculateWebSearchCost(1, nil, 1.0)
	require.InDelta(t, 0.01, cost.TotalCost, 1e-12)
	require.InDelta(t, 0.01, cost.ActualCost, 1e-12)
	require.Equal(t, string(domain.BillingModePerRequest), cost.BillingMode)

	// 分组覆盖价 + 倍率
	cost = s.CalculateWebSearchCost(1, ops.Float64Ptr(0.02), 2.5)
	require.InDelta(t, 0.02, cost.TotalCost, 1e-12)
	require.InDelta(t, 0.05, cost.ActualCost, 1e-12)

	// 0 = 免费（区别于 nil = 默认价）
	cost = s.CalculateWebSearchCost(1, ops.Float64Ptr(0), 3.0)
	require.Zero(t, cost.TotalCost)
	require.Zero(t, cost.ActualCost)

	// 负数倍率按 0 处理，避免按 1x 误扣
	cost = s.CalculateWebSearchCost(1, nil, -1)
	require.InDelta(t, 0.01, cost.TotalCost, 1e-12)
	require.Zero(t, cost.ActualCost)

	// 次数 <= 0 不产生费用
	cost = s.CalculateWebSearchCost(0, ops.Float64Ptr(0.02), 1.0)
	require.Zero(t, cost.TotalCost)
	require.Empty(t, cost.BillingMode)
}

func TestCalculateOpenAIRecordUsageCostWebSearchPerCall(t *testing.T) {
	t.Parallel()
	svc := &OpenAIGatewayService{billingService: nilcontract.Normalize[GatewayBillingEngine](appbilling.NewBillingServiceWithFallbackPrices(nil, nil))}
	groupID := int64(11)

	// 分组未配置单价：默认 0.01。按次搜索使用不含高峰因子的基础倍率（第 4 个倍率参数 2.0），
	// 即使 token 倍率（含高峰，3.0）更高也不采用。
	apiKey := &domain.APIKey{ID: 1, GroupID: &groupID, Group: &domain.Group{ID: groupID, Platform: domain.PlatformOpenAI}}
	result := &domain.OpenAIForwardResult{Model: "gpt-5.6-sol", UpstreamModel: "gpt-5.6-sol", WebSearchCalls: 1}
	resolution, err := svc.CalculateOpenAIRecordUsageCostWithResolution(context.Background(), result, apiKey, []string{"gpt-5.6-sol"}, 3.0, 1.0, 1.0, 2.0, domain.UsageTokens{}, "", false, false)
	require.NoError(t, err)
	require.NotNil(t, resolution.Cost)
	cost := resolution.Cost
	require.Equal(t, string(domain.BillingModePerRequest), cost.BillingMode)
	require.InDelta(t, 0.01, cost.TotalCost, 1e-12)
	require.InDelta(t, 0.02, cost.ActualCost, 1e-12)

	// 分组配置单价 0.005
	apiKey.Group.WebSearchPricePerCall = ops.Float64Ptr(0.005)
	resolution, err = svc.CalculateOpenAIRecordUsageCostWithResolution(context.Background(), result, apiKey, []string{"gpt-5.6-sol"}, 1.0, 1.0, 1.0, 1.0, domain.UsageTokens{}, "", false, false)
	require.NoError(t, err)
	require.NotNil(t, resolution.Cost)
	cost = resolution.Cost
	require.InDelta(t, 0.005, cost.TotalCost, 1e-12)
	require.InDelta(t, 0.005, cost.ActualCost, 1e-12)

	// WebSearchCalls = 0 时不得走按次分支（无定价数据会返回 pricing 错误，
	// 证明回落到了 token 路径而不是被按次分支吞掉）。
	result.WebSearchCalls = 0
	_, err = svc.CalculateOpenAIRecordUsageCostWithResolution(context.Background(), result, apiKey, []string{"gpt-5.6-sol"}, 1.0, 1.0, 1.0, 1.0, domain.UsageTokens{InputTokens: 10}, "", false, false)
	require.Error(t, err)
}

func TestAPIKeyService_SnapshotRoundTrip_PreservesWebSearchPricePerCall(t *testing.T) {
	svc := identity.NewAPIKeyService(nil, nil, nil, nil, nil, nil, &config.Config{})
	groupID := int64(9)
	apiKey := &domain.APIKey{
		ID:      1,
		UserID:  2,
		GroupID: &groupID,
		Key:     "k-websearch",
		Status:  domain.StatusActive,
		User:    &domain.User{ID: 2, Status: domain.StatusActive, Role: domain.RoleUser},
		Group: &domain.Group{
			ID:                    groupID,
			Name:                  "openai",
			Platform:              domain.PlatformOpenAI,
			Status:                domain.StatusActive,
			SubscriptionType:      domain.SubscriptionTypeStandard,
			RateMultiplier:        1,
			WebSearchPricePerCall: ops.Float64Ptr(0.008),
			SearchPricePer1k:      ops.Float64Ptr(7.5),
		},
	}

	snapshot := svc.SnapshotFromAPIKey(context.Background(), apiKey)
	roundTrip := svc.SnapshotToAPIKey(apiKey.Key, snapshot)

	require.NotNil(t, roundTrip)
	require.NotNil(t, roundTrip.Group)
	require.NotNil(t, roundTrip.Group.WebSearchPricePerCall)
	require.InDelta(t, 0.008, *roundTrip.Group.WebSearchPricePerCall, 1e-12)
	require.NotNil(t, roundTrip.Group.SearchPricePer1k)
	require.InDelta(t, 7.5, *roundTrip.Group.SearchPricePer1k, 1e-12)
}
