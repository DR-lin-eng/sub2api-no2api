package affiliate

import "github.com/google/wire"

var ProviderSet = wire.NewSet(NewAffiliateService)
