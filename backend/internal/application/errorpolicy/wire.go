package errorpolicy

import "github.com/google/wire"

var ProviderSet = wire.NewSet(
	NewErrorPassthroughService,
)
