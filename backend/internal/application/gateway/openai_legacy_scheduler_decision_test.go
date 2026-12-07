//go:build unit

package gateway

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

func newLegacySchedulerDecisionTestAccounts(groupID int64, secondWSEnabled bool) []domain.Account {
	return []domain.Account{
		{
			ID: 38101, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
			Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 0,
			GroupIDs: []int64{groupID},
			Extra:    map[string]any{"openai_apikey_responses_websockets_v2_enabled": true},
		},
		{
			ID: 38102, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey,
			Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 5,
			GroupIDs: []int64{groupID},
			Extra:    map[string]any{"openai_apikey_responses_websockets_v2_enabled": secondWSEnabled},
		},
	}
}

func newLegacySchedulerDecisionTestService(accounts []domain.Account, loadBatch bool, concurrency schedulerTestConcurrencyCache) *OpenAIGatewayService {
	cfg := newSchedulerTestOpenAIWSV2Config()
	cfg.Gateway.Scheduling.LoadBatchEnabled = loadBatch
	return &OpenAIGatewayService{
		accountRepo:        schedulerTestOpenAIAccountRepo{accounts: accounts},
		cache:              &schedulerTestGatewayCache{},
		cfg:                cfg,
		concurrencyService: nilcontract.Normalize[GatewayConcurrency](scheduler.NewConcurrencyService(concurrency)),
	}
}

func releaseLegacySchedulerDecisionSelection(selection *scheduler.AccountSelectionResult) {
	if selection != nil && selection.ReleaseFunc != nil {
		selection.ReleaseFunc()
	}
}

func TestLegacySchedulerDecision_StickySessionLayer(t *testing.T) {
	scheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
	ctx := context.Background()
	groupID := int64(38100)
	for _, loadBatch := range []bool{true, false} {
		name := "load_batch"
		if !loadBatch {
			name = "priority_lru"
		}
		t.Run(name, func(t *testing.T) {
			svc := newLegacySchedulerDecisionTestService(newLegacySchedulerDecisionTestAccounts(groupID, true), loadBatch, schedulerTestConcurrencyCache{})
			sessionHash := "legacy-sticky-session"
			require.NoError(t, svc.setStickySessionAccountID(ctx, &groupID, sessionHash, 38102, time.Hour))

			selection, decision, err := svc.SelectAccountWithSchedulerForCapability(
				ctx, &groupID, "", sessionHash, "gpt-5.1", nil,
				domain.OpenAIUpstreamTransportAny, domain.OpenAIEndpointCapabilityChatCompletions, false, false, true,
			)
			require.NoError(t, err)
			require.NotNil(t, selection)
			require.NotNil(t, selection.Account)
			releaseLegacySchedulerDecisionSelection(selection)
			require.Equal(t, int64(38102), selection.Account.ID, "sticky binding must win over priority order")
			require.Equal(t, appsettings.OpenAIAccountScheduleLayerSessionSticky, decision.Layer)
			require.True(t, decision.StickySessionHit)
			require.False(t, decision.StickyPreviousHit)
			require.Equal(t, int64(38102), decision.SelectedAccountID)
			require.Equal(t, domain.AccountTypeAPIKey, decision.SelectedAccountType)

			selection, decision, err = svc.SelectAccountWithSchedulerForCapability(
				ctx, &groupID, "", "", "gpt-5.1", nil,
				domain.OpenAIUpstreamTransportAny, domain.OpenAIEndpointCapabilityChatCompletions, false, false, true,
			)
			require.NoError(t, err)
			require.NotNil(t, selection)
			require.NotNil(t, selection.Account)
			releaseLegacySchedulerDecisionSelection(selection)
			require.Equal(t, int64(38101), selection.Account.ID)
			require.Equal(t, appsettings.OpenAIAccountScheduleLayerLoadBalance, decision.Layer)
			require.False(t, decision.StickySessionHit)
			require.Equal(t, int64(38101), decision.SelectedAccountID)
		})
	}
}

func TestLegacySchedulerDecision_PreviousResponseRouting(t *testing.T) {
	scheduler.ResetOpenAIAdvancedSchedulerSettingCacheForTest()
	ctx := context.Background()
	groupID := int64(38110)
	responseID := "resp_legacy_route"

	t.Run("routes to the account owning the response", func(t *testing.T) {
		svc := newLegacySchedulerDecisionTestService(newLegacySchedulerDecisionTestAccounts(groupID, true), true, schedulerTestConcurrencyCache{})
		require.NoError(t, svc.getOpenAIWSStateStore().BindResponseAccount(ctx, groupID, responseID, 38102, time.Hour))

		selection, decision, err := svc.SelectAccountWithSchedulerForCapability(
			ctx, &groupID, responseID, "legacy-prev-session", "gpt-5.1", nil,
			domain.OpenAIUpstreamTransportResponsesWebsocketV2Ingress, domain.OpenAIEndpointCapabilityChatCompletions, false, true, true,
		)
		require.NoError(t, err)
		require.NotNil(t, selection)
		require.NotNil(t, selection.Account)
		releaseLegacySchedulerDecisionSelection(selection)
		require.Equal(t, int64(38102), selection.Account.ID, "previous_response_id must route to the owning account")
		require.Equal(t, appsettings.OpenAIAccountScheduleLayerPreviousResponse, decision.Layer)
		require.True(t, decision.StickyPreviousHit)
		require.False(t, decision.StickySessionHit)
		require.Equal(t, int64(38102), decision.SelectedAccountID)
	})

	t.Run("excluded owner falls back to load balance", func(t *testing.T) {
		svc := newLegacySchedulerDecisionTestService(newLegacySchedulerDecisionTestAccounts(groupID, true), true, schedulerTestConcurrencyCache{})
		require.NoError(t, svc.getOpenAIWSStateStore().BindResponseAccount(ctx, groupID, responseID, 38102, time.Hour))

		selection, decision, err := svc.SelectAccountWithSchedulerForCapability(
			ctx, &groupID, responseID, "", "gpt-5.1", map[int64]struct{}{38102: {}},
			domain.OpenAIUpstreamTransportAny, domain.OpenAIEndpointCapabilityChatCompletions, false, true, true,
		)
		require.NoError(t, err)
		require.NotNil(t, selection)
		require.NotNil(t, selection.Account)
		releaseLegacySchedulerDecisionSelection(selection)
		require.Equal(t, int64(38101), selection.Account.ID)
		require.Equal(t, appsettings.OpenAIAccountScheduleLayerLoadBalance, decision.Layer)
		require.False(t, decision.StickyPreviousHit)
	})

	t.Run("transport-incompatible owner releases its slot and falls back", func(t *testing.T) {
		released := make([]int64, 0)
		svc := newLegacySchedulerDecisionTestService(newLegacySchedulerDecisionTestAccounts(groupID, false), true, schedulerTestConcurrencyCache{releasedIDs: &released})
		require.NoError(t, svc.getOpenAIWSStateStore().BindResponseAccount(ctx, groupID, responseID, 38102, time.Hour))

		selection, decision, err := svc.SelectAccountWithSchedulerForCapability(
			ctx, &groupID, responseID, "", "gpt-5.1", nil,
			domain.OpenAIUpstreamTransportResponsesWebsocketV2Ingress, domain.OpenAIEndpointCapabilityChatCompletions, false, true, true,
		)
		require.NoError(t, err)
		require.NotNil(t, selection)
		require.NotNil(t, selection.Account)
		releaseLegacySchedulerDecisionSelection(selection)
		require.Equal(t, int64(38101), selection.Account.ID)
		require.Equal(t, appsettings.OpenAIAccountScheduleLayerLoadBalance, decision.Layer)
		require.False(t, decision.StickyPreviousHit)
		// The local previous_response resolver rejects non-WSv2 owners before acquiring a slot.
		require.NotContains(t, released, int64(38102), "a non-WSv2 owner must not hold a slot")
	})

	t.Run("channel-restricted request model fails before routing", func(t *testing.T) {
		released := make([]int64, 0)
		svc := newLegacySchedulerDecisionTestService(newLegacySchedulerDecisionTestAccounts(groupID, true), true, schedulerTestConcurrencyCache{releasedIDs: &released})
		svc.channelService = nilcontract.Normalize[GatewayChannelReader](newTestChannelService(makeStandardRepo(domain.Channel{
			ID:                 38111,
			Status:             domain.StatusActive,
			GroupIDs:           []int64{groupID},
			RestrictModels:     true,
			BillingModelSource: domain.BillingModelSourceChannelMapped,
			ModelPricing:       []domain.ChannelModelPricing{{Platform: domain.PlatformOpenAI, Models: []string{"gpt-4o"}}},
			ModelMapping:       map[string]map[string]string{domain.PlatformOpenAI: {"gpt-5.1": "o3-mini"}},
		}, map[int64]string{groupID: domain.PlatformOpenAI})))
		require.NoError(t, svc.getOpenAIWSStateStore().BindResponseAccount(ctx, groupID, responseID, 38102, time.Hour))

		selection, _, err := svc.SelectAccountWithSchedulerForCapability(
			ctx, &groupID, responseID, "", "gpt-5.1", nil,
			domain.OpenAIUpstreamTransportAny, domain.OpenAIEndpointCapabilityChatCompletions, false, true, true,
		)
		require.ErrorIs(t, err, domain.ErrNoAvailableAccounts)
		require.Contains(t, err.Error(), "channel pricing restriction")
		require.Nil(t, selection)
		require.Empty(t, released, "the owning account's slot must not be touched for a channel-restricted model")
	})

	t.Run("channel-restricted upstream model of the owner releases its slot and falls back", func(t *testing.T) {
		released := make([]int64, 0)
		accounts := newLegacySchedulerDecisionTestAccounts(groupID, true)
		accounts[1].Credentials = map[string]any{"model_mapping": map[string]any{"gpt-5.1": "o3-mini"}}
		svc := newLegacySchedulerDecisionTestService(accounts, true, schedulerTestConcurrencyCache{releasedIDs: &released})
		svc.channelService = nilcontract.Normalize[GatewayChannelReader](newTestChannelService(makeStandardRepo(domain.Channel{
			ID:                 38112,
			Status:             domain.StatusActive,
			GroupIDs:           []int64{groupID},
			RestrictModels:     true,
			BillingModelSource: domain.BillingModelSourceUpstream,
			ModelPricing:       []domain.ChannelModelPricing{{Platform: domain.PlatformOpenAI, Models: []string{"gpt-5.1"}}},
		}, map[int64]string{groupID: domain.PlatformOpenAI})))
		require.NoError(t, svc.getOpenAIWSStateStore().BindResponseAccount(ctx, groupID, responseID, 38102, time.Hour))

		selection, decision, err := svc.SelectAccountWithSchedulerForCapability(
			ctx, &groupID, responseID, "", "gpt-5.1", nil,
			domain.OpenAIUpstreamTransportAny, domain.OpenAIEndpointCapabilityChatCompletions, false, true, true,
		)
		require.NoError(t, err)
		require.NotNil(t, selection)
		require.NotNil(t, selection.Account)
		releaseLegacySchedulerDecisionSelection(selection)
		require.Equal(t, int64(38101), selection.Account.ID)
		require.Equal(t, appsettings.OpenAIAccountScheduleLayerLoadBalance, decision.Layer)
		require.False(t, decision.StickyPreviousHit)
		require.NotContains(t, released, int64(38102), "the owner is validated before acquiring a slot, so the upstream model restriction check fails without holding one")
	})

	t.Run("quarantined owner proxy releases its slot and falls back", func(t *testing.T) {
		released := make([]int64, 0)
		healthyProxy, quarantinedProxy := int64(38113), int64(38114)
		accounts := newLegacySchedulerDecisionTestAccounts(groupID, true)
		accounts[0].ProxyID = &healthyProxy
		accounts[1].ProxyID = &quarantinedProxy
		svc := newLegacySchedulerDecisionTestService(accounts, false, schedulerTestConcurrencyCache{releasedIDs: &released})
		svc.cfg.Gateway.OpenAIProxyStreamCircuit.Enabled = true
		svc.openaiProxyStreamCircuit = newOpenAIProxyStreamCircuit(openAIProxyStreamCircuitSettings{
			failureThreshold: 1,
			failureWindow:    time.Minute,
			quarantineTTL:    10 * time.Minute,
			maxEntries:       16,
		})
		tripped, _ := svc.openaiProxyStreamCircuit.recordFailure(openAIProxyStreamCircuitKey{accountID: accounts[1].ID, proxyID: quarantinedProxy}, time.Now(), time.Now())
		require.True(t, tripped)
		require.NoError(t, svc.getOpenAIWSStateStore().BindResponseAccount(ctx, groupID, responseID, 38102, time.Hour))

		selection, decision, err := svc.SelectAccountWithSchedulerForCapability(
			ctx, &groupID, responseID, "", "gpt-5.1", nil,
			domain.OpenAIUpstreamTransportAny, domain.OpenAIEndpointCapabilityChatCompletions, false, true, true,
		)
		require.NoError(t, err)
		require.NotNil(t, selection)
		require.NotNil(t, selection.Account)
		releaseLegacySchedulerDecisionSelection(selection)
		require.Equal(t, int64(38101), selection.Account.ID)
		require.Equal(t, appsettings.OpenAIAccountScheduleLayerLoadBalance, decision.Layer)
		require.False(t, decision.StickyPreviousHit)
		require.NotContains(t, released, int64(38102), "the owner is validated before acquiring a slot, so the proxy quarantine check fails without holding one")
	})

	t.Run("all proxies quarantined fails open to the owner", func(t *testing.T) {
		proxy := int64(38115)
		accounts := newLegacySchedulerDecisionTestAccounts(groupID, true)
		accounts[0].ProxyID = &proxy
		accounts[1].ProxyID = &proxy
		svc := newLegacySchedulerDecisionTestService(accounts, false, schedulerTestConcurrencyCache{})
		svc.cfg.Gateway.OpenAIProxyStreamCircuit.Enabled = true
		svc.openaiProxyStreamCircuit = newOpenAIProxyStreamCircuit(openAIProxyStreamCircuitSettings{
			failureThreshold: 1,
			failureWindow:    time.Minute,
			quarantineTTL:    10 * time.Minute,
			maxEntries:       16,
		})
		svc.openaiProxyStreamCircuit.recordFailure(openAIProxyStreamCircuitKey{accountID: accounts[0].ID, proxyID: proxy}, time.Now(), time.Now())
		tripped, _ := svc.openaiProxyStreamCircuit.recordFailure(openAIProxyStreamCircuitKey{accountID: accounts[1].ID, proxyID: proxy}, time.Now(), time.Now())
		require.True(t, tripped)
		require.NoError(t, svc.getOpenAIWSStateStore().BindResponseAccount(ctx, groupID, responseID, 38102, time.Hour))

		selection, decision, err := svc.SelectAccountWithSchedulerForCapability(
			ctx, &groupID, responseID, "", "gpt-5.1", nil,
			domain.OpenAIUpstreamTransportAny, domain.OpenAIEndpointCapabilityChatCompletions, false, true, true,
		)
		require.NoError(t, err, "quarantine must fail open instead of returning no available accounts")
		require.NotNil(t, selection)
		require.NotNil(t, selection.Account)
		releaseLegacySchedulerDecisionSelection(selection)
		require.Equal(t, int64(38102), selection.Account.ID)
		require.Equal(t, appsettings.OpenAIAccountScheduleLayerPreviousResponse, decision.Layer)
		require.True(t, decision.StickyPreviousHit)
	})
}
