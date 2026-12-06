package channelmonitor

import (
	"context"
	"strconv"
	"strings"
)

const (
	channelMonitorPassiveMinSamplesMin      = 1
	channelMonitorPassiveMinSamplesMax      = 10000
	ChannelMonitorPassiveMinSamplesFallback = 1
)

// ChannelMonitorViewerRuntime holds the opt-in viewer policies for the passive
// monitor. Zero-value-safe defaults keep the pre-existing behavior.
type ChannelMonitorViewerRuntime struct {
	UserGroupScope     bool
	PassiveMinSamples  int
	UserRankingEnabled bool
}

func DefaultChannelMonitorViewerRuntime() ChannelMonitorViewerRuntime {
	return ChannelMonitorViewerRuntime{PassiveMinSamples: ChannelMonitorPassiveMinSamplesFallback}
}

func ParseChannelMonitorPassiveMinSamples(raw string) int {
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return ChannelMonitorPassiveMinSamplesFallback
	}
	return ClampChannelMonitorPassiveMinSamples(v)
}

func ClampChannelMonitorPassiveMinSamples(v int) int {
	if v < channelMonitorPassiveMinSamplesMin {
		return channelMonitorPassiveMinSamplesMin
	}
	if v > channelMonitorPassiveMinSamplesMax {
		return channelMonitorPassiveMinSamplesMax
	}
	return v
}

// ChannelMonitorViewerPolicyReader is the narrow settings port used by the
// monitor service for passive scoring policies.
type ChannelMonitorViewerPolicyReader interface {
	GetChannelMonitorViewerRuntime(ctx context.Context) ChannelMonitorViewerRuntime
}
