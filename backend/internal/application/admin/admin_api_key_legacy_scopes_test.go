//go:build unit

package admin

import (
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestLegacyAdminKeyCanGrantVoucherPermissionWithoutChangingSecret(t *testing.T) {
	ctx := t.Context()
	secret := "legacy-fixture-key-without-rotation"
	repo := &adminAPIKeySettingStub{values: map[string]string{domain.SettingKeyAdminAPIKey: secret}}
	svc := appsettings.NewSettingService(repo, nil)
	auth, err := svc.AuthenticateAdminAPIKey(ctx, secret)
	require.NoError(t, err)
	require.Equal(t, []string{appsettings.AdminAPIKeyScopeRead}, auth.Scopes)
	scopes := []string{appsettings.AdminAPIKeyScopeRead, appsettings.AdminAPIKeyScopeRedeemSecrets}
	updated, err := svc.UpdateAdminAPIKey(ctx, "legacy", appsettings.AdminAPIKeyUpdateInput{Scopes: &scopes})
	require.NoError(t, err)
	require.Equal(t, scopes, updated.Scopes)
	require.Equal(t, secret, repo.values[domain.SettingKeyAdminAPIKey])
	require.NotContains(t, repo.values[appsettings.LegacyAdminKeyOptionsSetting], secret)
	auth, err = svc.AuthenticateAdminAPIKey(ctx, secret)
	require.NoError(t, err)
	require.Equal(t, scopes, auth.Scopes)
	keys, err := svc.ListAdminAPIKeys(ctx)
	require.NoError(t, err)
	require.Len(t, keys, 1)
	require.Equal(t, scopes, keys[0].Scopes)
	// A new raw legacy key is a new identity and defaults to restricted read.
	repo.values[domain.SettingKeyAdminAPIKey] = "rotated-legacy-fixture"
	auth, err = svc.AuthenticateAdminAPIKey(ctx, "rotated-legacy-fixture")
	require.NoError(t, err)
	require.Equal(t, []string{appsettings.AdminAPIKeyScopeRead}, auth.Scopes)
	_, err = svc.AuthenticateAdminAPIKey(ctx, secret)
	require.Error(t, err)
}
