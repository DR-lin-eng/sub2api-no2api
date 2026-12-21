//go:build unit

package antigravity

import (
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/stretchr/testify/require"
)

// TestIsImageGenerationModel_GeminiProImage 测试 gemini-3-pro-image 识别
func TestIsImageGenerationModel_GeminiProImage(t *testing.T) {
	require.True(t, gatewayprotocol.IsImageGenerationModel("gemini-3-pro-image"))
	require.True(t, gatewayprotocol.IsImageGenerationModel("gemini-3-pro-image-preview"))
	require.True(t, gatewayprotocol.IsImageGenerationModel("models/gemini-3-pro-image"))
}

// TestIsImageGenerationModel_GeminiFlashImage 测试 gemini-2.5-flash-image 识别
func TestIsImageGenerationModel_GeminiFlashImage(t *testing.T) {
	require.True(t, gatewayprotocol.IsImageGenerationModel("gemini-2.5-flash-image"))
	require.True(t, gatewayprotocol.IsImageGenerationModel("gemini-2.5-flash-image-preview"))
}

func TestIsImageGenerationModel_GeminiFlashLiteImage(t *testing.T) {
	require.True(t, gatewayprotocol.IsImageGenerationModel("gemini-3.1-flash-lite-image"))
	require.True(t, gatewayprotocol.IsImageGenerationModel("models/gemini-3.1-flash-lite-image"))
	require.False(t, gatewayprotocol.IsImageGenerationModel("gemini-3.1-flash-lite"))
}

// TestIsImageGenerationModel_RegularModel 测试普通模型不被识别为图片模型
func TestIsImageGenerationModel_RegularModel(t *testing.T) {
	require.False(t, gatewayprotocol.IsImageGenerationModel("claude-3-opus"))
	require.False(t, gatewayprotocol.IsImageGenerationModel("claude-sonnet-4-20250514"))
	require.False(t, gatewayprotocol.IsImageGenerationModel("gpt-4o"))
	require.False(t, gatewayprotocol.IsImageGenerationModel("gemini-2.5-pro")) // 非图片模型
	require.False(t, gatewayprotocol.IsImageGenerationModel("gemini-2.5-flash"))
	// 验证不会误匹配包含关键词的自定义模型名
	require.False(t, gatewayprotocol.IsImageGenerationModel("my-gemini-3-pro-image-test"))
	require.False(t, gatewayprotocol.IsImageGenerationModel("custom-gemini-2.5-flash-image-wrapper"))
}

// TestIsImageGenerationModel_CaseInsensitive 测试大小写不敏感
func TestIsImageGenerationModel_CaseInsensitive(t *testing.T) {
	require.True(t, gatewayprotocol.IsImageGenerationModel("GEMINI-3-PRO-IMAGE"))
	require.True(t, gatewayprotocol.IsImageGenerationModel("Gemini-3-Pro-Image"))
	require.True(t, gatewayprotocol.IsImageGenerationModel("GEMINI-2.5-FLASH-IMAGE"))
}

// TestExtractImageSize_ValidSizes 测试有效尺寸解析
func TestExtractImageSize_ValidSizes(t *testing.T) {
	svc := &AntigravityGatewayService{}

	// 1K
	body := []byte(`{"generationConfig":{"imageConfig":{"imageSize":"1K"}}}`)
	require.Equal(t, "1K", domain.NormalizeImageBillingTierOrDefault(svc.extractImageInputSize(body)))

	// 2K
	body = []byte(`{"generationConfig":{"imageConfig":{"imageSize":"2K"}}}`)
	require.Equal(t, "2K", domain.NormalizeImageBillingTierOrDefault(svc.extractImageInputSize(body)))

	// 4K
	body = []byte(`{"generationConfig":{"imageConfig":{"imageSize":"4K"}}}`)
	require.Equal(t, "4K", domain.NormalizeImageBillingTierOrDefault(svc.extractImageInputSize(body)))
}

// TestExtractImageSize_CaseInsensitive 测试大小写不敏感
func TestExtractImageSize_CaseInsensitive(t *testing.T) {
	svc := &AntigravityGatewayService{}

	body := []byte(`{"generationConfig":{"imageConfig":{"imageSize":"1k"}}}`)
	require.Equal(t, "1K", domain.NormalizeImageBillingTierOrDefault(svc.extractImageInputSize(body)))

	body = []byte(`{"generationConfig":{"imageConfig":{"imageSize":"4k"}}}`)
	require.Equal(t, "4K", domain.NormalizeImageBillingTierOrDefault(svc.extractImageInputSize(body)))
}

// TestExtractImageSize_Default 测试无 imageConfig 返回默认 2K
func TestExtractImageSize_Default(t *testing.T) {
	svc := &AntigravityGatewayService{}

	// 无 generationConfig
	body := []byte(`{"contents":[]}`)
	require.Equal(t, "2K", domain.NormalizeImageBillingTierOrDefault(svc.extractImageInputSize(body)))

	// 有 generationConfig 但无 imageConfig
	body = []byte(`{"generationConfig":{"temperature":0.7}}`)
	require.Equal(t, "2K", domain.NormalizeImageBillingTierOrDefault(svc.extractImageInputSize(body)))

	// 有 imageConfig 但无 imageSize
	body = []byte(`{"generationConfig":{"imageConfig":{}}}`)
	require.Equal(t, "2K", domain.NormalizeImageBillingTierOrDefault(svc.extractImageInputSize(body)))
}

// TestExtractImageSize_InvalidJSON 测试非法 JSON 返回默认 2K
func TestExtractImageSize_InvalidJSON(t *testing.T) {
	svc := &AntigravityGatewayService{}

	body := []byte(`not valid json`)
	require.Equal(t, "2K", domain.NormalizeImageBillingTierOrDefault(svc.extractImageInputSize(body)))

	body = []byte(`{"broken":`)
	require.Equal(t, "2K", domain.NormalizeImageBillingTierOrDefault(svc.extractImageInputSize(body)))
}

// TestExtractImageSize_EmptySize 测试空 imageSize 返回默认 2K
func TestExtractImageSize_EmptySize(t *testing.T) {
	svc := &AntigravityGatewayService{}

	body := []byte(`{"generationConfig":{"imageConfig":{"imageSize":""}}}`)
	require.Equal(t, "2K", domain.NormalizeImageBillingTierOrDefault(svc.extractImageInputSize(body)))

	// 空格
	body = []byte(`{"generationConfig":{"imageConfig":{"imageSize":"   "}}}`)
	require.Equal(t, "2K", domain.NormalizeImageBillingTierOrDefault(svc.extractImageInputSize(body)))
}

// TestExtractImageSize_InvalidSize 测试无效尺寸返回默认 2K
func TestExtractImageSize_InvalidSize(t *testing.T) {
	svc := &AntigravityGatewayService{}

	body := []byte(`{"generationConfig":{"imageConfig":{"imageSize":"3K"}}}`)
	require.Equal(t, "2K", domain.NormalizeImageBillingTierOrDefault(svc.extractImageInputSize(body)))

	body = []byte(`{"generationConfig":{"imageConfig":{"imageSize":"8K"}}}`)
	require.Equal(t, "8K", domain.NormalizeImageBillingTierOrDefault(svc.extractImageInputSize(body)))

	body = []byte(`{"generationConfig":{"imageConfig":{"imageSize":"invalid"}}}`)
	require.Equal(t, "2K", domain.NormalizeImageBillingTierOrDefault(svc.extractImageInputSize(body)))
}
