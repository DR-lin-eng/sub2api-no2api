//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type plazaAccountSourceStub struct {
	accounts  map[int64][]Account
	available map[int64]map[string][]string
}

func (s plazaAccountSourceStub) GetAvailableModels(_ context.Context, groupID *int64, platform string) []string {
	if groupID == nil {
		return nil
	}
	return s.available[*groupID][platform]
}

func (s plazaAccountSourceStub) ListGroupModelCatalogAccounts(_ context.Context, groupID int64) ([]Account, error) {
	return s.accounts[groupID], nil
}

func TestListPlazaGroups_SharedChannelIsolatesModelsByGroupAccountSupport(t *testing.T) {
	// Single OpenAI channel bound to Group A (has gpt-6-luna + gpt-5.4) and Group B (only gpt-5.4).
	// gpt-6-luna MUST only appear in Group A, NEVER in Group B.
	ch := plazaPricedChannel(1, "openai-shared", []int64{10, 20, 30}, PlatformOpenAI, "gpt-5.4", "gpt-6-luna", "gpt-6-sol")
	groups := []Group{
		{ID: 10, Name: "group-with-luna", Platform: PlatformOpenAI, RateMultiplier: 1.0},
		{ID: 20, Name: "group-no-luna", Platform: PlatformOpenAI, RateMultiplier: 0.8},
		{ID: 30, Name: "group-no-accounts", Platform: PlatformOpenAI, RateMultiplier: 0.5},
	}
	source := plazaAccountSourceStub{
		accounts: map[int64][]Account{
			10: {{
				ID:       101,
				Platform: PlatformOpenAI,
				Type:     AccountTypeAPIKey,
				Status:   StatusActive,
				Credentials: map[string]any{
					"model_mapping": map[string]any{
						"gpt-5.4":    "gpt-5.4",
						"gpt-6-luna": "gpt-6-luna",
					},
				},
			}},
			20: {{
				ID:       201,
				Platform: PlatformOpenAI,
				Type:     AccountTypeAPIKey,
				Status:   StatusActive,
				Credentials: map[string]any{
					"model_mapping": map[string]any{
						"gpt-5.4": "gpt-5.4",
					},
				},
			}},
			30: nil,
		},
		available: map[int64]map[string][]string{
			10: {PlatformOpenAI: {"gpt-5.4", "gpt-6-luna"}},
			20: {PlatformOpenAI: {"gpt-5.4"}},
		},
	}

	svc := newPlazaChannelService([]Channel{ch}, groups, nil)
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
	ch := plazaPricedChannel(1, "codex-ch", []int64{10, 20}, PlatformOpenAI, "gpt-5.4", "gpt-6-luna")
	groups := []Group{
		{ID: 10, Name: "oauth-with-luna", Platform: PlatformOpenAI, RateMultiplier: 1},
		{ID: 20, Name: "oauth-without-luna", Platform: PlatformOpenAI, RateMultiplier: 1},
	}
	source := plazaAccountSourceStub{
		accounts: map[int64][]Account{
			10: {{
				ID:       101,
				Platform: PlatformOpenAI,
				Type:     AccountTypeOAuth,
				Status:   StatusActive,
				Extra: map[string]any{
					OAuthSupportedModelsExtraKey: []string{"gpt-5.4", "gpt-6-luna"},
				},
			}},
			20: {{
				ID:       201,
				Platform: PlatformOpenAI,
				Type:     AccountTypeOAuth,
				Status:   StatusActive,
				Extra: map[string]any{
					OAuthSupportedModelsExtraKey: []string{"gpt-5.4"},
				},
			}},
		},
		available: map[int64]map[string][]string{
			10: {PlatformOpenAI: {"gpt-5.4", "gpt-6-luna"}},
			20: {PlatformOpenAI: {"gpt-5.4"}},
		},
	}

	svc := newPlazaChannelService([]Channel{ch}, groups, nil)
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
	ch := Channel{
		ID:       1,
		Name:     "alias-ch",
		Status:   StatusActive,
		GroupIDs: []int64{10, 20},
		ModelMapping: map[string]map[string]string{
			PlatformOpenAI: {
				"gpt6luna-alias": "gpt-5.4",
			},
		},
		ModelPricing: []ChannelModelPricing{{
			Platform:    PlatformOpenAI,
			Models:      []string{"gpt-5.4", "gpt-6-luna"},
			BillingMode: BillingModeToken,
			InputPrice:  testPtrFloat64(1e-6),
			OutputPrice: testPtrFloat64(2e-6),
		}},
	}
	groups := []Group{
		{
			ID:             10,
			Name:           "allowlist-only-54",
			Platform:       PlatformOpenAI,
			RateMultiplier: 1,
			ModelAllowlist: GroupModelAllowlist{Enabled: true, Models: []string{"gpt-5.4"}},
		},
		{
			ID:             20,
			Name:           "alias-enabled",
			Platform:       PlatformOpenAI,
			RateMultiplier: 1,
		},
	}
	accOnly54 := Account{
		ID:       301,
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
		Status:   StatusActive,
		Credentials: map[string]any{
			"model_mapping": map[string]any{"gpt-5.4": "gpt-5.4"},
		},
	}
	source := plazaAccountSourceStub{
		accounts: map[int64][]Account{
			10: {accOnly54},
			20: {accOnly54},
		},
	}

	svc := newPlazaChannelService([]Channel{ch}, groups, nil)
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
