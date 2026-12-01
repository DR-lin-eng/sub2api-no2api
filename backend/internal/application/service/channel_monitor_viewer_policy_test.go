//go:build unit

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetChannelMonitorViewerRuntimeFailsClosedOnReadError(t *testing.T) {
	repo := &forwardedIPMigrationRepoStub{getMultipleErr: errors.New("db down")}
	svc := NewSettingService(repo, nil)

	runtime := svc.GetChannelMonitorViewerRuntime(context.Background())

	require.True(t, runtime.UserGroupScope)
	require.False(t, runtime.UserRankingEnabled)
	require.Equal(t, channelMonitorPassiveMinSamplesFallback, runtime.PassiveMinSamples)
}
