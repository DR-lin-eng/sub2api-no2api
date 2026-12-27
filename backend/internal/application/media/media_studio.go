package media

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	appcatalog "github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	identity "github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

var (
	ErrMediaStudioGroupRouteInvalid = infraerrors.BadRequest(
		"MEDIA_STUDIO_GROUP_ROUTE_INVALID",
		"invalid media studio group route",
	)
	ErrMediaStudioGroupUnavailable = infraerrors.Forbidden(
		"MEDIA_STUDIO_GROUP_UNAVAILABLE",
		"media studio group is not available",
	)
	ErrMediaStudioCostEstimateUnavailable = infraerrors.ServiceUnavailable(
		"MEDIA_STUDIO_COST_ESTIMATE_UNAVAILABLE",
		"media studio cost estimate is unavailable for this media type",
	)
)

// MediaStudioModelCatalog provides read-only model discovery for active groups.
type MediaStudioModelCatalog interface {
	GetAvailableModels(ctx context.Context, groupID *int64, platform string) []string
	GetSchedulablePlatforms(ctx context.Context, groupID *int64) map[string]struct{}
	GetCompositeRouteModels(ctx context.Context, groupID *int64, endpoint string, includeSystemOne bool) ([]string, error)
}

type MediaStudioImagePricing struct {
	Price1K  *float64 `json:"price_1k,omitempty"`
	Price2K  *float64 `json:"price_2k,omitempty"`
	Price4K  *float64 `json:"price_4k,omitempty"`
	MinPrice *float64 `json:"min_price,omitempty"`
	MaxPrice *float64 `json:"max_price,omitempty"`
	Currency string   `json:"currency,omitempty"`
}

type MediaStudioGroupOption struct {
	seedanceModels       map[string]string // internal only, never expose the upstream mapping
	videoSources         gatewaycore.VideoSources
	OpenAIImagesProtocol string                             `json:"openai_images_protocol,omitempty"`
	GroupID              int64                              `json:"group_id"`
	GroupName            string                             `json:"group_name"`
	Platform             string                             `json:"platform"`
	MediaType            string                             `json:"media_type"`
	RateMultiplier       float64                            `json:"rate_multiplier"`
	ImagePricing         map[string]MediaStudioImagePricing `json:"image_pricing,omitempty"`
	Models               []string                           `json:"models,omitempty"`
}

type MediaStudioConfig struct {
	OpenAIImagesProtocol string                   `json:"openai_images_protocol"`
	Groups               []MediaStudioGroupOption `json:"groups"`
	// StorageAvailable 保留协议字段；参考素材由浏览器编码，不依赖服务器存储。
	StorageAvailable bool `json:"storage_available"`
}

// MediaStudioCostEstimateRequest 描述媒体工坊提交前的计价输入。
type MediaStudioCostEstimateRequest struct {
	HasVideoInput bool   `json:"has_video_input"` // preview only; admission reads actual media
	OutputFormat  string `json:"output_format"`
	FrameCount    *int   `json:"frame_count"`
	MediaType     string `json:"media_type"`
	GroupID       int64  `json:"group_id"`
	Model         string `json:"model"`
	Resolution    string `json:"resolution"`
	Duration      int    `json:"duration"`
	Size          string `json:"size"`
	Count         int    `json:"count"`
}

// MediaStudioCostEstimate 是 sub2api 本地计价链路算出的预估消耗。
type MediaStudioCostEstimate struct {
	Amount          float64 `json:"amount"`
	Currency        string  `json:"currency"`
	BillingMode     string  `json:"billing_mode"`
	Model           string  `json:"model"`
	Resolution      string  `json:"resolution,omitempty"`
	DurationSeconds int     `json:"duration_seconds,omitempty"`
	ImageCount      int     `json:"image_count,omitempty"`
}

type MediaStudioService struct {
	settingRepo             ports.SettingRepository
	groupRepo               ports.GroupRepository
	apiKeyService           MediaAPIKeys
	customModelCapabilities ports.CustomModelCapabilityResolver
	gatewayService          MediaGateway
	modelCatalog            MediaStudioModelCatalog
	keyMu                   sync.Mutex
}

func NewMediaStudioService(
	settingRepo ports.SettingRepository,
	groupRepo ports.GroupRepository,
	apiKeyService MediaAPIKeys,
	customModelCapabilities ports.CustomModelCapabilityResolver,
	gatewayService MediaGateway,
	modelCatalog MediaStudioModelCatalog,
) *MediaStudioService {
	return &MediaStudioService{
		settingRepo:             settingRepo,
		groupRepo:               groupRepo,
		apiKeyService:           nilcontract.Normalize[MediaAPIKeys](apiKeyService),
		customModelCapabilities: customModelCapabilities,
		gatewayService:          nilcontract.Normalize[MediaGateway](gatewayService),
		modelCatalog:            nilcontract.Normalize[MediaStudioModelCatalog](modelCatalog),
	}
}

func ProvideMediaStudioService(
	settingRepo ports.SettingRepository,
	groupRepo ports.GroupRepository,
	apiKeyService MediaAPIKeys,
	customModelCapabilities ports.CustomModelCapabilityResolver,
	gatewayService MediaGateway,
	modelCatalog MediaStudioModelCatalog,
) *MediaStudioService {
	return NewMediaStudioService(
		settingRepo,
		groupRepo,
		apiKeyService,
		customModelCapabilities,
		gatewayService,
		modelCatalog,
	)
}

func (s *MediaStudioService) GetAvailableGroups(ctx context.Context, userID int64) (*MediaStudioConfig, error) {
	protocol := "chatgpt_app"
	if s.gatewayService != nil && s.gatewayService.LegacyImagesEnabled(ctx) {
		protocol = "legacy"
	} else if (s.gatewayService == nil || !s.gatewayService.RuntimeSettingsAvailable()) && s.settingRepo != nil {
		values, err := s.settingRepo.GetMultiple(ctx, []string{domain.SettingKeyOpenAIImagesLegacyEnabled})
		if err != nil {
			return nil, fmt.Errorf("load image protocol: %w", err)
		}
		if strings.EqualFold(values[domain.SettingKeyOpenAIImagesLegacyEnabled], "true") {
			protocol = "legacy"
		}
	}
	if s.apiKeyService == nil {
		return &MediaStudioConfig{StorageAvailable: true, OpenAIImagesProtocol: protocol}, nil
	}

	available, err := s.apiKeyService.GetAvailableGroups(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get available media studio groups: %w", err)
	}

	groups := make([]MediaStudioGroupOption, 0, len(available))
	for _, group := range available {
		if !group.IsActive() {
			continue
		}
		var native map[string]string
		var sources gatewaycore.VideoSources
		var discovered []string
		if catalog, ok := s.modelCatalog.(mediaVideoCatalog); ok && group.Platform == domain.PlatformMultimodal {
			discovered, sources = catalog.GetAvailableModelsWithVideoSources(ctx, &group.ID, group.Platform)
			native = sources.SeedanceModels()
		} else if catalog, ok := s.modelCatalog.(interface {
			AvailableMediaModels(context.Context, int64) ([]string, map[string]string)
		}); ok && group.Platform == domain.PlatformMultimodal {
			discovered, native = catalog.AvailableMediaModels(ctx, group.ID)
		} else {
			discovered, sources = s.discoverGroupModels(ctx, group)
		}
		models := resolveGroupModels(group, discovered)
		byModality, err := s.classifyGroupModels(ctx, group, models, native, sources)
		if err != nil {
			return nil, err
		}
		rateMultiplier := group.RateMultiplier
		if rateMultiplier <= 0 {
			rateMultiplier = 1.0
		}
		for _, mediaType := range []string{"image", "video", "audio", "chat"} {
			modalityModels := byModality[mediaType]
			if len(modalityModels) == 0 {
				continue
			}
			option := MediaStudioGroupOption{
				videoSources:   sources,
				GroupID:        group.ID,
				GroupName:      group.Name,
				Platform:       group.Platform,
				MediaType:      mediaType,
				RateMultiplier: domain.QuantizeUsageBillingAmount(rateMultiplier),
				Models:         modalityModels,
			}
			s.enrichGroupOptionPricing(ctx, userID, &option, group)
			switch mediaType {
			case "image":
				option.OpenAIImagesProtocol = s.imageProtocolForGroup(ctx, option, protocol)
			case "video":
				option.seedanceModels = native
			}
			groups = append(groups, option)
		}
	}
	return &MediaStudioConfig{
		Groups:               groups,
		OpenAIImagesProtocol: protocol,
		StorageAvailable:     true,
	}, nil
}

func (s *MediaStudioService) enrichGroupOptionPricing(
	ctx context.Context,
	userID int64,
	option *MediaStudioGroupOption,
	group domain.Group,
) {
	if option == nil {
		return
	}
	groupCopy := group
	groupCopy.CompileModelPricingIndex()
	groupID := groupCopy.ID
	apiKey := &domain.APIKey{UserID: userID, GroupID: &groupID, Group: &groupCopy}

	baseMultiplier := groupCopy.RateMultiplier
	if baseMultiplier <= 0 {
		baseMultiplier = 1.0
	}
	if s.gatewayService != nil {
		baseMultiplier = s.mediaStudioBaseRateMultiplier(ctx, apiKey, userID, groupCopy.ID)
	}

	effectiveMultiplier := baseMultiplier
	switch option.MediaType {
	case "image":
		effectiveMultiplier = domain.ResolveImageRateMultiplier(apiKey, baseMultiplier)
	case "video":
		if s.gatewayService != nil {
			effectiveMultiplier = s.gatewayService.MultimodalVideoRateMultiplier(ctx, apiKey, userID, groupCopy.ID)
		} else if groupCopy.VideoRateMultiplier > 0 {
			effectiveMultiplier = groupCopy.VideoRateMultiplier
		}
	}
	option.RateMultiplier = domain.QuantizeUsageBillingAmount(effectiveMultiplier)

	if option.MediaType != "image" || len(option.Models) == 0 {
		return
	}

	pricingMap := make(map[string]MediaStudioImagePricing, len(option.Models))
	for _, model := range option.Models {
		pricing := s.resolveImageModelUnitPricing(ctx, model, apiKey, &groupCopy, effectiveMultiplier)
		if pricing.MinPrice != nil {
			pricingMap[model] = pricing
		}
	}
	if len(pricingMap) > 0 {
		option.ImagePricing = pricingMap
	}
}

func (s *MediaStudioService) resolveImageModelUnitPricing(
	ctx context.Context,
	model string,
	apiKey *domain.APIKey,
	group *domain.Group,
	multiplier float64,
) MediaStudioImagePricing {
	calcTier := func(tier string, groupFallback *float64) *float64 {
		if s.gatewayService != nil {
			cost, err := s.gatewayService.CalculateOpenAIImageCost(ctx, model, apiKey, &domain.OpenAIForwardResult{
				ImageCount: 1,
				ImageSize:  tier,
			}, multiplier)
			if err == nil && cost != nil && cost.ActualCost >= 0 {
				v := domain.QuantizeUsageBillingAmount(cost.ActualCost)
				return &v
			}
		}
		if groupFallback != nil && *groupFallback >= 0 {
			v := domain.QuantizeUsageBillingAmount(*groupFallback * multiplier)
			return &v
		}
		return nil
	}

	var p1k, p2k, p4k *float64
	if group != nil {
		p1k = calcTier("1K", group.ImagePrice1K)
		p2k = calcTier("2K", group.ImagePrice2K)
		p4k = calcTier("4K", group.ImagePrice4K)
	} else {
		p1k = calcTier("1K", nil)
		p2k = calcTier("2K", nil)
		p4k = calcTier("4K", nil)
	}

	pricing := MediaStudioImagePricing{
		Price1K:  p1k,
		Price2K:  p2k,
		Price4K:  p4k,
		Currency: "USD",
	}
	for _, ptr := range []*float64{p1k, p2k, p4k} {
		if ptr == nil {
			continue
		}
		if pricing.MinPrice == nil || *ptr < *pricing.MinPrice {
			v := *ptr
			pricing.MinPrice = &v
		}
		if pricing.MaxPrice == nil || *ptr > *pricing.MaxPrice {
			v := *ptr
			pricing.MaxPrice = &v
		}
	}
	return pricing
}

type MediaStudioModel struct {
	ID               string         `json:"id"`
	VideoResolutions []string       `json:"video_resolutions,omitempty"`
	MaxVideoSeconds  int            `json:"max_video_seconds,omitempty"`
	Attributes       map[string]any `json:"attributes,omitempty"`
	Limits           map[string]any `json:"limits,omitempty"`
	OwnedBy          string         `json:"owned_by,omitempty"`
}

func (s *MediaStudioService) ListModels(
	ctx context.Context,
	userID int64,
	groupID int64,
	mediaType string,
) ([]MediaStudioModel, error) {
	mediaType = gatewayprotocol.NormalizeMediaStudioMediaType(mediaType)
	if mediaType == "" || groupID <= 0 {
		return nil, ErrMediaStudioGroupRouteInvalid
	}

	config, err := s.GetAvailableGroups(ctx, userID)
	if err != nil {
		return nil, err
	}
	var selected *MediaStudioGroupOption
	for index := range config.Groups {
		if config.Groups[index].GroupID == groupID && config.Groups[index].MediaType == mediaType {
			selected = &config.Groups[index]
			break
		}
	}
	if selected == nil {
		return nil, ErrMediaStudioGroupUnavailable
	}

	channelLimits, err := s.studioChannelVideoLimits(ctx, selected, selected.Models)
	if err != nil {
		return nil, fmt.Errorf("load channel video rules: %w", err)
	}
	models := make([]MediaStudioModel, 0, len(selected.Models))
	for _, model := range selected.Models {
		item := MediaStudioModel{ID: model}
		videoRules, thirdParty := selected.videoSources.StudioRules(model)
		if target := selected.seedanceModels[model]; target != "" && !thirdParty {
			item.VideoResolutions = mediaprotocol.SeedanceResolutions(target)
			item.MaxVideoSeconds = mediaprotocol.SeedanceMaxSeconds(target)
		}
		if s.customModelCapabilities != nil {
			raw, configured, err := s.customModelCapabilities.ResolveModelAttributes(ctx, model)
			if err != nil {
				return nil, fmt.Errorf("resolve media model attributes: %w", err)
			}
			if configured {
				if block := appcatalog.ModelAttributesForModality(raw, mediaType); len(block) > 0 {
					item.Attributes = block
				}
			}
			limits, limitsConfigured, err := s.customModelCapabilities.ResolveMediaLimits(ctx, model)
			if err != nil {
				return nil, fmt.Errorf("resolve media model limits: %w", err)
			}
			if limitsConfigured {
				item.Limits = limits
			}
		}
		if mediaType == "video" {
			item.Limits = appcatalog.IntersectVideoLimits(item.Limits, channelLimits[model])
			videoRules = appcatalog.ApplyVideoDuration(item.Limits, videoRules)
		}
		if thirdParty && mediaType == "video" {
			if _, exclusive := selected.videoSources.Rules(model); exclusive {
				item.OwnedBy = gatewaycore.ThirdPartyVideoSource
			}
			item.Limits = thirdPartyVideoLimits(item.Limits, videoRules)
		} else if mediaType == "video" && item.MaxVideoSeconds > 0 {
			item.Limits = arkVideoLimits(item.Limits, selected.seedanceModels[model])
		}
		models = append(models, item)
	}
	return models, nil
}

// EstimateCost 用 sub2api 本地计价链路估算一次媒体生成的消耗。
// 价格只来自分组/渠道的显式定价，缺少价格时直接返回错误，不做任何价格猜测。
func (s *MediaStudioService) EstimateCost(
	ctx context.Context,
	userID int64,
	req MediaStudioCostEstimateRequest,
) (*MediaStudioCostEstimate, error) {
	mediaType := gatewayprotocol.NormalizeMediaStudioMediaType(req.MediaType)
	model := strings.TrimSpace(req.Model)
	if mediaType == "" || req.GroupID <= 0 || model == "" {
		return nil, ErrMediaStudioGroupRouteInvalid
	}
	if s.gatewayService == nil {
		return nil, ErrMediaStudioCostEstimateUnavailable
	}

	config, err := s.GetAvailableGroups(ctx, userID)
	if err != nil {
		return nil, err
	}
	var selected *MediaStudioGroupOption
	for index := range config.Groups {
		if config.Groups[index].GroupID == req.GroupID && config.Groups[index].MediaType == mediaType {
			selected = &config.Groups[index]
			break
		}
	}
	if selected == nil {
		return nil, ErrMediaStudioGroupUnavailable
	}

	group, err := s.groupRepo.GetByID(ctx, req.GroupID)
	if err != nil {
		return nil, fmt.Errorf("get media studio group %d: %w", req.GroupID, err)
	}
	if group == nil || !group.IsActive() {
		return nil, ErrMediaStudioGroupUnavailable
	}
	// 仓库返回的分组不带模型定价索引，这里按网关鉴权的同样方式编译一次；
	// 否则逐模型定价永远解析不到，会被误判为“未配置价格”。
	group.CompileModelPricingIndex()

	groupIDValue := group.ID
	apiKey := &domain.APIKey{UserID: userID, GroupID: &groupIDValue, Group: group}
	// Seedance has a deterministic reservation estimate. Other token prices
	// still require a completed response.
	seedance := selected.seedanceModels[model]
	videoRules, thirdPartyVideo := selected.videoSources.StudioRules(model)
	if thirdPartyVideo && seedance == "" {
		seedance = videoRules.SeedanceModel
	}
	if (seedance != "" || thirdPartyVideo) && !slices.Contains(selected.Models, model) {
		return nil, ErrMediaStudioGroupUnavailable
	}
	// multimodal 是逐模型定价分组，没有条目时会退化成 LiteLLM/兜底 token 价，
	// 这种情况交给图片/视频计价链路报“未配置价格”，不能误报为预估不可用。
	if resolved := s.gatewayService.ResolveOpenAIChannelPricing(ctx, model, apiKey); seedance == "" && resolved != nil &&
		resolved.Mode == domain.BillingModeToken && (mediaType != "image" || !group.ImageCountBilling) &&
		(!domain.IsMultimodal(group.Platform) ||
			resolved.Source == appbilling.PricingSourceGroup ||
			resolved.Source == appbilling.PricingSourceChannel) {
		return nil, ErrMediaStudioCostEstimateUnavailable
	}
	baseMultiplier := s.mediaStudioBaseRateMultiplier(ctx, apiKey, userID, group.ID)

	switch mediaType {
	case "video":
		channelLimits, err := s.studioChannelVideoLimits(ctx, selected, []string{model})
		if err != nil {
			return nil, err
		}
		limits := channelLimits[model]
		if s.customModelCapabilities != nil {
			global, _, err := s.customModelCapabilities.ResolveMediaLimits(ctx, model)
			if err != nil {
				return nil, err
			}
			limits = appcatalog.IntersectVideoLimits(global, limits)
		}
		videoRules = appcatalog.ApplyVideoDuration(limits, videoRules)
		resolution := domain.NormalizeVideoBillingResolutionOrDefault(req.Resolution)
		tierBilling := s.gatewayService.MultimodalVideoRequestTierBilling(ctx, apiKey, model)
		if tierBilling {
			// 按次计费的视频按请求分辨率档位取价；无法解析时保留空档位，
			// 让统一计价链路返回缺价，而不是静默折成 480p。
			resolution = gatewaycore.VideoBillingResolutionTier(req.Resolution)
		}
		durationSeconds := domain.NormalizeVideoBillingDurationSecondsOrDefault(req.Duration)
		if seedance != "" && !thirdPartyVideo {
			seconds := req.Duration
			if seconds == 0 {
				seconds = domain.VideoBillingDefaultDurationSeconds
			}
			resolution, durationSeconds, err = gatewaycore.SeedanceVideoDimensions(seedance, req.Resolution, seconds, tierBilling)
			if err != nil {
				return nil, ErrMediaStudioGroupRouteInvalid.WithCause(err)
			}
		} else if thirdPartyVideo {
			if tierBilling && videoRules.Resolution == "" && strings.TrimSpace(req.Resolution) == "" {
				return nil, ErrMediaStudioGroupRouteInvalid
			}
			durationSeconds, resolution, err = videoRules.Settings(req.Duration, req.Resolution)
			if err != nil {
				return nil, ErrMediaStudioGroupRouteInvalid.WithCause(err)
			}
		}
		if err := appcatalog.ValidateVideoEstimate(limits, durationSeconds, resolution, req.HasVideoInput); err != nil {
			return nil, err
		}
		cost, err := s.gatewayService.CalculateOpenAIVideoCost(ctx, model, apiKey, &domain.OpenAIForwardResult{
			SeedanceModel: seedance, VideoHasInput: req.HasVideoInput, ThirdPartyVideo: thirdPartyVideo,
			VideoCount:           1,
			VideoResolution:      resolution,
			VideoDurationSeconds: durationSeconds,
		}, s.gatewayService.MultimodalVideoRateMultiplier(ctx, apiKey, userID, group.ID))
		if err != nil {
			return nil, s.videoPriceNotConfiguredError(ctx, model, req.Resolution, apiKey, err)
		}
		if cost == nil {
			return nil, s.videoPriceNotConfiguredError(ctx, model, req.Resolution, apiKey, nil)
		}
		currency := cost.Currency
		if currency == "" {
			currency = "USD"
		}
		return &MediaStudioCostEstimate{
			Amount:          domain.QuantizeUsageBillingAmount(cost.ActualCost),
			Currency:        currency,
			BillingMode:     cost.BillingMode,
			Model:           model,
			Resolution:      resolution,
			DurationSeconds: durationSeconds,
		}, nil
	case "image":
		if req.OutputFormat == "gif" && strings.EqualFold(strings.TrimSpace(req.Size), "auto") {
			return nil, ErrMediaStudioCostEstimateUnavailable
		}
		count := req.Count
		if count <= 0 {
			count = 1
		}
		if count > 10 {
			return nil, ErrMediaStudioGroupRouteInvalid
		}
		if req.OutputFormat == "svg" && count != 1 {
			return nil, ErrMediaStudioGroupRouteInvalid
		}
		if req.OutputFormat == "gif" {
			frames := gatewaycore.DefaultOpenAIImagesGIFFrameCount
			if req.FrameCount != nil {
				frames = *req.FrameCount
			}
			if frames < 2 || frames > 16 {
				return nil, ErrMediaStudioGroupRouteInvalid
			}
			if group.ImageCountBilling {
				count *= frames
			}
		}
		cost, err := s.gatewayService.CalculateOpenAIImageCost(ctx, model, apiKey, &domain.OpenAIForwardResult{
			ImageCount: count,
			ImageSize:  domain.NormalizeImageBillingTierOrDefault(req.Size),
		}, domain.ResolveImageRateMultiplier(apiKey, baseMultiplier))
		if err != nil {
			return nil, appbilling.ErrImagePriceNotConfigured.WithCause(err)
		}
		if cost == nil {
			return nil, appbilling.ErrImagePriceNotConfigured
		}
		return &MediaStudioCostEstimate{
			Amount:      domain.QuantizeUsageBillingAmount(cost.ActualCost),
			Currency:    "USD",
			BillingMode: cost.BillingMode,
			Model:       model,
			ImageCount:  count,
		}, nil
	default:
		return nil, ErrMediaStudioCostEstimateUnavailable
	}
}

func (s *MediaStudioService) videoPriceNotConfiguredError(
	ctx context.Context,
	model string,
	resolution string,
	apiKey *domain.APIKey,
	cause error,
) error {
	return s.gatewayService.VideoPriceNotConfiguredError(ctx, apiKey, model, resolution, cause)
}

// mediaStudioBaseRateMultiplier 复刻用量结算的基础倍率口径：
// 系统默认倍率，分组绑定时改用用户在该分组上的有效倍率。
func (s *MediaStudioService) mediaStudioBaseRateMultiplier(
	ctx context.Context,
	apiKey *domain.APIKey,
	userID int64,
	groupID int64,
) float64 {
	baseMultiplier := s.gatewayService.DefaultRateMultiplier()
	if apiKey != nil && apiKey.Group != nil && groupID > 0 {
		baseMultiplier = appbilling.RateForKey(ctx, apiKey, userID, groupID, apiKey.Group.RateMultiplier, s.gatewayService.ResolveUserGroupRateMultiplier)
	}
	return baseMultiplier
}

func (s *MediaStudioService) EnsureAPIKey(
	ctx context.Context,
	userID int64,
	mediaType string,
	groupID int64,
) (*domain.APIKey, error) {
	mediaType = gatewayprotocol.NormalizeMediaStudioMediaType(mediaType)
	if mediaType == "" || groupID <= 0 {
		return nil, ErrMediaStudioGroupRouteInvalid
	}

	config, err := s.GetAvailableGroups(ctx, userID)
	if err != nil {
		return nil, err
	}
	var selected *MediaStudioGroupOption
	for index := range config.Groups {
		if config.Groups[index].GroupID == groupID && config.Groups[index].MediaType == mediaType {
			selected = &config.Groups[index]
			break
		}
	}
	if selected == nil {
		return nil, ErrMediaStudioGroupUnavailable
	}

	s.keyMu.Lock()
	defer s.keyMu.Unlock()

	name := domain.MediaStudioAPIKeyName
	keys, err := s.apiKeyService.SearchAPIKeys(ctx, userID, name, 1000)
	if err != nil {
		return nil, fmt.Errorf("find media studio api key: %w", err)
	}
	var existing *domain.APIKey
	for _, key := range keys {
		if !strings.EqualFold(strings.TrimSpace(key.Name), name) {
			continue
		}
		if key.GroupID == nil || *key.GroupID != groupID {
			continue
		}
		if existing == nil || key.ID < existing.ID {
			keyCopy := key
			existing = &keyCopy
		}
	}
	if existing != nil {
		return existing, nil
	}

	groupIDValue := selected.GroupID
	// The allowed media type, group and owner were resolved above. Bind a migrated
	// managed key once, through the same authorized workflow as a new session.
	claimed, err := s.apiKeyService.ClaimMigratedMediaStudioKey(ctx, userID, groupIDValue)
	if err != nil {
		return nil, err
	}
	if claimed != nil {
		s.apiKeyService.InvalidateAuthCacheByKey(ctx, claimed.Key)
		return claimed, nil
	}
	created, err := s.apiKeyService.CreateMediaStudioAPIKey(ctx, userID, identity.CreateAPIKeyRequest{
		Name:    name,
		GroupID: &groupIDValue,
	})
	if err != nil {
		if retryKeys, retryErr := s.apiKeyService.SearchAPIKeys(ctx, userID, name, 1000); retryErr == nil {
			for index := range retryKeys {
				key := &retryKeys[index]
				if strings.EqualFold(strings.TrimSpace(key.Name), name) &&
					key.GroupID != nil &&
					*key.GroupID == groupID {
					return &retryKeys[index], nil
				}
			}
		}
		return nil, fmt.Errorf("create media studio api key: %w", err)
	}
	return created, nil
}

func resolveGroupModels(group domain.Group, discovered []string) []string {
	defaults := approuting.DefaultModelsListCandidateIDs(group.Platform)
	if group.Platform == domain.PlatformMultimodal && discovered != nil && len(discovered) == 0 {
		defaults = nil
	}

	if group.ModelAllowlistEnabled() {
		source := discovered
		if len(source) > 0 {
			if group.Platform == domain.PlatformAnthropic {
				source = mergeMediaStudioModelIDs(source, defaults)
			}
		} else {
			exactAllowlist := make([]string, 0, len(group.ModelAllowlist.Models))
			for _, raw := range group.ModelAllowlist.Models {
				model := strings.TrimSpace(raw)
				if model != "" && !strings.Contains(model, "*") {
					exactAllowlist = append(exactAllowlist, model)
				}
			}
			source = mergeMediaStudioModelIDs(defaults, exactAllowlist)
		}
		return filterConcreteMediaStudioModels(group.ModelAllowlist.FilterForListing(source))
	}

	if group.CustomModelsListEnabled() {
		if len(discovered) > 0 {
			source := discovered
			if group.Platform == domain.PlatformAnthropic {
				source = mergeMediaStudioModelIDs(source, defaults)
			}
			return filterConcreteMediaStudioModels(filterMediaStudioCustomModelsList(source, group.ModelsListConfig.Models))
		}
		return filterConcreteMediaStudioModels(group.ModelsListConfig.Models)
	}

	if len(discovered) > 0 {
		return filterConcreteMediaStudioModels(discovered)
	}
	if group.Platform == domain.PlatformOpenAI && discovered != nil {
		return nil
	}
	return filterConcreteMediaStudioModels(defaults)
}

func (s *MediaStudioService) discoverGroupModels(ctx context.Context, group domain.Group) ([]string, gatewaycore.VideoSources) {
	var sources gatewaycore.VideoSources
	if s.modelCatalog == nil {
		return nil, sources
	}
	gid := group.ID
	discover := func(platform string) []string {
		if catalog, ok := s.modelCatalog.(mediaVideoCatalog); ok && platform == domain.PlatformMultimodal {
			var ids []string
			ids, sources = catalog.GetAvailableModelsWithVideoSources(ctx, &gid, platform)
			return ids
		}
		return s.modelCatalog.GetAvailableModels(ctx, &gid, platform)
	}
	if group.Platform == domain.PlatformComposite {
		schedulable := s.modelCatalog.GetSchedulablePlatforms(ctx, &gid)
		var models []string
		for _, platform := range []string{
			domain.PlatformAnthropic, domain.PlatformGemini, domain.PlatformOpenAI, domain.PlatformAntigravity, domain.PlatformGrok,
			domain.PlatformKimi, domain.PlatformZhipu, domain.PlatformDeepseek, domain.PlatformMiniMax,
			domain.PlatformOpenCodeGo, domain.PlatformCommandCode, domain.PlatformCline, domain.PlatformTypeSafe, domain.PlatformMultimodal,
		} {
			pModels := discover(platform)
			if pModels == nil {
				if _, ok := schedulable[platform]; ok {
					pModels = approuting.DefaultModelsListCandidateIDs(platform)
				}
			}
			models = append(models, pModels...)
		}
		if routeModels, err := s.modelCatalog.GetCompositeRouteModels(ctx, &gid, "", true); err == nil {
			models = append(models, routeModels...)
		}
		return normalizeMediaStudioModels(models), sources.ExplicitOnly()
	}
	models := discover(group.Platform)
	return models, sources
}

func (s *MediaStudioService) classifyGroupModels(
	ctx context.Context,
	group domain.Group,
	models []string,
	native map[string]string,
	sources gatewaycore.VideoSources,
) (map[string][]string, error) {
	byModality := map[string][]string{
		"image": nil,
		"video": nil,
		"audio": nil,
		"chat":  nil,
	}
	for _, model := range models {
		var customImage, customVideo, customAudio bool
		if s.customModelCapabilities != nil {
			var err error
			if customImage, err = s.customModelCapabilities.HasCapability(ctx, model, "image"); err != nil {
				return nil, fmt.Errorf("resolve media model image capability: %w", err)
			}
			if customVideo, err = s.customModelCapabilities.HasCapability(ctx, model, "video"); err != nil {
				return nil, fmt.Errorf("resolve media model video capability: %w", err)
			}
			if customAudio, err = s.customModelCapabilities.HasCapability(ctx, model, "audio"); err != nil {
				return nil, fmt.Errorf("resolve media model audio capability: %w", err)
			}
		}

		if customImage || customVideo || customAudio {
			if customImage && mediaStudioPlatformSupportsImage(group.Platform) {
				byModality["image"] = append(byModality["image"], model)
			}
			if customVideo {
				supported := mediaStudioPlatformSupportsVideo(group.Platform)
				if !supported && s.customModelCapabilities != nil {
					if _, configured, err := s.customModelCapabilities.ResolveVideoAPIType(ctx, model); err == nil && configured {
						supported = true
					}
				}
				if supported {
					byModality["video"] = append(byModality["video"], model)
				}
			}
			if customAudio {
				byModality["audio"] = append(byModality["audio"], model)
			}
			continue
		}
		if modes, declared := sources.OutputModalities(model); declared {
			for _, mode := range modes {
				switch mode {
				case "image", "video", "audio":
					byModality[mode] = append(byModality[mode], model)
				case "text":
					if mediaStudioPlatformSupportsChat(group.Platform) {
						byModality["chat"] = append(byModality["chat"], model)
					}
				}
			}
			continue
		}

		if native[model] != "" || isBuiltInMediaStudioVideoModel(model) {
			if mediaStudioPlatformSupportsVideo(group.Platform) {
				byModality["video"] = append(byModality["video"], model)
			}
			continue
		}
		if isBuiltInMediaStudioImageModel(model) {
			if mediaStudioPlatformSupportsImage(group.Platform) {
				byModality["image"] = append(byModality["image"], model)
			}
			continue
		}
		if group.IsImageGenerationGroup() {
			if len(modelcatalog.KnownFallback(model)) > 0 {
				if mediaStudioPlatformSupportsChat(group.Platform) {
					byModality["chat"] = append(byModality["chat"], model)
				}
				continue
			}
			byModality["image"] = append(byModality["image"], model)
			continue
		}
		if _, thirdParty := sources.Rules(model); thirdParty {
			if mediaStudioPlatformSupportsVideo(group.Platform) {
				byModality["video"] = append(byModality["video"], model)
			}
			continue
		}
		if mediaStudioPlatformSupportsChat(group.Platform) {
			byModality["chat"] = append(byModality["chat"], model)
		}
	}
	return byModality, nil
}

func mediaStudioPlatformSupportsImage(platform string) bool {
	switch platform {
	case domain.PlatformOpenAI, domain.PlatformGrok, domain.PlatformMultimodal, domain.PlatformComposite:
		return true
	default:
		return false
	}
}

func mediaStudioPlatformSupportsVideo(platform string) bool {
	switch platform {
	case domain.PlatformGrok, domain.PlatformMultimodal, domain.PlatformComposite:
		return true
	default:
		return false
	}
}

func mediaStudioPlatformSupportsChat(platform string) bool {
	return !domain.IsMultimodal(platform) && platform != domain.PlatformTypeSafe
}

func isBuiltInMediaStudioVideoModel(model string) bool {
	normalized := strings.ToLower(strings.TrimSpace(model))
	return strings.HasPrefix(normalized, "grok-imagine-video") ||
		strings.HasPrefix(normalized, "seedance") ||
		strings.HasPrefix(normalized, "dreamina-seedance") ||
		strings.Contains(normalized, "seedance")
}

func isBuiltInMediaStudioImageModel(model string) bool {
	if domain.IsOpenAIImageGenerationModel(model) {
		return true
	}
	normalized := strings.ToLower(strings.TrimSpace(model))
	return strings.HasPrefix(normalized, "seedream") || strings.Contains(normalized, "seedream")
}

func mergeMediaStudioModelIDs(primary, secondary []string) []string {
	merged := make([]string, 0, len(primary)+len(secondary))
	merged = append(merged, primary...)
	merged = append(merged, secondary...)
	return normalizeMediaStudioModels(merged)
}

func filterConcreteMediaStudioModels(models []string) []string {
	filtered := make([]string, 0, len(models))
	seen := make(map[string]struct{}, len(models))
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" || strings.Contains(model, "*") {
			continue
		}
		key := strings.ToLower(model)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		filtered = append(filtered, model)
	}
	return filtered
}

func filterMediaStudioCustomModelsList(availableModels, selectedModels []string) []string {
	if len(selectedModels) == 0 {
		return availableModels
	}
	allowed := make([]string, 0, len(availableModels))
	for _, model := range availableModels {
		model = strings.TrimSpace(model)
		if model != "" {
			allowed = append(allowed, model)
		}
	}
	filtered := make([]string, 0, len(selectedModels))
	for _, model := range selectedModels {
		model = strings.TrimSpace(model)
		if model == "" {
			continue
		}
		for _, pattern := range allowed {
			if strings.EqualFold(pattern, model) ||
				(strings.HasSuffix(pattern, "*") && strings.HasPrefix(strings.ToLower(model), strings.ToLower(strings.TrimSuffix(pattern, "*")))) {
				filtered = append(filtered, model)
				break
			}
		}
	}
	return normalizeMediaStudioModels(filtered)
}

func normalizeMediaStudioModels(models []string) []string {
	normalized := make([]string, 0, len(models))
	seen := make(map[string]struct{}, len(models))
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" {
			continue
		}
		key := strings.ToLower(model)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		normalized = append(normalized, model)
	}
	return normalized
}

// MediaAPIKeys is the capability consumed by MediaStudioService.
type MediaAPIKeys interface {
	ClaimMigratedMediaStudioKey(ctx context.Context, userID int64, groupID int64) (*domain.APIKey, error)
	CreateMediaStudioAPIKey(ctx context.Context, userID int64, req identity.CreateAPIKeyRequest) (*domain.APIKey, error)
	GetAvailableGroups(ctx context.Context, userID int64) ([]domain.Group, error)
	InvalidateAuthCacheByKey(ctx context.Context, key string)
	SearchAPIKeys(ctx context.Context, userID int64, keyword string, limit int) ([]domain.APIKey, error)
}

// MediaGateway is the capability consumed by MediaStudioService.
type MediaGateway interface {
	VideoRulesForGroup(context.Context, int64) (appcatalog.ChannelVideoRules, error)
	CalculateOpenAIImageCost(ctx context.Context, billingModel string, apiKey *domain.APIKey, result *domain.OpenAIForwardResult, multiplier float64) (*appbilling.CostBreakdown, error)
	CalculateOpenAIVideoCost(ctx context.Context, billingModel string, apiKey *domain.APIKey, result *domain.OpenAIForwardResult, multiplier float64) (*appbilling.CostBreakdown, error)
	DefaultRateMultiplier() float64
	ImageProtocolForGroup(ctx context.Context, groupID int64, platform string, protocol string) string
	LegacyImagesEnabled(ctx context.Context) bool
	MultimodalVideoRateMultiplier(ctx context.Context, apiKey *domain.APIKey, userID int64, groupID int64) float64
	MultimodalVideoRequestTierBilling(ctx context.Context, apiKey *domain.APIKey, model string) bool
	ResolveOpenAIChannelPricing(ctx context.Context, billingModel string, apiKey *domain.APIKey) *domain.ResolvedPricing
	ResolveUserGroupRateMultiplier(ctx context.Context, userID int64, groupID int64, groupDefaultMultiplier float64) float64
	RuntimeSettingsAvailable() bool
	VideoPriceNotConfiguredError(ctx context.Context, apiKey *domain.APIKey, model string, resolution string, cause error) error
}
