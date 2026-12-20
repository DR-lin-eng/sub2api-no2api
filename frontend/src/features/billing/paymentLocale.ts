import { cryptoMethodLabel } from './cryptoPayments'
import { enumLocaleLabel, type LocaleTranslate } from '@/core/i18n/enumLocale'

const orderStatusKeys = {
  pending: 'payment.status.pending',
  paid: 'payment.status.paid',
  recharging: 'payment.status.recharging',
  completed: 'payment.status.completed',
  expired: 'payment.status.expired',
  cancelled: 'payment.status.cancelled',
  failed: 'payment.status.failed',
  refund_requested: 'payment.status.refund_requested',
  refunding: 'payment.status.refunding',
  refund_pending: 'payment.status.refund_pending',
  refunded: 'payment.status.refunded',
  partially_refunded: 'payment.status.partially_refunded',
  refund_failed: 'payment.status.refund_failed',
} as const

const orderTypeKeys = {
  balance: 'payment.admin.balanceOrder',
  subscription: 'payment.admin.subscriptionOrder',
} as const

const validityUnitKeys = {
  day: 'payment.admin.days',
  days: 'payment.admin.days',
  week: 'payment.admin.weeks',
  weeks: 'payment.admin.weeks',
  month: 'payment.admin.months',
  months: 'payment.admin.months',
} as const

const paymentMethodKeys = {
  easypay: 'payment.methods.easypay',
  alipay: 'payment.methods.alipay',
  wxpay: 'payment.methods.wxpay',
  stripe: 'payment.methods.stripe',
  airwallex: 'payment.methods.airwallex',
  crypto: 'payment.methods.crypto',
  bepusdt: 'payment.methods.bepusdt',
  binancepay: 'payment.methods.binancepay',
  binance: 'payment.methods.binance',
  okx: 'payment.methods.okx',
  card: 'payment.methods.card',
  link: 'payment.methods.link',
  alipay_direct: 'payment.methods.alipay_direct',
  wxpay_direct: 'payment.methods.wxpay_direct',
} as const

function normalizedLower(value: unknown): string {
  return typeof value === 'string' ? value.trim().toLowerCase() : ''
}

export function paymentOrderStatusLabel(t: LocaleTranslate, value: unknown): string {
  return enumLocaleLabel(t, orderStatusKeys, normalizedLower(value))
}

export function paymentOrderTypeLabel(t: LocaleTranslate, value: unknown): string {
  return enumLocaleLabel(t, orderTypeKeys, normalizedLower(value))
}

export function paymentPlanValidityUnitLabel(t: LocaleTranslate, value: unknown): string {
  return enumLocaleLabel(t, validityUnitKeys, normalizedLower(value))
}

export function paymentMethodLabel(t: LocaleTranslate, value: unknown): string {
  const normalized = normalizedLower(value)
  if (Object.prototype.hasOwnProperty.call(paymentMethodKeys, normalized)) {
    return t(paymentMethodKeys[normalized as keyof typeof paymentMethodKeys])
  }
  const crypto = cryptoMethodLabel(normalized)
  if (crypto) return crypto
  const raw = typeof value === 'string' ? value.trim() : ''
  return raw || t('common.unknown')
}
