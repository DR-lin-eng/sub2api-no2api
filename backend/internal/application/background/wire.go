package background

import (
	"time"

	"github.com/google/wire"

	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

// ProvideTimingWheelService creates and starts TimingWheelService
func ProvideTimingWheelService() (*TimingWheelService, error) {
	svc, err := NewTimingWheelService()
	if err != nil {
		return nil, err
	}
	svc.Start()
	return svc, nil
}

// ProvideDeferredService creates and starts DeferredService
func ProvideDeferredService(accountRepo ports.AccountRepository, apiKeyRepo ports.APIKeyRepository, timingWheel *TimingWheelService) *DeferredService {
	svc := NewDeferredService(accountRepo, timingWheel, 10*time.Second)
	svc.SetAPIKeyRepository(apiKeyRepo)
	svc.Start()
	return svc
}

var ProviderSet = wire.NewSet(ProvideTimingWheelService, ProvideDeferredService)
