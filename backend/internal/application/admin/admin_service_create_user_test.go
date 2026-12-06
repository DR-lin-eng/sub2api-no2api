//go:build unit

package admin

import (
	"context"
	"errors"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestAdminService_CreateUser_Success(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 10}
	svc := &adminServiceImpl{userRepo: repo}
	balance := 12.5

	input := &CreateUserInput{
		Email:         "user@test.com",
		Password:      "strong-pass",
		Username:      "tester",
		Notes:         "note",
		Balance:       &balance,
		Concurrency:   7,
		AllowedGroups: []int64{3, 5},
	}

	user, err := svc.CreateUser(context.Background(), input)
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, int64(10), user.ID)
	require.Equal(t, input.Email, user.Email)
	require.Equal(t, input.Username, user.Username)
	require.Equal(t, input.Notes, user.Notes)
	require.Equal(t, balance, user.Balance)
	require.Equal(t, input.Concurrency, user.Concurrency)
	require.Equal(t, input.AllowedGroups, user.AllowedGroups)
	require.Equal(t, domain.RoleUser, user.Role)
	require.Equal(t, domain.StatusActive, user.Status)
	require.Equal(t, domain.RequestSchedulingTierNormal, user.SchedulingTier)
	require.True(t, user.CheckPassword(input.Password))
	require.Len(t, repo.Created, 1)
	require.Equal(t, user, repo.Created[0])
}

func TestAdminService_CreateUser_AcceptsExplicitPriorityTier(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 13}
	svc := &adminServiceImpl{userRepo: repo}
	tier := domain.RequestSchedulingTierPriority

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:          "priority@test.com",
		Password:       "strong-pass",
		SchedulingTier: &tier,
	})

	require.NoError(t, err)
	require.Equal(t, domain.RequestSchedulingTierPriority, user.SchedulingTier)
}

func TestAdminService_CreateUser_UsesDefaultBalanceWhenBalanceOmitted(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 11}
	cfg := &config.Config{
		Default: config.DefaultConfig{
			UserBalance: 0,
		},
	}
	settingService := appsettings.NewSettingService(&testutil.SettingRepoStub{Values: map[string]string{
		domain.SettingKeyDefaultBalance: "0.02",
	}}, cfg)
	svc := &adminServiceImpl{userRepo: repo, settingService: nilcontract.Normalize[AdminSettings](settingService)}

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:    "default-balance@test.com",
		Password: "strong-pass",
	})

	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, 0.02, user.Balance)
	require.Len(t, repo.Created, 1)
	require.Equal(t, 0.02, repo.Created[0].Balance)
}

func TestAdminService_CreateUser_ExplicitZeroBalanceOverridesDefault(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 12}
	cfg := &config.Config{
		Default: config.DefaultConfig{
			UserBalance: 0,
		},
	}
	settingService := appsettings.NewSettingService(&testutil.SettingRepoStub{Values: map[string]string{
		domain.SettingKeyDefaultBalance: "0.02",
	}}, cfg)
	svc := &adminServiceImpl{userRepo: repo, settingService: nilcontract.Normalize[AdminSettings](settingService)}
	balance := 0.0

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:    "zero-balance@test.com",
		Password: "strong-pass",
		Balance:  &balance,
	})

	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, 0.0, user.Balance)
	require.Len(t, repo.Created, 1)
	require.Equal(t, 0.0, repo.Created[0].Balance)
}

func TestAdminService_CreateUser_EmailExists(t *testing.T) {
	repo := &testutil.UserRepoStub{CreateErr: identity.ErrEmailExists}
	svc := &adminServiceImpl{userRepo: repo}

	_, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:    "dup@test.com",
		Password: "password",
	})
	require.ErrorIs(t, err, identity.ErrEmailExists)
	require.Empty(t, repo.Created)
}

func TestAdminService_CreateUser_CreateError(t *testing.T) {
	createErr := errors.New("db down")
	repo := &testutil.UserRepoStub{CreateErr: createErr}
	svc := &adminServiceImpl{userRepo: repo}

	_, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:    "user@test.com",
		Password: "password",
	})
	require.ErrorIs(t, err, createErr)
	require.Empty(t, repo.Created)
}

func TestAdminService_CreateUser_AssignsDefaultSubscriptions(t *testing.T) {
	repo := &testutil.UserRepoStub{NextID: 21}
	assigner := &testutil.DefaultSubscriptionAssignerStub{}
	cfg := &config.Config{
		Default: config.DefaultConfig{
			UserBalance:     0,
			UserConcurrency: 1,
		},
	}
	settingService := appsettings.NewSettingService(&testutil.SettingRepoStub{Values: map[string]string{
		domain.SettingKeyDefaultSubscriptions: `[{"group_id":5,"validity_days":30}]`,
	}}, cfg)
	svc := &adminServiceImpl{
		userRepo:           repo,
		settingService:     nilcontract.Normalize[AdminSettings](settingService),
		defaultSubAssigner: assigner,
	}

	_, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:    "new-user@test.com",
		Password: "password",
	})
	require.NoError(t, err)
	require.Len(t, assigner.Calls, 1)
	require.Equal(t, int64(21), assigner.Calls[0].UserID)
	require.Equal(t, int64(5), assigner.Calls[0].GroupID)
	require.Equal(t, 30, assigner.Calls[0].ValidityDays)
}

func newAdminCreateUserQuotaService(t *testing.T, users *testutil.UserRepoStub, quotas ports.UserPlatformQuotaRepository, settings map[string]string) *adminServiceImpl {
	t.Helper()
	return &adminServiceImpl{
		userRepo:              users,
		settingService:        nilcontract.Normalize[AdminSettings](appsettings.NewSettingService(&testutil.SettingRepoStub{Values: settings}, &config.Config{})),
		userPlatformQuotaRepo: quotas,
	}
}

func TestAdminService_CreateUser_DefaultPlatformQuotasOffByDefault(t *testing.T) {
	quotas := &testutil.UserPlatformQuotaRepoStub{}
	svc := newAdminCreateUserQuotaService(t, &testutil.UserRepoStub{NextID: 39}, quotas, map[string]string{
		appsettings.SettingKeyDefaultPlatformQuotas: `{"openai":{"daily":100}}`,
	})

	_, err := svc.CreateUser(context.Background(), &CreateUserInput{Email: "off@example.test", Password: "strong-pass"})

	require.NoError(t, err)
	require.Empty(t, quotas.BulkInsertCalls, "without the explicit switch defaults stay signup-only")
}

func TestAdminService_CreateUser_SnapshotsDefaultPlatformQuotasWhenEnabled(t *testing.T) {
	users := &testutil.UserRepoStub{NextID: 40}
	quotas := &testutil.UserPlatformQuotaRepoStub{}
	svc := newAdminCreateUserQuotaService(t, users, quotas, map[string]string{
		appsettings.SettingKeyDefaultPlatformQuotasApplyToAdminCreated: "true",
		appsettings.SettingKeyDefaultPlatformQuotas: `{
			"openai": {"daily": 100, "weekly": 700, "monthly": 3000},
			"anthropic": {"daily": 100},
			"grok": {"daily": 0},
			"cline": {},
			"deepseek": null
		}`,
		domain.SettingKeyAuthSourceDefaultEmailGrantOnSignup:    "true",
		appsettings.SettingKeyAuthSourcePlatformQuotas("email"): `{"openai":{"daily":3}}`,
	})

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{Email: "quota-defaults@example.test", Password: "strong-pass"})

	require.NoError(t, err)
	require.Len(t, quotas.BulkInsertCalls, 1)
	records := make(map[string]domain.UserPlatformQuotaRecord)
	for _, record := range quotas.BulkInsertCalls[0] {
		require.Equal(t, user.ID, record.UserID)
		records[record.Platform] = record
	}
	require.Len(t, records, 3, "unconfigured platforms must not receive quota rows")
	require.Equal(t, 100.0, *records["openai"].DailyLimitUSD, "admin creation uses system defaults, not email signup overrides")
	require.Equal(t, 700.0, *records["openai"].WeeklyLimitUSD)
	require.Equal(t, 3000.0, *records["openai"].MonthlyLimitUSD)
	require.NotNil(t, records["grok"].DailyLimitUSD, "zero is an explicit limit")
	require.Zero(t, *records["grok"].DailyLimitUSD)
	require.Nil(t, records["anthropic"].WeeklyLimitUSD)
}

func TestAdminService_CreateUser_AdminRoleSkipsDefaultPlatformQuotas(t *testing.T) {
	quotas := &testutil.UserPlatformQuotaRepoStub{}
	svc := newAdminCreateUserQuotaService(t, &testutil.UserRepoStub{NextID: 42}, quotas, map[string]string{
		appsettings.SettingKeyDefaultPlatformQuotasApplyToAdminCreated: "true",
		appsettings.SettingKeyDefaultPlatformQuotas:                    `{"openai":{"daily":100}}`,
	})

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{Email: "admin@example.test", Password: "strong-pass", Role: domain.RoleAdmin})

	require.NoError(t, err)
	require.Equal(t, domain.RoleAdmin, user.Role)
	require.Empty(t, quotas.BulkInsertCalls)
}

func TestAdminService_CreateUser_QuotaWriteFailureDoesNotFailCreation(t *testing.T) {
	users := &testutil.UserRepoStub{NextID: 43}
	quotas := &testutil.UserPlatformQuotaRepoStub{BulkInsertErr: errors.New("quota insert failed")}
	svc := newAdminCreateUserQuotaService(t, users, quotas, map[string]string{
		appsettings.SettingKeyDefaultPlatformQuotasApplyToAdminCreated: "true",
		appsettings.SettingKeyDefaultPlatformQuotas:                    `{"openai":{"daily":100}}`,
	})

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{Email: "quota-failure@example.test", Password: "strong-pass"})

	require.NoError(t, err)
	require.Equal(t, int64(43), user.ID)
	require.Len(t, quotas.BulkInsertCalls, 1)
}
