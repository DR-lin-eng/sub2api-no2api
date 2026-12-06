package service

import (
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

// TestReproP1_2_RequestImageTierIsLockedAgainstUpstreamOutput 验证 P1-2 修复：
// 请求给出了可分类尺寸时，计费档位锁定为请求档位，不被上游输出尺寸改档。
func TestReproP1_2_RequestImageTierIsLockedAgainstUpstreamOutput(t *testing.T) {
	requestInfo := GrokMediaRequestInfo{Size: "1024x1024"}
	responseBody := []byte(`{"data":[{"url":"https://example.test/a.png","size":"3840x2160"}]}`)

	meta := gatewaycore.MultimodalMediaUsageFromResponse(
		MultimodalMediaEndpointImagesGenerations, requestInfo, nil, responseBody,
	)
	require.Equal(t, ImageBillingSize1K, meta.ImageSize, "multimodal 图片按请求档位计费")
	require.True(t, meta.ImageBillingSizeLocked)
	require.Equal(t, []string{"3840x2160"}, meta.ImageOutputSizes)

	grokMeta := grokupstream.GrokMediaUsageFromResponse(GrokMediaEndpointImagesGenerations, requestInfo, responseBody)
	require.Equal(t, ImageBillingSize1K, grokMeta.ImageSize, "grok 图片按请求档位计费")
	require.True(t, grokMeta.ImageBillingSizeLocked)

	// 未指定尺寸时不锁定档位，落账按上游实际输出解析。
	autoMeta := gatewaycore.MultimodalMediaUsageFromResponse(
		MultimodalMediaEndpointImagesGenerations, GrokMediaRequestInfo{Size: "auto"}, nil, responseBody,
	)
	require.Empty(t, autoMeta.ImageSize)
	require.False(t, autoMeta.ImageBillingSizeLocked)

	// 若缺少锁定位，落账时 ApplyOpenAIImageBillingResolution 会把 1K 改写成 4K。
	unlocked := &OpenAIForwardResult{
		ImageCount:       1,
		ImageSize:        ImageBillingSize1K,
		ImageInputSize:   "1024x1024",
		ImageOutputSizes: []string{"3840x2160"},
	}
	gatewaycore.ApplyOpenAIImageBillingResolution(unlocked)
	require.Equal(t, ImageBillingSize4K, unlocked.ImageSize, "证明锁定位是必需的")
}

// TestReproP1_4_UnclassifiableVideoResolutionIsRejected 验证 P1-4 修复：
// 无法映射到计费档位的分辨率在提交上游前被拒绝，不再静默按 480p 计费。
func TestReproP1_4_UnclassifiableVideoResolutionIsRejected(t *testing.T) {
	tier, ok := domain.ClassifyVideoBillingResolution("1440p")
	require.False(t, ok)
	require.Empty(t, tier)

	require.ErrorIs(t, gatewaycore.ValidateMultimodalVideoResolution("4k", true), appbilling.ErrVideoPriceNotConfigured)
	require.ErrorIs(t, gatewaycore.ValidateMultimodalVideoResolution("1440p", true), appbilling.ErrVideoPriceNotConfigured)
	require.ErrorIs(t, gatewaycore.ValidateMultimodalVideoResolution("", true), appbilling.ErrVideoPriceNotConfigured)
	require.NoError(t, gatewaycore.ValidateMultimodalVideoResolution("720p", true))
	require.NoError(t, gatewaycore.ValidateMultimodalVideoResolution("1080P", true))
	require.NoError(t, gatewaycore.ValidateMultimodalVideoResolution("4k", false))
	require.NoError(t, gatewaycore.ValidateMultimodalVideoResolution("1440p", false))

	info := grokupstream.ParseGrokMediaRequest(
		"application/json",
		[]byte(`{"model":"grok-imagine-video","prompt":"p","resolution":"1440p"}`),
	)
	require.Equal(t, "1440p", info.ResolutionRaw, "原始分辨率文本必须保留用于拦截")
	require.ErrorIs(t, gatewaycore.ValidateMultimodalVideoResolution(info.ResolutionRaw, true), appbilling.ErrVideoPriceNotConfigured)
	require.NoError(t, gatewaycore.ValidateMultimodalVideoResolution(info.ResolutionRaw, false))
}
