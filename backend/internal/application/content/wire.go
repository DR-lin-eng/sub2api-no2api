package content

import "github.com/google/wire"

var ProviderSet = wire.NewSet(ProvideContentModerationService)
