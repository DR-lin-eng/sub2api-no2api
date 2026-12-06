//go:build unit

package routing

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

// newPlazaChannelService 构造 ListPlazaGroups 测试用的 ChannelService。
func newPlazaChannelService(channels []domain.Channel, groups []domain.Group, pricing *appbilling.PricingService) *ChannelService {
	repo := &mockChannelRepository{
		listAllFn: func(ctx context.Context) ([]domain.Channel, error) { return channels, nil },
	}
	return NewChannelService(repo, &stubGroupRepoForAvailable{activeGroups: groups}, nil, pricing)
}

func plazaPricedChannel(id int64, name string, groupIDs []int64, platform string, models ...string) domain.Channel {
	return domain.Channel{
		ID:       id,
		Name:     name,
		Status:   domain.StatusActive,
		GroupIDs: groupIDs,
		ModelPricing: []domain.ChannelModelPricing{{
			Platform:    platform,
			Models:      models,
			BillingMode: domain.BillingModeToken,
			InputPrice:  testutil.TestPtrFloat64(3e-6),
			OutputPrice: testutil.TestPtrFloat64(1.5e-5),
		}},
	}
}

type plazaModelSourceStub map[int64]map[string][]string

func (s plazaModelSourceStub) GetAvailableModels(_ context.Context, groupID *int64, platform string) []string {
	if groupID == nil {
		return nil
	}
	return s[*groupID][platform]
}

func TestListPlazaGroups_GroupCentricAggregation(t *testing.T) {
	// 两个渠道挂同一分组:模型并入同一 PlazaGroup;无模型的分组不返回。
	channels := []domain.Channel{
		plazaPricedChannel(1, "chA", []int64{10}, "anthropic", "claude-sonnet"),
		plazaPricedChannel(2, "chB", []int64{10}, "anthropic", "claude-opus"),
	}
	groups := []domain.Group{
		{ID: 10, Name: "g-main", Description: "desc", Platform: "anthropic", RateMultiplier: 1},
		{ID: 20, Name: "g-empty", Platform: "anthropic", RateMultiplier: 0.5},
	}
	svc := newPlazaChannelService(channels, groups, nil)
	out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{})
	require.NoError(t, err)
	require.Len(t, out, 1, "无模型的分组不应返回")
	require.Equal(t, int64(10), out[0].ID)
	require.Equal(t, "desc", out[0].Description)
	require.Len(t, out[0].Models, 2)
	// 组内模型按名称排序
	require.Equal(t, "claude-opus", out[0].Models[0].Name)
	require.Equal(t, "claude-sonnet", out[0].Models[1].Name)
}

func TestListPlazaGroups_DedupFirstWinsWithPricingUpgrade(t *testing.T) {
	// 同名模型:先见者胜;仅当已存条目无定价而新条目有定价时升级替换。
	unpriced := domain.Channel{
		ID: 1, Name: "alpha", Status: domain.StatusActive, GroupIDs: []int64{10},
		// mapping-only → SupportedModels 产出无定价条目
		ModelMapping: map[string]map[string]string{
			"anthropic": {"claude-sonnet": "claude-sonnet"},
		},
	}
	priced := plazaPricedChannel(2, "beta", []int64{10}, "anthropic", "claude-sonnet")
	groups := []domain.Group{{ID: 10, Name: "g", Platform: "anthropic", RateMultiplier: 1}}

	// alpha(无价)按名称序先于 beta(有价):先见者无价,应被有价条目升级。
	svc := newPlazaChannelService([]domain.Channel{priced, unpriced}, groups, nil)
	out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{})
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Len(t, out[0].Models, 1)
	require.NotNil(t, out[0].Models[0].Pricing, "无价条目应被有价条目升级")
	require.NotNil(t, out[0].Models[0].Pricing.InputPrice)
}

func TestListPlazaGroups_PlatformIsolation(t *testing.T) {
	// 渠道同时有 anthropic/openai 定价,anthropic 分组只应看到 anthropic 模型。
	ch := domain.Channel{
		ID: 1, Name: "multi", Status: domain.StatusActive, GroupIDs: []int64{10, 20},
		ModelPricing: []domain.ChannelModelPricing{
			{Platform: "anthropic", Models: []string{"claude-sonnet"}, InputPrice: testutil.TestPtrFloat64(3e-6)},
			{Platform: "openai", Models: []string{"gpt-5"}, InputPrice: testutil.TestPtrFloat64(2e-6)},
		},
	}
	groups := []domain.Group{
		{ID: 10, Name: "g-claude", Platform: "anthropic", RateMultiplier: 1},
		{ID: 20, Name: "g-gpt", Platform: "openai", RateMultiplier: 1},
	}
	svc := newPlazaChannelService([]domain.Channel{ch}, groups, nil)
	out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{})
	require.NoError(t, err)
	require.Len(t, out, 2)
	byName := map[string][]PlazaModel{}
	for _, g := range out {
		byName[g.Name] = g.Models
	}
	require.Len(t, byName["g-claude"], 1)
	require.Equal(t, "claude-sonnet", byName["g-claude"][0].Name)
	require.Len(t, byName["g-gpt"], 1)
	require.Equal(t, "gpt-5", byName["g-gpt"][0].Name)
}

func TestListPlazaGroups_CompositeKeepsSameNamedModelsByPlatform(t *testing.T) {
	ch := domain.Channel{
		ID: 1, Name: "multi", Status: domain.StatusActive, GroupIDs: []int64{10},
		ModelPricing: []domain.ChannelModelPricing{
			{Platform: domain.PlatformAnthropic, Models: []string{"shared-model"}, InputPrice: testutil.TestPtrFloat64(3e-6)},
			{Platform: domain.PlatformOpenAI, Models: []string{"shared-model"}, InputPrice: testutil.TestPtrFloat64(2e-6)},
			{Platform: domain.PlatformComposite, Models: []string{"nested-composite"}},
		},
	}
	groups := []domain.Group{{ID: 10, Name: "composite", Platform: domain.PlatformComposite, RateMultiplier: 1}}

	out, err := newPlazaChannelService([]domain.Channel{ch}, groups, nil).ListPlazaGroups(context.Background(), PlazaListOptions{})

	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Len(t, out[0].Models, 2)
	require.Equal(t, []string{domain.PlatformAnthropic, domain.PlatformOpenAI}, []string{
		out[0].Models[0].Platform,
		out[0].Models[1].Platform,
	})
}

func TestListPlazaGroups_InactiveChannelSkipped(t *testing.T) {
	inactive := plazaPricedChannel(1, "off", []int64{10}, "anthropic", "claude-sonnet")
	inactive.Status = "inactive"
	groups := []domain.Group{{ID: 10, Name: "g", Platform: "anthropic", RateMultiplier: 1}}
	svc := newPlazaChannelService([]domain.Channel{inactive}, groups, nil)
	out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{})
	require.NoError(t, err)
	require.Empty(t, out)
}

func TestListPlazaGroups_SortedByRateMultiplierAsc(t *testing.T) {
	channels := []domain.Channel{
		plazaPricedChannel(1, "ch", []int64{10, 20, 30}, "anthropic", "claude-sonnet"),
	}
	groups := []domain.Group{
		{ID: 10, Name: "b-standard", Platform: "anthropic", RateMultiplier: 1},
		{ID: 20, Name: "a-standard", Platform: "anthropic", RateMultiplier: 1},
		{ID: 30, Name: "cheap", Platform: "anthropic", RateMultiplier: 0.5},
	}
	svc := newPlazaChannelService(channels, groups, nil)
	out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{})
	require.NoError(t, err)
	require.Len(t, out, 3)
	require.Equal(t, "cheap", out[0].Name, "倍率低者在前")
	require.Equal(t, "a-standard", out[1].Name, "同倍率按名称")
	require.Equal(t, "b-standard", out[2].Name)
}

func TestListPlazaGroups_OfficialPricingFill(t *testing.T) {
	pricingSvc := newStubPricingServiceFromMap(map[string]*appbilling.LiteLLMModelPricing{
		"claude-sonnet": {
			Mode:                                "chat",
			InputCostPerToken:                   3e-6,
			OutputCostPerToken:                  1.5e-5,
			CacheCreationInputTokenCost:         3.75e-6,
			CacheCreationInputTokenCostAbove1hr: 6e-6,
			CacheReadInputTokenCost:             3e-7,
		},
		"token-absent": {Mode: "image_generation", TokenPricingAbsent: true, OutputCostPerImage: 0.04},
	})
	channels := []domain.Channel{
		plazaPricedChannel(1, "ch", []int64{10}, "anthropic", "claude-sonnet", "unknown-model", "token-absent"),
	}
	groups := []domain.Group{{ID: 10, Name: "g", Platform: "anthropic", RateMultiplier: 1}}
	svc := newPlazaChannelService(channels, groups, pricingSvc)
	out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{})
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Len(t, out[0].Models, 3)

	byName := map[string]PlazaModel{}
	for _, m := range out[0].Models {
		byName[m.Name] = m
	}
	// 命中:填充完整官方价(含 1h 缓存写入)
	official := byName["claude-sonnet"].OfficialPricing
	require.NotNil(t, official)
	require.InDelta(t, 3e-6, *official.InputPrice, 1e-12)
	require.InDelta(t, 6e-6, *official.CacheWrite1hPrice, 1e-12)
	require.InDelta(t, 3e-7, *official.CacheReadPrice, 1e-12)
	// 未命中:nil(GetModelPricing 的 claude 系列模糊匹配对非 claude 名不生效)
	require.Nil(t, byName["unknown-model"].OfficialPricing)
	// TokenPricingAbsent 条目不作为官方 token 价展示
	require.Nil(t, byName["token-absent"].OfficialPricing)
}

func TestListPlazaGroups_AutoPublicModelsAddsDefaultsAndAccountModels(t *testing.T) {
	pricingSvc := newStubPricingServiceFromMap(map[string]*appbilling.LiteLLMModelPricing{
		"account-only-model": {
			LiteLLMProvider:    "anthropic",
			Mode:               "chat",
			InputCostPerToken:  2e-6,
			OutputCostPerToken: 8e-6,
		},
	})
	groups := []domain.Group{
		{ID: 10, Name: "public-configured", Platform: domain.PlatformAnthropic, RateMultiplier: 0.5},
		{ID: 20, Name: "public-auto", Platform: domain.PlatformAnthropic, RateMultiplier: 1},
		{ID: 30, Name: "exclusive", Platform: domain.PlatformAnthropic, RateMultiplier: 1, IsExclusive: true},
	}
	channels := []domain.Channel{
		plazaPricedChannel(1, "configured", []int64{10}, domain.PlatformAnthropic, "configured-model"),
	}
	source := plazaModelSourceStub{
		20: {domain.PlatformAnthropic: {"account-only-model"}},
		30: {domain.PlatformAnthropic: {"exclusive-account-model"}},
	}
	svc := newPlazaChannelService(channels, groups, pricingSvc)

	out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{
		AutoPublicModels: true,
		ModelSource:      source,
	})
	require.NoError(t, err)
	require.Len(t, out, 2, "automatic discovery must not populate exclusive groups")

	byGroupID := make(map[int64]PlazaGroup, len(out))
	for _, group := range out {
		byGroupID[group.ID] = group
	}
	require.Contains(t, byGroupID, int64(10))
	require.Contains(t, byGroupID, int64(20))
	require.NotContains(t, byGroupID, int64(30))

	autoModels := make(map[string]PlazaModel, len(byGroupID[20].Models))
	for _, model := range byGroupID[20].Models {
		autoModels[model.Name] = model
	}
	require.Len(t, autoModels, 1, "restricted account model source must not be polluted with unsupported platform defaults")
	require.Contains(t, autoModels, "account-only-model")
	require.NotNil(t, autoModels["account-only-model"].Pricing)
	require.InDelta(t, 2e-6, *autoModels["account-only-model"].Pricing.InputPrice, 1e-12)
	require.NotEmpty(t, plazaDefaultModelCandidateIDs(domain.PlatformAnthropic))
	configuredModels := make(map[string]PlazaModel, len(byGroupID[10].Models))
	for _, model := range byGroupID[10].Models {
		configuredModels[model.Name] = model
	}
	require.Contains(t, configuredModels, "configured-model")
	require.Contains(t, configuredModels, plazaDefaultModelCandidateIDs(domain.PlatformAnthropic)[0], "unrestricted group (nil available models) still receives platform defaults")
}

func TestListPlazaGroups_AutoPublicModelsDisabledPreservesConfiguredOnlyBehavior(t *testing.T) {
	groups := []domain.Group{{ID: 10, Name: "public", Platform: domain.PlatformAnthropic, RateMultiplier: 1}}
	svc := newPlazaChannelService(nil, groups, nil)

	out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{
		ModelSource: plazaModelSourceStub{10: {domain.PlatformAnthropic: {"account-only-model"}}},
	})
	require.NoError(t, err)
	require.Empty(t, out)
}

func TestListPlazaGroups_GroupImagePriceOverridesChannelPricing(t *testing.T) {
	perRequest := 0.2
	tier4K := 0.3
	imagePrice1K := 0.02
	channels := []domain.Channel{{
		ID: 1, Name: "img-ch", Status: domain.StatusActive, GroupIDs: []int64{10, 20},
		ModelPricing: []domain.ChannelModelPricing{{
			Platform:        domain.PlatformOpenAI,
			Models:          []string{"gpt-image-2"},
			BillingMode:     domain.BillingModeImage,
			PerRequestPrice: &perRequest,
			Intervals:       []domain.PricingInterval{{TierLabel: "4K", PerRequestPrice: &tier4K}},
		}},
	}}
	groups := []domain.Group{
		{
			ID: 10, Name: "g-media", Platform: domain.PlatformOpenAI, RateMultiplier: 0.1,
			ImagePrice1K: &imagePrice1K, ImageRateIndependent: true, ImageRateMultiplier: 1,
		},
		{ID: 20, Name: "g-plain", Platform: domain.PlatformOpenAI, RateMultiplier: 0.1},
	}
	svc := newPlazaChannelService(channels, groups, nil)

	out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{})
	require.NoError(t, err)
	require.Len(t, out, 2)
	byName := make(map[string]PlazaGroup, len(out))
	for _, group := range out {
		byName[group.Name] = group
	}

	media := byName["g-media"]
	require.True(t, media.ImageRateIndependent)
	require.InDelta(t, 1.0, media.ImageRateMultiplier, 1e-9)
	require.Len(t, media.Models, 1)
	require.NotNil(t, media.Models[0].Pricing)
	require.Len(t, media.Models[0].Pricing.Intervals, 3)
	tierPrices := make(map[string]float64)
	for _, interval := range media.Models[0].Pricing.Intervals {
		require.NotNil(t, interval.PerRequestPrice)
		tierPrices[interval.TierLabel] = *interval.PerRequestPrice
	}
	require.InDelta(t, 0.02, tierPrices["1K"], 1e-9)
	require.InDelta(t, 0.2, tierPrices["2K"], 1e-9)
	require.InDelta(t, 0.3, tierPrices["4K"], 1e-9)

	plain := byName["g-plain"]
	require.False(t, plain.ImageRateIndependent)
	require.Len(t, plain.Models, 1)
	require.Same(t, channels[0].ModelPricing[0].PerRequestPrice, plain.Models[0].Pricing.PerRequestPrice)
	require.Len(t, plain.Models[0].Pricing.Intervals, 1)

	// The display projection must not mutate cached channel pricing.
	require.Len(t, channels[0].ModelPricing[0].Intervals, 1)
	require.Equal(t, "4K", channels[0].ModelPricing[0].Intervals[0].TierLabel)
}

func TestListPlazaGroups_GroupImagePriceIgnoredForTokenPricing(t *testing.T) {
	imagePrice1K := 0.02
	channels := []domain.Channel{plazaPricedChannel(1, "ch", []int64{10}, domain.PlatformOpenAI, "gpt-5")}
	groups := []domain.Group{{
		ID: 10, Name: "g", Platform: domain.PlatformOpenAI, RateMultiplier: 1, ImagePrice1K: &imagePrice1K,
	}}
	svc := newPlazaChannelService(channels, groups, nil)

	out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{})
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.NotNil(t, out[0].Models[0].Pricing)
	require.Equal(t, domain.BillingModeToken, out[0].Models[0].Pricing.BillingMode)
	require.Empty(t, out[0].Models[0].Pricing.Intervals)
}

func TestListPlazaGroups_RepoErrorsPropagate(t *testing.T) {
	sentinel := errors.New("boom")
	repo := &mockChannelRepository{
		listAllFn: func(ctx context.Context) ([]domain.Channel, error) { return nil, sentinel },
	}
	svc := NewChannelService(repo, &stubGroupRepoForAvailable{}, nil, nil)
	out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{})
	require.Nil(t, out)
	require.ErrorIs(t, err, sentinel)

	svc2 := NewChannelService(
		&mockChannelRepository{listAllFn: func(ctx context.Context) ([]domain.Channel, error) { return nil, nil }},
		&stubGroupRepoForAvailable{listActiveErr: sentinel},
		nil, nil,
	)
	out2, err2 := svc2.ListPlazaGroups(context.Background(), PlazaListOptions{})
	require.Nil(t, out2)
	require.ErrorIs(t, err2, sentinel)
}

func TestListPlazaGroups_SnapshotCacheAndSingleflight(t *testing.T) {
	var listCalls atomic.Int32
	channels := []domain.Channel{plazaPricedChannel(1, "chA", []int64{10}, domain.PlatformAnthropic, "claude-sonnet-4-6")}
	groups := []domain.Group{{ID: 10, Name: "g-main", Platform: domain.PlatformAnthropic, RateMultiplier: 1, SortOrder: 2}}

	repo := &mockChannelRepository{
		listAllFn: func(ctx context.Context) ([]domain.Channel, error) {
			listCalls.Add(1)
			time.Sleep(15 * time.Millisecond)
			return channels, nil
		},
	}
	svc := NewChannelService(repo, &stubGroupRepoForAvailable{activeGroups: groups}, nil, nil)

	const workers = 12
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			got, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{})
			require.NoError(t, err)
			require.Len(t, got, 1)
			require.Equal(t, 2, got[0].SortOrder)
			require.NotNil(t, got[0].Models[0].Capabilities)
			require.True(t, got[0].Models[0].Capabilities.SupportsReasoning)
		}()
	}
	wg.Wait()
	require.Equal(t, int32(1), listCalls.Load(), "concurrent callers must coalesce via singleflight")

	// Subsequent call hits cached snapshot without touching repo.
	_, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{})
	require.NoError(t, err)
	require.Equal(t, int32(1), listCalls.Load())

	// Explicit invalidation forces reload on next call.
	svc.InvalidatePlazaCache()
	_, err = svc.ListPlazaGroups(context.Background(), PlazaListOptions{})
	require.NoError(t, err)
	require.Equal(t, int32(2), listCalls.Load())

	// Channel cache invalidation also invalidates plaza snapshot.
	svc.clearCache()
	_, err = svc.ListPlazaGroups(context.Background(), PlazaListOptions{})
	require.NoError(t, err)
	require.Equal(t, int32(3), listCalls.Load())
}
