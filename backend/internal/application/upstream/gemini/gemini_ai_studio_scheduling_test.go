package gemini

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

type aiStudioSchedulingAccountRepo struct {
	ports.AccountRepository
	accounts   []domain.Account
	byGroup    map[int64][]domain.Account
	groupCalls *[]int64
}

func (r aiStudioSchedulingAccountRepo) ListSchedulableByPlatforms(context.Context, []string) ([]domain.Account, error) {
	return append([]domain.Account(nil), r.accounts...), nil
}

func (r aiStudioSchedulingAccountRepo) ListSchedulableByGroupIDAndPlatforms(_ context.Context, groupID int64, _ []string) ([]domain.Account, error) {
	if r.groupCalls != nil {
		*r.groupCalls = append(*r.groupCalls, groupID)
	}
	return append([]domain.Account(nil), r.byGroup[groupID]...), nil
}

func TestSelectAccountForAIStudioEndpointsWithExclusions(t *testing.T) {
	accounts := []domain.Account{
		{
			ID:          1,
			Platform:    domain.PlatformGemini,
			Type:        domain.AccountTypeAPIKey,
			Priority:    0,
			Credentials: map[string]any{"api_key": "first"},
		},
		{
			ID:          2,
			Platform:    domain.PlatformGemini,
			Type:        domain.AccountTypeAPIKey,
			Priority:    1,
			Credentials: map[string]any{"api_key": "second"},
		},
	}
	svc := &GeminiMessagesCompatService{
		accountRepo: aiStudioSchedulingAccountRepo{accounts: accounts},
		cfg:         &config.Config{RunMode: config.RunModeSimple},
	}

	selected, err := svc.SelectAccountForAIStudioEndpointsWithExclusions(
		context.Background(),
		nil,
		map[int64]struct{}{1: {}},
	)
	require.NoError(t, err)
	require.Equal(t, int64(2), selected.ID)
}

func TestSelectAccountForAIStudioEndpointsFallsBackAcrossAPIKeyGroups(t *testing.T) {
	firstID := int64(31)
	secondID := int64(32)
	first := &domain.Group{ID: firstID, Platform: domain.PlatformGemini, Status: domain.StatusActive, SubscriptionType: domain.SubscriptionTypeStandard, Hydrated: true}
	second := &domain.Group{ID: secondID, Platform: domain.PlatformGemini, Status: domain.StatusActive, SubscriptionType: domain.SubscriptionTypeStandard, Hydrated: true}
	groupID := firstID
	apiKey := &domain.APIKey{
		GroupID: &groupID,
		Group:   first,
		GroupBindings: []domain.APIKeyRuntimeGroupBinding{
			{APIKeyGroupBinding: domain.APIKeyGroupBinding{GroupID: firstID}, Group: first, EffectiveRateMultiplier: 1},
			{APIKeyGroupBinding: domain.APIKeyGroupBinding{GroupID: secondID}, Group: second, EffectiveRateMultiplier: 1},
		},
	}
	var calls []int64
	svc := &GeminiMessagesCompatService{
		accountRepo: aiStudioSchedulingAccountRepo{
			byGroup: map[int64][]domain.Account{
				secondID: {{ID: 2, Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "second"}}},
			},
			groupCalls: &calls,
		},
		cfg: &config.Config{},
	}

	selected, err := svc.SelectAccountForAIStudioEndpoints(domain.WithAPIKeyGroupRouting(context.Background(), apiKey), apiKey.GroupID)

	require.NoError(t, err)
	require.Equal(t, int64(2), selected.ID)
	require.Equal(t, []int64{firstID, secondID}, calls)
	require.Equal(t, secondID, *apiKey.GroupID)
	require.Same(t, second, apiKey.Group)
}

func TestGeminiMixedModelCatalogUsesUnrestrictedSource(t *testing.T) {
	accounts := []domain.Account{
		{ID: 1, Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey, Priority: 1, Credentials: map[string]any{"api_key": "a", "model_mapping": map[string]any{"gemini-4-carbon": "gemini-4-carbon"}}},
		{ID: 2, Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey, Priority: 2, Credentials: map[string]any{"api_key": "b"}},
	}
	svc := &GeminiMessagesCompatService{accountRepo: aiStudioSchedulingAccountRepo{accounts: accounts}, cfg: &config.Config{RunMode: config.RunModeSimple}}
	selected, err := svc.SelectAccountForAIStudioEndpoints(t.Context(), nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, selected.ID)
	_, err = svc.SelectAccountForAIStudioEndpointsWithExclusions(t.Context(), nil, map[int64]struct{}{2: {}})
	require.ErrorIs(t, err, domain.ErrNoAvailableAccounts)
}
