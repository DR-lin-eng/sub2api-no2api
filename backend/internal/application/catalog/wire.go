package catalog

import "github.com/google/wire"

var ProviderSet = wire.NewSet(NewCustomModelConfigService)
