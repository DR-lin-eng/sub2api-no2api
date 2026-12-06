package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	appcatalog "github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	identity "github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

const SettingKeyMediaStudioGroupRoutes = "media_studio_group_routes"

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

type MediaStudioGroupRoute struct {
	GroupID   int64    `json:"group_id"`
	MediaType string   `json:"media_type"`
	Priority  int      `json:"priority"`
	Enabled   bool     `json:"enabled"`
	Models    []string `json:"models,omitempty"`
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

type MediaStudioGroupRoutes []MediaStudioGroupRoute

// MediaStudioCostEstimateRequest 描述媒体工坊提交前的计价输入。
type MediaStudioCostEstimateRequest struct {
	OutputFormat string `json:"output_format"`
	FrameCount   *int   `json:"frame_count"`
	MediaType    string `json:"media_type"`
	GroupID      int64  `json:"group_id"`
	Model        string `json:"model"`
	Resolution   string `json:"resolution"`
	Duration     int    `json:"duration"`
	Size         string `json:"size"`
	Count        int    `json:"count"`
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
	keyMu                   sync.Mutex
}

func NewMediaStudioService(
	settingRepo ports.SettingRepository,
	groupRepo ports.GroupRepository,
	apiKeyService MediaAPIKeys,
	customModelCapabilities ports.CustomModelCapabilityResolver,
	gatewayService MediaGateway,
) *MediaStudioService {
	return &MediaStudioService{
		settingRepo:             settingRepo,
		groupRepo:               groupRepo,
		apiKeyService:           nilcontract.Normalize[MediaAPIKeys](apiKeyService),
		customModelCapabilities: customModelCapabilities,
		gatewayService:          nilcontract.Normalize[MediaGateway](gatewayService),
	}
}

func ProvideMediaStudioService(
	settingRepo ports.SettingRepository,
	groupRepo ports.GroupRepository,
	apiKeyService MediaAPIKeys,
	customModelCapabilities ports.CustomModelCapabilityResolver,
	gatewayService MediaGateway,
) *MediaStudioService {
	return NewMediaStudioService(
		settingRepo,
		groupRepo,
		apiKeyService,
		customModelCapabilities,
		gatewayService,
	)
}

func (s *MediaStudioService) GetGroupRoutes(ctx context.Context) (MediaStudioGroupRoutes, error) {
	if s == nil || s.settingRepo == nil {
		return emptyMediaStudioGroupRoutes(), nil
	}
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyMediaStudioGroupRoutes)
	if err != nil {
		if errors.Is(err, domain.ErrSettingNotFound) {
			return emptyMediaStudioGroupRoutes(), nil
		}
		return nil, fmt.Errorf("get media studio group routes: %w", err)
	}
	if strings.TrimSpace(raw) == "" {
		return emptyMediaStudioGroupRoutes(), nil
	}

	var routes MediaStudioGroupRoutes
	if err := json.Unmarshal([]byte(raw), &routes); err != nil {
		var legacy map[string][]MediaStudioGroupRoute
		if legacyErr := json.Unmarshal([]byte(raw), &legacy); legacyErr != nil {
			return nil, fmt.Errorf("decode media studio group routes: %w", err)
		}
		routes = flattenLegacyMediaStudioGroupRoutes(legacy)
	}
	return s.resolveGroupRouteMediaTypes(ctx, normalizeMediaStudioGroupRoutes(routes)), nil
}

// resolveGroupRouteMediaTypes backfills the modality for routes saved before
// media types were part of the configuration. Each group keeps exactly one
// modality, so the first resolvable capability wins.
func (s *MediaStudioService) resolveGroupRouteMediaTypes(
	ctx context.Context,
	routes MediaStudioGroupRoutes,
) MediaStudioGroupRoutes {
	for index := range routes {
		if routes[index].MediaType != "" {
			continue
		}
		routes[index].MediaType = s.inferGroupMediaType(ctx, routes[index].Models)
	}
	return routes
}

func (s *MediaStudioService) inferGroupMediaType(ctx context.Context, models []string) string {
	if s.customModelCapabilities == nil {
		return "image"
	}
	for _, model := range models {
		for _, capability := range []string{"video", "audio", "image"} {
			ok, err := s.customModelCapabilities.HasCapability(ctx, model, capability)
			if err != nil {
				return "image"
			}
			if ok {
				return capability
			}
		}
	}
	return "image"
}

func (s *MediaStudioService) SaveGroupRoutes(ctx context.Context, routes MediaStudioGroupRoutes) (MediaStudioGroupRoutes, error) {
	normalized, err := s.validateGroupRoutes(ctx, routes)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(normalized)
	if err != nil {
		return nil, fmt.Errorf("encode media studio group routes: %w", err)
	}
	if err := s.settingRepo.Set(ctx, SettingKeyMediaStudioGroupRoutes, string(payload)); err != nil {
		return nil, fmt.Errorf("save media studio group routes: %w", err)
	}
	return normalized, nil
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
	routes, err := s.GetGroupRoutes(ctx)
	if err != nil {
		return nil, err
	}
	if s.apiKeyService == nil {
		return &MediaStudioConfig{StorageAvailable: true, OpenAIImagesProtocol: protocol}, nil
	}

	available, err := s.apiKeyService.GetAvailableGroups(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get available media studio groups: %w", err)
	}
	availableByID := make(map[int64]domain.Group, len(available))
	for _, group := range available {
		availableByID[group.ID] = group
	}

	groups := s.resolveGroupOptions(routes, availableByID)
	for index := range groups {
		groupModel, ok := availableByID[groups[index].GroupID]
		if ok {
			s.enrichGroupOptionPricing(ctx, userID, &groups[index], groupModel)
		}
		if groups[index].MediaType == "image" {
			groups[index].OpenAIImagesProtocol = s.imageProtocolForGroup(ctx, groups[index], protocol)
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
	ID         string         `json:"id"`
	Attributes map[string]any `json:"attributes,omitempty"`
	Limits     map[string]any `json:"limits,omitempty"`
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
	if mediaType != "chat" && s.customModelCapabilities == nil {
		return []MediaStudioModel{}, nil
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

	models := make([]MediaStudioModel, 0, len(selected.Models))
	for _, model := range selected.Models {
		if mediaType != "chat" {
			ok, err := s.customModelCapabilities.HasCapability(ctx, model, mediaType)
			if err != nil {
				return nil, fmt.Errorf("resolve media model capability: %w", err)
			}
			if !ok {
				continue
			}
		}
		item := MediaStudioModel{ID: model}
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
	// token 计费必须等上游返回用量才能计价，提交前不做金额臆测。
	// multimodal 是逐模型定价分组，没有条目时会退化成 LiteLLM/兜底 token 价，
	// 这种情况交给图片/视频计价链路报“未配置价格”，不能误报为预估不可用。
	if resolved := s.gatewayService.ResolveOpenAIChannelPricing(ctx, model, apiKey); resolved != nil &&
		resolved.Mode == domain.BillingModeToken && (mediaType != "image" || !group.ImageCountBilling) &&
		(!domain.IsMultimodal(group.Platform) ||
			resolved.Source == appbilling.PricingSourceGroup ||
			resolved.Source == appbilling.PricingSourceChannel) {
		return nil, ErrMediaStudioCostEstimateUnavailable
	}
	baseMultiplier := s.mediaStudioBaseRateMultiplier(ctx, apiKey, userID, group.ID)

	switch mediaType {
	case "video":
		resolution := domain.NormalizeVideoBillingResolutionOrDefault(req.Resolution)
		if s.gatewayService.MultimodalVideoRequestTierBilling(ctx, apiKey, model) {
			// 按次计费的视频按请求分辨率档位取价；无法解析时保留空档位，
			// 让统一计价链路返回缺价，而不是静默折成 480p。
			resolution = gatewaycore.VideoBillingResolutionTier(req.Resolution)
		}
		durationSeconds := domain.NormalizeVideoBillingDurationSecondsOrDefault(req.Duration)
		cost, err := s.gatewayService.CalculateOpenAIVideoCost(ctx, model, apiKey, &domain.OpenAIForwardResult{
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
		return &MediaStudioCostEstimate{
			Amount:          domain.QuantizeUsageBillingAmount(cost.ActualCost),
			Currency:        "USD",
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
		baseMultiplier = s.gatewayService.ResolveUserGroupRateMultiplier(
			ctx, userID, groupID, apiKey.Group.RateMultiplier,
		)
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

func (s *MediaStudioService) validateGroupRoutes(ctx context.Context, routes MediaStudioGroupRoutes) (MediaStudioGroupRoutes, error) {
	normalized := normalizeMediaStudioGroupRoutes(routes)
	for index := range normalized {
		entry := &normalized[index]
		if entry.GroupID <= 0 || entry.Priority < 0 {
			return nil, ErrMediaStudioGroupRouteInvalid
		}
		mediaType := gatewayprotocol.NormalizeMediaStudioMediaType(entry.MediaType)
		if mediaType == "" {
			return nil, fmt.Errorf("%w: group %d has an invalid media type", ErrMediaStudioGroupRouteInvalid, entry.GroupID)
		}
		entry.MediaType = mediaType
		if len(entry.Models) > 200 {
			return nil, fmt.Errorf("%w: group %d has too many models", ErrMediaStudioGroupRouteInvalid, entry.GroupID)
		}
		for _, model := range entry.Models {
			if len(model) > 255 {
				return nil, fmt.Errorf("%w: group %d has an invalid model name", ErrMediaStudioGroupRouteInvalid, entry.GroupID)
			}
		}
		group, err := s.groupRepo.GetByID(ctx, entry.GroupID)
		if err != nil {
			return nil, fmt.Errorf("get media studio group %d: %w", entry.GroupID, err)
		}
		if group == nil || !group.IsActive() {
			return nil, ErrMediaStudioGroupUnavailable
		}
		if entry.MediaType == "chat" && domain.IsMultimodal(group.Platform) {
			return nil, fmt.Errorf("%w: multimodal group %d does not support chat", ErrMediaStudioGroupRouteInvalid, entry.GroupID)
		}
	}
	return normalized, nil
}

func (s *MediaStudioService) resolveGroupOptions(
	entries []MediaStudioGroupRoute,
	available map[int64]domain.Group,
) []MediaStudioGroupOption {
	options := make([]MediaStudioGroupOption, 0, len(entries))
	for _, entry := range entries {
		if !entry.Enabled {
			continue
		}
		group, ok := available[entry.GroupID]
		if !ok || !group.IsActive() {
			continue
		}
		rateMultiplier := group.RateMultiplier
		if rateMultiplier <= 0 {
			rateMultiplier = 1.0
		}
		options = append(options, MediaStudioGroupOption{
			GroupID:        group.ID,
			GroupName:      group.Name,
			Platform:       group.Platform,
			MediaType:      entry.MediaType,
			RateMultiplier: domain.QuantizeUsageBillingAmount(rateMultiplier),
			Models:         append([]string(nil), entry.Models...),
		})
	}
	return options
}

type mediaStudioRouteKey struct {
	groupID   int64
	mediaType string
}

func normalizeMediaStudioGroupRoutes(routes MediaStudioGroupRoutes) MediaStudioGroupRoutes {
	byRoute := make(map[mediaStudioRouteKey]MediaStudioGroupRoute, len(routes))
	for _, entry := range routes {
		if entry.GroupID <= 0 {
			continue
		}
		mediaType := gatewayprotocol.NormalizeMediaStudioMediaType(entry.MediaType)
		key := mediaStudioRouteKey{groupID: entry.GroupID, mediaType: mediaType}
		current, exists := byRoute[key]
		if !exists || entry.Priority < current.Priority {
			current.Priority = entry.Priority
		}
		current.GroupID = entry.GroupID
		current.Enabled = current.Enabled || entry.Enabled
		current.MediaType = mediaType
		current.Models = append(current.Models, entry.Models...)
		byRoute[key] = current
	}

	normalized := make(MediaStudioGroupRoutes, 0, len(byRoute))
	for _, entry := range byRoute {
		entry.Models = normalizeMediaStudioModels(entry.Models)
		normalized = append(normalized, entry)
	}
	sort.SliceStable(normalized, func(i, j int) bool {
		if normalized[i].Priority != normalized[j].Priority {
			return normalized[i].Priority < normalized[j].Priority
		}
		if normalized[i].GroupID != normalized[j].GroupID {
			return normalized[i].GroupID < normalized[j].GroupID
		}
		return normalized[i].MediaType < normalized[j].MediaType
	})
	for index := range normalized {
		normalized[index].Priority = index
	}
	return normalized
}

func flattenLegacyMediaStudioGroupRoutes(
	legacy map[string][]MediaStudioGroupRoute,
) MediaStudioGroupRoutes {
	flattened := make(MediaStudioGroupRoutes, 0)
	for _, mediaType := range []string{"image", "video", "audio", "chat"} {
		for _, entry := range legacy[mediaType] {
			if entry.MediaType == "" {
				entry.MediaType = mediaType
			}
			flattened = append(flattened, entry)
		}
	}
	return flattened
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

func emptyMediaStudioGroupRoutes() MediaStudioGroupRoutes {
	return MediaStudioGroupRoutes{}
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
