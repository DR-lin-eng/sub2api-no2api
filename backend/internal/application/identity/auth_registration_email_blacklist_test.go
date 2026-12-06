//go:build unit

package identity

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestAuthService_Register_BlacklistedEmailAliasRejected(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 9}
	svc := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled:        "true",
		domain.SettingKeyRegistrationEmailBlacklist: `["spam.user@gmail.com"]`,
	}, nil, nil)

	_, _, err := svc.Register(context.Background(), "SpamUser+1@googlemail.com", "password")
	require.ErrorIs(t, err, ErrEmailBlocked)
	require.Equal(t, "EMAIL_BLOCKED", infraerrors.FromError(err).Reason)
	require.Empty(t, repo.Created)
}

func TestAuthService_Register_BlacklistOverridesSuffixWhitelist(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 9}
	svc := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled:              "true",
		domain.SettingKeyRegistrationEmailSuffixWhitelist: `["@gmail.com"]`,
		domain.SettingKeyRegistrationEmailBlacklist:       `["blocked@gmail.com"]`,
	}, nil, nil)

	_, _, err := svc.Register(context.Background(), "blocked@gmail.com", "password")
	require.ErrorIs(t, err, ErrEmailBlocked)
	require.Empty(t, repo.Created)

	_, user, err := svc.Register(context.Background(), "allowed@gmail.com", "password")
	require.NoError(t, err)
	require.Equal(t, "allowed@gmail.com", user.Email)
}

func TestAuthService_SendVerifyCode_BlacklistedEmailRejected(t *testing.T) {
	svc := newAuthService(&testutil.UserRepoStub{}, map[string]string{
		domain.SettingKeyRegistrationEnabled:        "true",
		domain.SettingKeyEmailVerifyEnabled:         "true",
		domain.SettingKeyRegistrationEmailBlacklist: `["blocked@example.com"]`,
	}, nil, nil)

	require.ErrorIs(t, svc.SendVerifyCode(context.Background(), "blocked@example.com"), ErrEmailBlocked)
	_, err := svc.SendVerifyCodeAsync(context.Background(), "blocked@example.com")
	require.ErrorIs(t, err, ErrEmailBlocked)
}

func TestAuthService_ValidateRegistrationEmailPolicy_BlacklistedEmailRejected(t *testing.T) {
	svc := newAuthService(&testutil.UserRepoStub{}, map[string]string{
		domain.SettingKeyRegistrationEmailBlacklist: `["bind.target@gmail.com"]`,
	}, nil, nil)

	require.ErrorIs(t, svc.validateRegistrationEmailPolicy(context.Background(), "bindtarget@gmail.com"), ErrEmailBlocked)
	require.NoError(t, svc.validateRegistrationEmailPolicy(context.Background(), "someone@gmail.com"))
}
