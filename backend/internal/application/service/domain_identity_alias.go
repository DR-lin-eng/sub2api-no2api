package service

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Compatibility names retain the pre-migration application API.
type APIKey = domain.APIKey

type APIKeyGroupBinding = domain.APIKeyRuntimeGroupBinding

type Account = domain.Account

const AccountExtraOpenAIImageSizeTiers = domain.AccountExtraOpenAIImageSizeTiers

type AccountGroup = domain.AccountGroup

const AccountSchedulingDisabledReasonExtraKey = domain.AccountSchedulingDisabledReasonExtraKey

type AccountStatsPricingRule = domain.AccountStatsPricingRule

var AccountSwitchCountFromContext = domain.AccountSwitchCountFromContext

var AccountTypeSupportsQuota = domain.AccountTypeSupportsQuota

type Group = domain.Group

type GroupModelAllowlist = domain.GroupRuntimeModelAllowlist

type Proxy = domain.Proxy

type User = domain.User

type UserSubscription = domain.UserSubscription

type AccountBulkUpdate = domain.AccountBulkUpdate

type GroupSortOrderUpdate = domain.GroupSortOrderUpdate

type ProxyAccountSummary = domain.ProxyAccountSummary

type ProxyWithAccountCount = domain.ProxyWithAccountCount

type UserAuthIdentityRecord = domain.UserAuthIdentityRecord

type UserAvatar = domain.UserAvatar

type UserListFilters = domain.UserListFilters

type UserUpdateFields = domain.UserUpdateFields

var ErrGroupExists = domain.ErrGroupExists

var ErrGroupNotFound = domain.ErrGroupNotFound

type AccountQuotaState = domain.AccountQuotaState

var ErrAccountNilInput = domain.ErrAccountNilInput

var ErrAccountNotFound = domain.ErrAccountNotFound

var ErrAccountNotInFallback = domain.ErrAccountNotInFallback

type GroupRPMOverrideInput = domain.GroupRPMOverrideInput

type GroupRateMultiplierInput = domain.GroupRateMultiplierInput

type UserGroupRateEntry = domain.UserGroupRateEntry

const AccountQualityOriginalGroupsExtraKey = domain.AccountQualityOriginalGroupsExtraKey

const AccountQualityRoutingGroupExtraKey = domain.AccountQualityRoutingGroupExtraKey

var ErrUserNotFound = domain.ErrUserNotFound

var ErrGroupNotSubscriptionType = domain.ErrGroupNotSubscriptionType

type UserSubscriptionListFilter = domain.UserSubscriptionListFilter

type APIKeyRateLimitCacheData = domain.APIKeyRateLimitCacheData

type APIKeyRateLimitData = domain.APIKeyRateLimitData

var ErrAPIKeyAuthOverloaded = domain.ErrAPIKeyAuthOverloaded

var ErrAPIKeyCountExceeded = domain.ErrAPIKeyCountExceeded

var ErrAPIKeyCreateLimited = domain.ErrAPIKeyCreateLimited

var ErrAPIKeyExists = domain.ErrAPIKeyExists

var ErrAPIKeyExpired = domain.ErrAPIKeyExpired

var ErrAPIKeyGroupBindingsInvalid = domain.ErrAPIKeyGroupBindingsInvalid

var ErrAPIKeyGroupNotBound = domain.ErrAPIKeyGroupNotBound

var ErrAPIKeyInvalidChars = domain.ErrAPIKeyInvalidChars

var ErrAPIKeyInvalidConcurrencyLimit = domain.ErrAPIKeyInvalidConcurrencyLimit

var ErrAPIKeyNotFound = domain.ErrAPIKeyNotFound

var ErrAPIKeyQuotaExhausted = domain.ErrAPIKeyQuotaExhausted

var ErrAPIKeyRateLimit1dExceeded = domain.ErrAPIKeyRateLimit1dExceeded

var ErrAPIKeyRateLimit5hExceeded = domain.ErrAPIKeyRateLimit5hExceeded

var ErrAPIKeyRateLimit7dExceeded = domain.ErrAPIKeyRateLimit7dExceeded

var ErrAPIKeyRateLimited = domain.ErrAPIKeyRateLimited

var ErrAPIKeyReservedName = domain.ErrAPIKeyReservedName

var ErrAPIKeyTooShort = domain.ErrAPIKeyTooShort

var ErrGroupNotAllowed = domain.ErrGroupNotAllowed

type UserPlatformQuotaCacheEntry = domain.UserPlatformQuotaCacheEntry

type UserPlatformQuotaKey = domain.UserPlatformQuotaKey

type UserPlatformQuotaRecord = domain.UserPlatformQuotaRecord

type UserPlatformQuotaSnapshot = domain.UserPlatformQuotaSnapshot

type APIKeyAuthBloomHealth = domain.APIKeyAuthBloomHealth

type APIKeyAuthLookupMetrics = domain.APIKeyAuthLookupMetrics

const AccountUsageDisplayDays = domain.AccountUsageDisplayDays

type AuthCacheInvalidationHealth = domain.AuthCacheInvalidationHealth

type AuthCacheInvalidationSubscriberHealth = domain.AuthCacheInvalidationSubscriberHealth

type APIKeyAuthCacheEntry = domain.APIKeyAuthCacheEntry

type APIKeyAuthGroupBindingSnapshot = domain.APIKeyAuthGroupBindingSnapshot

type APIKeyAuthGroupSnapshot = domain.APIKeyAuthGroupSnapshot

type APIKeyAuthSnapshot = domain.APIKeyAuthSnapshot

type APIKeyAuthUserSnapshot = domain.APIKeyAuthUserSnapshot

type APIKeyListFilters = domain.APIKeyListFilters

type APIKeyUpdateFields = domain.APIKeyUpdateFields

type AuthCacheInvalidationEvent = domain.AuthCacheInvalidationEvent

type AuthCacheInvalidationOutboxStats = domain.AuthCacheInvalidationOutboxStats
