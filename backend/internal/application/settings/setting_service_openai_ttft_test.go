package settings

import (
	"context"
	"testing"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestSettingServiceOpenAIVisibleOutputTTFTDefaultsEnabled(t *testing.T) {
	resetGatewayForwardingSettingsCacheForTest(t)
	repo := &gatewayTTLSettingRepo{data: map[string]string{}}
	svc := NewSettingService(repo, &config.Config{})

	require.True(t, svc.ParseSettings(repo.data).OpenAIVisibleOutputTTFTEnabled)
	require.True(t, svc.IsOpenAIVisibleOutputTTFTEnabled(context.Background()))
}

func TestSettingServiceOpenAIVisibleOutputTTFTPersistsAndRefreshesCache(t *testing.T) {
	resetGatewayForwardingSettingsCacheForTest(t)
	repo := &gatewayTTLSettingRepo{data: map[string]string{}}
	svc := NewSettingService(repo, &config.Config{})
	settings := svc.ParseSettings(repo.data)
	settings.OpenAIVisibleOutputTTFTEnabled = false

	require.NoError(t, svc.UpdateSettings(context.Background(), settings))
	require.Equal(t, "false", repo.data[domain.SettingKeyOpenAIVisibleOutputTTFTEnabled])
	require.False(t, svc.IsOpenAIVisibleOutputTTFTEnabled(context.Background()))
}
