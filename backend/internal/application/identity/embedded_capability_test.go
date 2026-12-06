//go:build unit

package identity

import (
	"context"
	"errors"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestEmbeddedCapabilityCannotAuthenticateBackToSub2API(t *testing.T) {
	user := &domain.User{ID: 42, Email: "user@example.test", Role: domain.RoleUser, Status: domain.StatusActive, TokenVersion: 7}
	svc := newAuthService(&testutil.UserRepoStub{User: user}, map[string]string{
		domain.SettingKeyCustomMenuItems: `[{"id":"billing","url":"https://billing.example.test/embed","visibility":"user","forward_access_token":true}]`,
	}, nil, nil)

	target, err := svc.settingService.ResolveEmbeddedCapabilityTarget(
		context.Background(),
		"billing",
		"https://billing.example.test",
		domain.RoleUser,
	)
	require.NoError(t, err)
	issued, err := svc.IssueEmbeddedCapability(user, target)
	require.NoError(t, err)
	require.NotEmpty(t, issued.Token)

	_, err = svc.ValidateToken(issued.Token)
	require.ErrorIs(t, err, ErrInvalidToken, "the normal JWT signing domain must reject embedded capabilities")

	claims, err := svc.VerifyEmbeddedCapability(
		context.Background(),
		issued.Token,
		"https://billing.example.test",
	)
	require.NoError(t, err)
	require.Equal(t, int64(42), claims.UserID)
	require.Equal(t, "billing", claims.MenuID)
	require.Equal(t, []string{embeddedCapabilityPermission}, claims.Permissions)

	_, err = svc.VerifyEmbeddedCapability(context.Background(), issued.Token, "https://attacker.example.test")
	require.ErrorIs(t, err, appsettings.ErrEmbeddedCapabilityInvalid)
}

func TestEmbeddedCapabilityRequiresCurrentExplicitMenuOptIn(t *testing.T) {
	user := &domain.User{ID: 7, Role: domain.RoleUser, Status: domain.StatusActive, TokenVersion: 2}
	settings := &testutil.SettingRepoStub{Values: map[string]string{
		domain.SettingKeyCustomMenuItems: `[{"id":"help","url":"https://help.example.test/embed","visibility":"user","forward_access_token":true}]`,
	}}
	svc := newAuthService(&testutil.UserRepoStub{User: user}, nil, nil, nil)
	svc.settingService = appsettings.NewSettingService(settings, svc.cfg)

	target, err := svc.settingService.ResolveEmbeddedCapabilityTarget(
		context.Background(), "help", "https://help.example.test", domain.RoleUser,
	)
	require.NoError(t, err)
	issued, err := svc.IssueEmbeddedCapability(user, target)
	require.NoError(t, err)

	settings.Values[domain.SettingKeyCustomMenuItems] = `[{"id":"help","url":"https://help.example.test/embed","visibility":"user","forward_access_token":false}]`
	_, err = svc.VerifyEmbeddedCapability(context.Background(), issued.Token, "https://help.example.test")
	require.ErrorIs(t, err, appsettings.ErrEmbeddedCapabilityInvalid)

	_, err = svc.settingService.ResolveEmbeddedCapabilityTarget(
		context.Background(), "help", "https://help.example.test/path", domain.RoleUser,
	)
	require.True(t, errors.Is(err, appsettings.ErrEmbeddedCapabilityDenied))
}

func TestEmbeddedCapabilityHonorsAdminMenuVisibility(t *testing.T) {
	settings := appsettings.NewSettingService(&testutil.SettingRepoStub{Values: map[string]string{
		domain.SettingKeyCustomMenuItems: `[{"id":"ops","url":"https://ops.example.test","visibility":"admin","forward_access_token":true}]`,
	}}, nil)

	_, err := settings.ResolveEmbeddedCapabilityTarget(
		context.Background(), "ops", "https://ops.example.test", domain.RoleUser,
	)
	require.ErrorIs(t, err, appsettings.ErrEmbeddedCapabilityDenied)

	target, err := settings.ResolveEmbeddedCapabilityTarget(
		context.Background(), "ops", "https://ops.example.test", domain.RoleAdmin,
	)
	require.NoError(t, err)
	require.Equal(t, "https://ops.example.test", target.Origin)
}

func TestEmbeddedCapabilityRequiresTLSOutsideLoopback(t *testing.T) {
	settings := appsettings.NewSettingService(&testutil.SettingRepoStub{Values: map[string]string{
		domain.SettingKeyCustomMenuItems: `[
			{"id":"remote","url":"http://remote.example.test/embed","visibility":"user","forward_access_token":true},
			{"id":"local","url":"http://127.0.0.1:18086/embed","visibility":"user","forward_access_token":true}
		]`,
	}}, nil)

	_, err := settings.ResolveEmbeddedCapabilityTarget(
		context.Background(), "remote", "http://remote.example.test", domain.RoleUser,
	)
	require.ErrorIs(t, err, appsettings.ErrEmbeddedCapabilityDenied)

	target, err := settings.ResolveEmbeddedCapabilityTarget(
		context.Background(), "local", "http://127.0.0.1:18086", domain.RoleUser,
	)
	require.NoError(t, err)
	require.Equal(t, "http://127.0.0.1:18086", target.Origin)
}
