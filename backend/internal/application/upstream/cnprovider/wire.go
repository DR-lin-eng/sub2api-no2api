package cnprovider

import "github.com/google/wire"

// ProviderSet owns this domain's constructors and startup.
var ProviderSet = wire.NewSet(NewCNProviderQuotaService, NewCNProviderBalanceService)
