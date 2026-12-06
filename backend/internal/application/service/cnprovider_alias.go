package service

import appcnprovider "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/cnprovider"

// Compatibility names retain the pre-migration application API.
type CNProviderBalanceEntry = appcnprovider.CNProviderBalanceEntry

type CNProviderBalanceResult = appcnprovider.CNProviderBalanceResult

type CNProviderBalanceService = appcnprovider.CNProviderBalanceService

type CNProviderQuotaProbeResult = appcnprovider.CNProviderQuotaProbeResult

type CNProviderQuotaService = appcnprovider.CNProviderQuotaService

type CNQuotaTier = appcnprovider.CNQuotaTier

var NewCNProviderBalanceService = appcnprovider.NewCNProviderBalanceService

var NewCNProviderQuotaService = appcnprovider.NewCNProviderQuotaService
