//go:build unit

package service

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestGetRateLimit429CooldownSettings_DefaultsWhenNotSet(t *testing.T) {
	repo := testutil.NewSettingRepositoryStub()
	svc := appsettings.NewSettingService(repo, &config.Config{})

	settings, err := svc.GetRateLimit429CooldownSettings(context.Background())
	require.NoError(t, err)
	require.True(t, settings.Enabled)
	require.Equal(t, 5, settings.CooldownSeconds)
	require.False(t, settings.AutoDisableEnabled)
	require.Equal(t, 3, settings.AutoDisableThreshold)
	require.False(t, settings.AutoDisableQuotaCheckEnabled)
	require.False(t, settings.AutoEnableAfterQuotaResetEnabled)
	require.False(t, settings.AutoEnableWhenQuotaAvailableEnabled)
}

func TestGetRateLimit429CooldownSettings_ReadsFromDB(t *testing.T) {
	repo := testutil.NewSettingRepositoryStub()
	data, _ := json.Marshal(RateLimit429CooldownSettings{
		Enabled:                             false,
		CooldownSeconds:                     12,
		AutoDisableEnabled:                  true,
		AutoDisableThreshold:                7,
		AutoDisableQuotaCheckEnabled:        true,
		AutoEnableAfterQuotaResetEnabled:    true,
		AutoEnableWhenQuotaAvailableEnabled: true,
	})
	repo.Data[SettingKeyRateLimit429CooldownSettings] = string(data)
	svc := appsettings.NewSettingService(repo, &config.Config{})

	settings, err := svc.GetRateLimit429CooldownSettings(context.Background())
	require.NoError(t, err)
	require.False(t, settings.Enabled)
	require.Equal(t, 12, settings.CooldownSeconds)
	require.True(t, settings.AutoDisableEnabled)
	require.Equal(t, 7, settings.AutoDisableThreshold)
	require.True(t, settings.AutoDisableQuotaCheckEnabled)
	require.True(t, settings.AutoEnableAfterQuotaResetEnabled)
	require.True(t, settings.AutoEnableWhenQuotaAvailableEnabled)
}

func TestGetRateLimit429CooldownSettings_LegacyJSONKeepsCircuitBreakerDisabled(t *testing.T) {
	repo := testutil.NewSettingRepositoryStub()
	repo.Data[SettingKeyRateLimit429CooldownSettings] = `{"enabled":true,"cooldown_seconds":8}`
	svc := appsettings.NewSettingService(repo, &config.Config{})

	settings, err := svc.GetRateLimit429CooldownSettings(context.Background())

	require.NoError(t, err)
	require.True(t, settings.Enabled)
	require.Equal(t, 8, settings.CooldownSeconds)
	require.False(t, settings.AutoDisableEnabled)
	require.Equal(t, 3, settings.AutoDisableThreshold)
	require.False(t, settings.AutoDisableQuotaCheckEnabled)
	require.False(t, settings.AutoEnableAfterQuotaResetEnabled)
	require.False(t, settings.AutoEnableWhenQuotaAvailableEnabled)
}

func TestSetRateLimit429CooldownSettings_EnabledRejectsOutOfRange(t *testing.T) {
	svc := appsettings.NewSettingService(testutil.NewSettingRepositoryStub(), &config.Config{})

	for _, seconds := range []int{0, -1, 7201, 99999} {
		err := svc.SetRateLimit429CooldownSettings(context.Background(), &RateLimit429CooldownSettings{
			Enabled: true, CooldownSeconds: seconds,
		})
		require.Error(t, err, "should reject enabled=true + cooldown_seconds=%d", seconds)
		require.Contains(t, err.Error(), "cooldown_seconds must be between 1-7200")
	}
}

func TestHandle429_FallbackUsesDBSeconds(t *testing.T) {
	accountRepo := &testutil.RateLimit429AccountRepoStub{}
	settingRepo := testutil.NewSettingRepositoryStub()
	data, _ := json.Marshal(RateLimit429CooldownSettings{Enabled: true, CooldownSeconds: 12})
	settingRepo.Data[SettingKeyRateLimit429CooldownSettings] = string(data)

	settingSvc := appsettings.NewSettingService(settingRepo, &config.Config{})
	svc := appscheduler.NewRateLimitService(accountRepo, nil, &config.Config{}, nil, nil)
	svc.SetSettingService(settingSvc)

	account := &Account{ID: 42, Platform: PlatformOpenAI, Type: AccountTypeOAuth}
	before := time.Now()
	svc.Handle429(context.Background(), account, http.Header{}, []byte(`{"error":{"type":"rate_limit_error","message":"slow down"}}`), "")
	after := time.Now()

	require.Equal(t, 1, accountRepo.RateLimitCalls)
	require.Equal(t, int64(42), accountRepo.LastRateLimitID)
	require.True(t, !accountRepo.LastRateLimitReset.Before(before.Add(12*time.Second)) && !accountRepo.LastRateLimitReset.After(after.Add(12*time.Second)))
}

func TestHandle429_FallbackDisabledSkipsLocalMark(t *testing.T) {
	accountRepo := &testutil.RateLimit429AccountRepoStub{}
	settingRepo := testutil.NewSettingRepositoryStub()
	data, _ := json.Marshal(RateLimit429CooldownSettings{Enabled: false, CooldownSeconds: 12})
	settingRepo.Data[SettingKeyRateLimit429CooldownSettings] = string(data)

	settingSvc := appsettings.NewSettingService(settingRepo, &config.Config{})
	svc := appscheduler.NewRateLimitService(accountRepo, nil, &config.Config{}, nil, nil)
	svc.SetSettingService(settingSvc)

	account := &Account{ID: 43, Platform: PlatformOpenAI, Type: AccountTypeOAuth}
	svc.Handle429(context.Background(), account, http.Header{}, []byte(`{"error":{"type":"rate_limit_error","message":"slow down"}}`), "")

	require.Zero(t, accountRepo.RateLimitCalls)
}

// Anthropic 无 reset 头的 429（如 Extra usage required）也应走兜底冷却，
// 否则账号永不冷却，调度器会让每个请求反复撞同一批 429 账号（旋转木马）。
func TestHandle429_AnthropicNoResetTimeUsesFallbackCooldown(t *testing.T) {
	accountRepo := &testutil.RateLimit429AccountRepoStub{}
	settingRepo := testutil.NewSettingRepositoryStub()
	data, _ := json.Marshal(RateLimit429CooldownSettings{Enabled: true, CooldownSeconds: 12})
	settingRepo.Data[SettingKeyRateLimit429CooldownSettings] = string(data)

	settingSvc := appsettings.NewSettingService(settingRepo, &config.Config{})
	svc := appscheduler.NewRateLimitService(accountRepo, nil, &config.Config{}, nil, nil)
	svc.SetSettingService(settingSvc)

	account := &Account{ID: 45, Platform: PlatformAnthropic, Type: AccountTypeOAuth}
	before := time.Now()
	svc.Handle429(context.Background(), account, http.Header{}, []byte(`{"error":{"type":"rate_limit_error","message":"Extra usage required"}}`), "")
	after := time.Now()

	require.Equal(t, 1, accountRepo.RateLimitCalls)
	require.Equal(t, int64(45), accountRepo.LastRateLimitID)
	require.True(t, !accountRepo.LastRateLimitReset.Before(before.Add(12*time.Second)) && !accountRepo.LastRateLimitReset.After(after.Add(12*time.Second)))
}

// 管理端关闭兜底冷却时，Anthropic 无 reset 头的 429 保持旧行为：不标记账号。
func TestHandle429_AnthropicNoResetTimeFallbackDisabledSkipsMark(t *testing.T) {
	accountRepo := &testutil.RateLimit429AccountRepoStub{}
	settingRepo := testutil.NewSettingRepositoryStub()
	data, _ := json.Marshal(RateLimit429CooldownSettings{Enabled: false, CooldownSeconds: 12})
	settingRepo.Data[SettingKeyRateLimit429CooldownSettings] = string(data)

	settingSvc := appsettings.NewSettingService(settingRepo, &config.Config{})
	svc := appscheduler.NewRateLimitService(accountRepo, nil, &config.Config{}, nil, nil)
	svc.SetSettingService(settingSvc)

	account := &Account{ID: 46, Platform: PlatformAnthropic, Type: AccountTypeOAuth}
	svc.Handle429(context.Background(), account, http.Header{}, []byte(`{"error":{"type":"rate_limit_error","message":"Extra usage required"}}`), "")

	require.Zero(t, accountRepo.RateLimitCalls)
}

func TestHandle429_FallbackUsesDefaultSecondsWhenSettingServiceMissing(t *testing.T) {
	accountRepo := &testutil.RateLimit429AccountRepoStub{}
	cfg := &config.Config{}
	svc := appscheduler.NewRateLimitService(accountRepo, nil, cfg, nil, nil)

	account := &Account{ID: 44, Platform: PlatformGemini, Type: AccountTypeAPIKey}
	before := time.Now()
	svc.Handle429(context.Background(), account, http.Header{}, []byte(`{"error":{"message":"slow down"}}`), "")
	after := time.Now()

	require.Equal(t, 1, accountRepo.RateLimitCalls)
	require.Equal(t, int64(44), accountRepo.LastRateLimitID)
	require.True(t, !accountRepo.LastRateLimitReset.Before(before.Add(5*time.Second)) && !accountRepo.LastRateLimitReset.After(after.Add(5*time.Second)))
}
