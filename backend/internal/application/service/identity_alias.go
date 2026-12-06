package service

import identity "github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"

// Compatibility names retain the pre-migration application API.
type APIKeyBillingRuntime = identity.APIKeyBillingRuntime

type APIKeyConcurrencyReader = identity.APIKeyConcurrencyReader

type APIKeyGroupBindingInput = identity.APIKeyGroupBindingInput

type APIKeyGroupRateInfo = identity.APIKeyGroupRateInfo

type APIKeyQuotaUsageState = identity.APIKeyQuotaUsageState

type APIKeyService = identity.APIKeyService

type AliyunCaptchaAPIError = identity.AliyunCaptchaAPIError

type AuthAffiliateAccrual = identity.AuthAffiliateAccrual

type AuthCacheInvalidationWorker = identity.AuthCacheInvalidationWorker

type AuthEmailQueue = identity.AuthEmailQueue

type AuthEmailSender = identity.AuthEmailSender

type AuthPendingIdentityService = identity.AuthPendingIdentityService

type AuthService = identity.AuthService

type AuthSettingsReader = identity.AuthSettingsReader

type ChangePasswordRequest = identity.ChangePasswordRequest

type CreateAPIKeyRequest = identity.CreateAPIKeyRequest

type CreatePendingAuthSessionInput = identity.CreatePendingAuthSessionInput

type CreatePromoCodeInput = identity.CreatePromoCodeInput

type DefaultSubscriptionAssigner = identity.DefaultSubscriptionAssigner

type EmailOAuthIdentityInput = identity.EmailOAuthIdentityInput

type EmbeddedCapabilityClaims = identity.EmbeddedCapabilityClaims

type EmbeddedCapabilityIssueResult = identity.EmbeddedCapabilityIssueResult

var ErrAccessTokenExpired = identity.ErrAccessTokenExpired

var ErrAliyunCaptchaInvalidCredentials = identity.ErrAliyunCaptchaInvalidCredentials

var ErrAliyunCaptchaNotConfigured = identity.ErrAliyunCaptchaNotConfigured

var ErrAliyunCaptchaVerificationFailed = identity.ErrAliyunCaptchaVerificationFailed

var ErrCapInvalidSecretKey = identity.ErrCapInvalidSecretKey

var ErrCapNotConfigured = identity.ErrCapNotConfigured

var ErrCapVerificationFailed = identity.ErrCapVerificationFailed

var ErrEmailBlocked = identity.ErrEmailBlocked

var ErrEmailExists = identity.ErrEmailExists

var ErrEmailReserved = identity.ErrEmailReserved

var ErrEmailSuffixNotAllowed = identity.ErrEmailSuffixNotAllowed

var ErrEmailVerifyRequired = identity.ErrEmailVerifyRequired

var ErrHumanVerificationConflict = identity.ErrHumanVerificationConflict

var ErrHumanVerificationUnavailable = identity.ErrHumanVerificationUnavailable

var ErrInvalidCredentials = identity.ErrInvalidCredentials

var ErrInvalidToken = identity.ErrInvalidToken

var ErrInvitationCodeInvalid = identity.ErrInvitationCodeInvalid

var ErrInvitationCodeRequired = identity.ErrInvitationCodeRequired

var ErrMCPOAuthGrantLimit = identity.ErrMCPOAuthGrantLimit

var ErrMCPOAuthGrantNotFound = identity.ErrMCPOAuthGrantNotFound

var ErrMCPOAuthInvalidToken = identity.ErrMCPOAuthInvalidToken

var ErrMCPOAuthNotFound = identity.ErrMCPOAuthNotFound

var ErrOAuth2ClientInvalid = identity.ErrOAuth2ClientInvalid

var ErrOAuth2ClientNotFound = identity.ErrOAuth2ClientNotFound

var ErrOAuth2GrantNotFound = identity.ErrOAuth2GrantNotFound

var ErrOAuth2IssuerInvalid = identity.ErrOAuth2IssuerInvalid

var ErrOAuth2ProviderDisabled = identity.ErrOAuth2ProviderDisabled

var ErrOAuthInvitationRequired = identity.ErrOAuthInvitationRequired

var ErrPasskeyExists = identity.ErrPasskeyExists

var ErrPasskeyNotFound = identity.ErrPasskeyNotFound

var ErrPasskeySession = identity.ErrPasskeySession

var ErrPasskeyVerify = identity.ErrPasskeyVerify

var ErrPasskeysDisabled = identity.ErrPasskeysDisabled

var ErrPasswordRequired = identity.ErrPasswordRequired

var ErrPendingAuthBrowserMismatch = identity.ErrPendingAuthBrowserMismatch

var ErrPendingAuthCodeConsumed = identity.ErrPendingAuthCodeConsumed

var ErrPendingAuthCodeExpired = identity.ErrPendingAuthCodeExpired

var ErrPendingAuthCodeInvalid = identity.ErrPendingAuthCodeInvalid

var ErrPendingAuthSessionConsumed = identity.ErrPendingAuthSessionConsumed

var ErrPendingAuthSessionExpired = identity.ErrPendingAuthSessionExpired

var ErrPendingAuthSessionNotFound = identity.ErrPendingAuthSessionNotFound

var ErrPromoCodeAlreadyUsed = identity.ErrPromoCodeAlreadyUsed

var ErrPromoCodeDisabled = identity.ErrPromoCodeDisabled

var ErrPromoCodeExpired = identity.ErrPromoCodeExpired

var ErrPromoCodeInvalid = identity.ErrPromoCodeInvalid

var ErrPromoCodeMaxUsed = identity.ErrPromoCodeMaxUsed

var ErrPromoCodeNotFound = identity.ErrPromoCodeNotFound

var ErrRecaptchaInvalidSecretKey = identity.ErrRecaptchaInvalidSecretKey

var ErrRecaptchaNotConfigured = identity.ErrRecaptchaNotConfigured

var ErrRecaptchaVerificationFailed = identity.ErrRecaptchaVerificationFailed

var ErrRefreshTokenExpired = identity.ErrRefreshTokenExpired

var ErrRefreshTokenInvalid = identity.ErrRefreshTokenInvalid

var ErrRefreshTokenReused = identity.ErrRefreshTokenReused

var ErrRegDisabled = identity.ErrRegDisabled

var ErrServiceUnavailable = identity.ErrServiceUnavailable

var ErrTencentCaptchaNotConfigured = identity.ErrTencentCaptchaNotConfigured

var ErrTencentCaptchaVerificationFailed = identity.ErrTencentCaptchaVerificationFailed

var ErrTokenExpired = identity.ErrTokenExpired

var ErrTokenRevoked = identity.ErrTokenRevoked

var ErrTokenTooLarge = identity.ErrTokenTooLarge

var ErrTotpAlreadyEnabled = identity.ErrTotpAlreadyEnabled

var ErrTotpInvalidCode = identity.ErrTotpInvalidCode

var ErrTotpNotEnabled = identity.ErrTotpNotEnabled

var ErrTotpNotSetup = identity.ErrTotpNotSetup

var ErrTotpSetupExpired = identity.ErrTotpSetupExpired

var ErrTotpTooManyAttempts = identity.ErrTotpTooManyAttempts

var ErrTurnstileInvalidSecretKey = identity.ErrTurnstileInvalidSecretKey

var ErrTurnstileNotConfigured = identity.ErrTurnstileNotConfigured

var ErrTurnstileVerificationFailed = identity.ErrTurnstileVerificationFailed

var ErrUserNotActive = identity.ErrUserNotActive

var ErrVerifyCodeRequired = identity.ErrVerifyCodeRequired

type HumanVerificationProof = identity.HumanVerificationProof

type HumanVerificationSettingsReader = identity.HumanVerificationSettingsReader

var IsRegistrationEmailSuffixAllowed = identity.IsRegistrationEmailSuffixAllowed

type IssuePendingAuthCompletionCodeInput = identity.IssuePendingAuthCompletionCodeInput

type IssuePendingAuthCompletionCodeResult = identity.IssuePendingAuthCompletionCodeResult

type MCPAuthentication = identity.MCPAuthentication

type MCPGrantRevoker = identity.MCPGrantRevoker

const MCPOAuthAccessLifetime = identity.MCPOAuthAccessLifetime

type MCPOAuthAuthorizeInput = identity.MCPOAuthAuthorizeInput

type MCPOAuthClient = identity.MCPOAuthClient

const MCPOAuthCodeLifetime = identity.MCPOAuthCodeLifetime

type MCPOAuthConsent = identity.MCPOAuthConsent

type MCPOAuthConsentInput = identity.MCPOAuthConsentInput

type MCPOAuthError = identity.MCPOAuthError

const MCPOAuthGrantLifetime = identity.MCPOAuthGrantLifetime

const MCPOAuthGrantLimit = identity.MCPOAuthGrantLimit

type MCPOAuthRegisterInput = identity.MCPOAuthRegisterInput

const MCPOAuthScope = identity.MCPOAuthScope

type MCPOAuthService = identity.MCPOAuthService

type MCPOAuthTokenInput = identity.MCPOAuthTokenInput

type MCPOAuthTokenResponse = identity.MCPOAuthTokenResponse

const MCPOAuthTouchInterval = identity.MCPOAuthTouchInterval

type MCPPrincipal = identity.MCPPrincipal

const MCPScopeAdmin = identity.MCPScopeAdmin

const MCPScopeUser = identity.MCPScopeUser

var MCPUserTokenVersion = identity.MCPUserTokenVersion

var MaskEmail = identity.MaskEmail

const MaxAPIKeyCredentialBytes = identity.MaxAPIKeyCredentialBytes

const MinimumRefreshTokenSessionDays = identity.MinimumRefreshTokenSessionDays

var NewAPIKeyService = identity.NewAPIKeyService

var NewAuthCacheInvalidationWorker = identity.NewAuthCacheInvalidationWorker

var NewAuthPendingIdentityService = identity.NewAuthPendingIdentityService

var NewAuthService = identity.NewAuthService

var NewHumanVerificationService = identity.NewHumanVerificationService

var NewHumanVerificationServiceWithAliyun = identity.NewHumanVerificationServiceWithAliyun

var NewMCPOAuthService = identity.NewMCPOAuthService

var NewOAuth2ProviderService = identity.NewOAuth2ProviderService

var NewPasskeyService = identity.NewPasskeyService

var NewPromoService = identity.NewPromoService

var NewTotpService = identity.NewTotpService

var NewTurnstileService = identity.NewTurnstileService

var NewUserService = identity.NewUserService

var NotifyAuthCacheSubscriptionReady = identity.NotifyAuthCacheSubscriptionReady

const OAuth2AuthorizationCodeTTL = identity.OAuth2AuthorizationCodeTTL

type OAuth2AuthorizationPreview = identity.OAuth2AuthorizationPreview

type OAuth2AuthorizationRequest = identity.OAuth2AuthorizationRequest

type OAuth2AuthorizationResult = identity.OAuth2AuthorizationResult

type OAuth2ClientCreateInput = identity.OAuth2ClientCreateInput

type OAuth2ClientSecretResult = identity.OAuth2ClientSecretResult

const OAuth2ClientTypeConfidential = identity.OAuth2ClientTypeConfidential

const OAuth2ClientTypePublic = identity.OAuth2ClientTypePublic

type OAuth2ClientUpdateInput = identity.OAuth2ClientUpdateInput

type OAuth2ClientView = identity.OAuth2ClientView

const OAuth2DefaultAccessTokenTTL = identity.OAuth2DefaultAccessTokenTTL

type OAuth2DiscoveryDocument = identity.OAuth2DiscoveryDocument

const OAuth2MaxAccessTokenTTL = identity.OAuth2MaxAccessTokenTTL

const OAuth2MaxClients = identity.OAuth2MaxClients

const OAuth2MinAccessTokenTTL = identity.OAuth2MinAccessTokenTTL

type OAuth2ProtocolError = identity.OAuth2ProtocolError

type OAuth2ProviderClient = identity.OAuth2ProviderClient

type OAuth2ProviderConfig = identity.OAuth2ProviderConfig

const OAuth2ProviderConfigKey = identity.OAuth2ProviderConfigKey

type OAuth2ProviderConfigUpdate = identity.OAuth2ProviderConfigUpdate

type OAuth2ProviderConfigView = identity.OAuth2ProviderConfigView

var OAuth2ProviderScopes = identity.OAuth2ProviderScopes

type OAuth2ProviderService = identity.OAuth2ProviderService

type OAuth2Scope = identity.OAuth2Scope

type OAuth2TokenRequest = identity.OAuth2TokenRequest

type OAuth2TokenResponse = identity.OAuth2TokenResponse

type OAuth2UserInfo = identity.OAuth2UserInfo

type PasskeyCredentialSummary = identity.PasskeyCredentialSummary

type PasskeyService = identity.PasskeyService

type PendingAuthIdentityKey = identity.PendingAuthIdentityKey

type PendingIdentityAdoptionDecisionInput = identity.PendingIdentityAdoptionDecisionInput

type PromoBillingInvalidator = identity.PromoBillingInvalidator

type PromoService = identity.PromoService

var ProvideAPIKeyAuthCacheInvalidator = identity.ProvideAPIKeyAuthCacheInvalidator

var ProvideAPIKeyService = identity.ProvideAPIKeyService

var ProvideAuthCacheInvalidationWorker = identity.ProvideAuthCacheInvalidationWorker

var ProvideMCPAwareAuthService = identity.ProvideMCPAwareAuthService

var RegistrationEmailSuffix = identity.RegistrationEmailSuffix

type SendVerifyCodeResult = identity.SendVerifyCodeResult

type StartUserIdentityBindingRequest = identity.StartUserIdentityBindingRequest

type StartUserIdentityBindingResult = identity.StartUserIdentityBindingResult

const StatusAPIKeyActive = identity.StatusAPIKeyActive

const StatusAPIKeyDisabled = identity.StatusAPIKeyDisabled

const StatusAPIKeyExpired = identity.StatusAPIKeyExpired

const StatusAPIKeyQuotaExhausted = identity.StatusAPIKeyQuotaExhausted

const StepUpGrantTTL = identity.StepUpGrantTTL

type TokenPair = identity.TokenPair

type TokenPairWithUser = identity.TokenPairWithUser

type TotpEmailQueue = identity.TotpEmailQueue

type TotpService = identity.TotpService

type TotpSettingsReader = identity.TotpSettingsReader

type TotpSetupResponse = identity.TotpSetupResponse

type TotpStatus = identity.TotpStatus

type TurnstileService = identity.TurnstileService

type UpdateAPIKeyRequest = identity.UpdateAPIKeyRequest

type UpdateProfileRequest = identity.UpdateProfileRequest

type UpdatePromoCodeInput = identity.UpdatePromoCodeInput

type UserIdentitySummary = identity.UserIdentitySummary

type UserIdentitySummarySet = identity.UserIdentitySummarySet

type UserService = identity.UserService

var ValidateCapAPIEndpoint = identity.ValidateCapAPIEndpoint

var ValidateUserAvatar = identity.ValidateUserAvatar

type VerificationMethod = identity.VerificationMethod
