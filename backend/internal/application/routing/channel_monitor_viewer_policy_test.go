//go:build unit

package routing

import (
	"context"
	"errors"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/channelmonitor"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/stretchr/testify/require"
)

func TestGetChannelMonitorViewerRuntimeFailsClosedOnReadError(t *testing.T) {
	repo := &forwardedIPMigrationRepoStub{getMultipleErr: errors.New("db down")}
	svc := appsettings.NewSettingService(repo, nil)

	runtime := svc.GetChannelMonitorViewerRuntime(context.Background())

	require.True(t, runtime.UserGroupScope)
	require.False(t, runtime.UserRankingEnabled)
	require.Equal(t, channelmonitor.ChannelMonitorPassiveMinSamplesFallback, runtime.PassiveMinSamples)
}
