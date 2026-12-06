package service

import (
	"context"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/stretchr/testify/require"
)

func TestOAuth401CleanupSettingsDefaultOffAndRoundTrip(t *testing.T) {
	repo := &inspectionSettingRepoStub{values: map[string]string{}}
	svc := appsettings.NewSettingService(repo, nil)

	settings, err := svc.GetOAuth401CleanupSettings(context.Background())
	require.NoError(t, err)
	require.False(t, settings.Enabled)

	require.NoError(t, svc.SetOAuth401CleanupSettings(context.Background(), &OAuth401CleanupSettings{Enabled: true}))
	settings, err = svc.GetOAuth401CleanupSettings(context.Background())
	require.NoError(t, err)
	require.True(t, settings.Enabled)
}

func TestOAuth401CleanupSettingsMalformedValueFailsClosed(t *testing.T) {
	repo := &inspectionSettingRepoStub{values: map[string]string{SettingKeyOAuth401CleanupSettings: "{"}}
	svc := appsettings.NewSettingService(repo, nil)

	settings, err := svc.GetOAuth401CleanupSettings(context.Background())
	require.NoError(t, err)
	require.False(t, settings.Enabled)
}
