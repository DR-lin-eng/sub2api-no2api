package groups

import "github.com/google/wire"

var ProviderSet = wire.NewSet(NewGroupService, NewGroupCapacityService)
