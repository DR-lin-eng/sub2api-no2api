package service

import appcrssync "github.com/DR-lin-eng/sub2api-no2api/internal/application/crssync"

// Compatibility names retain the pre-migration application API.
type CRSClaudeOAuth = appcrssync.CRSClaudeOAuth

type CRSGeminiOAuth = appcrssync.CRSGeminiOAuth

type CRSOpenAIOAuth = appcrssync.CRSOpenAIOAuth

type CRSPreviewAccount = appcrssync.CRSPreviewAccount

type CRSProxySettings = appcrssync.CRSProxySettings

type CRSSyncService = appcrssync.CRSSyncService

var NewCRSSyncService = appcrssync.NewCRSSyncService

type PreviewFromCRSResult = appcrssync.PreviewFromCRSResult

var ProvideCRSSyncService = appcrssync.ProvideCRSSyncService

type SyncFromCRSInput = appcrssync.SyncFromCRSInput

type SyncFromCRSItemResult = appcrssync.SyncFromCRSItemResult

type SyncFromCRSResult = appcrssync.SyncFromCRSResult
