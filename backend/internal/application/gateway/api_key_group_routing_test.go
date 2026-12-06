package gateway

import (
	"context"
	"testing"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type apiKeyGroupRoutingAccountRepo struct {
	ports.AccountRepository
	byGroup    map[int64][]domain.Account
	groupCalls []int64
}

func (r *apiKeyGroupRoutingAccountRepo) ListSchedulableByGroupIDAndPlatform(_ context.Context, groupID int64, platform string) ([]domain.Account, error) {
	r.groupCalls = append(r.groupCalls, groupID)
	accounts := r.byGroup[groupID]
	out := make([]domain.Account, 0, len(accounts))
	for i := range accounts {
		if accounts[i].Platform == platform {
			out = append(out, accounts[i])
		}
	}
	return out, nil
}

func (r *apiKeyGroupRoutingAccountRepo) ListSchedulableByPlatform(_ context.Context, platform string) ([]domain.Account, error) {
	var out []domain.Account
	for _, accounts := range r.byGroup {
		for i := range accounts {
			if accounts[i].Platform == platform {
				out = append(out, accounts[i])
			}
		}
	}
	return out, nil
}

func (r *apiKeyGroupRoutingAccountRepo) ListSchedulableUngroupedByPlatform(ctx context.Context, platform string) ([]domain.Account, error) {
	return r.ListSchedulableByPlatform(ctx, platform)
}

func TestGatewayServiceFallsBackAcrossAPIKeyGroupsInOrder(t *testing.T) {
	first := testutil.ActiveRoutingGroup(11)
	second := testutil.ActiveRoutingGroup(12)
	apiKey := testutil.RoutingAPIKey(first, second, nil)
	groupIDAlias := apiKey.GroupID
	repo := &apiKeyGroupRoutingAccountRepo{byGroup: map[int64][]domain.Account{
		second.ID: {routingAccount(1201, second.ID)},
	}}
	svc := &GatewayService{
		accountRepo:        repo,
		cfg:                &config.Config{},
		concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(nil)),
	}

	ctx := domain.WithAPIKeyGroupRouting(context.Background(), apiKey)
	account, err := svc.SelectAccountForModel(ctx, apiKey.GroupID, "", "")

	require.NoError(t, err)
	require.NotNil(t, account)
	require.Equal(t, int64(1201), account.ID)
	require.Equal(t, []int64{first.ID, second.ID}, uniqueConsecutiveGroupIDs(repo.groupCalls))
	require.Equal(t, second.ID, *apiKey.GroupID)
	require.Equal(t, second.ID, *groupIDAlias)
	require.Same(t, second, apiKey.Group)
}

func TestOpenAIGatewayServiceFallsBackAcrossAPIKeyGroupsInOrder(t *testing.T) {
	appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
	t.Cleanup(appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest)

	first := testutil.ActiveRoutingGroup(21)
	second := testutil.ActiveRoutingGroup(22)
	apiKey := testutil.RoutingAPIKey(first, second, nil)
	repo := &apiKeyGroupRoutingAccountRepo{byGroup: map[int64][]domain.Account{
		second.ID: {routingAccount(2201, second.ID)},
	}}
	svc := &OpenAIGatewayService{
		accountRepo:        repo,
		cache:              &schedulerTestGatewayCache{},
		cfg:                newSchedulerTestSubscriptionPriorityConfig(),
		rateLimitService:   nilcontract.Normalize[GatewayRateLimitPolicy](newOpenAIAdvancedSchedulerRateLimitService("true")),
		concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(schedulerTestConcurrencyCache{})),
	}

	ctx := domain.WithAPIKeyGroupRouting(context.Background(), apiKey)
	selection, _, err := svc.SelectAccountWithScheduler(
		ctx,
		apiKey.GroupID,
		"",
		"group-routing-test",
		"gpt-5.1",
		nil,
		domain.OpenAIUpstreamTransportAny,
		false,
	)

	require.NoError(t, err)
	require.NotNil(t, selection)
	require.NotNil(t, selection.Account)
	require.Equal(t, int64(2201), selection.Account.ID)
	require.Equal(t, []int64{first.ID, second.ID}, uniqueConsecutiveGroupIDs(repo.groupCalls))
	require.Equal(t, second.ID, *apiKey.GroupID)
	require.Same(t, second, apiKey.Group)
	if selection.ReleaseFunc != nil {
		selection.ReleaseFunc()
	}
}

func routingAccount(id, groupID int64) domain.Account {
	return domain.Account{
		ID:          id,
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeAPIKey,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 1,
		GroupIDs:    []int64{groupID},
	}
}

func uniqueConsecutiveGroupIDs(values []int64) []int64 {
	out := make([]int64, 0, len(values))
	for _, value := range values {
		if len(out) == 0 || out[len(out)-1] != value {
			out = append(out, value)
		}
	}
	return out
}
