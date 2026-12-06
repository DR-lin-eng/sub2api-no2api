package service

import clientidentity "github.com/DR-lin-eng/sub2api-no2api/internal/application/clientidentity"

// Compatibility names retain the pre-migration application API.
var ApplyCodexCanonicalAuthIdentity = clientidentity.ApplyCodexCanonicalAuthIdentity

var CodexCanonicalAuthIdentity = clientidentity.CodexCanonicalAuthIdentity

var CodexCanonicalClientVersion = clientidentity.CodexCanonicalClientVersion

var CodexCanonicalUserAgent = clientidentity.CodexCanonicalUserAgent

var CompareVersions = clientidentity.CompareVersions

var ExtractCLIVersion = clientidentity.ExtractCLIVersion

var FormatMetadataUserID = clientidentity.FormatMetadataUserID

type IdentityService = clientidentity.IdentityService

var IsNewMetadataFormatVersion = clientidentity.IsNewMetadataFormatVersion

var NewIdentityService = clientidentity.NewIdentityService

const NewMetadataFormatMinVersion = clientidentity.NewMetadataFormatMinVersion

var ParseMetadataUserID = clientidentity.ParseMetadataUserID

type ParsedUserID = clientidentity.ParsedUserID

var SetCodexCanonicalUserAgentResolver = clientidentity.SetCodexCanonicalUserAgentResolver

var SetCodexIdentityEnforcementEnabled = clientidentity.SetCodexIdentityEnforcementEnabled

var SetCodexOriginatorNormalizationEnabled = clientidentity.SetCodexOriginatorNormalizationEnabled

type CodexVersionCacheInvalidator = clientidentity.CodexVersionCacheInvalidator

var NewOpenAICodexVersionSyncService = clientidentity.NewOpenAICodexVersionSyncService

type OpenAICodexVersionSyncService = clientidentity.OpenAICodexVersionSyncService

var ProvideOpenAICodexVersionSyncService = clientidentity.ProvideOpenAICodexVersionSyncService
