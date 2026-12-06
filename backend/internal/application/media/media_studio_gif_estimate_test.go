//go:build unit

package media

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type image26EstimateGroups struct {
	ports.GroupRepository
	group *domain.Group
}

func (r image26EstimateGroups) GetByID(context.Context, int64) (*domain.Group, error) {
	return r.group, nil
}

func (r image26EstimateGroups) ListActive(context.Context) ([]domain.Group, error) {
	return []domain.Group{*r.group}, nil
}

type image26EstimateUsers struct{ ports.UserRepository }

func (image26EstimateUsers) GetByID(context.Context, int64) (*domain.User, error) {
	return &domain.User{ID: 1}, nil
}

type image26EstimateSubscriptions struct {
	ports.UserSubscriptionRepository
}

func (image26EstimateSubscriptions) ListActiveByUserID(context.Context, int64) ([]domain.UserSubscription, error) {
	return nil, nil
}

func TestMediaStudioGPTImage26FrameEstimateMatchesSettlement(t *testing.T) {
	price := 0.25
	frames := 4
	group := &domain.Group{ID: 266, Platform: domain.PlatformOpenAI, Status: domain.StatusActive, RateMultiplier: 2, ImageCountBilling: true, ImagePrice1K: &price}
	groups := image26EstimateGroups{group: group}
	gateway := newOpenAIRecordUsageServiceWithBillingRepoForTest(&testutil.OpenAIRecordUsageLogRepoStub{}, &openAIRecordUsageBillingRepoStub{}, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil, newOpenAITokenImageChannelPricingResolverForTest(t, group.ID, "gpt-image-2.6-flare"))
	studio := &MediaStudioService{groupRepo: groups, gatewayService: nilcontract.Normalize[MediaGateway](gateway),
		settingRepo:   &openAIAdvancedSchedulerSettingRepoStub{values: map[string]string{SettingKeyMediaStudioGroupRoutes: `[{"group_id":266,"media_type":"image","enabled":true,"models":["gpt-image-2.6-flare"]}]`}},
		apiKeyService: nilcontract.Normalize[MediaAPIKeys](identity.NewAPIKeyService(nil, image26EstimateUsers{}, groups, image26EstimateSubscriptions{}, nil, nil, nil)),
	}
	estimate, err := studio.EstimateCost(t.Context(), 1, MediaStudioCostEstimateRequest{MediaType: "image", GroupID: group.ID, Model: "gpt-image-2.6-flare", Size: "1024x1024", Count: 2, OutputFormat: "gif", FrameCount: &frames})
	require.NoError(t, err)
	require.Equal(t, 8, estimate.ImageCount)
	require.InDelta(t, 4.0, estimate.Amount, 1e-8)
	_, err = studio.EstimateCost(t.Context(), 1, MediaStudioCostEstimateRequest{MediaType: "image", GroupID: group.ID, Model: "gpt-image-2.6-flare", Count: 2, OutputFormat: "svg"})
	require.Error(t, err, "SVG is a single generated file")
	_, err = studio.EstimateCost(t.Context(), 1, MediaStudioCostEstimateRequest{MediaType: "image", GroupID: group.ID, Model: "gpt-image-2.6-flare", Size: "auto", Count: 1, OutputFormat: "gif", FrameCount: &frames})
	require.ErrorIs(t, err, ErrMediaStudioCostEstimateUnavailable, "automatic GIF frame dimensions cannot establish a price tier before generation")
	group.ImageCountBilling = false
	_, err = studio.EstimateCost(t.Context(), 1, MediaStudioCostEstimateRequest{MediaType: "image", GroupID: group.ID, Model: "gpt-image-2.6-flare", Count: 1, OutputFormat: "gif", FrameCount: &frames})
	require.ErrorIs(t, err, ErrMediaStudioCostEstimateUnavailable, "token mode must wait for real usage")
}
