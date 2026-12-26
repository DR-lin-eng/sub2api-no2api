//go:build unit

package admin

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

type accountRepoStubForCompositeModelsList struct {
	accountRepoStub
	accounts []domain.Account
}

func (s *accountRepoStubForCompositeModelsList) ListSchedulableByGroupID(_ context.Context, _ int64) ([]domain.Account, error) {
	return s.accounts, nil
}

func (s *accountRepoStubForCompositeModelsList) ListSchedulableByPlatform(_ context.Context, platform string) ([]domain.Account, error) {
	accounts := make([]domain.Account, 0, len(s.accounts))
	for _, account := range s.accounts {
		if account.Platform == platform {
			accounts = append(accounts, account)
		}
	}
	return accounts, nil
}

func TestAdminService_CreateCompositeGroupCopiesAccountsFromConcreteGroups(t *testing.T) {
	var copiedFrom []int64
	var boundGroupID int64
	var boundAccountIDs []int64
	groupRepo := &groupRepoStubForAdmin{
		createID: 99,
		getByIDByID: map[int64]*domain.Group{
			10: {ID: 10, Platform: domain.PlatformOpenAI},
			20: {ID: 20, Platform: domain.PlatformGemini},
		},
		getAccountIDsByGroupIDsFn: func(groupIDs []int64) ([]int64, error) {
			copiedFrom = append([]int64{}, groupIDs...)
			return []int64{101, 202}, nil
		},
		bindAccountsToGroupFn: func(groupID int64, accountIDs []int64) error {
			boundGroupID = groupID
			boundAccountIDs = append([]int64{}, accountIDs...)
			return nil
		},
	}
	svc := &adminServiceImpl{groupRepo: groupRepo}

	group, err := svc.CreateGroup(context.Background(), &CreateGroupInput{
		Name:               "Composite",
		Platform:           domain.PlatformComposite,
		RateMultiplier:     1,
		MaxReasoningEffort: "medium",
		ReasoningEffortMappings: []domain.ReasoningEffortMapping{
			{From: "max", To: "xhigh"},
		},
		CopyAccountsFromGroupIDs: []int64{10, 20, 10},
	})

	require.NoError(t, err)
	require.Equal(t, domain.PlatformComposite, groupRepo.created.Platform)
	require.Equal(t, "medium", groupRepo.created.MaxReasoningEffort)
	require.Equal(t, []domain.ReasoningEffortMapping{{From: "max", To: "xhigh"}}, groupRepo.created.ReasoningEffortMappings)
	require.Equal(t, int64(99), group.ID)
	require.Equal(t, int64(2), group.AccountCount)
	require.ElementsMatch(t, []int64{10, 20}, copiedFrom)
	require.Equal(t, int64(99), boundGroupID)
	require.ElementsMatch(t, []int64{101, 202}, boundAccountIDs)
}

func TestAdminService_UpdateCompositeGroupCopiesAccountsFromConcreteGroups(t *testing.T) {
	var clearedGroupID int64
	var copiedFrom []int64
	var boundGroupID int64
	var boundAccountIDs []int64
	groupRepo := &groupRepoStubForAdmin{
		getByIDByID: map[int64]*domain.Group{
			10: {ID: 10, Platform: domain.PlatformOpenAI},
			20: {ID: 20, Platform: domain.PlatformGrok},
			99: {ID: 99, Platform: domain.PlatformComposite, RateMultiplier: 1, SubscriptionType: domain.SubscriptionTypeStandard},
		},
		deleteAccountGroupsByGroupIDFn: func(groupID int64) (int64, error) {
			clearedGroupID = groupID
			return 2, nil
		},
		getAccountIDsByGroupIDsFn: func(groupIDs []int64) ([]int64, error) {
			copiedFrom = append([]int64{}, groupIDs...)
			return []int64{301, 302}, nil
		},
		bindAccountsToGroupFn: func(groupID int64, accountIDs []int64) error {
			boundGroupID = groupID
			boundAccountIDs = append([]int64{}, accountIDs...)
			return nil
		},
	}
	svc := &adminServiceImpl{groupRepo: groupRepo}
	maxReasoningEffort := "low"
	reasoningEffortMappings := []domain.ReasoningEffortMapping{{From: "max", To: "high"}}

	group, err := svc.UpdateGroup(context.Background(), 99, &UpdateGroupInput{
		MaxReasoningEffort:       &maxReasoningEffort,
		ReasoningEffortMappings:  &reasoningEffortMappings,
		CopyAccountsFromGroupIDs: []int64{10, 20},
	})

	require.NoError(t, err)
	require.Equal(t, domain.PlatformComposite, group.Platform)
	require.Equal(t, "low", group.MaxReasoningEffort)
	require.Equal(t, reasoningEffortMappings, group.ReasoningEffortMappings)
	require.Equal(t, int64(99), clearedGroupID)
	require.ElementsMatch(t, []int64{10, 20}, copiedFrom)
	require.Equal(t, int64(99), boundGroupID)
	require.ElementsMatch(t, []int64{301, 302}, boundAccountIDs)
}

func TestAdminService_CreateAccountAllowsCompositeGroupAssignment(t *testing.T) {
	accountRepo := &accountRepoStubForBulkUpdate{createID: 7}
	groupRepo := &groupRepoStubForAdmin{
		getByIDByID: map[int64]*domain.Group{
			99: {ID: 99, Platform: domain.PlatformComposite},
		},
	}
	svc := &adminServiceImpl{accountRepo: accountRepo, groupRepo: groupRepo}

	account, err := svc.CreateAccount(context.Background(), &CreateAccountInput{
		Name:                  "OpenAI account",
		Platform:              domain.PlatformOpenAI,
		Type:                  domain.AccountTypeAPIKey,
		Concurrency:           1,
		GroupIDs:              []int64{99},
		SkipDefaultGroupBind:  true,
		SkipMixedChannelCheck: true,
	})

	require.NoError(t, err)
	require.Equal(t, int64(7), account.ID)
	require.Equal(t, domain.PlatformOpenAI, accountRepo.createAccount.Platform)
	require.ElementsMatch(t, []int64{99}, accountRepo.bindGroupsByAccount[7])
}

func TestAdminService_UpdateAccountAllowsCompositeGroupAssignment(t *testing.T) {
	accountRepo := &accountRepoStubForBulkUpdate{
		getByIDAccounts: map[int64]*domain.Account{
			7: {ID: 7, Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Extra: map[string]any{}},
		},
	}
	groupRepo := &groupRepoStubForAdmin{
		getByIDByID: map[int64]*domain.Group{
			99: {ID: 99, Platform: domain.PlatformComposite},
		},
	}
	svc := &adminServiceImpl{accountRepo: accountRepo, groupRepo: groupRepo}
	groupIDs := []int64{99}

	account, err := svc.UpdateAccount(context.Background(), 7, &UpdateAccountInput{
		GroupIDs:              &groupIDs,
		SkipMixedChannelCheck: true,
	})

	require.NoError(t, err)
	require.Equal(t, int64(7), account.ID)
	require.Len(t, accountRepo.updatedAccounts, 1)
	require.ElementsMatch(t, []int64{99}, accountRepo.bindGroupsByAccount[7])
}

func TestAdminService_CompositeModelsListCandidatesIncludeConcreteAccountMappings(t *testing.T) {
	accountRepo := &accountRepoStubForCompositeModelsList{
		accounts: []domain.Account{
			{
				ID:       1,
				Platform: domain.PlatformOpenAI,
				Credentials: map[string]any{
					"model_mapping": map[string]any{"gpt-custom": "gpt-5"},
				},
			},
			{
				ID:       2,
				Platform: domain.PlatformGemini,
				Credentials: map[string]any{
					"model_mapping": map[string]any{"gemini-custom": "gemini-2.5-flash"},
				},
			},
		},
	}
	groupRepo := &groupRepoStubForAdmin{
		getByIDByID: map[int64]*domain.Group{
			99: {ID: 99, Platform: domain.PlatformComposite},
		},
	}
	svc := &adminServiceImpl{accountRepo: accountRepo, groupRepo: groupRepo}

	candidates, err := svc.GetGroupModelsListCandidates(context.Background(), 99, domain.PlatformComposite)

	require.NoError(t, err)
	require.Contains(t, candidates, "gpt-custom")
	require.Contains(t, candidates, "gemini-custom")
	require.Contains(t, candidates, "gpt-5.5")
	require.Contains(t, candidates, "gemini-3.8-flash")
	require.NotContains(t, candidates, "gemini-2.5-flash")
}

func TestSystemOneModelCandidates(t *testing.T) {
	for _, platform := range []string{domain.PlatformTypeSafe, domain.PlatformOllamaCloud} {
		svc := &adminServiceImpl{
			groupRepo: &groupRepoStubForAdmin{getByIDByID: map[int64]*domain.Group{99: {ID: 99, Platform: platform}}},
			accountRepo: &accountRepoStubForCompositeModelsList{accounts: []domain.Account{
				{Platform: platform, Type: domain.AccountTypeAPIKey, Extra: map[string]any{"allowed_models": []any{" decision ", "decision"}}},
				{Platform: platform, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"alias": "private-target"}}, Extra: map[string]any{"allowed_models": []string{"stale"}}},
			}},
		}
		for _, group := range []string{platform, domain.PlatformComposite} {
			names, err := svc.GetGroupModelsListCandidates(t.Context(), 99, group)
			require.NoError(t, err)
			require.Contains(t, names, "decision")
			require.Contains(t, names, "alias")
			require.NotContains(t, names, "private-target")
			require.NotContains(t, names, "stale")
		}
	}
}

func TestMultimodalGroupCandidatesUseObservedAndConfiguredModels(t *testing.T) {
	svc := &adminServiceImpl{
		groupRepo: &groupRepoStubForAdmin{getByIDByID: map[int64]*domain.Group{99: {ID: 99, Platform: domain.PlatformMultimodal}}},
		accountRepo: &accountRepoStubForCompositeModelsList{accounts: []domain.Account{
			{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"public-image": "private-target"}}},
			{Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey, Extra: map[string]any{modelcatalog.ExtraKey: &modelcatalog.Snapshot{Version: 1, Source: domain.PlatformMultimodal, Models: map[string]modelcatalog.Descriptor{"observed video": {}}}}},
		}},
	}
	models, err := svc.GetGroupModelsListCandidates(t.Context(), 0, domain.PlatformMultimodal)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"public-image", "observed video"}, models)
	require.NotContains(t, models, "private-target")
	models, err = svc.GetGroupModelsListCandidates(t.Context(), 99, domain.PlatformMultimodal)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"public-image", "observed video"}, models)
}
