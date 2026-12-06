package proxy

import (
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/google/wire"
)

// ProvideProxyExpiryService creates and starts ProxyExpiryService.
func ProvideProxyExpiryService(proxyRepo ports.ProxyRepository, settingService ProxyAssignmentSettingsReader) *ProxyExpiryService {
	svc := NewProxyExpiryService(proxyRepo, time.Minute)
	autoAssignRepo, _ := proxyRepo.(ports.ProxyAutoAssignmentRepository)
	svc.SetAutoAssignment(settingService, autoAssignRepo)
	svc.Start()
	return svc
}

var ProviderSet = wire.NewSet(NewProxyService, ProvideProxyExpiryService, ProvideProxyHealthService)
