package service

import appauditlog "github.com/DR-lin-eng/sub2api-no2api/internal/application/auditlog"

// Compatibility names retain the pre-migration application API.
const AuditActionAuditLogClear = appauditlog.AuditActionAuditLogClear

const AuditActionLogin = appauditlog.AuditActionLogin

const AuditActionLogin2FA = appauditlog.AuditActionLogin2FA

const AuditActionRegister = appauditlog.AuditActionRegister

const AuditActionSessionBindingMismatch = appauditlog.AuditActionSessionBindingMismatch

const AuditActionStepUpVerify = appauditlog.AuditActionStepUpVerify

const AuditActionTokenRefresh = appauditlog.AuditActionTokenRefresh

const AuditAuthMethodAdminAPIKey = appauditlog.AuditAuthMethodAdminAPIKey

const AuditAuthMethodJWT = appauditlog.AuditAuthMethodJWT

const AuditAuthMethodMCPOAuth = appauditlog.AuditAuthMethodMCPOAuth

const AuditAuthMethodPasskey = appauditlog.AuditAuthMethodPasskey

type AuditLogService = appauditlog.AuditLogService

const AuditRequestBodyCaptureLimit = appauditlog.AuditRequestBodyCaptureLimit

type AuditRetentionSettings = appauditlog.AuditRetentionSettings

var ErrAuditLogNotFound = appauditlog.ErrAuditLogNotFound

var MaskAuditCredential = appauditlog.MaskAuditCredential

var NewAuditLogService = appauditlog.NewAuditLogService

var ProvideAuditLogService = appauditlog.ProvideAuditLogService

var RedactAuditBody = appauditlog.RedactAuditBody

var RedactAuditQuery = appauditlog.RedactAuditQuery
