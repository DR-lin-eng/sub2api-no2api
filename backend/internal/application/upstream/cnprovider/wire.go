package cnprovider

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/google/wire"
)

// ProviderSet owns this domain's constructors and startup.
var ProviderSet = wire.NewSet(NewCNProviderQuotaService, ProvideBalanceService)

func ProvideBalanceService(accounts ports.AccountRepository, proxies ports.ProxyRepository, upstream ports.HTTPUpstream, cfg *config.Config, alerts ports.BalanceAlertSink) *CNProviderBalanceService {
	s := NewCNProviderBalanceService(accounts, proxies, upstream, cfg)
	s.balanceAlerts = alerts
	return s
}
