//go:build unit

package routing

import (
	"context"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/catalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func plazaMediaProvider(protocol string, mapping, metadata map[string]any) domain.Account {
	acc := domain.Account{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"media_protocol": protocol, "model_mapping": mapping}}
	if metadata != nil {
		acc.Extra = map[string]any{modelcatalog.ExtraKey: map[string]any{
			"version": modelcatalog.Version, "source": domain.PlatformMultimodal, "models": metadata,
		}}
	}
	return acc
}

type plazaCustomModels struct {
	ports.CustomModelConfigRepository
	calls int
}

func (r *plazaCustomModels) LoadRuntimeSnapshot(context.Context) (*domain.CustomModelRuntimeSnapshot, error) {
	r.calls++
	return &domain.CustomModelRuntimeSnapshot{Enabled: true, Configs: []domain.CustomModelConfig{
		{ModelName: "custom-", PrefixMatch: true, Capabilities: []string{"video"}},
		{ModelName: "custom-image", Capabilities: []string{"image"}},
	}}, nil
}

func TestPlazaVideoDiscoveryIsGroupScoped(t *testing.T) {
	const platform = domain.PlatformMultimodal
	image := map[string]any{"output_modalities": []string{"image"}}
	video := map[string]any{"supported_endpoint_types": []string{"openai-video"}}
	providers := []domain.Account{
		plazaMediaProvider(domain.ThirdPartyVideoProtocol, map[string]any{
			"movie": "yb2-seedance2.6-30s", "bad": "picture", "clip-*": "internal", "not-allowed": "unknown",
		}, map[string]any{"picture": image, "unmapped": video}),
		plazaMediaProvider("relay", map[string]any{
			"film": "private-video", "seedance-poster": "private-image", "custom-film": "x", "custom-image": "y",
		}, map[string]any{"private-video": video, "private-image": image}),
	}
	groups := []domain.Group{
		{ID: 1, Name: "VIP", Platform: platform, IsExclusive: true, ModelAllowlist: domain.GroupRuntimeModelAllowlist{
			Enabled: true, Models: []string{"movie", "bad", "clip-*", "film", "unmapped", "custom-*", "seedance-poster"},
		}},
		{ID: 2, Name: "public", Platform: platform},
		{ID: 3, Name: "empty", Platform: platform, IsExclusive: true},
		{ID: 4, Name: "combo", Platform: domain.PlatformComposite, IsExclusive: true,
			ModelsListConfig: domain.GroupModelsListConfig{Enabled: true, Models: []string{"视频 A", "picture"}}},
	}
	source := plazaAccountSourceStub{accounts: map[int64][]domain.Account{
		1: providers, 2: providers, 3: nil,
		4: {plazaMediaProvider("relay", nil, map[string]any{"视频 A": video, "picture": image, "filtered": video})},
	}}
	custom := &plazaCustomModels{}
	billing := appbilling.NewBillingService(&config.Config{}, nil)
	billing.SetCNYPricingSource(func() bool { return true })
	svc := newPlazaChannelService(nil, groups, nil)
	svc.plazaCustomModels = catalog.NewCustomModelConfigService(custom)
	svc.seedancePricing = billing.SeedanceVideoPricing
	list := func(auto bool) map[int64]map[string]PlazaModel {
		out, err := svc.ListPlazaGroups(t.Context(), PlazaListOptions{AutoPublicModels: auto, ModelSource: source})
		require.NoError(t, err)
		result := map[int64]map[string]PlazaModel{}
		for _, g := range out {
			result[g.ID] = map[string]PlazaModel{}
			for _, m := range g.Models {
				result[g.ID][m.Name] = m
				if g.IsExclusive {
					require.True(t, m.SupportsVideo, m.Name)
				}
			}
		}
		return result
	}
	for _, auto := range []bool{false, true} {
		got := list(auto)
		require.Len(t, got[1], 3)
		require.Contains(t, got[1], "film")
		require.Contains(t, got[1], "custom-film")
		movie := got[1]["movie"]
		require.NotNil(t, movie.Pricing)
		require.Equal(t, domain.BillingModeToken, movie.Pricing.BillingMode)
		require.Equal(t, "CNY", movie.Currency)
		require.InDelta(t, 70e-6, *movie.Pricing.OutputPrice, 1e-12)
		require.NotContains(t, got, int64(3))
		require.Len(t, got[4], 1)
		require.Contains(t, got[4], "视频 A")
		if auto {
			require.Contains(t, got[2], "movie")
			require.Contains(t, got[2], "custom-image")
			require.False(t, got[2]["custom-image"].SupportsVideo)
			require.False(t, got[2]["seedance-poster"].SupportsVideo)
			require.NotContains(t, got[2], "bad")
		} else {
			require.NotContains(t, got, int64(2))
		}
	}
	require.Equal(t, 1, custom.calls)
}

func TestPlazaVideoAliasesPricesAndRestrictions(t *testing.T) {
	const platform = domain.PlatformMultimodal
	provider := plazaMediaProvider(domain.ThirdPartyVideoProtocol, map[string]any{
		"internal": "ov-seedance-2.0-fast-720p", "clip-1": "private", "clip-2": "other", "unpriced": "other",
	}, nil)
	group := domain.Group{ID: 1, Name: "studio", Platform: platform, IsExclusive: true,
		ModelAllowlist: domain.GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"movie", "clip-*", "unpriced", "not-mapped"}},
		ModelPricing:   []domain.ChannelModelPricing{{Models: []string{"clip-2"}, BillingMode: domain.BillingModePerRequest, PerRequestPrice: testutil.TestPtrFloat64(.9)}},
	}
	for _, tc := range []struct{ source, billed string }{
		{domain.BillingModelSourceChannelMapped, "internal"},
		{domain.BillingModelSourceRequested, "movie"},
		{domain.BillingModelSourceUpstream, "ov-seedance-2.0-fast-720p"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			ch := domain.Channel{ID: 1, Status: domain.StatusActive, GroupIDs: []int64{1}, RestrictModels: true, BillingModelSource: tc.source,
				ModelMapping: map[string]map[string]string{platform: {"movie": "internal"}},
				ModelPricing: []domain.ChannelModelPricing{
					{Platform: platform, Models: []string{tc.billed, "not-mapped"}, BillingMode: domain.BillingModeToken, OutputPrice: testutil.TestPtrFloat64(3e-6)},
					{Platform: platform, Models: []string{"clip-*", "private"}, BillingMode: domain.BillingModeVideo, Intervals: []domain.PricingInterval{{TierLabel: "720p", PerRequestPrice: testutil.TestPtrFloat64(.15)}}},
					{Platform: domain.PlatformOpenAI, Models: []string{"unpriced", "other"}, BillingMode: domain.BillingModeVideo},
				}}
			svc := newPlazaChannelService([]domain.Channel{ch}, []domain.Group{group}, nil)
			svc.seedancePricing = appbilling.NewBillingService(&config.Config{}, nil).SeedanceVideoPricing
			out, err := svc.ListPlazaGroups(t.Context(), PlazaListOptions{ModelSource: plazaAccountSourceStub{accounts: map[int64][]domain.Account{1: {provider}}}})
			require.NoError(t, err)
			require.Len(t, out, 1)
			got := map[string]*domain.ChannelModelPricing{}
			for _, m := range out[0].Models {
				require.True(t, m.SupportsVideo)
				require.Empty(t, m.Currency)
				got[m.Name] = m.Pricing
			}
			require.NotContains(t, got, "not-mapped")
			require.NotContains(t, got, "internal")
			require.NotContains(t, got, "unpriced")
			require.NotNil(t, got["movie"])
			require.Equal(t, 3e-6, *got["movie"].OutputPrice)
			require.Equal(t, domain.BillingModeVideo, got["clip-1"].BillingMode)
			require.Equal(t, .15, *got["clip-1"].Intervals[0].PerRequestPrice)
			if tc.source == domain.BillingModelSourceUpstream {
				require.NotContains(t, got, "clip-2")
			} else {
				require.Equal(t, domain.BillingModePerRequest, got["clip-2"].BillingMode)
				require.Equal(t, .9, *got["clip-2"].PerRequestPrice)
			}
		})
	}
}

func TestPlazaVideoNoInventedModelsOrConflictingPrices(t *testing.T) {
	const platform = domain.PlatformMultimodal
	const release = "doubao-seedance-2-6-261215"
	groups := []domain.Group{
		{ID: 1, Platform: platform, IsExclusive: true},
		{ID: 2, Platform: platform, IsExclusive: true},
		{ID: 3, Platform: platform, IsExclusive: true},
		{ID: 4, Platform: platform, IsExclusive: true},
	}
	ark := plazaMediaProvider("ark", map[string]any{"movie": release}, nil)
	official := plazaMediaProvider("ark", nil, nil)
	official.Credentials["base_url"] = "https://ark.cn-beijing.volces.com/api/v3"
	source := plazaAccountSourceStub{accounts: map[int64][]domain.Account{
		1: {ark, plazaMediaProvider(domain.ThirdPartyVideoProtocol, map[string]any{"movie": "yb-seedance-2.0-15s"}, nil)},
		2: {plazaMediaProvider(domain.ThirdPartyVideoProtocol, nil, nil)},
		3: {official},
		4: {plazaMediaProvider("relay", map[string]any{release: release}, nil)},
	}}
	svc := newPlazaChannelService(nil, groups, nil)
	svc.seedancePricing = appbilling.NewBillingService(&config.Config{}, nil).SeedanceVideoPricing
	out, err := svc.ListPlazaGroups(t.Context(), PlazaListOptions{ModelSource: source})
	require.NoError(t, err)
	require.Len(t, out, 3)
	for _, g := range out {
		switch g.ID {
		case 1, 4:
			require.Len(t, g.Models, 1)
			require.True(t, g.Models[0].SupportsVideo)
			require.Nil(t, g.Models[0].Pricing)
		case 3:
			require.Len(t, g.Models, len(official.SeedanceModelDefaults()))
			require.NotNil(t, g.Models[0].Pricing)
		default:
			t.Fatalf("unexpected group %d", g.ID)
		}
	}
}

func TestPlazaVideoGrokEligibility(t *testing.T) {
	const platform = domain.PlatformGrok
	groups := []domain.Group{
		{ID: 1, Platform: platform, IsExclusive: true, VideoPrice720P: testutil.TestPtrFloat64(.32)},
		{ID: 2, Platform: platform, IsExclusive: true},
	}
	acc := domain.Account{Platform: platform, Type: domain.AccountTypeAPIKey}
	blocked := acc
	blocked.Extra = map[string]any{domain.GrokMediaEligibleExtraKey: false}
	source := plazaAccountSourceStub{accounts: map[int64][]domain.Account{1: {acc}, 2: {blocked}}}
	out, err := newPlazaChannelService(nil, groups, nil).ListPlazaGroups(t.Context(), PlazaListOptions{ModelSource: source})
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Equal(t, int64(1), out[0].ID)
	require.Len(t, out[0].Models, 2)
	for _, m := range out[0].Models {
		require.True(t, m.SupportsVideo)
		require.Equal(t, domain.BillingModeVideo, m.Pricing.BillingMode)
		require.Equal(t, .32, *m.Pricing.GetTierByLabel("720p").PerRequestPrice)
	}
}

func TestPlazaVideoDoesNotBorrowOtherAccountOrGroupCapabilities(t *testing.T) {
	const platform = domain.PlatformMultimodal
	vip := domain.Group{ID: 1, Platform: platform, IsExclusive: true, ModelPricing: []domain.ChannelModelPricing{{
		Models: []string{"shared"}, BillingMode: domain.BillingModeVideo, Intervals: []domain.PricingInterval{
			{TierLabel: "720p", PerRequestPrice: testutil.TestPtrFloat64(.15)},
		},
	}}}
	public := domain.Group{ID: 2, Platform: platform}
	relay := plazaMediaProvider("relay", nil, map[string]any{
		"shared": map[string]any{"output_modalities": []string{"image"}},
		"poster": map[string]any{"output_modalities": []string{"image"}},
	})
	source := plazaAccountSourceStub{accounts: map[int64][]domain.Account{
		1: {plazaMediaProvider(domain.ThirdPartyVideoProtocol, nil, map[string]any{"shared": map[string]any{}}), relay},
		2: {relay},
		3: {plazaMediaProvider(domain.ThirdPartyVideoProtocol, nil, nil), relay},
	}}
	out, err := newPlazaChannelService(nil, []domain.Group{vip, public, {ID: 3, Platform: platform, IsExclusive: true}}, nil).
		ListPlazaGroups(t.Context(), PlazaListOptions{ModelSource: source, AutoPublicModels: true})
	require.NoError(t, err)
	require.Len(t, out, 2)
	for _, g := range out {
		switch g.ID {
		case 1:
			require.Len(t, g.Models, 1)
			require.Equal(t, "shared", g.Models[0].Name)
			require.True(t, g.Models[0].SupportsVideo)
		case 2:
			require.Len(t, g.Models, 2)
			for _, m := range g.Models {
				require.False(t, m.SupportsVideo)
				require.Nil(t, m.Capabilities)
			}
		default:
			t.Fatalf("empty third-party catalog must not claim another account's image output")
		}
	}
}
