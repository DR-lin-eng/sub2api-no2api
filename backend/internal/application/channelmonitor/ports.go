package channelmonitor

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// ChannelLookup is the channel projection consumed by monitor validation and visibility.
type ChannelLookup interface {
	GetByID(context.Context, int64) (*domain.Channel, error)
	GetGroupIDs(context.Context, int64) ([]int64, error)
}

// RuntimeSettingsReader supplies only the flags consulted by the scheduler.
type RuntimeSettingsReader interface {
	GetChannelMonitorRuntime(context.Context) ChannelMonitorRuntime
}
