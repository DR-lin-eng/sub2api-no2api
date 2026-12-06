package gateway

import "github.com/google/wire"

// ProviderSet owns gateway construction and startup ordering.
var ProviderSet = wire.NewSet(NewGatewayService, ProvideOpenAIGatewayService)
