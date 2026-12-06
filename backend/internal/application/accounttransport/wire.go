package accounttransport

import "github.com/google/wire"

var ProviderSet = wire.NewSet(NewTLSFingerprintProfileService)
