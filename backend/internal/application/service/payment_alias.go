package service

import (
	payment "github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"

	paymentapp "github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment/usecase"
)

// Compatibility names retain the pre-migration application API.
var CanonicalizeReturnURL = paymentapp.CanonicalizeReturnURL

type CreateOrderRequest = paymentapp.CreateOrderRequest

type CreateOrderResponse = paymentapp.CreateOrderResponse

type CreatePlanRequest = paymentapp.CreatePlanRequest

type CreateProviderInstanceRequest = paymentapp.CreateProviderInstanceRequest

type CurrencyAmounts = paymentapp.CurrencyAmounts

type DailyStats = paymentapp.DailyStats

type DashboardStats = paymentapp.DashboardStats

var ErrOrderNotFound = paymentapp.ErrOrderNotFound

var ErrPaymentAfterRecoveryWindow = paymentapp.ErrPaymentAfterRecoveryWindow

var ErrPaymentUpstreamUnconfirmed = paymentapp.ErrPaymentUpstreamUnconfirmed

const MaxPaymentDashboardDays = paymentapp.MaxPaymentDashboardDays

type MethodLimits = paymentapp.MethodLimits

type MethodLimitsResponse = paymentapp.MethodLimitsResponse

var NewLegacyAwarePaymentResumeService = paymentapp.NewLegacyAwarePaymentResumeService

var NewPaymentConfigService = paymentapp.NewPaymentConfigService

var NewPaymentOrderExpiryService = paymentapp.NewPaymentOrderExpiryService

var NewPaymentResumeService = paymentapp.NewPaymentResumeService

var NewPaymentService = paymentapp.NewPaymentService

var NormalizePaymentSource = paymentapp.NormalizePaymentSource

var NormalizeRechargeBonusMode = paymentapp.NormalizeRechargeBonusMode

var NormalizeRechargeBonusTiers = paymentapp.NormalizeRechargeBonusTiers

var NormalizeVisibleMethods = paymentapp.NormalizeVisibleMethods

type OrderListParams = paymentapp.OrderListParams

type PaymentAffiliateRebates = paymentapp.PaymentAffiliateRebates

type PaymentConfig = paymentapp.PaymentConfig

type PaymentConfigService = paymentapp.PaymentConfigService

type PaymentMethodStat = paymentapp.PaymentMethodStat

type PaymentNotifications = paymentapp.PaymentNotifications

var PaymentOrderCurrency = paymentapp.PaymentOrderCurrency

type PaymentOrderExpiryService = paymentapp.PaymentOrderExpiryService

type PaymentRedemption = paymentapp.PaymentRedemption

type PaymentResumeService = paymentapp.PaymentResumeService

type PaymentService = paymentapp.PaymentService

type PaymentSubscriptions = paymentapp.PaymentSubscriptions

type PlanGroupInfo = paymentapp.PlanGroupInfo

var ProvidePaymentConfigService = paymentapp.ProvidePaymentConfigService

var ProvidePaymentOrderExpiryService = paymentapp.ProvidePaymentOrderExpiryService

var ProvidePaymentService = paymentapp.ProvidePaymentService

type ProviderInstanceResponse = paymentapp.ProviderInstanceResponse

type RefundPlan = paymentapp.RefundPlan

type RefundResult = paymentapp.RefundResult

type ResumeTokenClaims = paymentapp.ResumeTokenClaims

const SettingRechargeBonusEnabled = paymentapp.SettingRechargeBonusEnabled

const SettingRechargeBonusMode = paymentapp.SettingRechargeBonusMode

const SettingRechargeBonusNotice = paymentapp.SettingRechargeBonusNotice

const SettingRechargeBonusTiers = paymentapp.SettingRechargeBonusTiers

type TopUserStat = paymentapp.TopUserStat

type TopUsersByCurrency = paymentapp.TopUsersByCurrency

type UpdatePaymentConfigRequest = paymentapp.UpdatePaymentConfigRequest

type UpdatePlanRequest = paymentapp.UpdatePlanRequest

type UpdateProviderInstanceRequest = paymentapp.UpdateProviderInstanceRequest

var ValidateRechargeBonusTiersForMode = paymentapp.ValidateRechargeBonusTiersForMode

var VisibleMethodProviderKeyForSource = paymentapp.VisibleMethodProviderKeyForSource

type WeChatPaymentResumeClaims = paymentapp.WeChatPaymentResumeClaims

const RechargeBonusModeBonus = payment.RechargeBonusModeBonus

const RechargeBonusModeDiscount = payment.RechargeBonusModeDiscount

type RechargeBonusTier = payment.RechargeBonusTier

const OrderStatusCancelled = payment.OrderStatusCancelled

const OrderStatusCompleted = payment.OrderStatusCompleted

const OrderStatusExpired = payment.OrderStatusExpired

const OrderStatusFailed = payment.OrderStatusFailed

const OrderStatusPaid = payment.OrderStatusPaid

const OrderStatusPartiallyRefunded = payment.OrderStatusPartiallyRefunded

const OrderStatusPending = payment.OrderStatusPending

const OrderStatusRecharging = payment.OrderStatusRecharging

const OrderStatusRefundFailed = payment.OrderStatusRefundFailed

const OrderStatusRefundPending = payment.OrderStatusRefundPending

const OrderStatusRefundRequested = payment.OrderStatusRefundRequested

const OrderStatusRefunded = payment.OrderStatusRefunded

const OrderStatusRefunding = payment.OrderStatusRefunding
