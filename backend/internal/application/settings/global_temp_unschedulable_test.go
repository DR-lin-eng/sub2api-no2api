//go:build unit

package settings

import (
	"context"
	"testing"
	"time"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestGlobalTempUnschedulableSettingsDefaultEnabled(t *testing.T) {
	svc := NewSettingService(testutil.NewSettingRepositoryStub(), &config.Config{})

	settings, err := svc.GetGlobalTempUnschedulableSettings(context.Background())
	require.NoError(t, err)
	require.True(t, settings.Enabled)
	require.True(t, svc.IsGlobalTempUnschedulableEnabled(context.Background()))
}

func TestGlobalTempUnschedulableSettingsPersistAndPublish(t *testing.T) {
	repo := testutil.NewSettingRepositoryStub()
	svc := NewSettingService(repo, &config.Config{})

	require.NoError(t, svc.SetGlobalTempUnschedulableSettings(context.Background(), &GlobalTempUnschedulableSettings{Enabled: false}))
	require.False(t, svc.IsGlobalTempUnschedulableEnabled(context.Background()))
	require.Equal(t, "false", repo.Data[domain.SettingKeyGlobalTempUnschedulableEnabled])

	reloaded := NewSettingService(repo, &config.Config{})
	require.NoError(t, reloaded.LoadGlobalTempUnschedulableSetting(context.Background()))
	require.False(t, reloaded.IsGlobalTempUnschedulableEnabled(context.Background()))
}

func TestGlobalTempUnschedulableRuntimeCacheRefreshesAcrossInstances(t *testing.T) {
	repo := testutil.NewSettingRepositoryStub()
	svc := NewSettingService(repo, &config.Config{})
	require.NoError(t, svc.LoadGlobalTempUnschedulableSetting(context.Background()))
	require.True(t, svc.IsGlobalTempUnschedulableEnabled(context.Background()))

	repo.Data[domain.SettingKeyGlobalTempUnschedulableEnabled] = "false"
	svc.globalTempUnschedulableLoaded.Store(time.Now().Add(-2 * GlobalTempUnschedulableRefreshInterval).UnixNano())
	require.False(t, svc.IsGlobalTempUnschedulableEnabled(context.Background()))
}
