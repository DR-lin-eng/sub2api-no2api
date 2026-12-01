package repository

import (
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestConfigureUpstreamDeadPeer(t *testing.T) {
	t.Cleanup(func() { configureUpstreamDeadPeer(nil) })

	configureUpstreamDeadPeer(&config.Config{})
	d := newUpstreamDialer()
	require.Equal(t, defaultUpstreamDialKeepAlive, d.KeepAlive)
	require.False(t, d.KeepAliveConfig.Enable)
	require.Nil(t, d.Control)
	require.False(t, upstreamEgressDialerOptions().DeadPeer.Enabled())

	cfg := &config.Config{}
	cfg.Gateway.UpstreamTCPDeadPeer = config.GatewayUpstreamTCPDeadPeerConfig{Enabled: true, IdleSeconds: 15, IntervalSeconds: 5, Count: 3}
	configureUpstreamDeadPeer(cfg)
	d = newUpstreamDialer()
	require.True(t, d.KeepAliveConfig.Enable)
	require.Equal(t, 15*time.Second, d.KeepAliveConfig.Idle)
	require.Equal(t, 5*time.Second, d.KeepAliveConfig.Interval)
	require.Equal(t, 3, d.KeepAliveConfig.Count)
	require.NotNil(t, d.Control)
	require.Equal(t, 30*time.Second, upstreamEgressDialerOptions().DeadPeer.UserTimeout())

	cfg.Gateway.UpstreamTCPDeadPeer.Count = 0
	configureUpstreamDeadPeer(cfg)
	require.False(t, newUpstreamDialer().KeepAliveConfig.Enable)
}
