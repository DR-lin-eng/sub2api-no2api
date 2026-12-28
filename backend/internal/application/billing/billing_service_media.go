package billing

import (
	"fmt"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// ImagePriceConfig 图片计费配置
type ImagePriceConfig struct {
	Price1K *float64 // 1K 尺寸价格（nil 表示使用默认值）
	Price2K *float64 // 2K 尺寸价格（nil 表示使用默认值）
	Price4K *float64 // 4K 尺寸价格（nil 表示使用默认值）
	Price8K *float64 // 8K 尺寸价格（nil 表示使用默认值）
}

// VideoPriceConfig 视频生成计费配置。所有价格均为**每秒**单价（USD/s），与 xAI 官方计费口径一致。
// Grok 平台缺价时回落到内置每秒价；multimodal 平台没有内置价，缺价直接报错。
type VideoPriceConfig struct {
	Platform   string   // 所属分组平台；multimodal 没有内置每秒价，缺价必须报错
	Price480P  *float64 // 480p 每秒价格（nil 表示使用默认值）
	Price720P  *float64 // 720p 每秒价格（nil 表示使用默认值）
	Price1080P *float64 // 1080p 每秒价格（nil 表示使用默认值）
}

const (
	defaultImageGenerationPrice = 0.134

	defaultGrokImagineImagePrice1K        = 0.02
	defaultGrokImagineImagePrice2K        = 0.02
	defaultGrokImagineImageQualityPrice1K = 0.05
	defaultGrokImagineImageQualityPrice2K = 0.07

	// 视频默认价为 xAI 官方**每秒**输出价格（USD/s），总价 = 每秒价 × 时长（秒）。
	defaultGrokImagineVideoPrice480P    = 0.05
	defaultGrokImagineVideoPrice720P    = 0.07
	defaultGrokImagineVideo15Price480P  = 0.08
	defaultGrokImagineVideo15Price720P  = 0.14
	defaultGrokImagineVideo15Price1080P = 0.25

	// Codex alpha/search 网页搜索单次默认价：OpenAI 官方 web search 定价 $10/1000 次。
	defaultWebSearchPricePerCall = 0.01
)

// CalculateImageCost 计算图片生成费用
// model: 请求的模型名称（用于获取 LiteLLM 默认价格）
// imageSize: 图片尺寸 "1K", "2K", "4K"
// imageCount: 生成的图片数量
// groupConfig: 分组配置的价格（可能为 nil，表示使用默认值）
// rateMultiplier: 费率倍数
func (s *BillingService) CalculateImageCost(model string, imageSize string, imageCount int, groupConfig *ImagePriceConfig, rateMultiplier float64) *CostBreakdown {
	if imageCount <= 0 {
		return &CostBreakdown{}
	}
	imageSize = domain.NormalizeImageBillingTierOrDefault(imageSize)

	// 获取单价
	unitPrice := s.getImageUnitPrice(model, imageSize, groupConfig)

	// 计算总费用
	totalCost := unitPrice * float64(imageCount)

	// 应用倍率（保存时强制 > 0；负数按 0 处理避免按 1x 误扣）
	if rateMultiplier < 0 {
		rateMultiplier = 0
	}
	actualCost := totalCost * rateMultiplier

	return &CostBreakdown{
		TotalCost:   totalCost,
		ActualCost:  actualCost,
		BillingMode: string(domain.BillingModeImage),
	}
}

// CalculateVideoCost 计算视频生成费用（按秒计费，与 xAI 口径一致）。
// model: 请求的模型名称（用于获取默认价格）
// resolution: 视频分辨率 "480p", "720p", "1080p"
// videoCount: 生成的视频数量
// durationSeconds: 单个视频时长（秒），<=0 时按上游默认时长计
// groupConfig: 分组配置的每秒价格（可能为 nil，表示使用默认值）
// rateMultiplier: 费率倍数
//
// 视频单价只能来自分组视频价或模型内置每秒价。两者都缺失时返回错误，
// 不允许回落到图片价格或用任何硬编码金额猜测视频单价。
func (s *BillingService) CalculateVideoCost(model string, resolution string, videoCount int, durationSeconds int, groupConfig *VideoPriceConfig, rateMultiplier float64) (*CostBreakdown, error) {
	if videoCount <= 0 {
		return &CostBreakdown{}, nil
	}
	resolution = domain.NormalizeVideoBillingResolutionOrDefault(resolution)
	durationSeconds = domain.NormalizeVideoBillingDurationSecondsOrDefault(durationSeconds)

	perSecondPrice, ok := s.getVideoUnitPrice(model, resolution, groupConfig)
	if !ok {
		return nil, fmt.Errorf("video price is not configured: model=%q resolution=%q", model, resolution)
	}
	totalCost := perSecondPrice * float64(durationSeconds) * float64(videoCount)

	if rateMultiplier < 0 {
		rateMultiplier = 0
	}
	actualCost := totalCost * rateMultiplier

	return &CostBreakdown{
		TotalCost:   totalCost,
		ActualCost:  actualCost,
		BillingMode: string(domain.BillingModeVideo),
	}, nil
}

// getImageUnitPrice 获取图片单价
func (s *BillingService) getImageUnitPrice(model string, imageSize string, groupConfig *ImagePriceConfig) float64 {
	// 优先使用分组配置的价格
	if groupConfig != nil {
		switch imageSize {
		case "1K":
			if groupConfig.Price1K != nil {
				return *groupConfig.Price1K
			}
		case "2K":
			if groupConfig.Price2K != nil {
				return *groupConfig.Price2K
			}
		case "4K":
			if groupConfig.Price4K != nil {
				return *groupConfig.Price4K
			}
		case "8K":
			if groupConfig.Price8K != nil {
				return *groupConfig.Price8K
			}
		}
	}

	// 回退到 LiteLLM 默认价格
	return s.getDefaultImagePrice(model, imageSize)
}

func (s *BillingService) getVideoUnitPrice(model string, resolution string, groupConfig *VideoPriceConfig) (float64, bool) {
	if groupConfig != nil {
		// multimodal 是逐模型定价分组：分组级视频价不参与计费，也绝不继承 Grok 的
		// 内置每秒价，否则 seedance 等模型会被按 Grok 价静默计费。
		if domain.IsMultimodal(groupConfig.Platform) {
			return 0, false
		}
		switch resolution {
		case domain.VideoBillingResolution480P:
			if groupConfig.Price480P != nil {
				return *groupConfig.Price480P, true
			}
		case domain.VideoBillingResolution720P:
			if groupConfig.Price720P != nil {
				return *groupConfig.Price720P, true
			}
		case domain.VideoBillingResolution1080P:
			if groupConfig.Price1080P != nil {
				return *groupConfig.Price1080P, true
			}
		}
	}

	return DefaultGrokImagineVideoPrice(model, resolution)
}

// getDefaultImagePrice 获取 LiteLLM 默认图片价格
func (s *BillingService) getDefaultImagePrice(model string, imageSize string) float64 {
	if price, ok := getDefaultGrokImagineImagePrice(model, imageSize); ok {
		return price
	}

	if price, ok := getDefaultGeminiNanoBanana3ImagePrice(model, imageSize); ok {
		return price
	}
	basePrice := 0.0

	// 从 PricingService 获取 output_cost_per_image
	if s.pricingService != nil {
		pricing := s.pricingService.GetModelPricing(model)
		if pricing != nil && pricing.OutputCostPerImage > 0 {
			basePrice = pricing.OutputCostPerImage
		}
	}

	// 如果没有找到价格，使用硬编码默认值（$0.134，来自 gemini-3-pro-image-preview）
	if basePrice <= 0 {
		basePrice = defaultImageGenerationPrice
	}

	// 2K 尺寸 1.5 倍，4K 尺寸翻倍
	if imageSize == "2K" {
		return basePrice * 1.5
	}
	if imageSize == "8K" {
		return basePrice * 4
	}
	if imageSize == "4K" {
		return basePrice * 2
	}

	return basePrice
}

func isGeminiNanoBanana3Model(model string) bool {
	normalized := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model)), "models/")
	return normalized == "gemini-nano-banana-3" || strings.HasPrefix(normalized, "gemini-nano-banana-3-")
}

func getDefaultGeminiNanoBanana3ImagePrice(model string, imageSize string) (float64, bool) {
	if !isGeminiNanoBanana3Model(model) {
		return 0, false
	}
	switch domain.NormalizeImageBillingTierOrDefault(imageSize) {
	case domain.ImageBillingSize1K:
		return 0.0336, true
	case domain.ImageBillingSize2K:
		return 0.0504, true
	case domain.ImageBillingSize4K:
		return 0.1130, true
	case domain.ImageBillingSize8K:
		return 0.3402, true
	default:
		return 0.0504, true
	}
}

func getDefaultGrokImagineImagePrice(model string, imageSize string) (float64, bool) {
	model = strings.ToLower(strings.TrimSpace(model))
	switch model {
	case "grok-imagine-image-quality":
		return getGrokImagineImageTierPrice(
			imageSize,
			defaultGrokImagineImageQualityPrice1K,
			defaultGrokImagineImageQualityPrice2K,
		), true
	case "grok-imagine", "grok-imagine-image", "grok-imagine-edit":
		return getGrokImagineImageTierPrice(
			imageSize,
			defaultGrokImagineImagePrice1K,
			defaultGrokImagineImagePrice2K,
		), true
	default:
		return 0, false
	}
}

func getGrokImagineImageTierPrice(imageSize string, price1K float64, price2K float64) float64 {
	switch domain.NormalizeImageBillingTierOrDefault(imageSize) {
	case domain.ImageBillingSize1K:
		return price1K
	case domain.ImageBillingSize2K, domain.ImageBillingSize4K, domain.ImageBillingSize8K:
		return price2K
	default:
		return price2K
	}
}

// DefaultGrokImagineVideoPrice supplies the same per-second rates to billing and the plaza.
func DefaultGrokImagineVideoPrice(model string, resolution string) (float64, bool) {
	model = strings.ToLower(strings.TrimSpace(model))
	switch {
	case strings.HasPrefix(model, "grok-imagine-video-1.5"):
		switch domain.NormalizeVideoBillingResolutionOrDefault(resolution) {
		case domain.VideoBillingResolution480P:
			return defaultGrokImagineVideo15Price480P, true
		case domain.VideoBillingResolution720P:
			return defaultGrokImagineVideo15Price720P, true
		case domain.VideoBillingResolution1080P:
			return defaultGrokImagineVideo15Price1080P, true
		default:
			return defaultGrokImagineVideo15Price480P, true
		}
	case strings.HasPrefix(model, "grok-imagine-video"):
		switch domain.NormalizeVideoBillingResolutionOrDefault(resolution) {
		case domain.VideoBillingResolution480P:
			return defaultGrokImagineVideoPrice480P, true
		case domain.VideoBillingResolution720P, domain.VideoBillingResolution1080P:
			return defaultGrokImagineVideoPrice720P, true
		default:
			return defaultGrokImagineVideoPrice480P, true
		}
	default:
		return 0, false
	}
}
