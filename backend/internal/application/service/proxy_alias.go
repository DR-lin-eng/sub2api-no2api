package service

import appproxy "github.com/DR-lin-eng/sub2api-no2api/internal/application/proxy"

// Compatibility names retain the pre-migration application API.
var NewProxyExpiryService = appproxy.NewProxyExpiryService

var NewProxyHealthService = appproxy.NewProxyHealthService

var NewProxyService = appproxy.NewProxyService

var ProvideProxyExpiryService = appproxy.ProvideProxyExpiryService

var ProvideProxyHealthService = appproxy.ProvideProxyHealthService

type ProxyAssignmentSettingsReader = appproxy.ProxyAssignmentSettingsReader

type ProxyExpiryService = appproxy.ProxyExpiryService

type ProxyHealthService = appproxy.ProxyHealthService

type ProxyService = appproxy.ProxyService
