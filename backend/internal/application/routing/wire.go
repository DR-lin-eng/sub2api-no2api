package routing

import "github.com/google/wire"

var ProviderSet = wire.NewSet(ProvideChannelService, NewCompositeRouteResolver, NewChannelPricingCatalog)
