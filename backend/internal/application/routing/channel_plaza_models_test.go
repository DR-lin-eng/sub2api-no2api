//go:build unit

package routing

import (
	"context"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type plazaAccountSourceStub struct {
	accounts  map[int64][]domain.Account
	available map[int64]map[string][]string
}

func (s plazaAccountSourceStub) GetAvailableModels(_ context.Context, groupID *int64, platform string) []string {
	if groupID == nil {
		return nil
	}
	return s.available[*groupID][platform]
}

func (s plazaAccountSourceStub) ListGroupModelCatalogAccounts(_ context.Context, groupID int64) ([]domain.Account, error) {
	return s.accounts[groupID], nil
}

func TestListPlazaGroups_SharedChannelIsolatesModelsByGroupAccountSupport(t *testing.T) {
	// Single OpenAI channel bound to Group A (has gpt-6-luna + gpt-5.4) and Group B (only gpt-5.4).
	// gpt-6-luna MUST only appear in Group A, NEVER in Group B.
	ch := plazaPricedChannel(1, "openai-shared", []int64{10, 20, 30}, domain.PlatformOpenAI, "gpt-5.4", "gpt-6-luna", "gpt-6-sol")
	groups := []domain.Group{
		{ID: 10, Name: "group-with-luna", Platform: domain.PlatformOpenAI, RateMultiplier: 1.0},
		{ID: 20, Name: "group-no-luna", Platform: domain.PlatformOpenAI, RateMultiplier: 0.8},
		{ID: 30, Name: "group-no-accounts", Platform: domain.PlatformOpenAI, RateMultiplier: 0.5},
	}
	source := plazaAccountSourceStub{
		accounts: map[int64][]domain.Account{
			10: {{
				ID:       101,
				Platform: domain.PlatformOpenAI,
				Type:     domain.AccountTypeAPIKey,
				Status:   domain.StatusActive,
				Credentials: map[string]any{
					"model_mapping": map[string]any{
						"gpt-5.4":    "gpt-5.4",
						"gpt-6-luna": "gpt-6-luna",
					},
				},
			}},
			20: {{
				ID:       201,
				Platform: domain.PlatformOpenAI,
				Type:     domain.AccountTypeAPIKey,
				Status:   domain.StatusActive,
				Credentials: map[string]any{
					"model_mapping": map[string]any{
						"gpt-5.4": "gpt-5.4",
					},
				},
			}},
			30: nil,
		},
		available: map[int64]map[string][]string{
			10: {domain.PlatformOpenAI: {"gpt-5.4", "gpt-6-luna"}},
			20: {domain.PlatformOpenAI: {"gpt-5.4"}},
		},
	}

	svc := newPlazaChannelService([]domain.Channel{ch}, groups, nil)
	out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{
		AutoPublicModels: true,
		ModelSource:      source,
	})
	require.NoError(t, err)
	require.Len(t, out, 2, "group without any schedulable accounts must not appear")

	byName := make(map[string][]string, len(out))
	for _, g := range out {
		names := make([]string, 0, len(g.Models))
		for _, m := range g.Models {
			names = append(names, m.Name)
		}
		byName[g.Name] = names
	}

	require.Equal(t, []string{"gpt-5.4", "gpt-6-luna"}, byName["group-with-luna"])
	require.Equal(t, []string{"gpt-5.4"}, byName["group-no-luna"], "group without gpt-6-luna must not inherit it from shared channel")
	require.NotContains(t, byName, "group-no-accounts")
}

func TestListPlazaGroups_OAuthSyncedSnapshotFiltersUnsupportedChannelModels(t *testing.T) {
	ch := plazaPricedChannel(1, "codex-ch", []int64{10, 20}, domain.PlatformOpenAI, "gpt-5.4", "gpt-6-luna")
	groups := []domain.Group{
		{ID: 10, Name: "oauth-with-luna", Platform: domain.PlatformOpenAI, RateMultiplier: 1},
		{ID: 20, Name: "oauth-without-luna", Platform: domain.PlatformOpenAI, RateMultiplier: 1},
	}
	source := plazaAccountSourceStub{
		accounts: map[int64][]domain.Account{
			10: {{
				ID:       101,
				Platform: domain.PlatformOpenAI,
				Type:     domain.AccountTypeOAuth,
				Status:   domain.StatusActive,
				Extra: map[string]any{
					domain.OAuthSupportedModelsExtraKey: []string{"gpt-5.4", "gpt-6-luna"},
				},
			}},
			20: {{
				ID:       201,
				Platform: domain.PlatformOpenAI,
				Type:     domain.AccountTypeOAuth,
				Status:   domain.StatusActive,
				Extra: map[string]any{
					domain.OAuthSupportedModelsExtraKey: []string{"gpt-5.4"},
				},
			}},
		},
		available: map[int64]map[string][]string{
			10: {domain.PlatformOpenAI: {"gpt-5.4", "gpt-6-luna"}},
			20: {domain.PlatformOpenAI: {"gpt-5.4"}},
		},
	}

	svc := newPlazaChannelService([]domain.Channel{ch}, groups, nil)
	out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{
		AutoPublicModels: true,
		ModelSource:      source,
	})
	require.NoError(t, err)
	require.Len(t, out, 2)

	byName := make(map[string][]string, len(out))
	for _, g := range out {
		for _, m := range g.Models {
			byName[g.Name] = append(byName[g.Name], m.Name)
		}
	}
	require.Equal(t, []string{"gpt-5.4", "gpt-6-luna"}, byName["oauth-with-luna"])
	require.Equal(t, []string{"gpt-5.4"}, byName["oauth-without-luna"])
}

func TestListPlazaGroups_RespectsGroupAllowlistAndChannelAliasMapping(t *testing.T) {
	ch := domain.Channel{
		ID:       1,
		Name:     "alias-ch",
		Status:   domain.StatusActive,
		GroupIDs: []int64{10, 20},
		ModelMapping: map[string]map[string]string{
			domain.PlatformOpenAI: {
				"gpt6luna-alias": "gpt-5.4",
			},
		},
		ModelPricing: []domain.ChannelModelPricing{{
			Platform:    domain.PlatformOpenAI,
			Models:      []string{"gpt-5.4", "gpt-6-luna"},
			BillingMode: domain.BillingModeToken,
			InputPrice:  testutil.TestPtrFloat64(1e-6),
			OutputPrice: testutil.TestPtrFloat64(2e-6),
		}},
	}
	groups := []domain.Group{
		{
			ID:             10,
			Name:           "allowlist-only-54",
			Platform:       domain.PlatformOpenAI,
			RateMultiplier: 1,
			ModelAllowlist: domain.GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"gpt-5.4"}},
		},
		{
			ID:             20,
			Name:           "alias-enabled",
			Platform:       domain.PlatformOpenAI,
			RateMultiplier: 1,
		},
	}
	accOnly54 := domain.Account{
		ID:       301,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
		Status:   domain.StatusActive,
		Credentials: map[string]any{
			"model_mapping": map[string]any{"gpt-5.4": "gpt-5.4"},
		},
	}
	source := plazaAccountSourceStub{
		accounts: map[int64][]domain.Account{
			10: {accOnly54},
			20: {accOnly54},
		},
	}

	svc := newPlazaChannelService([]domain.Channel{ch}, groups, nil)
	out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{
		ModelSource: source,
	})
	require.NoError(t, err)
	require.Len(t, out, 2)

	byName := make(map[string][]string, len(out))
	for _, g := range out {
		for _, m := range g.Models {
			byName[g.Name] = append(byName[g.Name], m.Name)
		}
	}
	require.Equal(t, []string{"gpt-5.4"}, byName["allowlist-only-54"])
	require.Equal(t, []string{"gpt-5.4", "gpt6luna-alias"}, byName["alias-enabled"], "channel alias routed to supported account model should be kept while unsupported gpt-6-luna is excluded")
}

func TestListPlazaGroups_DeepSeekOfficialPeakTimePricingAndChannelTimePricingPreserved(t *testing.T) {
	customIn := 1e-6
	customOut := 4e-6
	customTP := &domain.ChannelTimePricing{
		Timezone: "Asia/Shanghai",
		Periods:  []domain.ChannelTimePricingPeriod{{StartTime: "00:00", EndTime: "08:00", Multiplier: 0.5}},
	}
	ch := domain.Channel{
		ID:       3,
		Name:     "deepseek-shared",
		Status:   domain.StatusActive,
		GroupIDs: []int64{101, 102, 103},
		ModelPricing: []domain.ChannelModelPricing{
			// Model with empty prices + custom TimePricing -> fallback catalog price must preserve TimePricing
			{Platform: domain.PlatformDeepseek, Models: []string{"deepseek-v4-flash"}, TimePricing: customTP},
			// Model with custom prices (non-fallback) -> should NOT get synthetic DeepSeek official peak schedule
			{Platform: domain.PlatformDeepseek, Models: []string{"deepseek-v4-pro"}, InputPrice: &customIn, OutputPrice: &customOut},
		},
	}
	groups := []domain.Group{
		{ID: 101, Name: "ds-peak-on", Platform: domain.PlatformDeepseek, RateMultiplier: 1, DeepSeekPeakPricingEnabled: true},
		{ID: 102, Name: "ds-peak-off", Platform: domain.PlatformDeepseek, RateMultiplier: 1, DeepSeekPeakPricingEnabled: false},
		{ID: 103, Name: "ds-auto-peak-on", Platform: domain.PlatformDeepseek, RateMultiplier: 1, DeepSeekPeakPricingEnabled: true},
	}
	pricingSvc := appbilling.NewPricingServiceWithSnapshot(nil, map[string]*appbilling.LiteLLMModelPricing{
		"deepseek-v4-flash": {InputCostPerToken: 1.5e-7, OutputCostPerToken: 6e-7},
		"deepseek-chat":     {InputCostPerToken: 2.7e-7, OutputCostPerToken: 1.1e-6},
	})
	accAuto := domain.Account{
		ID:       501,
		Platform: domain.PlatformDeepseek,
		Type:     domain.AccountTypeAPIKey,
		Status:   domain.StatusActive,
		Credentials: map[string]any{
			"model_mapping": map[string]any{"deepseek-chat": "deepseek-chat"},
		},
	}
	accChannel := domain.Account{
		ID:       502,
		Platform: domain.PlatformDeepseek,
		Type:     domain.AccountTypeAPIKey,
		Status:   domain.StatusActive,
	}
	source := plazaAccountSourceStub{
		available: map[int64]map[string][]string{
			102: {domain.PlatformDeepseek: {"deepseek-chat"}},
			103: {domain.PlatformDeepseek: {"deepseek-chat"}},
		},
		accounts: map[int64][]domain.Account{
			101: {accChannel},
			102: {accChannel, accAuto},
			103: {accAuto},
		},
	}

	svc := newPlazaChannelService([]domain.Channel{ch}, groups, pricingSvc)
	out, err := svc.ListPlazaGroups(context.Background(), PlazaListOptions{
		AutoPublicModels: true,
		ModelSource:      source,
	})
	require.NoError(t, err)

	groupModels := make(map[string]map[string]PlazaModel, len(out))
	for _, g := range out {
		mMap := make(map[string]PlazaModel, len(g.Models))
		for _, m := range g.Models {
			mMap[m.Name] = m
		}
		groupModels[g.Name] = mMap
	}

	// 1. Custom TimePricing on fallback-priced model must be preserved
	flash := groupModels["ds-peak-on"]["deepseek-v4-flash"]
	require.NotNil(t, flash.Pricing)
	require.NotNil(t, flash.Pricing.TimePricing)
	require.Len(t, flash.Pricing.TimePricing.Periods, 1)
	require.Equal(t, 0.5, flash.Pricing.TimePricing.Periods[0].Multiplier)

	// 2. Custom channel-priced DeepSeek model does NOT receive synthetic official peak schedule
	pro := groupModels["ds-peak-on"]["deepseek-v4-pro"]
	require.NotNil(t, pro.Pricing)
	require.Nil(t, pro.Pricing.TimePricing)

	// 3. Auto/default-priced DeepSeek model gets official peak schedule when DeepSeekPeakPricingEnabled=true
	chatOn := groupModels["ds-auto-peak-on"]["deepseek-chat"]
	require.NotNil(t, chatOn.Pricing)
	require.NotNil(t, chatOn.Pricing.TimePricing)
	require.Equal(t, "Asia/Shanghai", chatOn.Pricing.TimePricing.Timezone)
	require.True(t, chatOn.Pricing.TimePricing.WeekdaysOnly)
	require.Len(t, chatOn.Pricing.TimePricing.Periods, 2)
	require.Equal(t, "09:00", chatOn.Pricing.TimePricing.Periods[0].StartTime)
	require.Equal(t, 2.0, chatOn.Pricing.TimePricing.Periods[0].Multiplier)

	// 4. Group with DeepSeekPeakPricingEnabled=false does NOT get official peak schedule on auto-priced models
	chatOff := groupModels["ds-peak-off"]["deepseek-chat"]
	require.NotNil(t, chatOff.Pricing)
	require.Nil(t, chatOff.Pricing.TimePricing)
}
