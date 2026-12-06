package settings

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/channelmonitor"
)

// GetChannelMonitorViewerRuntime reads the passive monitor viewer policies.
// On read failure it fails closed: group scoping on (a viewer never sees groups
// it cannot access), min samples 1, ranking admin-only.
func (s *SettingService) GetChannelMonitorViewerRuntime(ctx context.Context) channelmonitor.ChannelMonitorViewerRuntime {
	if s == nil || s.Repository() == nil {
		return channelmonitor.DefaultChannelMonitorViewerRuntime()
	}
	vals, err := s.Repository().GetMultiple(ctx, []string{
		domain.SettingKeyChannelMonitorUserGroupScope,
		domain.SettingKeyChannelMonitorPassiveMinSamples,
		domain.SettingKeyChannelMonitorUserRankingEnabled,
	})
	if err != nil {
		runtime := channelmonitor.DefaultChannelMonitorViewerRuntime()
		runtime.UserGroupScope = true
		return runtime
	}
	return channelmonitor.ChannelMonitorViewerRuntime{
		UserGroupScope:     vals[domain.SettingKeyChannelMonitorUserGroupScope] == "true",
		PassiveMinSamples:  channelmonitor.ParseChannelMonitorPassiveMinSamples(vals[domain.SettingKeyChannelMonitorPassiveMinSamples]),
		UserRankingEnabled: vals[domain.SettingKeyChannelMonitorUserRankingEnabled] == "true",
	}
}
