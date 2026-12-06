package gateway

import "github.com/DR-lin-eng/sub2api-no2api/internal/domain"

const (
	FallbackModeNone     = domain.FallbackModeNone
	FallbackModeProxy    = domain.FallbackModeProxy
	FallbackModeDirect   = domain.FallbackModeDirect
	ProxyHealthUnknown   = domain.ProxyHealthUnknown
	ProxyHealthHealthy   = domain.ProxyHealthHealthy
	ProxyHealthDegraded  = domain.ProxyHealthDegraded
	ProxyHealthUnhealthy = domain.ProxyHealthUnhealthy
	ProxyStatusInactive  = domain.ProxyStatusInactive
)
