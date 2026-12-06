//go:build unit

package gateway

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestOpenAIImagesOAuthUnavailableCooldownSettingsDefaultAndStoredValue(t *testing.T) {
	repo := testutil.NewSettingRepositoryStub()
	svc := appsettings.NewSettingService(repo, &config.Config{})

	settings, err := svc.GetOpenAIImagesOAuthUnavailableCooldownSettings(context.Background())
	require.NoError(t, err)
	require.Equal(t, 30, settings.CooldownMinutes)

	require.NoError(t, svc.SetOpenAIImagesOAuthUnavailableCooldownSettings(context.Background(), &appsettings.OpenAIImagesOAuthUnavailableCooldownSettings{CooldownMinutes: 7}))
	settings, err = svc.GetOpenAIImagesOAuthUnavailableCooldownSettings(context.Background())
	require.NoError(t, err)
	require.Equal(t, 7, settings.CooldownMinutes)
}

func TestSetOpenAIImagesOAuthUnavailableCooldownSettingsBoundaries(t *testing.T) {
	svc := appsettings.NewSettingService(testutil.NewSettingRepositoryStub(), &config.Config{})

	for _, minutes := range []int{1, appsettings.OpenAIImagesOAuthUnavailableMaxCooldownMinutes} {
		err := svc.SetOpenAIImagesOAuthUnavailableCooldownSettings(context.Background(), &appsettings.OpenAIImagesOAuthUnavailableCooldownSettings{CooldownMinutes: minutes})
		require.NoError(t, err, "should accept cooldown_minutes=%d", minutes)
	}

	for _, minutes := range []int{0, -1, appsettings.OpenAIImagesOAuthUnavailableMaxCooldownMinutes + 1} {
		err := svc.SetOpenAIImagesOAuthUnavailableCooldownSettings(context.Background(), &appsettings.OpenAIImagesOAuthUnavailableCooldownSettings{CooldownMinutes: minutes})
		require.ErrorContains(t, err, "cooldown_minutes must be between 1-120")
	}
}

func TestOpenAIImagesOAuthUnavailableCooldownSettingsRejectsOverflowingValue(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	repo := testutil.NewSettingRepositoryStub()
	svc := appsettings.NewSettingService(repo, &config.Config{})

	err := svc.SetOpenAIImagesOAuthUnavailableCooldownSettings(context.Background(), &appsettings.OpenAIImagesOAuthUnavailableCooldownSettings{CooldownMinutes: maxInt})
	require.ErrorContains(t, err, "cooldown_minutes must be between 1-120")

	for _, minutes := range []int{appsettings.OpenAIImagesOAuthUnavailableMaxCooldownMinutes + 1, maxInt} {
		data, marshalErr := json.Marshal(appsettings.OpenAIImagesOAuthUnavailableCooldownSettings{CooldownMinutes: minutes})
		require.NoError(t, marshalErr)
		repo.Data[domain.SettingKeyOpenAIImagesOAuthUnavailableCooldownSettings] = string(data)

		settings, getErr := svc.GetOpenAIImagesOAuthUnavailableCooldownSettings(context.Background())
		require.NoError(t, getErr)
		require.Equal(t, appsettings.OpenAIImagesOAuthUnavailableDefaultCooldownMinutes, settings.CooldownMinutes)
	}
}

func TestOpenAIGatewayService_CoolOpenAIImagesOAuthToolUsesConfiguredCooldown(t *testing.T) {
	accountRepo := &testutil.ModelNotFoundAccountRepoStub{}
	settingRepo := testutil.NewSettingRepositoryStub()
	settingRepo.Data[domain.SettingKeyOpenAIImagesOAuthUnavailableCooldownSettings] = `{"cooldown_minutes":7}`
	svc := &OpenAIGatewayService{
		accountRepo:    accountRepo,
		settingService: nilcontract.Normalize[GatewaySettingsReader](appsettings.NewSettingService(settingRepo, &config.Config{})),
	}

	before := time.Now()
	svc.coolOpenAIImagesOAuthTool(context.Background(), &domain.Account{ID: 206, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth})

	require.Len(t, accountRepo.ModelRateLimitCalls, 1)
	require.WithinDuration(t, before.Add(7*time.Minute), accountRepo.ModelRateLimitCalls[0].ResetAt, time.Second)
}
