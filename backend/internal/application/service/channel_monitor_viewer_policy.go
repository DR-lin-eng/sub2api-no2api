package service

import (
	"context"
	"strconv"
	"strings"
)

const (
	channelMonitorPassiveMinSamplesMin      = 1
	channelMonitorPassiveMinSamplesMax      = 10000
	channelMonitorPassiveMinSamplesFallback = 1
)

// ChannelMonitorViewerRuntime holds the opt-in viewer policies for the passive
// monitor. Zero-value-safe defaults keep the pre-existing behavior.
type ChannelMonitorViewerRuntime struct {
	UserGroupScope     bool
	PassiveMinSamples  int
	UserRankingEnabled bool
}

func defaultChannelMonitorViewerRuntime() ChannelMonitorViewerRuntime {
	return ChannelMonitorViewerRuntime{PassiveMinSamples: channelMonitorPassiveMinSamplesFallback}
}

func parseChannelMonitorPassiveMinSamples(raw string) int {
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return channelMonitorPassiveMinSamplesFallback
	}
	return clampChannelMonitorPassiveMinSamples(v)
}

func clampChannelMonitorPassiveMinSamples(v int) int {
	if v < channelMonitorPassiveMinSamplesMin {
		return channelMonitorPassiveMinSamplesMin
	}
	if v > channelMonitorPassiveMinSamplesMax {
		return channelMonitorPassiveMinSamplesMax
	}
	return v
}

// GetChannelMonitorViewerRuntime reads the passive monitor viewer policies.
// On read failure it fails closed: group scoping on (a viewer never sees groups
// it cannot access), min samples 1, ranking admin-only.
func (s *SettingService) GetChannelMonitorViewerRuntime(ctx context.Context) ChannelMonitorViewerRuntime {
	if s == nil || s.settingRepo == nil {
		return defaultChannelMonitorViewerRuntime()
	}
	vals, err := s.settingRepo.GetMultiple(ctx, []string{
		SettingKeyChannelMonitorUserGroupScope,
		SettingKeyChannelMonitorPassiveMinSamples,
		SettingKeyChannelMonitorUserRankingEnabled,
	})
	if err != nil {
		runtime := defaultChannelMonitorViewerRuntime()
		runtime.UserGroupScope = true
		return runtime
	}
	return ChannelMonitorViewerRuntime{
		UserGroupScope:     vals[SettingKeyChannelMonitorUserGroupScope] == "true",
		PassiveMinSamples:  parseChannelMonitorPassiveMinSamples(vals[SettingKeyChannelMonitorPassiveMinSamples]),
		UserRankingEnabled: vals[SettingKeyChannelMonitorUserRankingEnabled] == "true",
	}
}

// ChannelMonitorViewerPolicyReader is the narrow settings port used by the
// monitor service for passive scoring policies.
type ChannelMonitorViewerPolicyReader interface {
	GetChannelMonitorViewerRuntime(ctx context.Context) ChannelMonitorViewerRuntime
}
