package billing

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestClaudeOpus5_FamilyFallbackDoesNotUseOpus4Rates 覆盖定价数据里还没有
// claude-opus-5 条目的场景（远端价格表滞后于模型发布）。
// 修复前 matchByModelFamily 会把 claude-opus-5 归到 "opus-4" 系列，
// 按 $15/$75 计费 —— 输入与输出双双 3 倍超收。
func TestClaudeOpus5_FamilyFallbackDoesNotUseOpus4Rates(t *testing.T) {
	svc := NewBillingService(&config.Config{}, &PricingService{
		pricingData: map[string]*LiteLLMModelPricing{
			// 有 4.8（同价），故意不放 claude-opus-5
			"claude-opus-4-8": {
				InputCostPerToken:           testutil.Opus5InputPricePerToken,
				OutputCostPerToken:          testutil.Opus5OutputPricePerToken,
				CacheCreationInputTokenCost: testutil.Opus5CacheCreationPricePerToken,
				CacheReadInputTokenCost:     testutil.Opus5CacheReadPricePerToken,
			},
			// 修复前会被误命中的旧 Opus 条目（$15/$75）
			"claude-opus-4-1":        {InputCostPerToken: 15e-6, OutputCostPerToken: 75e-6},
			"claude-opus-4-20250514": {InputCostPerToken: 15e-6, OutputCostPerToken: 75e-6},
			"claude-3-opus-20240229": {InputCostPerToken: 15e-6, OutputCostPerToken: 75e-6},
		},
	})

	for _, model := range []string{"claude-opus-5", "us.anthropic.claude-opus-5-v1"} {
		t.Run(model, func(t *testing.T) {
			pricing, err := svc.GetModelPricing(model)
			require.NoError(t, err)
			require.NotNil(t, pricing)
			assert.InDelta(t, testutil.Opus5InputPricePerToken, pricing.InputPricePerToken, 1e-12)
			assert.InDelta(t, testutil.Opus5OutputPricePerToken, pricing.OutputPricePerToken, 1e-12)
		})
	}

}
