package identity

import (
	"context"
	"math"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type apiKeyGroupRoutingGroupRepo struct {
	ports.GroupRepository
	groups map[int64]*domain.Group
}

func (r apiKeyGroupRoutingGroupRepo) GetByID(_ context.Context, id int64) (*domain.Group, error) {
	group, ok := r.groups[id]
	if !ok {
		return nil, domain.ErrGroupNotFound
	}
	return group, nil
}

func TestNormalizeAPIKeyGroupBindingInputs(t *testing.T) {
	primaryID := int64(10)
	ceiling := 1.25
	inputs := []APIKeyGroupBindingInput{
		{GroupID: primaryID, MaxRateMultiplier: &ceiling},
		{GroupID: 20},
	}

	bindings, err := normalizeAPIKeyGroupBindingInputs(&primaryID, &inputs)
	require.NoError(t, err)
	require.Equal(t, []int64{10, 20}, []int64{bindings[0].GroupID, bindings[1].GroupID})
	require.Equal(t, 1.25, *bindings[0].MaxRateMultiplier)
	require.Nil(t, bindings[1].MaxRateMultiplier)
}

func TestNormalizeAPIKeyGroupBindingInputsRejectsInvalidBindings(t *testing.T) {
	tests := []struct {
		name    string
		groupID *int64
		inputs  []APIKeyGroupBindingInput
	}{
		{name: "duplicate", inputs: []APIKeyGroupBindingInput{{GroupID: 1}, {GroupID: 1}}},
		{name: "non-positive group", inputs: []APIKeyGroupBindingInput{{GroupID: 0}}},
		{name: "zero ceiling", inputs: []APIKeyGroupBindingInput{{GroupID: 1, MaxRateMultiplier: routingTestFloat64Pointer(0)}}},
		{name: "nan ceiling", inputs: []APIKeyGroupBindingInput{{GroupID: 1, MaxRateMultiplier: routingTestFloat64Pointer(math.NaN())}}},
		{name: "infinite ceiling", inputs: []APIKeyGroupBindingInput{{GroupID: 1, MaxRateMultiplier: routingTestFloat64Pointer(math.Inf(1))}}},
		{name: "primary mismatch", groupID: routingTestInt64Pointer(2), inputs: []APIKeyGroupBindingInput{{GroupID: 1}}},
		{name: "too many", inputs: makeAPIKeyGroupBindingInputs(maxAPIKeyGroupBindings + 1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := normalizeAPIKeyGroupBindingInputs(tt.groupID, &tt.inputs)
			require.ErrorIs(t, err, domain.ErrAPIKeyGroupBindingsInvalid)
		})
	}
}

func TestValidateAPIKeyGroupBindingsRejectsMixedPlatforms(t *testing.T) {
	openAIGroup := testutil.ActiveRoutingGroup(1)
	geminiGroup := testutil.ActiveRoutingGroup(2)
	geminiGroup.Platform = domain.PlatformGemini
	svc := &APIKeyService{groupRepo: apiKeyGroupRoutingGroupRepo{groups: map[int64]*domain.Group{
		openAIGroup.ID: openAIGroup,
		geminiGroup.ID: geminiGroup,
	}}}

	_, err := svc.validateAndHydrateAPIKeyGroupBindings(context.Background(), &domain.User{ID: 7}, []domain.APIKeyRuntimeGroupBinding{
		{APIKeyGroupBinding: domain.APIKeyGroupBinding{GroupID: openAIGroup.ID}},
		{APIKeyGroupBinding: domain.APIKeyGroupBinding{GroupID: geminiGroup.ID}},
	})

	require.ErrorIs(t, err, domain.ErrAPIKeyGroupBindingsInvalid)
}

func TestValidateAPIKeyGroupBindingsRejectsInactiveGroups(t *testing.T) {
	inactive := testutil.ActiveRoutingGroup(3)
	inactive.Status = "inactive"
	svc := &APIKeyService{groupRepo: apiKeyGroupRoutingGroupRepo{groups: map[int64]*domain.Group{
		inactive.ID: inactive,
	}}}

	_, err := svc.validateAndHydrateAPIKeyGroupBindings(context.Background(), &domain.User{ID: 7}, []domain.APIKeyRuntimeGroupBinding{
		{APIKeyGroupBinding: domain.APIKeyGroupBinding{GroupID: inactive.ID}},
	})

	require.ErrorIs(t, err, domain.ErrGroupNotAllowed)
}

type bindingMutationKeyRepo struct {
	ports.APIKeyRepository
	key    *domain.APIKey
	fields []domain.APIKeyUpdateFields
}

func (r *bindingMutationKeyRepo) GetByID(context.Context, int64) (*domain.APIKey, error) {
	return r.key.CloneForRequest(), nil
}

func (r *bindingMutationKeyRepo) Update(_ context.Context, _ *domain.APIKey, fields domain.APIKeyUpdateFields) error {
	r.fields = append(r.fields, fields)
	return nil
}

type bindingMutationUserRepo struct {
	ports.UserRepository
	user *domain.User
}

func (r bindingMutationUserRepo) GetByID(context.Context, int64) (*domain.User, error) {
	return r.user, nil
}

func TestAPIKeyUpdatePreservesUnchangedInactiveFallback(t *testing.T) {
	primary, fallback := testutil.ActiveRoutingGroup(1), testutil.ActiveRoutingGroup(2)
	fallback.Status = "inactive"
	key := testutil.RoutingAPIKey(primary, fallback, routingTestFloat64Pointer(1.25))
	key.ID, key.UserID, key.Name = 10, 7, "before"
	repo := &bindingMutationKeyRepo{key: key}
	svc := &APIKeyService{apiKeyRepo: repo}
	name := "after"
	inputs := []APIKeyGroupBindingInput{
		{GroupID: primary.ID, MaxRateMultiplier: routingTestFloat64Pointer(1.25)},
		{GroupID: fallback.ID},
	}
	updated, err := svc.Update(context.Background(), key.ID, key.UserID, UpdateAPIKeyRequest{
		Name: &name, GroupID: &primary.ID, GroupBindings: &inputs,
	})
	require.NoError(t, err)
	require.Equal(t, name, updated.Name)
	require.Equal(t, []domain.APIKeyUpdateFields{{Name: true}}, repo.fields)
	require.Equal(t, []int64{primary.ID}, testutil.BindingGroupIDs(domain.EligibleAPIKeyGroupBindings(updated)))
}

func TestAPIKeyUpdateRejectsAddingInactiveFallback(t *testing.T) {
	primary, fallback := testutil.ActiveRoutingGroup(1), testutil.ActiveRoutingGroup(2)
	fallback.Status = "inactive"
	repo := &bindingMutationKeyRepo{key: &domain.APIKey{ID: 10, UserID: 7, GroupID: &primary.ID}}
	svc := &APIKeyService{
		apiKeyRepo: repo,
		userRepo:   bindingMutationUserRepo{user: &domain.User{ID: 7}},
		groupRepo:  apiKeyGroupRoutingGroupRepo{groups: map[int64]*domain.Group{1: primary, 2: fallback}},
	}
	inputs := []APIKeyGroupBindingInput{{GroupID: primary.ID}, {GroupID: fallback.ID}}
	_, err := svc.Update(context.Background(), 10, 7, UpdateAPIKeyRequest{GroupBindings: &inputs})
	require.ErrorIs(t, err, domain.ErrGroupNotAllowed)
	require.Empty(t, repo.fields)
}

func TestAPIKeyUpdateRejectsChangingAnotherUsersGroupAndQuota(t *testing.T) {
	repo := &bindingMutationKeyRepo{key: &domain.APIKey{ID: 10, UserID: 7}}
	svc := &APIKeyService{apiKeyRepo: repo}
	groupID, quota := int64(29), 0.0
	_, err := svc.Update(context.Background(), 10, 8, UpdateAPIKeyRequest{GroupID: &groupID, Quota: &quota})
	require.ErrorIs(t, err, domain.ErrInsufficientPerms)
	require.Empty(t, repo.fields)
}

func TestAPIKeyCloneForRequestDoesNotAliasRoutingFields(t *testing.T) {
	groupID := int64(1)
	ceiling := 2.0
	original := &domain.APIKey{
		GroupID: &groupID,
		GroupBindings: []domain.APIKeyRuntimeGroupBinding{{APIKeyGroupBinding: domain.APIKeyGroupBinding{
			GroupID:           groupID,
			MaxRateMultiplier: &ceiling,
		}}},
	}

	clone := original.CloneForRequest()
	*clone.GroupID = 2
	clone.GroupBindings[0].GroupID = 3
	*clone.GroupBindings[0].MaxRateMultiplier = 4

	require.Equal(t, int64(1), *original.GroupID)
	require.Equal(t, int64(1), original.GroupBindings[0].GroupID)
	require.Equal(t, 2.0, *original.GroupBindings[0].MaxRateMultiplier)
}

func makeAPIKeyGroupBindingInputs(count int) []APIKeyGroupBindingInput {
	out := make([]APIKeyGroupBindingInput, 0, count)
	for i := 1; i <= count; i++ {
		out = append(out, APIKeyGroupBindingInput{GroupID: int64(i)})
	}
	return out
}

func routingTestInt64Pointer(value int64) *int64 { return &value }

func routingTestFloat64Pointer(value float64) *float64 { return &value }
