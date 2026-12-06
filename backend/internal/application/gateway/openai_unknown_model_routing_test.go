//go:build unit

package gateway

import (
	"context"
	"testing"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestOpenAIUnknownModelRoutingSkipsEmptyMappingOAuth(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		t.Run(schedulerModeName(advanced), func(t *testing.T) {
			appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
			groupID := int64(990101)
			oauth := domain.Account{
				ID: 910001, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
				Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 0,
			}
			apiKey := domain.Account{
				ID: 910002, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
				Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 10,
			}
			svc := newUnknownModelRoutingService([]domain.Account{oauth, apiKey}, advanced)

			selection, _, err := svc.SelectAccountWithScheduler(
				context.Background(), &groupID, "", "", "unknown-model-x", nil,
				domain.OpenAIUpstreamTransportAny, false,
			)

			require.NoError(t, err)
			require.NotNil(t, selection)
			require.Equal(t, apiKey.ID, selection.Account.ID)
		})
	}
}

func TestOpenAIModelRoutingUsesSyncedOAuthCapabilitySnapshot(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		t.Run(schedulerModeName(advanced), func(t *testing.T) {
			appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
			groupID := int64(990105)
			oauth := domain.Account{
				ID: 910051, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
				Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 0,
				Extra: map[string]any{domain.OAuthSupportedModelsExtraKey: []any{"gpt-5.6"}},
			}
			apiKey := domain.Account{
				ID: 910052, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
				Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 10,
			}
			svc := newUnknownModelRoutingService([]domain.Account{oauth, apiKey}, advanced)

			selection, _, err := svc.SelectAccountWithScheduler(
				context.Background(), &groupID, "", "", "gpt-5.4", nil,
				domain.OpenAIUpstreamTransportAny, false,
			)
			require.NoError(t, err)
			require.NotNil(t, selection)
			require.Equal(t, apiKey.ID, selection.Account.ID)

			selection, _, err = svc.SelectAccountWithScheduler(
				context.Background(), &groupID, "", "", "gpt-5.6", nil,
				domain.OpenAIUpstreamTransportAny, false,
			)
			require.NoError(t, err)
			require.NotNil(t, selection)
			require.Equal(t, oauth.ID, selection.Account.ID)
		})
	}
}

func TestOpenAIUnknownModelRoutingUsesChannelMappedModelForOAuth(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		t.Run(schedulerModeName(advanced), func(t *testing.T) {
			appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
			groupID := int64(990102)
			oauth := domain.Account{
				ID: 910011, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
				Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 0,
			}
			apiKey := domain.Account{
				ID: 910012, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
				Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 10,
			}
			channel := domain.Channel{
				ID:       9101,
				Status:   domain.StatusActive,
				GroupIDs: []int64{groupID},
				ModelMapping: map[string]map[string]string{
					domain.PlatformOpenAI: {"unknown-model-x": "gpt-5.4"},
				},
			}
			repo := makeStandardRepo(channel, map[int64]string{groupID: domain.PlatformOpenAI})
			svc := newUnknownModelRoutingService([]domain.Account{oauth, apiKey}, advanced)
			svc.channelService = nilcontract.Normalize[GatewayChannelReader](newTestChannelService(repo))

			selection, _, err := svc.SelectAccountWithScheduler(
				context.Background(), &groupID, "", "", "unknown-model-x", nil,
				domain.OpenAIUpstreamTransportAny, false,
			)

			require.NoError(t, err)
			require.NotNil(t, selection)
			require.Equal(t, oauth.ID, selection.Account.ID)
		})
	}
}

func TestOpenAIUnknownModelRoutingKeepsPassthroughOAuthEligible(t *testing.T) {
	account := &domain.Account{
		ID:       910021,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Extra:    map[string]any{"openai_passthrough": true},
	}

	require.True(t, account.IsModelSupportedForRequest("unknown-model-x", "unknown-model-x"))
}

func TestOpenAIUnknownModelRoutingClearsIncompatibleOAuthStickyBinding(t *testing.T) {
	appscheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
	groupID := int64(990103)
	oauth := domain.Account{
		ID: 910031, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
		Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 0,
	}
	apiKey := domain.Account{
		ID: 910032, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
		Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 10,
	}
	svc := newUnknownModelRoutingService([]domain.Account{oauth, apiKey}, true)
	cache := &schedulerTestGatewayCache{sessionBindings: map[string]int64{"openai:unknown-sticky": oauth.ID}}
	svc.cache = cache

	selection, _, err := svc.SelectAccountWithScheduler(
		context.Background(), &groupID, "", "unknown-sticky", "unknown-model-x", nil,
		domain.OpenAIUpstreamTransportAny, false,
	)

	require.NoError(t, err)
	require.NotNil(t, selection)
	require.Equal(t, apiKey.ID, selection.Account.ID)
	require.NotEqual(t, oauth.ID, cache.sessionBindings["openai:unknown-sticky"])
}

func TestOpenAIDiagnoseUnknownModelDoesNotCountEmptyMappingOAuth(t *testing.T) {
	groupID := int64(990104)
	repo := &testutil.MockAccountRepoForPlatform{Accounts: []domain.Account{
		{
			ID: 910041, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth,
			Status: domain.StatusActive, Schedulable: true, GroupIDs: []int64{groupID},
		},
	}}
	svc := &OpenAIGatewayService{accountRepo: repo, cfg: testConfig()}

	diagnosis := svc.DiagnoseModelAvailabilityForPlatform(
		context.Background(), &groupID, "unknown-model-x", domain.PlatformOpenAI,
	)

	require.True(t, diagnosis.HasAccountsInPool)
	require.False(t, diagnosis.HasModelSupport)
}

func newUnknownModelRoutingService(accounts []domain.Account, advanced bool) *OpenAIGatewayService {
	cfg := &config.Config{}
	cfg.Gateway.Scheduling.LoadBatchEnabled = false
	svc := &OpenAIGatewayService{
		accountRepo:        schedulerTestOpenAIAccountRepo{accounts: accounts},
		cache:              &schedulerTestGatewayCache{},
		cfg:                cfg,
		concurrencyService: nilcontract.Normalize[GatewayConcurrency](appscheduler.NewConcurrencyService(schedulerTestConcurrencyCache{})),
	}
	if advanced {
		svc.rateLimitService = nilcontract.Normalize[GatewayRateLimitPolicy](newOpenAIAdvancedSchedulerRateLimitService("true"))
	}
	return svc
}

func schedulerModeName(advanced bool) string {
	if advanced {
		return "advanced_scheduler"
	}
	return "legacy_scheduler"
}
