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
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type emailCacheStub struct {
	data *domain.VerificationCodeData
	err  error
}

type refreshTokenCacheStub struct{}

func (s *refreshTokenCacheStub) StoreRefreshToken(context.Context, string, *domain.RefreshTokenData, time.Duration) error {
	return nil
}

func (s *refreshTokenCacheStub) GetRefreshToken(context.Context, string) (*domain.RefreshTokenData, error) {
	return nil, domain.ErrRefreshTokenNotFound
}

func (s *refreshTokenCacheStub) ConsumeRefreshToken(context.Context, string) (*domain.RefreshTokenData, error) {
	return nil, domain.ErrRefreshTokenNotFound
}

func (s *refreshTokenCacheStub) DeleteRefreshToken(context.Context, string) error {
	return nil
}

func (s *refreshTokenCacheStub) DeleteUserRefreshTokens(context.Context, int64) error {
	return nil
}

func (s *refreshTokenCacheStub) DeleteTokenFamily(context.Context, string) error {
	return nil
}

func (s *refreshTokenCacheStub) AddToUserTokenSet(context.Context, int64, string, time.Duration) error {
	return nil
}

func (s *refreshTokenCacheStub) AddToFamilyTokenSet(context.Context, string, string, time.Duration) error {
	return nil
}

func (s *refreshTokenCacheStub) GetUserTokenHashes(context.Context, int64) ([]string, error) {
	return nil, nil
}

func (s *refreshTokenCacheStub) GetFamilyTokenHashes(context.Context, string) ([]string, error) {
	return nil, nil
}

func (s *refreshTokenCacheStub) IsTokenInFamily(context.Context, string, string) (bool, error) {
	return false, nil
}

func (s *emailCacheStub) GetVerificationCode(ctx context.Context, email string) (*domain.VerificationCodeData, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.data, nil
}

func (s *emailCacheStub) SetVerificationCode(ctx context.Context, email string, data *domain.VerificationCodeData, ttl time.Duration) error {
	return nil
}

func (s *emailCacheStub) DeleteVerificationCode(ctx context.Context, email string) error {
	return nil
}

func (s *emailCacheStub) GetNotifyVerifyCode(ctx context.Context, email string) (*domain.VerificationCodeData, error) {
	return nil, nil
}

func (s *emailCacheStub) SetNotifyVerifyCode(ctx context.Context, email string, data *domain.VerificationCodeData, ttl time.Duration) error {
	return nil
}

func (s *emailCacheStub) DeleteNotifyVerifyCode(ctx context.Context, email string) error {
	return nil
}

func (s *emailCacheStub) GetPasswordResetToken(ctx context.Context, email string) (*domain.PasswordResetTokenData, error) {
	return nil, nil
}

func (s *emailCacheStub) SetPasswordResetToken(ctx context.Context, email string, data *domain.PasswordResetTokenData, ttl time.Duration) error {
	return nil
}

func (s *emailCacheStub) DeletePasswordResetToken(ctx context.Context, email string) error {
	return nil
}

func (s *emailCacheStub) IsPasswordResetEmailInCooldown(ctx context.Context, email string) bool {
	return false
}

func (s *emailCacheStub) SetPasswordResetEmailCooldown(ctx context.Context, email string, ttl time.Duration) error {
	return nil
}

func (s *emailCacheStub) GetNotifyCodeUserRate(ctx context.Context, userID int64) (int64, error) {
	return 0, nil
}

func (s *emailCacheStub) IncrNotifyCodeUserRate(ctx context.Context, userID int64, window time.Duration) (int64, error) {
	return 0, nil
}

func newAuthService(repo *testutil.UserRepoStub, settings map[string]string, emailCache ports.EmailCache, quotaRepo ports.UserPlatformQuotaRepository) *AuthService {
	cfg := &config.Config{
		JWT: config.JWTConfig{
			Secret:     "test-secret",
			ExpireHour: 1,
		},
		Default: config.DefaultConfig{
			UserBalance:     3.5,
			UserConcurrency: 2,
		},
	}

	var settingService *appsettings.SettingService
	if settings != nil {
		settingService = appsettings.NewSettingService(&testutil.SettingRepoStub{Values: settings}, cfg)
	}

	var emailService *appnotification.EmailService
	if emailCache != nil {
		emailService = appnotification.NewEmailService(&testutil.SettingRepoStub{Values: settings}, emailCache)
	}

	return NewAuthService(
		nil, // entClient
		repo,
		nil, // redeemRepo
		nil, // refreshTokenCache
		cfg,
		settingService,
		emailService,
		nil,
		nil,
		nil, // promoService
		nil, // defaultSubAssigner
		nil, // affiliateService
		quotaRepo,
	)
}

func TestAuthService_Register_Disabled(t *testing.T) {
	repo := &testutil.UserRepoStub{}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled: "false",
	}, nil, nil)

	_, _, err := service.Register(context.Background(), "user@test.com", "password")
	require.ErrorIs(t, err, ErrRegDisabled)
}

func TestAuthService_Register_DisabledByDefault(t *testing.T) {
	// 当 settings 为 nil（设置项不存在）时，注册应该默认关闭
	repo := &testutil.UserRepoStub{}
	service := newAuthService(repo, nil, nil, nil)

	_, _, err := service.Register(context.Background(), "user@test.com", "password")
	require.ErrorIs(t, err, ErrRegDisabled)
}

func TestAuthService_Register_SnapshotsPlatformQuotaDefaults(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 77}
	quotaRepo := &testutil.UserPlatformQuotaRepoStub{}

	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled:        "true",
		appsettings.SettingKeyDefaultPlatformQuotas: `{"openai": {"weekly": 12.34}}`,
	}, nil, quotaRepo)

	_, user, err := service.Register(context.Background(), "newuser@test.com", "password")
	require.NoError(t, err)
	require.NotNil(t, user)

	require.Len(t, quotaRepo.BulkInsertCalls, 1)

	records := quotaRepo.BulkInsertCalls[0]
	var openaiRecord *domain.UserPlatformQuotaRecord
	for i := range records {
		if records[i].Platform == "openai" {
			openaiRecord = &records[i]
			break
		}
	}
	require.NotNil(t, openaiRecord, "expected openai platform record")
	require.Equal(t, int64(77), openaiRecord.UserID)
	require.NotNil(t, openaiRecord.WeeklyLimitUSD)
	require.InDelta(t, 12.34, *openaiRecord.WeeklyLimitUSD, 0.0001)
}

func TestAuthService_Register_DoesNotSnapshotOnDisabled(t *testing.T) {
	repo := &testutil.UserRepoStub{}
	quotaRepo := &testutil.UserPlatformQuotaRepoStub{}

	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled: "false",
	}, nil, quotaRepo)

	_, _, err := service.Register(context.Background(), "user@test.com", "password")
	require.ErrorIs(t, err, ErrRegDisabled)

	require.Empty(t, quotaRepo.BulkInsertCalls, "registration rejected before user creation must not snapshot")
}

func TestAuthService_Register_EmailVerifyEnabledButServiceNotConfigured(t *testing.T) {
	repo := &testutil.UserRepoStub{}
	// 邮件验证开启但 emailCache 为 nil（emailService 未配置）
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled: "true",
		domain.SettingKeyEmailVerifyEnabled:  "true",
	}, nil, nil)

	// 应返回服务不可用错误，而不是允许绕过验证
	_, _, err := service.RegisterWithVerification(context.Background(), "user@test.com", "password", "any-code", "", "", "")
	require.ErrorIs(t, err, ErrServiceUnavailable)
}

func TestAuthService_Register_EmailVerifyRequired(t *testing.T) {
	repo := &testutil.UserRepoStub{}
	cache := &emailCacheStub{} // 配置 emailService
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled: "true",
		domain.SettingKeyEmailVerifyEnabled:  "true",
	}, cache, nil)

	_, _, err := service.RegisterWithVerification(context.Background(), "user@test.com", "password", "", "", "", "")
	require.ErrorIs(t, err, ErrEmailVerifyRequired)
}

func TestAuthService_Register_EmailVerifyInvalid(t *testing.T) {
	repo := &testutil.UserRepoStub{}
	cache := &emailCacheStub{
		data: &domain.VerificationCodeData{Code: "expected", Attempts: 0},
	}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled: "true",
		domain.SettingKeyEmailVerifyEnabled:  "true",
	}, cache, nil)

	_, _, err := service.RegisterWithVerification(context.Background(), "user@test.com", "password", "wrong", "", "", "")
	require.ErrorIs(t, err, appnotification.ErrInvalidVerifyCode)
	require.ErrorContains(t, err, "verify code")
}

func TestAuthService_Register_EmailExists(t *testing.T) {
	repo := &testutil.UserRepoStub{Exists: true}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled: "true",
	}, nil, nil)

	_, _, err := service.Register(context.Background(), "user@test.com", "password")
	require.ErrorIs(t, err, ErrEmailExists)
}

func TestAuthService_Register_AliasDuplicateRejected(t *testing.T) {
	repo := &testutil.UserRepoStub{AliasExists: true}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled: "true",
	}, nil, nil)

	_, _, err := service.Register(context.Background(), "some.one+bulk294@gmail.com", "password")
	require.ErrorIs(t, err, ErrEmailExists)
	require.Empty(t, repo.Created)
}

func TestAuthService_Register_UsesAliasGuardedCreate(t *testing.T) {
	// 注册必须走带别名兜底的创建路径：服务层前置查重与写入之间存在竞态窗口。
	repo := &testutil.UserRepoStub{NextID: 91}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled: "true",
	}, nil, nil)

	_, user, err := service.Register(context.Background(), "newuser@gmail.com", "password")
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, 1, repo.GuardedCreates)
}

func TestAuthService_Register_CheckEmailError(t *testing.T) {
	repo := &testutil.UserRepoStub{ExistsErr: errors.New("db down")}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled: "true",
	}, nil, nil)

	_, _, err := service.Register(context.Background(), "user@test.com", "password")
	require.ErrorIs(t, err, ErrServiceUnavailable)
}

func TestAuthService_Register_ReservedEmail(t *testing.T) {
	repo := &testutil.UserRepoStub{}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled: "true",
	}, nil, nil)

	_, _, err := service.Register(context.Background(), "linuxdo-123@linuxdo-connect.invalid", "password")
	require.ErrorIs(t, err, ErrEmailReserved)
}

func TestAuthService_Register_EmailSuffixNotAllowed(t *testing.T) {
	repo := &testutil.UserRepoStub{}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled:              "true",
		domain.SettingKeyRegistrationEmailSuffixWhitelist: `["@example.com","@company.com"]`,
	}, nil, nil)

	_, _, err := service.Register(context.Background(), "user@other.com", "password")
	require.ErrorIs(t, err, ErrEmailSuffixNotAllowed)
	appErr := infraerrors.FromError(err)
	require.Contains(t, appErr.Message, "@example.com")
	require.Contains(t, appErr.Message, "@company.com")
	require.Equal(t, "EMAIL_SUFFIX_NOT_ALLOWED", appErr.Reason)
	require.Equal(t, "2", appErr.Metadata["allowed_suffix_count"])
	require.Equal(t, "@example.com,@company.com", appErr.Metadata["allowed_suffixes"])
}

func TestAuthService_Register_EmailSuffixAllowed(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 8}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled:              "true",
		domain.SettingKeyRegistrationEmailSuffixWhitelist: `["example.com"]`,
	}, nil, nil)

	_, user, err := service.Register(context.Background(), "user@example.com", "password")
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, int64(8), user.ID)
}

func TestAuthService_SendVerifyCode_EmailSuffixNotAllowed(t *testing.T) {
	repo := &testutil.UserRepoStub{}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled:              "true",
		domain.SettingKeyRegistrationEmailSuffixWhitelist: `["@example.com","@company.com"]`,
	}, nil, nil)

	err := service.SendVerifyCode(context.Background(), "user@other.com")
	require.ErrorIs(t, err, ErrEmailSuffixNotAllowed)
	appErr := infraerrors.FromError(err)
	require.Contains(t, appErr.Message, "@example.com")
	require.Contains(t, appErr.Message, "@company.com")
	require.Equal(t, "2", appErr.Metadata["allowed_suffix_count"])
}

func TestAuthService_Register_CreateError(t *testing.T) {
	repo := &testutil.UserRepoStub{CreateErr: errors.New("create failed")}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled: "true",
	}, nil, nil)

	_, _, err := service.Register(context.Background(), "user@test.com", "password")
	require.ErrorIs(t, err, ErrServiceUnavailable)
}

func TestAuthService_Register_CreateEmailExistsRace(t *testing.T) {
	// 模拟竞态条件：ExistsByEmail 返回 false，但 Create 时因唯一约束失败
	repo := &testutil.UserRepoStub{CreateErr: ErrEmailExists}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled: "true",
	}, nil, nil)

	_, _, err := service.Register(context.Background(), "user@test.com", "password")
	require.ErrorIs(t, err, ErrEmailExists)
}

func TestAuthService_Register_Success(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 5}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled:                 "true",
		domain.SettingKeyAuthSourceDefaultEmailGrantOnSignup: "false",
	}, nil, nil)

	token, user, err := service.Register(context.Background(), "user@test.com", "password")
	require.NoError(t, err)
	require.NotEmpty(t, token)
	require.NotNil(t, user)
	require.Equal(t, int64(5), user.ID)
	require.Equal(t, "user@test.com", user.Email)
	require.Equal(t, domain.RoleUser, user.Role)
	require.Equal(t, domain.StatusActive, user.Status)
	require.Equal(t, 3.5, user.Balance)
	require.Equal(t, 2, user.Concurrency)
	require.Len(t, repo.Created, 1)
	require.True(t, user.CheckPassword("password"))
}

func TestAuthService_ValidateToken_ExpiredReturnsClaimsWithError(t *testing.T) {
	repo := &testutil.UserRepoStub{}
	service := newAuthService(repo, nil, nil, nil)

	// 创建用户并生成 token
	user := &domain.User{
		ID:           1,
		Email:        "test@test.com",
		Role:         domain.RoleUser,
		Status:       domain.StatusActive,
		TokenVersion: 1,
	}
	token, err := service.GenerateToken(context.Background(), user)
	require.NoError(t, err)

	// 验证有效 token
	claims, err := service.ValidateToken(token)
	require.NoError(t, err)
	require.NotNil(t, claims)
	require.Equal(t, int64(1), claims.UserID)

	// 模拟过期 token（通过创建一个过期很久的 token）
	service.cfg.JWT.ExpireHour = -1 // 设置为负数使 token 立即过期
	expiredToken, err := service.GenerateToken(context.Background(), user)
	require.NoError(t, err)
	service.cfg.JWT.ExpireHour = 1 // 恢复

	// 验证过期 token 应返回 claims 和 ErrTokenExpired
	claims, err = service.ValidateToken(expiredToken)
	require.ErrorIs(t, err, ErrTokenExpired)
	require.NotNil(t, claims, "claims should not be nil when token is expired")
	require.Equal(t, int64(1), claims.UserID)
	require.Equal(t, "test@test.com", claims.Email)
}

func TestAuthService_RefreshToken_ExpiredTokenNoPanic(t *testing.T) {
	user := &domain.User{
		ID:           1,
		Email:        "test@test.com",
		Role:         domain.RoleUser,
		Status:       domain.StatusActive,
		TokenVersion: 1,
	}
	repo := &testutil.UserRepoStub{User: user}
	service := newAuthService(repo, nil, nil, nil)

	// 创建过期 token
	service.cfg.JWT.ExpireHour = -1
	expiredToken, err := service.GenerateToken(context.Background(), user)
	require.NoError(t, err)
	service.cfg.JWT.ExpireHour = 1

	// RefreshToken 使用过期 token 不应 panic
	require.NotPanics(t, func() {
		newToken, err := service.RefreshToken(context.Background(), expiredToken)
		require.NoError(t, err)
		require.NotEmpty(t, newToken)
	})
}

func TestAuthService_GetAccessTokenExpiresIn_FallbackToExpireHour(t *testing.T) {
	service := newAuthService(&testutil.UserRepoStub{}, nil, nil, nil)
	service.cfg.JWT.ExpireHour = 24
	service.cfg.JWT.AccessTokenExpireMinutes = 0

	require.Equal(t, 24*3600, service.GetAccessTokenExpiresIn())
}

func TestAuthService_GetAccessTokenExpiresIn_MinutesHasPriority(t *testing.T) {
	service := newAuthService(&testutil.UserRepoStub{}, nil, nil, nil)
	service.cfg.JWT.ExpireHour = 24
	service.cfg.JWT.AccessTokenExpireMinutes = 90

	require.Equal(t, 90*60, service.GetAccessTokenExpiresIn())
}

func TestAuthService_GenerateToken_UsesExpireHourWhenMinutesZero(t *testing.T) {
	service := newAuthService(&testutil.UserRepoStub{}, nil, nil, nil)
	service.cfg.JWT.ExpireHour = 24
	service.cfg.JWT.AccessTokenExpireMinutes = 0

	user := &domain.User{
		ID:           1,
		Email:        "test@test.com",
		Role:         domain.RoleUser,
		Status:       domain.StatusActive,
		TokenVersion: 1,
	}

	token, err := service.GenerateToken(context.Background(), user)
	require.NoError(t, err)

	claims, err := service.ValidateToken(token)
	require.NoError(t, err)
	require.NotNil(t, claims)
	require.NotNil(t, claims.IssuedAt)
	require.NotNil(t, claims.ExpiresAt)

	require.WithinDuration(t, claims.IssuedAt.Time.Add(24*time.Hour), claims.ExpiresAt.Time, 2*time.Second)
}

func TestAuthService_GenerateToken_UsesMinutesWhenConfigured(t *testing.T) {
	service := newAuthService(&testutil.UserRepoStub{}, nil, nil, nil)
	service.cfg.JWT.ExpireHour = 24
	service.cfg.JWT.AccessTokenExpireMinutes = 90

	user := &domain.User{
		ID:           2,
		Email:        "test2@test.com",
		Role:         domain.RoleUser,
		Status:       domain.StatusActive,
		TokenVersion: 1,
	}

	token, err := service.GenerateToken(context.Background(), user)
	require.NoError(t, err)

	claims, err := service.ValidateToken(token)
	require.NoError(t, err)
	require.NotNil(t, claims)
	require.NotNil(t, claims.IssuedAt)
	require.NotNil(t, claims.ExpiresAt)

	require.WithinDuration(t, claims.IssuedAt.Time.Add(90*time.Minute), claims.ExpiresAt.Time, 2*time.Second)
}

func TestAuthService_Register_AssignsDefaultSubscriptions(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 42}
	assigner := &testutil.DefaultSubscriptionAssignerStub{}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled:                 "true",
		domain.SettingKeyDefaultSubscriptions:                `[{"group_id":11,"validity_days":30},{"group_id":12,"validity_days":7}]`,
		domain.SettingKeyAuthSourceDefaultEmailGrantOnSignup: "false",
	}, nil, nil)
	service.defaultSubAssigner = assigner

	_, user, err := service.Register(context.Background(), "default-sub@test.com", "password")
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Len(t, assigner.Calls, 2)
	require.Equal(t, int64(42), assigner.Calls[0].UserID)
	require.Equal(t, int64(11), assigner.Calls[0].GroupID)
	require.Equal(t, 30, assigner.Calls[0].ValidityDays)
	require.Equal(t, int64(12), assigner.Calls[1].GroupID)
	require.Equal(t, 7, assigner.Calls[1].ValidityDays)
}

func TestAuthService_Register_UsesEmailAuthSourceDefaultsWhenGrantEnabled(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 52}
	assigner := &testutil.DefaultSubscriptionAssignerStub{}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled:                 "true",
		domain.SettingKeyDefaultSubscriptions:                `[{"group_id":91,"validity_days":3}]`,
		domain.SettingKeyAuthSourceDefaultEmailBalance:       "12.5",
		domain.SettingKeyAuthSourceDefaultEmailConcurrency:   "7",
		domain.SettingKeyAuthSourceDefaultEmailSubscriptions: `[{"group_id":11,"validity_days":30}]`,
		domain.SettingKeyAuthSourceDefaultEmailGrantOnSignup: "true",
	}, nil, nil)
	service.defaultSubAssigner = assigner

	_, user, err := service.Register(context.Background(), "email-defaults@test.com", "password")
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, 12.5, user.Balance)
	require.Equal(t, 7, user.Concurrency)
	require.Len(t, assigner.Calls, 1)
	require.Equal(t, int64(11), assigner.Calls[0].GroupID)
	require.Equal(t, 30, assigner.Calls[0].ValidityDays)
}

func TestAuthService_Register_GrantOnSignupFalseFallsBackToGlobalDefaults(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 53}
	assigner := &testutil.DefaultSubscriptionAssignerStub{}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled:                 "true",
		domain.SettingKeyDefaultSubscriptions:                `[{"group_id":31,"validity_days":5}]`,
		domain.SettingKeyAuthSourceDefaultEmailBalance:       "99",
		domain.SettingKeyAuthSourceDefaultEmailConcurrency:   "88",
		domain.SettingKeyAuthSourceDefaultEmailSubscriptions: `[{"group_id":32,"validity_days":9}]`,
		domain.SettingKeyAuthSourceDefaultEmailGrantOnSignup: "false",
	}, nil, nil)
	service.defaultSubAssigner = assigner

	_, user, err := service.Register(context.Background(), "email-global@test.com", "password")
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, 3.5, user.Balance)
	require.Equal(t, 2, user.Concurrency)
	require.Len(t, assigner.Calls, 1)
	require.Equal(t, int64(31), assigner.Calls[0].GroupID)
	require.Equal(t, 5, assigner.Calls[0].ValidityDays)
}

func TestAuthService_Register_GrantOnSignupMergesSourceOverridesWithGlobalDefaults(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 54}
	assigner := &testutil.DefaultSubscriptionAssignerStub{}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled:                 "true",
		domain.SettingKeyDefaultSubscriptions:                `[{"group_id":31,"validity_days":5}]`,
		domain.SettingKeyAuthSourceDefaultEmailBalance:       "9.5",
		domain.SettingKeyAuthSourceDefaultEmailConcurrency:   "5",
		domain.SettingKeyAuthSourceDefaultEmailSubscriptions: `[]`,
		domain.SettingKeyAuthSourceDefaultEmailGrantOnSignup: "true",
	}, nil, nil)
	service.defaultSubAssigner = assigner

	_, user, err := service.Register(context.Background(), "email-merged@test.com", "password")
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, 9.5, user.Balance)
	require.Equal(t, 5, user.Concurrency)
	require.Len(t, assigner.Calls, 1)
	require.Equal(t, int64(31), assigner.Calls[0].GroupID)
	require.Equal(t, 5, assigner.Calls[0].ValidityDays)
}

func TestAuthService_LoginOrRegisterOAuthWithTokenPair_UsesLinuxDoAuthSourceDefaultsOnSignup(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 61}
	assigner := &testutil.DefaultSubscriptionAssignerStub{}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled:                   "true",
		domain.SettingKeyDefaultSubscriptions:                  `[{"group_id":81,"validity_days":1}]`,
		domain.SettingKeyAuthSourceDefaultLinuxDoBalance:       "21.75",
		domain.SettingKeyAuthSourceDefaultLinuxDoConcurrency:   "9",
		domain.SettingKeyAuthSourceDefaultLinuxDoSubscriptions: `[{"group_id":22,"validity_days":14}]`,
		domain.SettingKeyAuthSourceDefaultLinuxDoGrantOnSignup: "true",
	}, nil, nil)
	service.defaultSubAssigner = assigner
	service.refreshTokenCache = &refreshTokenCacheStub{}

	tokenPair, user, err := service.LoginOrRegisterOAuthWithTokenPair(context.Background(), "linuxdo-123@linuxdo-connect.invalid", "linuxdo_user", "", "", "linuxdo")
	require.NoError(t, err)
	require.NotNil(t, tokenPair)
	require.NotNil(t, user)
	require.Equal(t, int64(61), user.ID)
	require.Equal(t, 21.75, user.Balance)
	require.Equal(t, 9, user.Concurrency)
	require.Len(t, repo.Created, 1)
	require.Len(t, assigner.Calls, 1)
	require.Equal(t, int64(22), assigner.Calls[0].GroupID)
	require.Equal(t, 14, assigner.Calls[0].ValidityDays)
}

func TestAuthService_LoginOrRegisterOAuthWithTokenPair_ExistingUserDoesNotGrantAgain(t *testing.T) {
	existing := &domain.User{
		ID:           88,
		Email:        "linuxdo-123@linuxdo-connect.invalid",
		Username:     "existing-linuxdo",
		Role:         domain.RoleUser,
		Status:       domain.StatusActive,
		Balance:      4,
		Concurrency:  1,
		TokenVersion: 2,
	}
	repo := &testutil.UserRepoStub{User: existing}
	assigner := &testutil.DefaultSubscriptionAssignerStub{}
	service := newAuthService(repo, map[string]string{
		domain.SettingKeyRegistrationEnabled:                   "true",
		domain.SettingKeyAuthSourceDefaultLinuxDoBalance:       "21.75",
		domain.SettingKeyAuthSourceDefaultLinuxDoConcurrency:   "9",
		domain.SettingKeyAuthSourceDefaultLinuxDoSubscriptions: `[{"group_id":22,"validity_days":14}]`,
		domain.SettingKeyAuthSourceDefaultLinuxDoGrantOnSignup: "true",
	}, nil, nil)
	service.defaultSubAssigner = assigner
	service.refreshTokenCache = &refreshTokenCacheStub{}

	tokenPair, user, err := service.LoginOrRegisterOAuthWithTokenPair(context.Background(), existing.Email, "linuxdo_user", "", "", "linuxdo")
	require.NoError(t, err)
	require.NotNil(t, tokenPair)
	require.Equal(t, existing.ID, user.ID)
	require.Equal(t, 4.0, user.Balance)
	require.Equal(t, 1, user.Concurrency)
	require.Empty(t, repo.Created)
	require.Empty(t, assigner.Calls)
}

// newAuthServiceWithDingTalkCfg 构建一个含完整 DingTalk config 的 AuthService，
// 用于测试 canBypassRegistrationDisabledForOAuth。
func newAuthServiceWithDingTalkCfg(settings map[string]string, dtCfg config.DingTalkConnectConfig) *AuthService {
	cfg := &config.Config{
		JWT:      config.JWTConfig{Secret: "test-secret", ExpireHour: 1},
		Default:  config.DefaultConfig{UserBalance: 3.5, UserConcurrency: 2},
		DingTalk: dtCfg,
	}
	settingService := appsettings.NewSettingService(&testutil.SettingRepoStub{Values: settings}, cfg)
	return NewAuthService(nil, nil, nil, nil, cfg, settingService, nil, nil, nil, nil, nil, nil, nil)
}

// minDingTalkURLs 返回一个包含必填字段的基础 DingTalkConnectConfig（不设 Enabled/BypassRegistration/Policy）。
func minDingTalkURLs() config.DingTalkConnectConfig {
	return config.DingTalkConnectConfig{
		ClientID:            "test-client",
		ClientSecret:        "test-secret",
		AuthorizeURL:        "https://example.com/oauth2/auth",
		TokenURL:            "https://example.com/oauth2/token",
		UserInfoURL:         "https://example.com/oauth2/userinfo",
		RedirectURL:         "https://example.com/callback",
		FrontendRedirectURL: "https://example.com/auth/callback",
		DingTalkAppKind:     "internal_app",
		AppType:             "internal",
	}
}

func TestCanBypassRegistrationDisabledForOAuth(t *testing.T) {
	cases := []struct {
		name         string
		signupSource string
		settings     map[string]string
		dtCfg        config.DingTalkConnectConfig
		want         bool
	}{
		{
			name:         "non-dingtalk source → false",
			signupSource: "linuxdo",
			settings:     map[string]string{},
			dtCfg:        minDingTalkURLs(),
			want:         false,
		},
		{
			name:         "dingtalk but cfg.Enabled=false → false",
			signupSource: "dingtalk",
			settings: map[string]string{
				domain.SettingKeyDingTalkConnectEnabled:               "false",
				domain.SettingKeyDingTalkConnectBypassRegistration:    "true",
				domain.SettingKeyDingTalkConnectCorpRestrictionPolicy: "internal_only",
			},
			dtCfg: minDingTalkURLs(),
			want:  false,
		},
		{
			name:         "dingtalk enabled but BypassRegistration=false → false",
			signupSource: "dingtalk",
			settings: map[string]string{
				domain.SettingKeyDingTalkConnectEnabled:               "true",
				domain.SettingKeyDingTalkConnectBypassRegistration:    "false",
				domain.SettingKeyDingTalkConnectCorpRestrictionPolicy: "internal_only",
			},
			dtCfg: minDingTalkURLs(),
			want:  false,
		},
		{
			name:         "dingtalk enabled + bypass=true but policy=none → false",
			signupSource: "dingtalk",
			settings: map[string]string{
				domain.SettingKeyDingTalkConnectEnabled:               "true",
				domain.SettingKeyDingTalkConnectBypassRegistration:    "true",
				domain.SettingKeyDingTalkConnectCorpRestrictionPolicy: "none",
			},
			dtCfg: minDingTalkURLs(),
			want:  false,
		},
		{
			name:         "dingtalk enabled + bypass=true + policy=internal_only → true",
			signupSource: "dingtalk",
			settings: map[string]string{
				domain.SettingKeyDingTalkConnectEnabled:               "true",
				domain.SettingKeyDingTalkConnectBypassRegistration:    "true",
				domain.SettingKeyDingTalkConnectCorpRestrictionPolicy: "internal_only",
			},
			dtCfg: minDingTalkURLs(),
			want:  true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := newAuthServiceWithDingTalkCfg(tc.settings, tc.dtCfg)
			got := svc.canBypassRegistrationDisabledForOAuth(context.Background(), tc.signupSource)
			require.Equal(t, tc.want, got)
		})
	}
}

func (s *emailCacheStub) VerifyVerificationCode(ctx context.Context, email, code string, maxAttempts int) error {
	data, err := s.GetVerificationCode(ctx, email)
	if err != nil || data == nil {
		return appnotification.ErrInvalidVerifyCode
	}
	if data.Attempts >= maxAttempts {
		return appnotification.ErrVerifyCodeMaxAttempts
	}
	if data.Code != code {
		data.Attempts++
		if data.Attempts >= maxAttempts {
			return appnotification.ErrVerifyCodeMaxAttempts
		}
		return appnotification.ErrInvalidVerifyCode
	}
	return s.DeleteVerificationCode(ctx, email)
}

func (s *emailCacheStub) VerifyNotifyVerificationCode(ctx context.Context, email, code string, maxAttempts int) error {
	data, err := s.GetNotifyVerifyCode(ctx, email)
	if err != nil || data == nil {
		return appnotification.ErrInvalidVerifyCode
	}
	if data.Attempts >= maxAttempts {
		return appnotification.ErrVerifyCodeMaxAttempts
	}
	if data.Code != code {
		data.Attempts++
		if data.Attempts >= maxAttempts {
			return appnotification.ErrVerifyCodeMaxAttempts
		}
		return appnotification.ErrInvalidVerifyCode
	}
	return s.DeleteNotifyVerifyCode(ctx, email)
}

func (s *emailCacheStub) ConsumePasswordResetToken(context.Context, string, string, string) (bool, error) {
	return false, nil
}
