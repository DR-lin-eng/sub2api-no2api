package ports

import (
	"context"
)

// ChannelCachePubSub invalidates local pricing and mapping snapshots across nodes.
// SubscribeUpdates returns an idempotent stop function. Reconnection must also
// signal invalidation because Redis Pub/Sub does not replay missed updates.
type ChannelCachePubSub interface {
	NotifyUpdate(context.Context) error
	SubscribeUpdates(func()) func()
}
