package cluster

import "github.com/google/wire"

var ProviderSet = wire.NewSet(
	ProvideClusterService,
	ProvideClusterReleaseService,
)
