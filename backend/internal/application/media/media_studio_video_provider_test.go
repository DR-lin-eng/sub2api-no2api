//go:build unit

package media

import (
	"context"
	"encoding/json"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type studioVideoAccounts struct{ ports.AccountRepository }

func (studioVideoAccounts) ListSchedulableByGroupID(context.Context, int64) ([]domain.Account, error) {
	return []domain.Account{
		{ID: 1, Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
			"media_protocol": "third_party_video", "model_mapping": map[string]any{
				"movie": "provider/movie-24s-gz-2img-720p", "variable": "provider/movie", "hidden": "provider/private",
				"via-provider": "doubao-seedance-2-6-261215", "seedance-2.0-15s": "yb-seedance-2.0-15s", "dreamina-seedance-2-5-260628": "vendor/opaque-12s-gz-1080p",
			},
		}},
		{ID: 2, Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
			"media_protocol": "ark", "model_mapping": map[string]any{"native": "doubao-seedance-2-6-261215"},
		}},
	}, nil
}

func TestThirdPartyVideoStudioMixedCatalogAndEstimates(t *testing.T) {
	cfg := &config.Config{}
	engine := appbilling.NewBillingService(cfg, nil)
	engine.SetCNYPricingSource(func() bool { return true })
	gateway := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{
		cfg: cfg, billingService: engine, resolver: appbilling.NewModelPricingResolver(nil, engine),
	})
	catalog := gatewaycore.NewGatewayService(studioVideoAccounts{},
		nil, nil, nil, nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	perSecond, perTask := .10, .35
	groups := &mediaStudioGroupRepoStub{groups: []domain.Group{{
		ID: 3, Platform: domain.PlatformMultimodal, Status: domain.StatusActive, RateMultiplier: 1,
		ModelAllowlist: domain.GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"movie", "variable", "native", "via-provider", "dreamina-seedance-2-5-260628"}},
		ModelPricing: []domain.ChannelModelPricing{
			{Models: []string{"movie"}, BillingMode: domain.BillingModeVideo, Intervals: []domain.PricingInterval{{TierLabel: "720p", PerRequestPrice: &perSecond}}},
			{Models: []string{"variable"}, BillingMode: domain.BillingModePerRequest, Intervals: []domain.PricingInterval{{TierLabel: "480p", PerRequestPrice: &perTask}}},
		},
	}}}
	keys := identity.NewAPIKeyService(nil, &mediaStudioUserRepoStub{}, groups, &mediaStudioSubRepoStub{}, nil, nil, nil)
	svc := NewMediaStudioService(&mediaStudioSettingRepoStub{}, groups, keys, nil, gateway, catalog)
	models, err := svc.ListModels(t.Context(), 1, 3, "video")
	require.NoError(t, err)
	byID := map[string]MediaStudioModel{}
	for _, model := range models {
		byID[model.ID] = model
	}
	require.Len(t, byID, 5)
	require.NotContains(t, byID, "hidden")
	require.Equal(t, "第三方视频供应商", byID["movie"].OwnedBy)
	require.Empty(t, byID["movie"].VideoResolutions)
	require.Equal(t, map[string]any{
		"reference_urls_only": true, "min_images": 2, "no_video_reference": false,
		"min_duration": 24, "max_duration": 24, "resolution": "720p",
		"max_images": 50, "max_videos": 10, "max_audios": 10,
		"max_total_files": 70, "max_prompt_chars": 18000,
	}, byID["movie"].Limits["video_provider"])
	require.Empty(t, byID["native"].OwnedBy)
	native, ok := byID["native"].Limits["video_provider"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, 30, native["max_images"])
	require.Contains(t, byID["native"].VideoResolutions, "4k")
	require.Equal(t, "第三方视频供应商", byID["via-provider"].OwnedBy)
	require.Empty(t, byID["via-provider"].VideoResolutions)
	require.Contains(t, byID["via-provider"].Limits, "video_provider")
	req := MediaStudioCostEstimateRequest{GroupID: 3, MediaType: "video", Model: "movie", Duration: 8}
	quote, err := svc.EstimateCost(t.Context(), 1, req)
	require.NoError(t, err)
	require.InDelta(t, 2.4, quote.Amount, 1e-8)
	require.Equal(t, 24, quote.DurationSeconds)
	require.Equal(t, "720p", quote.Resolution)
	req.Model = "hidden"
	_, err = svc.EstimateCost(t.Context(), 1, req)
	require.ErrorIs(t, err, ErrMediaStudioGroupUnavailable)
	req.Model = "variable"
	_, err = svc.EstimateCost(t.Context(), 1, req)
	require.ErrorIs(t, err, ErrMediaStudioGroupRouteInvalid)
	req.Resolution = "480p"
	quote, err = svc.EstimateCost(t.Context(), 1, req)
	require.NoError(t, err)
	require.InDelta(t, .35, quote.Amount, 1e-8)
	for _, hasVideo := range []bool{false, true} {
		req = MediaStudioCostEstimateRequest{GroupID: 3, MediaType: "video", Model: "via-provider", Duration: 20, HasVideoInput: hasVideo}
		thirdParty, err := svc.EstimateCost(t.Context(), 1, req)
		require.NoError(t, err)
		require.Equal(t, "CNY", thirdParty.Currency)
		require.Equal(t, "720p", thirdParty.Resolution)
		require.Equal(t, "token", thirdParty.BillingMode)
		req.Model = "native"
		native, err := svc.EstimateCost(t.Context(), 1, req)
		require.NoError(t, err)
		require.Equal(t, native.Amount, thirdParty.Amount)
	}
	req = MediaStudioCostEstimateRequest{GroupID: 3, MediaType: "video", Model: "dreamina-seedance-2-5-260628", Duration: 5}
	quote, err = svc.EstimateCost(t.Context(), 1, req)
	require.NoError(t, err)
	require.Equal(t, "CNY", quote.Currency)
	require.Equal(t, "token", quote.BillingMode)
	require.Equal(t, "1080p", quote.Resolution)
	require.Equal(t, 12, quote.DurationSeconds)
}

type studioVideoOnlyAccounts struct{ ports.AccountRepository }

func (studioVideoOnlyAccounts) ListSchedulableByGroupID(context.Context, int64) ([]domain.Account, error) {
	return []domain.Account{{ID: 1, Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"media_protocol": "third_party_video", "model_mapping": map[string]any{
			"Seedream-5.0-pro2k": "provider-image", "gpt-image-2": "task-image", "nano-banana-3": "task-banana",
		}}}}, nil
}

func TestThirdPartyVideoStudioDoesNotExposeUnsupportedImageControls(t *testing.T) {
	catalog := gatewaycore.NewGatewayService(studioVideoOnlyAccounts{},
		nil, nil, nil, nil, nil, nil, nil, &config.Config{}, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	groups := &mediaStudioGroupRepoStub{groups: []domain.Group{{ID: 3, Platform: domain.PlatformMultimodal,
		Status: domain.StatusActive, RateMultiplier: 1, ModelsListConfig: domain.GroupModelsListConfig{ImageGenerationGroup: true}}}}
	keys := identity.NewAPIKeyService(nil, &mediaStudioUserRepoStub{}, groups, &mediaStudioSubRepoStub{}, nil, nil, nil)
	svc := NewMediaStudioService(&mediaStudioSettingRepoStub{}, groups, keys, nil, nil, catalog)
	cfg, err := svc.GetAvailableGroups(t.Context(), 1)
	require.NoError(t, err)
	require.Len(t, cfg.Groups, 1)
	require.Equal(t, "video", cfg.Groups[0].MediaType)
	require.ElementsMatch(t, []string{"Seedream-5.0-pro2k", "gpt-image-2", "nano-banana-3"}, cfg.Groups[0].Models)
}

func TestThirdPartySeedanceAliasStudioUsesBuiltInPriceWithoutGroupPrice(t *testing.T) {
	cfg := &config.Config{}
	engine := appbilling.NewBillingService(cfg, nil)
	cny := true
	engine.SetCNYPricingSource(func() bool { return cny })
	gateway := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{
		cfg: cfg, billingService: engine, resolver: appbilling.NewModelPricingResolver(nil, engine),
	})
	catalog := gatewaycore.NewGatewayService(studioVideoAccounts{},
		nil, nil, nil, nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	groups := &mediaStudioGroupRepoStub{groups: []domain.Group{{
		ID: 3, Platform: domain.PlatformMultimodal, Status: domain.StatusActive, RateMultiplier: 1,
	}}}
	keys := identity.NewAPIKeyService(nil, &mediaStudioUserRepoStub{}, groups, &mediaStudioSubRepoStub{}, nil, nil, nil)
	svc := NewMediaStudioService(&mediaStudioSettingRepoStub{}, groups, keys, nil, gateway, catalog)
	req := MediaStudioCostEstimateRequest{GroupID: 3, MediaType: "video", Model: "seedance-2.0-15s", Duration: 6, Resolution: "720p"}
	estimate, err := svc.EstimateCost(t.Context(), 1, req)
	require.NoError(t, err)
	require.Equal(t, "CNY", estimate.Currency)
	require.Positive(t, estimate.Amount)
	require.Equal(t, 6, estimate.DurationSeconds)
	require.Equal(t, "token", estimate.BillingMode)
	price, _ := engine.SeedanceVideoPricing("doubao-seedance-2-0-260128", "720p", false)
	require.InDelta(t, price.OutputPricePerToken*float64(gatewaycore.EstimateMultimodalVideoCompletionTokens("720p", 6)), estimate.Amount, 0.01)
	cny = false
	usd, err := svc.EstimateCost(t.Context(), 1, req)
	require.NoError(t, err)
	require.Equal(t, "USD", usd.Currency)
	require.InDelta(t, 46.0/7.0, estimate.Amount/usd.Amount, 1e-4)
}

func TestStudioChannelModelNotesAndLimits(t *testing.T) {
	cfg := &config.Config{}
	fixture := testutil.NewChannelFixture()
	fixture.ChannelByGroupID[3] = &domain.Channel{ID: 8, Status: domain.StatusActive, FeaturesConfig: map[string]any{
		"video_model_rules": map[string]any{"multimodal": map[string]any{
			"movie":    map[string]any{"note": "private ops note", "limits": map[string]any{"max_files": map[string]any{"image": 2}}},
			"variable": map[string]any{"note": "Two images only", "show_note": true, "limits": map[string]any{"duration": map[string]any{"min": 4, "max": 45}}},
		}},
	}}
	fixture.GroupPlatform[3] = domain.PlatformMultimodal
	channels := newTestChannelServiceFromFixture(fixture)
	engine := appbilling.NewBillingService(cfg, nil)
	gateway := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{cfg: cfg, channelService: channels, billingService: engine, resolver: appbilling.NewModelPricingResolver(channels, engine)})
	catalog := gatewaycore.NewGatewayService(studioVideoAccounts{}, nil, nil, nil, nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	price := 0.1
	groups := &mediaStudioGroupRepoStub{groups: []domain.Group{{
		ID: 3, Platform: domain.PlatformMultimodal, Status: domain.StatusActive, RateMultiplier: 1,
		ModelPricing: []domain.ChannelModelPricing{{
			Models: []string{"variable"}, BillingMode: domain.BillingModeVideo, Intervals: []domain.PricingInterval{{TierLabel: "720p", PerRequestPrice: &price}},
		}},
	}}}
	keys := identity.NewAPIKeyService(nil, &mediaStudioUserRepoStub{}, groups, &mediaStudioSubRepoStub{}, nil, nil, nil)
	svc := NewMediaStudioService(&mediaStudioSettingRepoStub{}, groups, keys, nil, gateway, catalog)
	items, err := svc.ListModels(t.Context(), 1, 3, "video")
	require.NoError(t, err)
	raw, err := json.Marshal(items)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "private ops note")
	found := map[string]map[string]any{}
	for _, item := range items {
		found[item.ID] = item.Limits
	}
	require.Equal(t, "Two images only", found["variable"]["note"])
	require.Equal(t, map[string]any{"image": float64(2)}, found["movie"]["max_files"])
	require.NotContains(t, found["movie"], "note")
	provider, ok := found["variable"]["video_provider"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, 45, provider["max_duration"])
	req := MediaStudioCostEstimateRequest{GroupID: 3, MediaType: "video", Model: "variable", Resolution: "720p", Duration: 45}
	quote, err := svc.EstimateCost(t.Context(), 1, req)
	require.NoError(t, err)
	require.Equal(t, 45, quote.DurationSeconds)
	require.InDelta(t, 4.5, quote.Amount, 1e-8)
	for _, duration := range []int{3, 46} {
		req.Duration = duration
		_, err = svc.EstimateCost(t.Context(), 1, req)
		require.Error(t, err)
	}
}
