//go:build unit

package identity

import (
	"context"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func newEmailOAuthAutoAuthService(
	userRepo ports.UserRepository,
	settings map[string]string,
	quotaRepo ports.UserPlatformQuotaRepository,
) *AuthService {
	cfg := &config.Config{
		JWT: config.JWTConfig{
			Secret:                   "test-secret",
			ExpireHour:               1,
			AccessTokenExpireMinutes: 60,
			RefreshTokenExpireDays:   7,
		},
		Default: config.DefaultConfig{
			UserBalance:     3.5,
			UserConcurrency: 2,
		},
	}

	settingService := appsettings.NewSettingService(&testutil.SettingRepoStub{Values: settings}, cfg)

	return NewAuthService(
		nil, // entClient — nil, updateUserSignupSource early return
		userRepo,
		nil, // redeemRepo — invitationCode="" 时不触发
		&refreshTokenCacheStub{},
		cfg,
		settingService,
		nil, // emailService
		nil, // turnstileService
		nil, // emailQueueService
		nil, // promoService
		nil, // defaultSubAssigner — nil, assignSubscriptions early return
		nil, // affiliateService — nil, bindOAuthAffiliate early return
		quotaRepo,
	)
}

func TestEmailOAuthAuto_SnapshotsPlatformQuotaDefaults(t *testing.T) {
	userRepo := &testutil.UserRepoStub{NextID: 88}
	quotaRepo := &testutil.UserPlatformQuotaRepoStub{}

	svc := newEmailOAuthAutoAuthService(
		userRepo,
		map[string]string{
			domain.SettingKeyRegistrationEnabled:        "true",
			appsettings.SettingKeyDefaultPlatformQuotas: `{"gemini": {"monthly": 100.0}}`,
		},
		quotaRepo,
	)

	user, err := svc.createEmailOAuthUser(
		context.Background(),
		"newoauth@example.com",
		"newoauth",
		"github",
		"", // invitationCode
		"", // affiliateCode
	)
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, int64(88), user.ID)
	require.Equal(t, 1, userRepo.GuardedCreates)

	require.Len(t, quotaRepo.BulkInsertCalls, 1, "createEmailOAuthUser must snapshot platform quotas via BulkInsertInitial")

	records := quotaRepo.BulkInsertCalls[0]
	var geminiRecord *domain.UserPlatformQuotaRecord
	for i := range records {
		if records[i].Platform == "gemini" {
			geminiRecord = &records[i]
			break
		}
	}
	require.NotNil(t, geminiRecord, "expected gemini platform record")
	require.NotNil(t, geminiRecord.MonthlyLimitUSD)
	require.InDelta(t, 100.0, *geminiRecord.MonthlyLimitUSD, 0.0001)
}

func TestEmailOAuthAuto_RejectsAliasOnlyCollision(t *testing.T) {
	userRepo := &testutil.UserRepoStub{AliasExists: true}
	quotaRepo := &testutil.UserPlatformQuotaRepoStub{}
	svc := newEmailOAuthAutoAuthService(userRepo, map[string]string{
		domain.SettingKeyRegistrationEnabled: "true",
	}, quotaRepo)

	user, err := svc.createEmailOAuthUser(
		context.Background(),
		"some.one+oidc@gmail.com",
		"alias-attempt",
		"oidc",
		"",
		"",
	)

	require.Nil(t, user)
	require.ErrorIs(t, err, ErrEmailExists)
	require.Equal(t, 1, userRepo.GuardedCreates)
	require.Empty(t, userRepo.Created)
	require.Empty(t, quotaRepo.BulkInsertCalls)
}

func TestEmailOAuthAuto_ResumesExactConcurrentRegistration(t *testing.T) {
	existing := &domain.User{ID: 91, Email: "exact@example.com", Status: domain.StatusActive}
	userRepo := &testutil.UserRepoStub{
		AliasExists:  true,
		UsersByEmail: map[string]*domain.User{existing.Email: existing},
	}
	svc := newEmailOAuthAutoAuthService(userRepo, map[string]string{
		domain.SettingKeyRegistrationEnabled: "true",
	}, &testutil.UserPlatformQuotaRepoStub{})

	user, err := svc.createEmailOAuthUser(
		context.Background(),
		existing.Email,
		"exact",
		"google",
		"",
		"",
	)

	require.NoError(t, err)
	require.Same(t, existing, user)
	require.Equal(t, 1, userRepo.GuardedCreates)
}
