package service

import background "github.com/DR-lin-eng/sub2api-no2api/internal/application/background"

// Compatibility names retain the pre-migration application API.
type DeferredService = background.DeferredService

var NewDeferredService = background.NewDeferredService

var NewTimingWheelService = background.NewTimingWheelService

var ProvideDeferredService = background.ProvideDeferredService

var ProvideTimingWheelService = background.ProvideTimingWheelService

type TimingWheelService = background.TimingWheelService
