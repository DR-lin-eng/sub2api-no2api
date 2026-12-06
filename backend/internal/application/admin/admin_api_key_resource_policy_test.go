//go:build unit

package admin

import (
	"context"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain/adminaccess"
	"github.com/stretchr/testify/require"
)

func TestAdminAPIKeyResourcePolicyLifecycle(t *testing.T) {
	svc := appsettings.NewSettingService(&adminAPIKeySettingStub{values: map[string]string{}}, nil)
	ctx := context.Background()

	plain, _, err := svc.CreateAdminAPIKey(ctx, appsettings.AdminAPIKeyCreateInput{Name: "plain"}, 1)
	require.NoError(t, err)
	require.Nil(t, plain.ResourcePolicy, "keys stay unrestricted unless a policy is supplied")
	require.Empty(t, plain.AllowedIPs)
	require.False(t, plain.ResourceRestricted())

	input := &adminaccess.Policy{Rules: []adminaccess.Rule{{GroupIDs: []int64{7, 3, 7}, Platforms: []string{" openai "}}}}
	created, secret, err := svc.CreateAdminAPIKey(ctx, appsettings.AdminAPIKeyCreateInput{
		Name: "scoped", AllowedIPs: []string{"198.51.100.9/24"}, ResourcePolicy: input,
	}, 1)
	require.NoError(t, err)
	require.Equal(t, []string{"198.51.100.0/24"}, created.AllowedIPs)
	require.Equal(t, []int64{3, 7}, created.ResourcePolicy.Rules[0].GroupIDs)
	require.Equal(t, []int64{7, 3, 7}, input.Rules[0].GroupIDs, "caller input is not mutated")
	require.True(t, created.ResourceRestricted())

	// Returned records never alias the stored policy.
	created.ResourcePolicy.Rules[0].GroupIDs[0] = 999
	authenticated, err := svc.AuthenticateAdminAPIKey(ctx, secret)
	require.NoError(t, err)
	require.Equal(t, []int64{3, 7}, authenticated.ResourcePolicy.Rules[0].GroupIDs)

	_, _, err = svc.CreateAdminAPIKey(ctx, appsettings.AdminAPIKeyCreateInput{Name: "bad", ResourcePolicy: &adminaccess.Policy{Rules: []adminaccess.Rule{{}}}}, 1)
	require.Error(t, err)
	_, _, err = svc.CreateAdminAPIKey(ctx, appsettings.AdminAPIKeyCreateInput{Name: "bad", AllowedIPs: []string{"example.com"}}, 1)
	require.Error(t, err)

	// Unrelated edits keep the restrictions.
	name := "renamed"
	updated, err := svc.UpdateAdminAPIKey(ctx, created.ID, appsettings.AdminAPIKeyUpdateInput{Name: &name})
	require.NoError(t, err)
	require.NotNil(t, updated.ResourcePolicy)
	require.Equal(t, []string{"198.51.100.0/24"}, updated.AllowedIPs)

	// Full access keeps the policy stored but inactive.
	enable := true
	updated, err = svc.UpdateAdminAPIKey(ctx, created.ID, appsettings.AdminAPIKeyUpdateInput{FullAccess: &enable, ConfirmFullAccess: true})
	require.NoError(t, err)
	require.NotNil(t, updated.ResourcePolicy)
	require.False(t, updated.ResourceRestricted())
	disable := false
	updated, err = svc.UpdateAdminAPIKey(ctx, created.ID, appsettings.AdminAPIKeyUpdateInput{FullAccess: &disable})
	require.NoError(t, err)
	require.True(t, updated.ResourceRestricted())

	var none *adminaccess.Policy
	noIPs := []string{}
	updated, err = svc.UpdateAdminAPIKey(ctx, created.ID, appsettings.AdminAPIKeyUpdateInput{ResourcePolicy: &none, AllowedIPs: &noIPs})
	require.NoError(t, err)
	require.Nil(t, updated.ResourcePolicy)
	require.Empty(t, updated.AllowedIPs)

	invalid := &adminaccess.Policy{Rules: []adminaccess.Rule{{GroupIDs: []int64{-1}}}}
	_, err = svc.UpdateAdminAPIKey(ctx, created.ID, appsettings.AdminAPIKeyUpdateInput{ResourcePolicy: &invalid})
	require.Error(t, err)
}

func TestLegacyAdminAPIKeyRejectsResourceRestrictions(t *testing.T) {
	secret := "legacy-fixture-key-without-rotation"
	svc := appsettings.NewSettingService(&adminAPIKeySettingStub{values: map[string]string{domain.SettingKeyAdminAPIKey: secret}}, nil)
	ctx := context.Background()
	policy := &adminaccess.Policy{Rules: []adminaccess.Rule{{AllGroups: true}}}
	_, err := svc.UpdateAdminAPIKey(ctx, "legacy", appsettings.AdminAPIKeyUpdateInput{ResourcePolicy: &policy})
	require.ErrorIs(t, err, appsettings.ErrLegacyAdminAPIKeyResourcePolicy)
	ips := []string{"192.0.2.1"}
	_, err = svc.UpdateAdminAPIKey(ctx, "legacy", appsettings.AdminAPIKeyUpdateInput{AllowedIPs: &ips})
	require.ErrorIs(t, err, appsettings.ErrLegacyAdminAPIKeyResourcePolicy)
	// Clearing fields that the UI always submits stays a no-op.
	var none *adminaccess.Policy
	empty := []string{}
	_, err = svc.UpdateAdminAPIKey(ctx, "legacy", appsettings.AdminAPIKeyUpdateInput{ResourcePolicy: &none, AllowedIPs: &empty})
	require.NoError(t, err)
}
