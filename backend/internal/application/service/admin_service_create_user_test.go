//go:build unit

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestAdminService_CreateUser_Success(t *testing.T) {
	repo := &userRepoStub{nextID: 10}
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
	require.Equal(t, RoleUser, user.Role)
	require.Equal(t, StatusActive, user.Status)
	require.Equal(t, RequestSchedulingTierNormal, user.SchedulingTier)
	require.True(t, user.CheckPassword(input.Password))
	require.Len(t, repo.created, 1)
	require.Equal(t, user, repo.created[0])
}

func TestAdminService_CreateUser_AcceptsExplicitPriorityTier(t *testing.T) {
	repo := &userRepoStub{nextID: 13}
	svc := &adminServiceImpl{userRepo: repo}
	tier := RequestSchedulingTierPriority

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:          "priority@test.com",
		Password:       "strong-pass",
		SchedulingTier: &tier,
	})

	require.NoError(t, err)
	require.Equal(t, RequestSchedulingTierPriority, user.SchedulingTier)
}

func TestAdminService_CreateUser_UsesDefaultBalanceWhenBalanceOmitted(t *testing.T) {
	repo := &userRepoStub{nextID: 11}
	cfg := &config.Config{
		Default: config.DefaultConfig{
			UserBalance: 0,
		},
	}
	settingService := NewSettingService(&settingRepoStub{values: map[string]string{
		SettingKeyDefaultBalance: "0.02",
	}}, cfg)
	svc := &adminServiceImpl{userRepo: repo, settingService: settingService}

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:    "default-balance@test.com",
		Password: "strong-pass",
	})

	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, 0.02, user.Balance)
	require.Len(t, repo.created, 1)
	require.Equal(t, 0.02, repo.created[0].Balance)
}

func TestAdminService_CreateUser_ExplicitZeroBalanceOverridesDefault(t *testing.T) {
	repo := &userRepoStub{nextID: 12}
	cfg := &config.Config{
		Default: config.DefaultConfig{
			UserBalance: 0,
		},
	}
	settingService := NewSettingService(&settingRepoStub{values: map[string]string{
		SettingKeyDefaultBalance: "0.02",
	}}, cfg)
	svc := &adminServiceImpl{userRepo: repo, settingService: settingService}
	balance := 0.0

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:    "zero-balance@test.com",
		Password: "strong-pass",
		Balance:  &balance,
	})

	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, 0.0, user.Balance)
	require.Len(t, repo.created, 1)
	require.Equal(t, 0.0, repo.created[0].Balance)
}

func TestAdminService_CreateUser_EmailExists(t *testing.T) {
	repo := &userRepoStub{createErr: ErrEmailExists}
	svc := &adminServiceImpl{userRepo: repo}

	_, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:    "dup@test.com",
		Password: "password",
	})
	require.ErrorIs(t, err, ErrEmailExists)
	require.Empty(t, repo.created)
}

func TestAdminService_CreateUser_CreateError(t *testing.T) {
	createErr := errors.New("db down")
	repo := &userRepoStub{createErr: createErr}
	svc := &adminServiceImpl{userRepo: repo}

	_, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:    "user@test.com",
		Password: "password",
	})
	require.ErrorIs(t, err, createErr)
	require.Empty(t, repo.created)
}

func TestAdminService_CreateUser_AssignsDefaultSubscriptions(t *testing.T) {
	repo := &userRepoStub{nextID: 21}
	assigner := &defaultSubscriptionAssignerStub{}
	cfg := &config.Config{
		Default: config.DefaultConfig{
			UserBalance:     0,
			UserConcurrency: 1,
		},
	}
	settingService := NewSettingService(&settingRepoStub{values: map[string]string{
		SettingKeyDefaultSubscriptions: `[{"group_id":5,"validity_days":30}]`,
	}}, cfg)
	svc := &adminServiceImpl{
		userRepo:           repo,
		settingService:     settingService,
		defaultSubAssigner: assigner,
	}

	_, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Email:    "new-user@test.com",
		Password: "password",
	})
	require.NoError(t, err)
	require.Len(t, assigner.calls, 1)
	require.Equal(t, int64(21), assigner.calls[0].UserID)
	require.Equal(t, int64(5), assigner.calls[0].GroupID)
	require.Equal(t, 30, assigner.calls[0].ValidityDays)
}

func newAdminCreateUserQuotaService(t *testing.T, users *userRepoStub, quotas UserPlatformQuotaRepository, settings map[string]string) *adminServiceImpl {
	t.Helper()
	return &adminServiceImpl{
		userRepo:              users,
		settingService:        NewSettingService(&settingRepoStub{values: settings}, &config.Config{}),
		userPlatformQuotaRepo: quotas,
	}
}

func TestAdminService_CreateUser_DefaultPlatformQuotasOffByDefault(t *testing.T) {
	quotas := &userPlatformQuotaRepoStub{}
	svc := newAdminCreateUserQuotaService(t, &userRepoStub{nextID: 39}, quotas, map[string]string{
		SettingKeyDefaultPlatformQuotas: `{"openai":{"daily":100}}`,
	})

	_, err := svc.CreateUser(context.Background(), &CreateUserInput{Email: "off@example.test", Password: "strong-pass"})

	require.NoError(t, err)
	require.Empty(t, quotas.bulkInsertCalls, "without the explicit switch defaults stay signup-only")
}

func TestAdminService_CreateUser_SnapshotsDefaultPlatformQuotasWhenEnabled(t *testing.T) {
	users := &userRepoStub{nextID: 40}
	quotas := &userPlatformQuotaRepoStub{}
	svc := newAdminCreateUserQuotaService(t, users, quotas, map[string]string{
		SettingKeyDefaultPlatformQuotasApplyToAdminCreated: "true",
		SettingKeyDefaultPlatformQuotas: `{
			"openai": {"daily": 100, "weekly": 700, "monthly": 3000},
			"anthropic": {"daily": 100},
			"grok": {"daily": 0},
			"cline": {},
			"deepseek": null
		}`,
		SettingKeyAuthSourceDefaultEmailGrantOnSignup: "true",
		SettingKeyAuthSourcePlatformQuotas("email"):   `{"openai":{"daily":3}}`,
	})

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{Email: "quota-defaults@example.test", Password: "strong-pass"})

	require.NoError(t, err)
	require.Len(t, quotas.bulkInsertCalls, 1)
	records := make(map[string]UserPlatformQuotaRecord)
	for _, record := range quotas.bulkInsertCalls[0] {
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
	quotas := &userPlatformQuotaRepoStub{}
	svc := newAdminCreateUserQuotaService(t, &userRepoStub{nextID: 42}, quotas, map[string]string{
		SettingKeyDefaultPlatformQuotasApplyToAdminCreated: "true",
		SettingKeyDefaultPlatformQuotas:                    `{"openai":{"daily":100}}`,
	})

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{Email: "admin@example.test", Password: "strong-pass", Role: RoleAdmin})

	require.NoError(t, err)
	require.Equal(t, RoleAdmin, user.Role)
	require.Empty(t, quotas.bulkInsertCalls)
}

func TestAdminService_CreateUser_QuotaWriteFailureDoesNotFailCreation(t *testing.T) {
	users := &userRepoStub{nextID: 43}
	quotas := &userPlatformQuotaRepoStub{bulkInsertErr: errors.New("quota insert failed")}
	svc := newAdminCreateUserQuotaService(t, users, quotas, map[string]string{
		SettingKeyDefaultPlatformQuotasApplyToAdminCreated: "true",
		SettingKeyDefaultPlatformQuotas:                    `{"openai":{"daily":100}}`,
	})

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{Email: "quota-failure@example.test", Password: "strong-pass"})

	require.NoError(t, err)
	require.Equal(t, int64(43), user.ID)
	require.Len(t, quotas.bulkInsertCalls, 1)
}
