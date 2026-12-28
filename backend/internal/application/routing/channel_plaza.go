package routing

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

const plazaCacheTTL = 45 * time.Second

type plazaCacheKey struct {
	autoPublicModels bool
	withModelSource  bool
	cnyEnabled       bool
}

func (k plazaCacheKey) sfKey() string {
	return fmt.Sprintf("plaza:%t:%t:%t", k.autoPublicModels, k.withModelSource, k.cnyEnabled)
}

type plazaSnapshot struct {
	groups   []PlazaGroup
	loadedAt time.Time
}

// PlazaModelCapabilities describes display-only model metadata exposed in the
// compact plaza catalog so the UI can show context/cache/reasoning/vision tags.
type PlazaModelCapabilities struct {
	Mode                  string
	SupportsPromptCaching bool
	LongContextThreshold  int
	SupportsVision        bool
	SupportsReasoning     bool
}

// The same public name may be billed as video in an exclusive group and
// presented as a text model elsewhere. Never reuse another offer's card.
type plazaCapabilityKey struct {
	name    string
	pricing *domain.ChannelModelPricing
}

// PlazaOfficialPricing 模型广场展示用的 LiteLLM 官方参考价（USD per token）。
// 字段为 nil 表示官方数据中该项缺失（0 视为未配置）。
type PlazaOfficialPricing struct {
	InputPrice        *float64
	OutputPrice       *float64
	CacheWritePrice   *float64 // 5m 缓存写入（= LiteLLM cache_creation）
	CacheWrite1hPrice *float64 // 1h 缓存写入（LiteLLM cache_creation_above_1hr）
	CacheReadPrice    *float64
	Currency          string // "CNY" for RMB list prices; empty = USD
}

// PlazaCurrencyCNY marks plaza prices taken from the official RMB price list.
const PlazaCurrencyCNY = "CNY"

// PlazaModel 模型广场中单个模型条目：渠道定价 + 官方参考价。
type PlazaModel struct {
	Name            string
	Platform        string
	SupportsVideo   bool // Per offer, independent of the billing unit and other groups with the same alias.
	Pricing         *domain.ChannelModelPricing
	OfficialPricing *PlazaOfficialPricing
	Capabilities    *PlazaModelCapabilities
	Currency        string // "CNY" when Pricing is the official RMB price; empty = USD
}

// PlazaGroup 模型广场中以分组为顶层的条目。
//
// Models 合并渠道配置和本分组的可调度模型。专属分组的可见性在每个请求上单独判断。
type PlazaGroup struct {
	ID                   int64
	Name                 string
	Description          string
	I18n                 domain.GroupI18n
	Platform             string
	SubscriptionType     string
	RateMultiplier       float64
	SortOrder            int
	PeakRateEnabled      bool
	PeakStart            string
	PeakEnd              string
	PeakRateMultiplier   float64
	IsExclusive          bool
	ImageRateIndependent bool
	ImageRateMultiplier  float64
	VideoRateIndependent bool
	VideoRateMultiplier  float64
	Models               []PlazaModel
}

// PlazaModelSource supplies the schedulable-account model names used by the
// optional automatic public-group catalog. GatewayService implements this
// interface without making ChannelService depend on gateway orchestration.
type PlazaModelSource interface {
	GetAvailableModels(ctx context.Context, groupID *int64, platform string) []string
}

// PlazaListOptions controls display-only model discovery for the plaza.
type PlazaListOptions struct {
	AutoPublicModels bool
	ModelSource      PlazaModelSource
}

// InvalidatePlazaCache clears cached plaza snapshots so subsequent reads rebuild
// from the latest channels, groups, and pricing configuration.
func (s *ChannelService) InvalidatePlazaCache() {
	if s == nil {
		return
	}
	s.plazaCacheMu.Lock()
	s.plazaCacheGeneration++
	s.plazaSnapshots = nil
	s.plazaCacheMu.Unlock()
	for _, autoPublic := range []bool{false, true} {
		for _, withSource := range []bool{false, true} {
			for _, cny := range []bool{false, true} {
				s.plazaCacheSF.Forget((plazaCacheKey{
					autoPublicModels: autoPublic,
					withModelSource:  withSource,
					cnyEnabled:       cny,
				}).sfKey())
			}
		}
	}
}

func (s *ChannelService) isPlazaCNYEnabled() bool {
	return s.plazaCNYPricing("deepseek-flash") != nil
}

// ListPlazaGroups 返回模型广场数据：每个活跃分组附带其可用模型与定价。
//
// 使用 45s 进程内快照缓存 + singleflight 防击穿；写路径调用 InvalidateCache/InvalidatePlazaCache
// 时立即失效，避免多分组 × 多模型场景下重复查库与全量聚合。
func (s *ChannelService) ListPlazaGroups(ctx context.Context, opts PlazaListOptions) ([]PlazaGroup, error) {
	key := plazaCacheKey{
		autoPublicModels: opts.AutoPublicModels,
		withModelSource:  opts.ModelSource != nil,
		cnyEnabled:       s.isPlazaCNYEnabled(),
	}
	if snap := s.loadPlazaSnapshot(key); snap != nil {
		return snap.groups, nil
	}

	result, err, _ := s.plazaCacheSF.Do(key.sfKey(), func() (any, error) {
		if snap := s.loadPlazaSnapshot(key); snap != nil {
			return snap.groups, nil
		}
		s.plazaCacheMu.Lock()
		gen := s.plazaCacheGeneration
		s.plazaCacheMu.Unlock()

		buildCtx := ctx
		if buildCtx == nil {
			buildCtx = context.Background()
		}
		groups, err := s.buildPlazaGroups(context.WithoutCancel(buildCtx), opts)
		if err != nil {
			return nil, err
		}

		s.plazaCacheMu.Lock()
		if gen == s.plazaCacheGeneration {
			if s.plazaSnapshots == nil {
				s.plazaSnapshots = make(map[plazaCacheKey]*plazaSnapshot, 4)
			}
			s.plazaSnapshots[key] = &plazaSnapshot{
				groups:   groups,
				loadedAt: time.Now(),
			}
		}
		s.plazaCacheMu.Unlock()
		return groups, nil
	})
	if err != nil {
		return nil, err
	}
	groups, _ := result.([]PlazaGroup)
	return groups, nil
}

func (s *ChannelService) loadPlazaSnapshot(key plazaCacheKey) *plazaSnapshot {
	s.plazaCacheMu.Lock()
	defer s.plazaCacheMu.Unlock()
	if s.plazaSnapshots == nil {
		return nil
	}
	snap := s.plazaSnapshots[key]
	if snap == nil || time.Since(snap.loadedAt) >= plazaCacheTTL {
		return nil
	}
	return snap
}

func (s *ChannelService) buildPlazaGroups(ctx context.Context, opts PlazaListOptions) ([]PlazaGroup, error) {
	channels, err := s.repo.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("list channels: %w", err)
	}
	groups, err := s.groupRepo.ListActive(ctx)
	if err != nil {
		return nil, fmt.Errorf("list active groups: %w", err)
	}
	var customVideo catalog.VideoCapabilityLookup
	if s.plazaCustomModels != nil {
		customVideo, err = s.plazaCustomModels.VideoCapabilities(ctx)
		if err != nil {
			return nil, fmt.Errorf("load model plaza capabilities: %w", err)
		}
	}

	sort.SliceStable(channels, func(i, j int) bool {
		return strings.ToLower(channels[i].Name) < strings.ToLower(channels[j].Name)
	})

	byGroup := make(map[int64]*PlazaGroup, len(groups))
	groupByID := make(map[int64]*domain.Group, len(groups))
	order := make([]int64, 0, len(groups))
	for i := range groups {
		g := &groups[i]
		// ListActive returns repository values, unlike compiled auth prototypes.
		// Build once per group, then share the index across its displayed models.
		if g.ModelPricingIndex == nil {
			g.CompileModelPricingIndex()
		}
		byGroup[g.ID] = &PlazaGroup{
			ID:                   g.ID,
			Name:                 g.Name,
			Description:          g.Description,
			I18n:                 g.I18n,
			Platform:             g.Platform,
			SubscriptionType:     g.SubscriptionType,
			RateMultiplier:       g.RateMultiplier,
			SortOrder:            g.SortOrder,
			PeakRateEnabled:      g.PeakRateEnabled,
			PeakStart:            g.PeakStart,
			PeakEnd:              g.PeakEnd,
			PeakRateMultiplier:   g.PeakRateMultiplier,
			IsExclusive:          g.IsExclusive,
			ImageRateIndependent: g.ImageRateIndependent,
			ImageRateMultiplier:  g.ImageRateMultiplier,
			VideoRateIndependent: g.VideoRateIndependent,
			VideoRateMultiplier:  g.VideoRateMultiplier,
		}
		groupByID[g.ID] = g
		order = append(order, g.ID)
	}

	// modelIdx[groupID][platform/modelName] = index into byGroup[groupID].Models
	modelIdx := make(map[int64]map[string]int, len(groups))
	addModel := func(pg *PlazaGroup, model PlazaModel) {
		model.Name = strings.TrimSpace(model.Name)
		model.Platform = strings.TrimSpace(model.Platform)
		if model.Name == "" || model.Platform == "" {
			return
		}
		group := groupByID[pg.ID]
		if model.Platform == domain.PlatformGrok && model.SupportsVideo && pricingNeedsFallback(model.Pricing) {
			model.Pricing = plazaGrokVideoPricing(group, model.Name)
			model.Currency = ""
		}
		if fixed := group.ModelPricingFor(model.Name); fixed != nil &&
			((fixed.BillingMode != "" && fixed.BillingMode != domain.BillingModeToken) ||
				(model.Platform == domain.PlatformMultimodal && fixed.OutputPrice != nil)) {
			// Match the billing resolver: a model's fixed card wins over image fallbacks.
			model.Pricing = fixed
			model.Currency = ""
		} else {
			model.Pricing = plazaImageDisplayPricing(model.Pricing, group)
		}
		if model.Pricing != nil && model.Pricing.BillingMode == domain.BillingModeVideo {
			model.SupportsVideo = true
		}
		idx := modelIdx[pg.ID]
		if idx == nil {
			idx = make(map[string]int)
			modelIdx[pg.ID] = idx
		}
		key := strings.ToLower(model.Platform) + "\x00" + strings.ToLower(model.Name)
		if at, seen := idx[key]; seen {
			pg.Models[at].SupportsVideo = pg.Models[at].SupportsVideo || model.SupportsVideo
			// 先见者胜；仅当已存条目无定价而新条目有定价时升级。
			if pg.Models[at].Pricing == nil && model.Pricing != nil {
				pg.Models[at].Pricing = model.Pricing
				pg.Models[at].Currency = model.Currency
			}
			return
		}
		idx[key] = len(pg.Models)
		pg.Models = append(pg.Models, model)
	}

	accountCache := newPlazaGroupAccountCache(opts.ModelSource)
	availableCache := newPlazaAvailableModelsCache(opts.ModelSource)
	channelByGroupID := make(map[int64]*domain.Channel, len(groups))

	for i := range channels {
		ch := &channels[i]
		if ch.Status != domain.StatusActive {
			continue
		}
		ch.NormalizeBillingModelSource()
		supported := ch.SupportedModels()
		fallbackFlags := make([]bool, len(supported))
		for j := range supported {
			fallbackFlags[j] = pricingNeedsFallback(supported[j].Pricing)
		}
		s.fillGlobalPricingFallback(supported)

		for _, gid := range ch.GroupIDs {
			pg, ok := byGroup[gid]
			if !ok {
				continue
			}
			if _, exists := channelByGroupID[gid]; !exists {
				channelByGroupID[gid] = ch
			}
			group := groupByID[gid]
			var groupAccounts []domain.Account
			if accountCache != nil {
				groupAccounts, err = accountCache.accountsForGroup(ctx, gid)
				if err != nil {
					return nil, fmt.Errorf("list group %d model catalog accounts: %w", gid, err)
				}
				if isPlatformPricingMatch(pg.Platform, domain.PlatformMultimodal) {
					newPlazaMediaCatalog(group, ch, customVideo).list(s, supported, groupAccounts, opts.AutoPublicModels, func(m PlazaModel) {
						addModel(pg, m)
					})
				}
			}
			for j := range supported {
				m := supported[j]
				if accountCache != nil && m.Platform == domain.PlatformMultimodal {
					continue // Already projected with its account-specific output and pricing.
				}
				if !isPlatformPricingMatch(pg.Platform, m.Platform) {
					continue
				}
				if !groupAllowsPlazaModel(group, m.Name) {
					continue
				}
				routedModel := channelMappedTargetModel(ch, m.Platform, m.Name)
				if accountCache != nil {
					if !accountsSupportPlazaModel(groupAccounts, m.Platform, m.Name, routedModel) {
						continue
					}
				} else if availableCache != nil {
					if available := availableCache.get(ctx, gid, m.Platform); available != nil &&
						!modelInAvailableList(available, m.Name, routedModel) {
						continue
					}
				}
				pricing := plazaAttachDeepSeekOfficialTimePricing(m.Name, m.Pricing, group, fallbackFlags[j])
				video := m.Platform == domain.PlatformGrok && (catalog.IsBuiltInVideoModel(m.Name) || catalog.IsBuiltInVideoModel(routedModel))
				if video && accountCache != nil && !plazaGrokVideoEligible(groupAccounts, m.Name, routedModel) {
					continue
				}
				addModel(pg, PlazaModel{
					Name:          m.Name,
					Platform:      m.Platform,
					SupportsVideo: video,
					Pricing:       pricing,
					Currency:      m.Currency,
				})
			}
		}
	}

	for _, gid := range order {
		pg := byGroup[gid]
		group := groupByID[gid]
		groupChannel := channelByGroupID[gid]
		if accountCache != nil && (pg.IsExclusive || opts.AutoPublicModels) &&
			(isPlatformPricingMatch(pg.Platform, domain.PlatformGrok) ||
				groupChannel == nil && isPlatformPricingMatch(pg.Platform, domain.PlatformMultimodal)) {
			accounts, err := accountCache.accountsForGroup(ctx, gid)
			if err != nil {
				return nil, fmt.Errorf("list group %d model catalog accounts: %w", gid, err)
			}
			if groupChannel == nil && isPlatformPricingMatch(pg.Platform, domain.PlatformMultimodal) {
				newPlazaMediaCatalog(group, nil, customVideo).list(s, nil, accounts, opts.AutoPublicModels, func(m PlazaModel) {
					addModel(pg, m)
				})
			}
			if pg.IsExclusive && isPlatformPricingMatch(pg.Platform, domain.PlatformGrok) {
				addExclusiveGrokVideos(group, pg, groupChannel, accounts, addModel)
			}
		}
		if opts.AutoPublicModels && !pg.IsExclusive {
			for _, platform := range plazaAutoPlatforms(pg.Platform) {
				if accountCache != nil && platform == domain.PlatformMultimodal {
					continue
				}
				candidates, err := resolvePlazaAutoCandidates(ctx, group, groupChannel, platform, accountCache, availableCache)
				if err != nil {
					return nil, fmt.Errorf("resolve plaza auto models for group %d: %w", gid, err)
				}
				for _, modelName := range candidates {
					video := platform == domain.PlatformGrok && catalog.IsBuiltInVideoModel(modelName)
					if video && accountCache != nil && !plazaGrokVideoEligible(accountCache.byGroup[gid], modelName, channelMappedTargetModel(groupChannel, platform, modelName)) {
						continue
					}
					pricing, currency := s.plazaCNYOrPricing(modelName, s.plazaFallbackPricing(modelName))
					pricing = plazaAttachDeepSeekOfficialTimePricing(modelName, pricing, group, true)
					addModel(pg, PlazaModel{
						Name:          modelName,
						Platform:      platform,
						SupportsVideo: video,
						Pricing:       pricing,
						Currency:      currency,
					})
				}
			}
		}
	}

	officialMemo := make(map[string]*PlazaOfficialPricing)
	capMemo := make(map[plazaCapabilityKey]*PlazaModelCapabilities)
	out := make([]PlazaGroup, 0, len(order))
	for _, gid := range order {
		pg := byGroup[gid]
		if len(pg.Models) == 0 {
			continue
		}
		sort.SliceStable(pg.Models, func(i, j int) bool {
			if pg.Models[i].Name != pg.Models[j].Name {
				return pg.Models[i].Name < pg.Models[j].Name
			}
			return pg.Models[i].Platform < pg.Models[j].Platform
		})
		for j := range pg.Models {
			pg.Models[j].OfficialPricing = s.lookupOfficialPricing(pg.Models[j].Name, officialMemo)
			pg.Models[j].Capabilities = s.lookupModelCapabilities(pg.Models[j].Name, pg.Models[j].Pricing, capMemo)
		}
		out = append(out, *pg)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].RateMultiplier != out[j].RateMultiplier {
			return out[i].RateMultiplier < out[j].RateMultiplier
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// plazaImageDisplayPricing returns a display-only clone for image pricing. Each
// standard size uses the group override first, then the matching channel tier,
// then the channel default per-request price. Non-image pricing and groups
// without image overrides retain the original pointer.
func plazaImageDisplayPricing(p *domain.ChannelModelPricing, g *domain.Group) *domain.ChannelModelPricing {
	if p == nil || g == nil || p.BillingMode != domain.BillingModeImage {
		return p
	}
	if g.ImagePrice1K == nil && g.ImagePrice2K == nil && g.ImagePrice4K == nil && g.ImagePrice8K == nil {
		return p
	}

	channelTierPrice := func(label string) *float64 {
		for i := range p.Intervals {
			interval := &p.Intervals[i]
			if strings.EqualFold(strings.TrimSpace(interval.TierLabel), label) && interval.PerRequestPrice != nil {
				return interval.PerRequestPrice
			}
		}
		if label == "8K" {
			return nil
		}
		return p.PerRequestPrice
	}
	tiers := []struct {
		label      string
		groupPrice *float64
	}{
		{label: "1K", groupPrice: g.ImagePrice1K},
		{label: "2K", groupPrice: g.ImagePrice2K},
		{label: "4K", groupPrice: g.ImagePrice4K},
		{label: "8K", groupPrice: g.ImagePrice8K},
	}

	clone := *p
	clone.Intervals = make([]domain.PricingInterval, 0, len(tiers))
	for i, tier := range tiers {
		price := tier.groupPrice
		if price == nil {
			price = channelTierPrice(tier.label)
		}
		if price == nil {
			continue
		}
		value := *price
		clone.Intervals = append(clone.Intervals, domain.PricingInterval{
			TierLabel:       tier.label,
			PerRequestPrice: &value,
			SortOrder:       i,
		})
	}
	return &clone
}

// plazaFallbackPricing converts the global catalog price into the same
// display-only channel shape used by existing plaza rows. It never changes the
// channel cache or the billing path.
func (s *ChannelService) plazaFallbackPricing(modelName string) *domain.ChannelModelPricing {
	if s.pricingService == nil {
		return nil
	}
	return synthesizePricingFromLiteLLM(s.pricingService.GetModelPricing(modelName), nil)
}

// lookupOfficialPricing 查询模型的 LiteLLM 官方参考价，带 memo 避免同名模型重复转换。
// pricingService 为 nil（测试场景）或查不到时返回 nil。
func (s *ChannelService) lookupOfficialPricing(modelName string, memo map[string]*PlazaOfficialPricing) *PlazaOfficialPricing {
	if s.pricingService == nil && s.cnyDisplayPricing == nil && s.seedancePricing == nil {
		return nil
	}
	if cached, ok := memo[modelName]; ok {
		return cached
	}
	var result *PlazaOfficialPricing
	if card, currency := s.seedanceDisplayPrice(modelName); card != nil {
		result = &PlazaOfficialPricing{OutputPrice: card.OutputPrice, Currency: currency}
	} else if cny := s.plazaCNYPricing(modelName); cny != nil {
		display := cnyChannelDisplayPricing(cny)
		result = &PlazaOfficialPricing{
			InputPrice:        display.InputPrice,
			OutputPrice:       display.OutputPrice,
			CacheWritePrice:   display.CacheWritePrice,
			CacheWrite1hPrice: display.CacheWrite1hPrice,
			CacheReadPrice:    display.CacheReadPrice,
			Currency:          PlazaCurrencyCNY,
		}
	} else if lp := s.lookupCatalogPricing(modelName); lp != nil && !lp.TokenPricingAbsent {
		result = &PlazaOfficialPricing{
			InputPrice:        nonZeroPtr(lp.InputCostPerToken),
			OutputPrice:       nonZeroPtr(lp.OutputCostPerToken),
			CacheWritePrice:   nonZeroPtr(lp.CacheCreationInputTokenCost),
			CacheWrite1hPrice: nonZeroPtr(lp.CacheCreationInputTokenCostAbove1hr),
			CacheReadPrice:    nonZeroPtr(lp.CacheReadInputTokenCost),
		}
		if result.InputPrice == nil && result.OutputPrice == nil &&
			result.CacheWritePrice == nil && result.CacheWrite1hPrice == nil && result.CacheReadPrice == nil {
			result = nil
		}
	}
	memo[modelName] = result
	return result
}

func (s *ChannelService) plazaCNYPricing(modelName string) *domain.ModelPricing {
	if s == nil || s.cnyDisplayPricing == nil {
		return nil
	}
	return s.cnyDisplayPricing(modelName)
}

func (s *ChannelService) seedanceDisplayPrice(modelName string) (*domain.ChannelModelPricing, string) {
	if s == nil || s.seedancePricing == nil {
		return nil, ""
	}
	price, currency := s.seedancePricing(modelName, "720p", false)
	if price == nil {
		return nil, ""
	}
	return cnyChannelDisplayPricing(price), currency
}

// plazaCNYOrPricing shows the RMB list price billed for catalog-priced token
// models when the CNY setting is on; other rows keep their USD display price.
func (s *ChannelService) plazaCNYOrPricing(modelName string, fallback *domain.ChannelModelPricing) (*domain.ChannelModelPricing, string) {
	if fallback != nil && fallback.BillingMode != "" && fallback.BillingMode != domain.BillingModeToken {
		return fallback, ""
	}
	if card, currency := s.seedanceDisplayPrice(modelName); card != nil {
		return card, currency
	}
	if cny := s.plazaCNYPricing(modelName); cny != nil {
		return cnyChannelDisplayPricing(cny), PlazaCurrencyCNY
	}
	return fallback, ""
}

func cnyChannelDisplayPricing(p *domain.ModelPricing) *domain.ChannelModelPricing {
	cacheWrite := p.CacheCreation5mPrice
	if cacheWrite <= 0 {
		cacheWrite = p.CacheCreationPricePerToken
	}
	return &domain.ChannelModelPricing{
		BillingMode:       domain.BillingModeToken,
		InputPrice:        nonZeroPtr(p.InputPricePerToken),
		OutputPrice:       nonZeroPtr(p.OutputPricePerToken),
		CacheWritePrice:   nonZeroPtr(cacheWrite),
		CacheWrite1hPrice: nonZeroPtr(p.CacheCreation1hPrice),
		CacheReadPrice:    nonZeroPtr(p.CacheReadPricePerToken),
	}
}

func (s *ChannelService) lookupCatalogPricing(modelName string) *appbilling.LiteLLMModelPricing {
	if s.pricingService == nil {
		return nil
	}
	return s.pricingService.GetModelPricing(modelName)
}

func (s *ChannelService) lookupModelCapabilities(
	modelName string,
	pricing *domain.ChannelModelPricing,
	memo map[plazaCapabilityKey]*PlazaModelCapabilities,
) *PlazaModelCapabilities {
	lower := strings.ToLower(strings.TrimSpace(modelName))
	if lower == "" {
		return nil
	}
	key := plazaCapabilityKey{lower, pricing}
	if cached, ok := memo[key]; ok {
		return cached
	}

	caps := &PlazaModelCapabilities{}
	if pricing != nil {
		if pricing.BillingMode != "" && pricing.BillingMode != domain.BillingModeToken {
			caps.Mode = string(pricing.BillingMode)
		}
		if pricing.CacheWritePrice != nil || pricing.CacheWrite1hPrice != nil ||
			pricing.CacheWrite12hPrice != nil || pricing.CacheReadPrice != nil {
			caps.SupportsPromptCaching = true
		}
		for _, iv := range pricing.Intervals {
			if iv.MaxTokens != nil && *iv.MaxTokens > caps.LongContextThreshold {
				caps.LongContextThreshold = *iv.MaxTokens
			}
			if iv.MinTokens > caps.LongContextThreshold {
				caps.LongContextThreshold = iv.MinTokens
			}
		}
	}
	if lp := s.lookupCatalogPricing(modelName); lp != nil {
		if caps.Mode == "" && lp.Mode != "" {
			caps.Mode = lp.Mode
		}
		if lp.SupportsPromptCaching || lp.CacheReadInputTokenCost > 0 || lp.CacheCreationInputTokenCost > 0 {
			caps.SupportsPromptCaching = true
		}
		if lp.LongContextInputTokenThreshold > caps.LongContextThreshold {
			caps.LongContextThreshold = lp.LongContextInputTokenThreshold
		}
		if lp.InputCostPerImageToken > 0 {
			caps.SupportsVision = true
		}
	}
	if inferModelSupportsVision(lower) {
		caps.SupportsVision = true
	}
	if inferModelSupportsReasoning(lower) {
		caps.SupportsReasoning = true
	}
	if caps.Mode == "" && !caps.SupportsPromptCaching && caps.LongContextThreshold == 0 &&
		!caps.SupportsVision && !caps.SupportsReasoning {
		memo[key] = nil
		return nil
	}
	memo[key] = caps
	return caps
}
