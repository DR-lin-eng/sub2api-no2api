package service

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain/adminaccess"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/stretchr/testify/require"
)

type adminAccountPlacementGroupRepo struct {
	GroupRepository
	groups []Group
}

func (r adminAccountPlacementGroupRepo) ListActiveByPlatform(ctx context.Context, platform string) ([]Group, error) {
	var visible []Group
	for _, group := range r.groups {
		if group.Platform == platform && adminaccess.PolicyFromContext(ctx).AllowsGroup(group.ID, platform) {
			visible = append(visible, group)
		}
	}
	return visible, nil
}

type adminAccountPlacementRepo struct {
	AccountRepository
	created bool
	groups  []int64
}

func (r *adminAccountPlacementRepo) Create(_ context.Context, account *Account) error {
	r.created = true
	account.ID = 1
	return nil
}

func (r *adminAccountPlacementRepo) BindGroups(_ context.Context, _ int64, groupIDs []int64) error {
	r.groups = groupIDs
	return nil
}

func TestCreateAccountAuthorizesEffectiveGroups(t *testing.T) {
	const defaultGroupID = 7
	ungrouped := &adminaccess.Policy{Rules: []adminaccess.Rule{{IncludeUngrouped: true}}}
	separateRules := &adminaccess.Policy{Rules: []adminaccess.Rule{
		{IncludeUngrouped: true, AccountTypes: []string{AccountTypeAPIKey}},
		{GroupIDs: []int64{defaultGroupID}, AccountTypes: []string{AccountTypeOAuth}},
	}}
	for _, tt := range []struct {
		name   string
		policy *adminaccess.Policy
		groups []int64
		skip   bool
		deny   bool
		want   []int64
	}{
		{name: "default group visible only for another account type", policy: separateRules, deny: true},
		{name: "explicit placement outside the scope", policy: ungrouped, groups: []int64{defaultGroupID}, deny: true},
		{name: "hidden default leaves account ungrouped", policy: ungrouped},
		{name: "ungrouped placement with auto bind disabled", policy: separateRules, skip: true},
		{name: "authorized explicit group", policy: &adminaccess.Policy{Rules: []adminaccess.Rule{{GroupIDs: []int64{8}}}}, groups: []int64{8}, want: []int64{8}},
		{name: "one rule covers the implicit default", policy: &adminaccess.Policy{Rules: []adminaccess.Rule{{IncludeUngrouped: true, GroupIDs: []int64{defaultGroupID}}}}, want: []int64{defaultGroupID}},
		{name: "unrestricted default", want: []int64{defaultGroupID}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &adminAccountPlacementRepo{}
			svc := &adminServiceImpl{
				accountRepo: repo,
				groupRepo:   adminAccountPlacementGroupRepo{groups: []Group{{ID: defaultGroupID, Name: "openai-default", Platform: PlatformOpenAI}}},
			}
			ctx := adminaccess.WithPolicy(context.Background(), tt.policy)
			_, err := svc.CreateAccount(ctx, &CreateAccountInput{
				Name: "account", Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
				Credentials: map[string]any{"api_key": "fixture"}, GroupIDs: tt.groups,
				SkipDefaultGroupBind: tt.skip, SkipMixedChannelCheck: true,
			})
			if tt.deny {
				require.Equal(t, "ADMIN_API_KEY_RESOURCE_SCOPE", infraerrors.Reason(err))
				require.False(t, repo.created)
				return
			}
			require.NoError(t, err)
			require.True(t, repo.created)
			require.Equal(t, tt.want, repo.groups)
		})
	}
}
