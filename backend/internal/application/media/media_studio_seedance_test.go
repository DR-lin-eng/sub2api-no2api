//go:build unit

package media

import (
	"context"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

type seedanceStudioCatalog struct{ *mediaStudioCatalogStub }

func (seedanceStudioCatalog) AvailableMediaModels(context.Context, int64) ([]string, map[string]string) {
	return []string{"my-video", "hidden"}, map[string]string{
		"my-video": "doubao-seedance-2-6-261215", "hidden": "doubao-seedance-2-0-260128",
	}
}

func TestSeedanceStudioRegionalEstimateAndAliasLimits(t *testing.T) {
	cfg := &config.Config{}
	engine := appbilling.NewBillingService(cfg, nil)
	cny := true
	engine.SetCNYPricingSource(func() bool { return cny })
	gateway := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{
		cfg: cfg, billingService: engine, resolver: appbilling.NewModelPricingResolver(nil, engine),
	})
	groups := &mediaStudioGroupRepoStub{groups: []domain.Group{{
		ID: 3, Platform: domain.PlatformMultimodal, Status: domain.StatusActive, RateMultiplier: 1,
		ModelAllowlist: domain.GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"my-video"}},
	}}}
	keys := identity.NewAPIKeyService(nil, &mediaStudioUserRepoStub{}, groups, &mediaStudioSubRepoStub{}, nil, nil, nil)
	svc := NewMediaStudioService(&mediaStudioSettingRepoStub{}, groups, keys, nil, gateway, seedanceStudioCatalog{&mediaStudioCatalogStub{}})
	models, err := svc.ListModels(t.Context(), 1, 3, "video")
	require.NoError(t, err)
	require.Len(t, models, 1)
	require.Equal(t, "my-video", models[0].ID)
	require.Equal(t, 30, models[0].MaxVideoSeconds)
	require.Equal(t, []string{"720p", "1080p", "4k"}, models[0].VideoResolutions)
	req := MediaStudioCostEstimateRequest{GroupID: 3, MediaType: "video", Model: "my-video", Resolution: "4K", Duration: 20}
	rmb, err := svc.EstimateCost(t.Context(), 1, req)
	require.NoError(t, err)
	require.Equal(t, "CNY", rmb.Currency)
	require.Equal(t, "4k", rmb.Resolution)
	require.Equal(t, 20, rmb.DurationSeconds)
	require.Equal(t, "token", rmb.BillingMode)
	cny = false
	usd, err := svc.EstimateCost(t.Context(), 1, req)
	require.NoError(t, err)
	require.Equal(t, "USD", usd.Currency)
	require.InDelta(t, 31.0/5.2, rmb.Amount/usd.Amount, 1e-7)
	req.HasVideoInput = true
	ref, err := svc.EstimateCost(t.Context(), 1, req)
	require.NoError(t, err)
	require.InDelta(t, 50.0*3.2/(20*5.2), ref.Amount/usd.Amount, 1e-5)
	req.Model = "hidden"
	_, err = svc.EstimateCost(t.Context(), 1, req)
	require.ErrorIs(t, err, ErrMediaStudioGroupUnavailable)
}
