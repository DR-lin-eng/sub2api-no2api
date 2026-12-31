//go:build unit

package gateway

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"

	"github.com/stretchr/testify/require"
)

func TestOpenAISelectAccountForModelWithExclusions_ChannelMappedRestrictionRejectsEarly(t *testing.T) {
	t.Parallel()

	channelSvc := newTestChannelService(makeStandardRepo(domain.Channel{
		ID:                 1,
		Status:             domain.StatusActive,
		GroupIDs:           []int64{10},
		RestrictModels:     true,
		BillingModelSource: domain.BillingModelSourceChannelMapped,
		ModelPricing: []domain.ChannelModelPricing{
			{Platform: domain.PlatformOpenAI, Models: []string{"gpt-4o"}},
		},
		ModelMapping: map[string]map[string]string{
			domain.PlatformOpenAI: {"gpt-4.1": "o3-mini"},
		},
	}, map[int64]string{10: domain.PlatformOpenAI}))

	svc := &OpenAIGatewayService{
		accountRepo: stubOpenAIAccountRepo{accounts: []domain.Account{
			{ID: 1, Platform: domain.PlatformOpenAI, Status: domain.StatusActive, Schedulable: true},
		}},
		channelService: nilcontract.Normalize[GatewayChannelReader](channelSvc),
	}

	groupID := int64(10)
	_, err := svc.SelectAccountForModelWithExclusions(context.Background(), &groupID, "", "gpt-4.1", nil)
	require.ErrorIs(t, err, domain.ErrNoAvailableAccounts)
	require.Contains(t, err.Error(), "channel pricing restriction")
	require.ErrorIs(t, err, domain.ErrChannelModelRestricted)
}

func TestOpenAISelectAccountForModelWithExclusions_UpstreamRestrictionSkipsDisallowedAccount(t *testing.T) {
	t.Parallel()

	channelSvc := newTestChannelService(makeStandardRepo(domain.Channel{
		ID:                 1,
		Status:             domain.StatusActive,
		GroupIDs:           []int64{10},
		RestrictModels:     true,
		BillingModelSource: domain.BillingModelSourceUpstream,
		ModelPricing: []domain.ChannelModelPricing{
			{Platform: domain.PlatformOpenAI, Models: []string{"o3-mini"}},
		},
	}, map[int64]string{10: domain.PlatformOpenAI}))

	svc := &OpenAIGatewayService{
		accountRepo: stubOpenAIAccountRepo{accounts: []domain.Account{
			{
				ID:          1,
				Platform:    domain.PlatformOpenAI,
				Status:      domain.StatusActive,
				Schedulable: true,
				Priority:    10,
				Credentials: map[string]any{
					"model_mapping": map[string]any{"gpt-4.1": "gpt-4o"},
				},
			},
			{
				ID:          2,
				Platform:    domain.PlatformOpenAI,
				Status:      domain.StatusActive,
				Schedulable: true,
				Priority:    20,
				Credentials: map[string]any{
					"model_mapping": map[string]any{"gpt-4.1": "o3-mini"},
				},
			},
		}},
		channelService: nilcontract.Normalize[GatewayChannelReader](channelSvc),
	}

	groupID := int64(10)
	account, err := svc.SelectAccountForModelWithExclusions(context.Background(), &groupID, "", "gpt-4.1", nil)
	require.NoError(t, err)
	require.NotNil(t, account)
	require.Equal(t, int64(2), account.ID)
}

func TestIsUpstreamModelRestrictedByChannel_CompactMappingMatchesForwardPath(t *testing.T) {
	t.Parallel()

	account := &domain.Account{
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"model_mapping":         map[string]any{"gpt-5.4-channel": "gpt-5.4-account"},
			"compact_model_mapping": map[string]any{"gpt-5.4-account": "gpt-5.4-compact"},
		},
	}
	for _, tt := range []struct {
		name                   string
		allowedUpstreamModel   string
		useCompactModelMapping bool
	}{
		{name: "legacy compact", allowedUpstreamModel: "gpt-5.4-compact", useCompactModelMapping: true},
		{name: "native v2", allowedUpstreamModel: "gpt-5.4-account"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			requestAccount := *account
			channelSvc := newTestChannelService(makeStandardRepo(domain.Channel{
				ID:                 1,
				Status:             domain.StatusActive,
				GroupIDs:           []int64{10},
				RestrictModels:     true,
				BillingModelSource: domain.BillingModelSourceUpstream,
				ModelPricing: []domain.ChannelModelPricing{
					{Platform: domain.PlatformOpenAI, Models: []string{tt.allowedUpstreamModel}},
				},
				ModelMapping: map[string]map[string]string{
					domain.PlatformOpenAI: {"gpt-5.4": "gpt-5.4-channel"},
				},
			}, map[int64]string{10: domain.PlatformOpenAI}))
			svc := &OpenAIGatewayService{channelService: nilcontract.Normalize[GatewayChannelReader](channelSvc)}
			ctx := WithOpenAIForwardModel(context.Background(), "gpt-5.4-channel", tt.useCompactModelMapping)

			require.False(t, svc.IsUpstreamModelRestrictedByChannel(ctx, 10, &requestAccount, "gpt-5.4", true))
		})
	}
}

func TestIsUpstreamModelRestrictedByChannel_PassthroughMatchesForwardPath(t *testing.T) {
	t.Parallel()

	account := &domain.Account{
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"model_mapping":         map[string]any{"gpt-5.4-channel": "gpt-5.4-account"},
			"compact_model_mapping": map[string]any{"gpt-5.4-channel": "gpt-5.4-compact"},
		},
		Extra: map[string]any{"openai_passthrough": true},
	}
	for _, tt := range []struct {
		name                   string
		allowedUpstreamModel   string
		useCompactModelMapping bool
	}{
		{name: "native v2", allowedUpstreamModel: "gpt-5.4-channel"},
		{name: "legacy compact", allowedUpstreamModel: "gpt-5.4-compact", useCompactModelMapping: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			channelSvc := newTestChannelService(makeStandardRepo(domain.Channel{
				ID:                 1,
				Status:             domain.StatusActive,
				GroupIDs:           []int64{10},
				RestrictModels:     true,
				BillingModelSource: domain.BillingModelSourceUpstream,
				ModelPricing: []domain.ChannelModelPricing{
					{Platform: domain.PlatformOpenAI, Models: []string{tt.allowedUpstreamModel}},
				},
			}, map[int64]string{10: domain.PlatformOpenAI}))
			svc := &OpenAIGatewayService{channelService: nilcontract.Normalize[GatewayChannelReader](channelSvc)}
			ctx := WithOpenAIForwardModel(context.Background(), "gpt-5.4-channel", tt.useCompactModelMapping)

			require.False(t, svc.IsUpstreamModelRestrictedByChannel(ctx, 10, account, "gpt-5.4", true))
		})
	}
}

func TestIsUpstreamModelRestrictedByChannel_RawChatFallbackIgnoresCompactMapping(t *testing.T) {
	t.Parallel()

	account := &domain.Account{
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
		Credentials: map[string]any{
			"model_mapping":         map[string]any{"gpt-5.4-channel": "gpt-5.4-account"},
			"compact_model_mapping": map[string]any{"gpt-5.4-account": "gpt-5.4-compact"},
		},
		Extra: map[string]any{
			"openai_passthrough":         true,
			"openai_responses_supported": false,
		},
	}
	channelSvc := newTestChannelService(makeStandardRepo(domain.Channel{
		ID:                 1,
		Status:             domain.StatusActive,
		GroupIDs:           []int64{10},
		RestrictModels:     true,
		BillingModelSource: domain.BillingModelSourceUpstream,
		ModelPricing: []domain.ChannelModelPricing{
			{Platform: domain.PlatformOpenAI, Models: []string{"gpt-5.4-account"}},
		},
	}, map[int64]string{10: domain.PlatformOpenAI}))
	svc := &OpenAIGatewayService{channelService: nilcontract.Normalize[GatewayChannelReader](channelSvc)}

	for _, legacyCompact := range []bool{false, true} {
		ctx := WithOpenAIForwardModel(context.Background(), "gpt-5.4-channel", legacyCompact)
		require.False(t, svc.IsUpstreamModelRestrictedByChannel(ctx, 10, account, "gpt-5.4", legacyCompact))
	}
}

func TestIsUpstreamModelRestrictedByChannel_PrewarmContinuationUsesNormalForwardMapping(t *testing.T) {
	t.Parallel()

	account := &domain.Account{
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"model_mapping": map[string]any{"custom-channel": "custom-account"},
		},
		Extra: map[string]any{
			"openai_passthrough":                    true,
			domain.CodexPrewarmContinuationExtraKey: true,
		},
	}
	channelSvc := newTestChannelService(makeStandardRepo(domain.Channel{
		ID:                 1,
		Status:             domain.StatusActive,
		GroupIDs:           []int64{10},
		RestrictModels:     true,
		BillingModelSource: domain.BillingModelSourceUpstream,
		ModelPricing: []domain.ChannelModelPricing{
			{Platform: domain.PlatformOpenAI, Models: []string{"custom-account"}},
		},
	}, map[int64]string{10: domain.PlatformOpenAI}))
	svc := &OpenAIGatewayService{channelService: nilcontract.Normalize[GatewayChannelReader](channelSvc)}
	ctx := WithOpenAIForwardModel(context.Background(), "custom-channel", false)

	require.False(t, svc.IsUpstreamModelRestrictedByChannel(ctx, 10, account, "custom-request", false))
}

func TestOpenAISelectAccountForModelWithExclusions_StickyRestrictedUpstreamFallsBack(t *testing.T) {
	t.Parallel()

	channelSvc := newTestChannelService(makeStandardRepo(domain.Channel{
		ID:                 1,
		Status:             domain.StatusActive,
		GroupIDs:           []int64{10},
		RestrictModels:     true,
		BillingModelSource: domain.BillingModelSourceUpstream,
		ModelPricing: []domain.ChannelModelPricing{
			{Platform: domain.PlatformOpenAI, Models: []string{"o3-mini"}},
		},
	}, map[int64]string{10: domain.PlatformOpenAI}))

	cache := &stubGatewayCache{
		sessionBindings: map[string]int64{"openai:sticky-session": 1},
	}
	svc := &OpenAIGatewayService{
		accountRepo: stubOpenAIAccountRepo{accounts: []domain.Account{
			{
				ID:          1,
				Platform:    domain.PlatformOpenAI,
				Status:      domain.StatusActive,
				Schedulable: true,
				Priority:    10,
				Credentials: map[string]any{
					"model_mapping": map[string]any{"gpt-4.1": "gpt-4o"},
				},
			},
			{
				ID:          2,
				Platform:    domain.PlatformOpenAI,
				Status:      domain.StatusActive,
				Schedulable: true,
				Priority:    20,
				Credentials: map[string]any{
					"model_mapping": map[string]any{"gpt-4.1": "o3-mini"},
				},
			},
		}},
		channelService: nilcontract.Normalize[GatewayChannelReader](channelSvc),
		cache:          cache,
	}

	groupID := int64(10)
	account, err := svc.SelectAccountForModelWithExclusions(context.Background(), &groupID, "sticky-session", "gpt-4.1", nil)
	require.NoError(t, err)
	require.NotNil(t, account)
	require.Equal(t, int64(2), account.ID)
	require.Equal(t, 1, cache.deletedSessions["openai:sticky-session"])
	require.Equal(t, int64(2), cache.sessionBindings["openai:sticky-session"])
}

func TestChannelSelectionPersistentEligibility(t *testing.T) {
	for _, platform := range []string{domain.PlatformOpenAI, domain.PlatformAnthropic} {
		for _, batch := range []bool{false, true} {
			for _, peer := range []string{"disabled", "cooling", "excluded", "allowed"} {
				groupID := int64(10)
				channel := newTestChannelService(makeStandardRepo(domain.Channel{
					ID: 1, Status: domain.StatusActive, GroupIDs: []int64{groupID}, RestrictModels: true, BillingModelSource: domain.BillingModelSourceUpstream,
					ModelPricing: []domain.ChannelModelPricing{{Platform: platform, Models: []string{"allowed"}}},
				}, map[int64]string{groupID: platform}))
				accounts := []domain.Account{}
				for n, target := range []string{"blocked", "allowed"} {
					accounts = append(accounts, domain.Account{ID: int64(n + 1), Platform: platform, Status: domain.StatusActive, Type: domain.AccountTypeAPIKey, GroupIDs: []int64{groupID}, Schedulable: true, Concurrency: 1, Priority: n, Credentials: map[string]any{"model_mapping": map[string]any{"public": target}}})
				}
				excluded := map[int64]struct{}{}
				switch peer {
				case "disabled":
					accounts[1].Schedulable = false
				case "cooling":
					accounts[1].RateLimitResetAt = new(time.Now().Add(time.Minute))
				case "excluded":
					excluded[2] = struct{}{}
				}
				repo := &testutil.MockAccountRepoForPlatform{Accounts: accounts, AccountsByID: map[int64]*domain.Account{1: &accounts[0], 2: &accounts[1]}}
				cfg := testConfig()
				cfg.Gateway.Scheduling.LoadBatchEnabled = batch
				con := scheduler.NewConcurrencyService(schedulerTestConcurrencyCache{})
				var result *scheduler.AccountSelectionResult
				var err error
				if platform == domain.PlatformOpenAI {
					svc := &OpenAIGatewayService{channelService: channel, accountRepo: repo, cfg: cfg, concurrencyService: con}
					result, err = svc.SelectAccountWithLoadAwareness(t.Context(), &groupID, "", "public", excluded)
				} else {
					svc := &GatewayService{channelService: channel, accountRepo: repo, cfg: cfg, concurrencyService: con, groupRepo: &mockGroupRepoForGateway{groups: map[int64]*domain.Group{groupID: {ID: groupID, Status: domain.StatusActive, Platform: platform, Hydrated: true}}}}
					result, err = svc.SelectAccountWithLoadAwareness(t.Context(), &groupID, "", "public", excluded, "", 0)
				}
				if peer == "allowed" {
					require.NoError(t, err, platform)
					require.EqualValues(t, 2, result.Account.ID)
					result.ReleaseFunc()
					continue
				}
				require.ErrorIs(t, err, domain.ErrNoAvailableAccounts, "%s batch=%v peer=%s", platform, batch, peer)
				if peer == "disabled" {
					require.ErrorIs(t, err, domain.ErrChannelModelRestricted, platform)
				} else {
					require.NotErrorIs(t, err, domain.ErrChannelModelRestricted, peer)
				}
			}
		}
	}
}
