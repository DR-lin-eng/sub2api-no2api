//go:build unit

package identity

import (
	"context"
	"errors"
	"testing"
	"time"

	appnotification "github.com/DR-lin-eng/sub2api-no2api/internal/application/notification"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func newOAuthEmailFlowAuthService(
	userRepo ports.UserRepository,
	redeemRepo ports.RedeemCodeRepository,
	refreshTokenCache ports.RefreshTokenCache,
	settings map[string]string,
	emailCache ports.EmailCache,
	quotaRepo ports.UserPlatformQuotaRepository, // 新增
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
	emailService := appnotification.NewEmailService(&testutil.SettingRepoStub{Values: settings}, emailCache)

	return NewAuthService(
		nil,
		userRepo,
		redeemRepo,
		refreshTokenCache,
		cfg,
		settingService,
		emailService,
		nil,
		nil,
		nil,
		nil,
		nil,
		quotaRepo, // 替换原来的 nil
	)
}

func TestRegisterOAuthEmailAccountRollsBackCreatedUserWhenTokenPairGenerationFails(t *testing.T) {
	userRepo := &testutil.UserRepoStub{NextID: 42}
	redeemRepo := &testutil.RedeemCodeRepoStub{
		CodesByCode: map[string]*domain.RedeemCode{
			"INVITE123": {
				ID:     7,
				Code:   "INVITE123",
				Type:   domain.RedeemTypeInvitation,
				Status: domain.StatusUnused,
			},
		},
	}
	emailCache := &emailCacheStub{
		data: &domain.VerificationCodeData{
			Code:      "246810",
			Attempts:  0,
			CreatedAt: time.Now().UTC(),
			ExpiresAt: time.Now().UTC().Add(15 * time.Minute),
		},
	}
	authService := newOAuthEmailFlowAuthService(
		userRepo,
		redeemRepo,
		nil,
		map[string]string{
			domain.SettingKeyRegistrationEnabled:   "true",
			domain.SettingKeyInvitationCodeEnabled: "true",
			domain.SettingKeyEmailVerifyEnabled:    "true",
		},
		emailCache,
		nil,
	)

	tokenPair, user, err := authService.RegisterOAuthEmailAccount(
		context.Background(),
		"fresh@example.com",
		"secret-123",
		"246810",
		"INVITE123",
		"oidc",
	)

	require.Nil(t, tokenPair)
	require.Nil(t, user)
	require.Error(t, err)
	require.Contains(t, err.Error(), "generate token pair")
	require.Equal(t, []int64{42}, userRepo.DeletedIDs)
	require.Len(t, userRepo.Created, 1)
	require.Empty(t, redeemRepo.UseCalls)
	require.Empty(t, redeemRepo.UpdateCalls)
}

func TestRegisterOAuthEmailAccountSetsNormalizedSignupSourceOnCreatedUser(t *testing.T) {
	userRepo := &testutil.UserRepoStub{NextID: 42}
	emailCache := &emailCacheStub{
		data: &domain.VerificationCodeData{
			Code:      "246810",
			Attempts:  0,
			CreatedAt: time.Now().UTC(),
			ExpiresAt: time.Now().UTC().Add(15 * time.Minute),
		},
	}
	authService := newOAuthEmailFlowAuthService(
		userRepo,
		&testutil.RedeemCodeRepoStub{},
		&refreshTokenCacheStub{},
		map[string]string{
			domain.SettingKeyRegistrationEnabled: "true",
			domain.SettingKeyEmailVerifyEnabled:  "true",
		},
		emailCache,
		nil,
	)

	tokenPair, user, err := authService.RegisterOAuthEmailAccount(
		context.Background(),
		"fresh@example.com",
		"secret-123",
		"246810",
		"",
		" OIDC ",
	)

	require.NoError(t, err)
	require.NotNil(t, tokenPair)
	require.NotNil(t, user)
	require.Len(t, userRepo.Created, 1)
	require.Equal(t, "oidc", userRepo.Created[0].SignupSource)
}

func TestRegisterOAuthEmailAccountKeepsGitHubAndGoogleSignupSource(t *testing.T) {
	tests := []struct {
		name         string
		email        string
		signupSource string
		want         string
	}{
		{
			name:         "github",
			email:        "github@example.com",
			signupSource: " GitHub ",
			want:         "github",
		},
		{
			name:         "google",
			email:        "google@example.com",
			signupSource: " Google ",
			want:         "google",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			userRepo := &testutil.UserRepoStub{NextID: 43}
			emailCache := &emailCacheStub{
				data: &domain.VerificationCodeData{
					Code:      "246810",
					Attempts:  0,
					CreatedAt: time.Now().UTC(),
					ExpiresAt: time.Now().UTC().Add(15 * time.Minute),
				},
			}
			authService := newOAuthEmailFlowAuthService(
				userRepo,
				&testutil.RedeemCodeRepoStub{},
				&refreshTokenCacheStub{},
				map[string]string{
					domain.SettingKeyRegistrationEnabled: "true",
					domain.SettingKeyEmailVerifyEnabled:  "true",
				},
				emailCache,
				nil,
			)

			tokenPair, user, err := authService.RegisterOAuthEmailAccount(
				context.Background(),
				tt.email,
				"secret-123",
				"246810",
				"",
				tt.signupSource,
			)

			require.NoError(t, err)
			require.NotNil(t, tokenPair)
			require.NotNil(t, user)
			require.Len(t, userRepo.Created, 1)
			require.Equal(t, tt.want, userRepo.Created[0].SignupSource)
		})
	}
}

func TestRegisterOAuthEmailAccountFallsBackUnknownSignupSourceToEmail(t *testing.T) {
	userRepo := &testutil.UserRepoStub{NextID: 43}
	emailCache := &emailCacheStub{
		data: &domain.VerificationCodeData{
			Code:      "246810",
			Attempts:  0,
			CreatedAt: time.Now().UTC(),
			ExpiresAt: time.Now().UTC().Add(15 * time.Minute),
		},
	}
	authService := newOAuthEmailFlowAuthService(
		userRepo,
		&testutil.RedeemCodeRepoStub{},
		&refreshTokenCacheStub{},
		map[string]string{
			domain.SettingKeyRegistrationEnabled: "true",
			domain.SettingKeyEmailVerifyEnabled:  "true",
		},
		emailCache,
		nil,
	)

	tokenPair, user, err := authService.RegisterOAuthEmailAccount(
		context.Background(),
		"fallback@example.com",
		"secret-123",
		"246810",
		"",
		"unknown-provider",
	)

	require.NoError(t, err)
	require.NotNil(t, tokenPair)
	require.NotNil(t, user)
	require.Len(t, userRepo.Created, 1)
	require.Equal(t, "email", userRepo.Created[0].SignupSource)
}

func TestRollbackOAuthEmailAccountCreationRestoresInvitationUsage(t *testing.T) {
	userRepo := &testutil.UserRepoStub{}
	redeemRepo := &testutil.RedeemCodeRepoStub{
		CodesByCode: map[string]*domain.RedeemCode{
			"INVITE123": {
				ID:     7,
				Code:   "INVITE123",
				Type:   domain.RedeemTypeInvitation,
				Status: domain.StatusUsed,
				UsedBy: func() *int64 {
					v := int64(42)
					return &v
				}(),
				UsedAt: func() *time.Time {
					v := time.Now().UTC()
					return &v
				}(),
			},
		},
	}
	authService := newOAuthEmailFlowAuthService(
		userRepo,
		redeemRepo,
		&refreshTokenCacheStub{},
		map[string]string{
			domain.SettingKeyRegistrationEnabled:   "true",
			domain.SettingKeyInvitationCodeEnabled: "true",
		},
		&emailCacheStub{},
		nil,
	)

	err := authService.RollbackOAuthEmailAccountCreation(context.Background(), 42, "INVITE123")

	require.NoError(t, err)
	require.Equal(t, []int64{42}, userRepo.DeletedIDs)
	require.Len(t, redeemRepo.UpdateCalls, 1)
	require.Equal(t, domain.StatusUnused, redeemRepo.UpdateCalls[0].Status)
	require.Nil(t, redeemRepo.UpdateCalls[0].UsedBy)
	require.Nil(t, redeemRepo.UpdateCalls[0].UsedAt)
}

func TestRollbackOAuthEmailAccountCreationPropagatesDeleteError(t *testing.T) {
	userRepo := &testutil.UserRepoStub{DeleteErr: errors.New("delete failed")}
	authService := newOAuthEmailFlowAuthService(
		userRepo,
		&testutil.RedeemCodeRepoStub{},
		&refreshTokenCacheStub{},
		map[string]string{
			domain.SettingKeyRegistrationEnabled: "true",
		},
		&emailCacheStub{},
		nil,
	)

	err := authService.RollbackOAuthEmailAccountCreation(context.Background(), 42, "")

	require.Error(t, err)
	require.Contains(t, err.Error(), "delete created oauth user")
}

func TestFinalizeOAuthEmailAccount_SnapshotsPlatformQuotaDefaults(t *testing.T) {
	userRepo := &testutil.UserRepoStub{NextID: 99}
	quotaRepo := &testutil.UserPlatformQuotaRepoStub{}

	authService := newOAuthEmailFlowAuthService(
		userRepo,
		nil,
		&refreshTokenCacheStub{},
		map[string]string{
			domain.SettingKeyRegistrationEnabled:        "true",
			domain.SettingKeyEmailVerifyEnabled:         "true",
			appsettings.SettingKeyDefaultPlatformQuotas: `{"anthropic": {"daily": 5.5}}`,
		},
		&emailCacheStub{},
		quotaRepo,
	)

	user := &domain.User{
		ID:           99,
		Email:        "newuser@example.com",
		Role:         domain.RoleUser,
		Status:       domain.StatusActive,
		SignupSource: "oidc",
	}

	err := authService.FinalizeOAuthEmailAccount(
		context.Background(),
		user,
		"",
		"oidc",
		"",
	)

	require.NoError(t, err)

	require.Len(t, quotaRepo.BulkInsertCalls, 1, "snapshotPlatformQuotaDefaults must call BulkInsertInitial once on successful OAuth signup")

	records := quotaRepo.BulkInsertCalls[0]
	var anthropicRecord *domain.UserPlatformQuotaRecord
	for i := range records {
		if records[i].Platform == "anthropic" {
			anthropicRecord = &records[i]
			break
		}
	}
	require.NotNil(t, anthropicRecord, "expected anthropic platform record")
	require.Equal(t, int64(99), anthropicRecord.UserID)
	require.NotNil(t, anthropicRecord.DailyLimitUSD)
	require.InDelta(t, 5.5, *anthropicRecord.DailyLimitUSD, 0.0001)
}
