package domain

const (
	FallbackModeNone   = "none"
	FallbackModeProxy  = "proxy"
	FallbackModeDirect = "direct"

	ProxyHealthUnknown   = "unknown"
	ProxyHealthHealthy   = "healthy"
	ProxyHealthDegraded  = "degraded"
	ProxyHealthUnhealthy = "unhealthy"
	ProxyStatusInactive  = "inactive"
)
