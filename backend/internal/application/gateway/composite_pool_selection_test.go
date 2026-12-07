//go:build unit

package gateway

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestCompositePoolKeepsPriorityAndCrossPlatformFailover(t *testing.T) {
	scheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
	accounts := []domain.Account{
		{ID: 7101, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 0, Credentials: map[string]any{"model_mapping": map[string]any{"alias": "gpt-6-sol"}}},
		{ID: 7102, Platform: domain.PlatformDeepseek, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 9, Credentials: map[string]any{"model_mapping": map[string]any{"alias": "deepseek-v4-pro"}}},
	}
	cfg := &config.Config{}
	svc := &OpenAIGatewayService{accountRepo: compositePoolTestRepository{schedulerTestOpenAIAccountRepo{accounts: accounts}}, cfg: cfg, concurrencyService: nilcontract.Normalize[GatewayConcurrency](scheduler.NewConcurrencyService(schedulerTestConcurrencyCache{}))}
	ctx := routing.WithCompositeRouteDecision(context.Background(), routing.CompositeRouteDecision{Matched: true, Source: routing.CompositeRouteSourceAccountPool, PublicModel: "alias", CandidatePlatforms: []string{domain.PlatformOpenAI, domain.PlatformDeepseek}, RequiredClaimStrength: domain.CompositeClaimExplicit})
	for _, excluded := range []map[int64]struct{}{nil, {7101: {}}} {
		selected, _, err := svc.SelectAccountWithSchedulerForCapability(ctx, nil, "", "", "alias", excluded, domain.OpenAIUpstreamTransportAny, domain.OpenAIEndpointCapabilityChatCompletions, false, false, false, domain.PlatformOpenAI)
		require.NoError(t, err)
		require.NotNil(t, selected)
		expected := int64(7101)
		if excluded != nil {
			expected = 7102
		}
		require.Equal(t, expected, selected.Account.ID)
		if selected.ReleaseFunc != nil {
			selected.ReleaseFunc()
		}
	}
	require.Equal(t, []string{domain.PlatformDeepseek, domain.PlatformOpenAI}, routing.CompositeCandidatePlatformsFromContext(ctx))
}

type compositePoolTestRepository struct{ schedulerTestOpenAIAccountRepo }

func (r compositePoolTestRepository) ListSchedulableUngroupedByPlatforms(ctx context.Context, platforms []string) ([]domain.Account, error) {
	var out []domain.Account
	for _, platform := range platforms {
		values, err := r.ListSchedulableUngroupedByPlatform(ctx, platform)
		if err != nil {
			return nil, err
		}
		out = append(out, values...)
	}
	return out, nil
}
func (r compositePoolTestRepository) ListSchedulableByGroupIDAndPlatforms(ctx context.Context, groupID int64, platforms []string) ([]domain.Account, error) {
	return r.ListSchedulableUngroupedByPlatforms(ctx, platforms)
}
func (r compositePoolTestRepository) ListSchedulableByPlatforms(ctx context.Context, platforms []string) ([]domain.Account, error) {
	return r.ListSchedulableUngroupedByPlatforms(ctx, platforms)
}
