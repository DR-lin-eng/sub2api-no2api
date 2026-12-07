package admin

import "github.com/google/wire"

// ProviderSet owns management use cases; the composition root binds their dependencies.
var ProviderSet = wire.NewSet(ProvideAdminService, NewAdminResourceScopeService)
