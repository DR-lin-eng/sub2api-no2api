//go:build unit

package settings

import (
	"context"
	"testing"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestSettingService_SubscriptionsEnabledDefaultAndToggle(t *testing.T) {
	defaultSvc := NewSettingService(&settingPublicRepoStub{values: map[string]string{}}, &config.Config{})

	// Default is opt-out (enabled)
	pubDefault, err := defaultSvc.GetPublicSettings(context.Background())
	require.NoError(t, err)
	require.True(t, pubDefault.SubscriptionsEnabled)

	injDefault, err := defaultSvc.GetPublicSettingsForInjection(context.Background())
	require.NoError(t, err)
	payloadDefault, ok := injDefault.(*PublicSettingsInjectionPayload)
	require.True(t, ok)
	require.True(t, payloadDefault.SubscriptionsEnabled)

	// Explicitly turning off persists "false"
	updateRepo := &settingUpdateRepoStub{}
	require.NoError(t, NewSettingService(updateRepo, &config.Config{}).UpdateSettings(
		context.Background(),
		&SystemSettings{SubscriptionsEnabled: false},
	))
	require.Equal(t, "false", updateRepo.updates[domain.SettingKeySubscriptionsEnabled])

	// Reading persisted "false" propagates to public and SSR injection settings
	disabledSvc := NewSettingService(&settingPublicRepoStub{values: map[string]string{
		domain.SettingKeySubscriptionsEnabled: "false",
	}}, &config.Config{})
	pubDisabled, err := disabledSvc.GetPublicSettings(context.Background())
	require.NoError(t, err)
	require.False(t, pubDisabled.SubscriptionsEnabled)

	injDisabled, err := disabledSvc.GetPublicSettingsForInjection(context.Background())
	require.NoError(t, err)
	payloadDisabled, ok := injDisabled.(*PublicSettingsInjectionPayload)
	require.True(t, ok)
	require.False(t, payloadDisabled.SubscriptionsEnabled)
}
