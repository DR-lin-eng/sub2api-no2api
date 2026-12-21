package billing

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestGetModelPricing_JevAndClefFallback(t *testing.T) {
	svc := NewBillingService(&config.Config{}, nil)

	tests := []struct {
		model string
		input float64
	}{
		{"jev-1.18.0", 0.042e-6},
		{"jev-latest", 0.042 / 1_000_000},
		{"jev-1.16.0", 0.042 / 1_000_000},
		{"jev-1.14.0", 0.042 / 1_000_000},
		{"jev-1.13.0", 0.042 / 1_000_000},
		{"jev-preview", 0.042 / 1_000_000},
		{"clef", 0.24 / 1_000_000},
		{"clef-2", 0.24 / 1_000_000},
		{"clef:27b", 0.24 / 1_000_000},
		{"clef-2:35b-a3b", 0.24 / 1_000_000},
	}

	for _, tt := range tests {
		require.True(t, svc.HasIdentifiedTokenPricing(tt.model))
		require.True(t, svc.HasIdentifiedPositiveTokenPricing(tt.model))
		pricing, err := svc.GetModelPricing(tt.model)
		require.NoError(t, err, "模型 %s", tt.model)
		require.InDelta(t, tt.input, pricing.InputPricePerToken, 1e-15, "模型 %s 输入价格", tt.model)
		require.Zero(t, pricing.OutputPricePerToken, "模型 %s 输出价格", tt.model)
	}

	// 未列出的模型仍须拒绝，避免 clef/jev 匹配过度放宽。
	for _, model := range []string{"clef-unknown", "xclef", "jev"} {
		_, err := svc.GetModelPricing(model)
		require.Error(t, err, "模型 %s 不应匹配内置回退价", model)
	}
}
