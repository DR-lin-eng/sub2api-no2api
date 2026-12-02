import type { UserSubscription } from '@/types'

const ONE_DAY_MS = 24 * 60 * 60 * 1000

export type ExpirationDateRelation = 'expired' | 'today' | 'tomorrow' | 'later'

export type RemainingExpiryDuration =
  | { unit: 'days'; days: number }
  | { unit: 'hoursMinutes'; hours: number; minutes: number }

export interface RemainingDurationParts {
  days: number
  hours: number
  minutes: number
}

export function isOneTimeDailyQuota(
  subscription: Pick<UserSubscription, 'starts_at' | 'expires_at'>
): boolean {
  if (!subscription.starts_at || !subscription.expires_at) return false

  const startsAt = new Date(subscription.starts_at).getTime()
  const expiresAt = new Date(subscription.expires_at).getTime()

  if (!Number.isFinite(startsAt) || !Number.isFinite(expiresAt)) return false

  return expiresAt <= startsAt + ONE_DAY_MS
}

export function getRemainingDurationParts(
  targetAt: Date | string,
  now: Date = new Date()
): RemainingDurationParts | null {
  const targetTime = targetAt instanceof Date ? targetAt.getTime() : new Date(targetAt).getTime()
  const nowTime = now.getTime()

  if (!Number.isFinite(targetTime) || !Number.isFinite(nowTime)) return null

  const diffMs = targetTime - nowTime
  if (diffMs <= 0) return null

  const totalMinutes = Math.floor(diffMs / (1000 * 60))
  const days = Math.floor(totalMinutes / (24 * 60))
  const hours = Math.floor((totalMinutes % (24 * 60)) / 60)
  const minutes = totalMinutes % 60

  return { days, hours, minutes }
}

export function getExpirationDateRelation(
  targetAt: Date | string,
  now: Date = new Date()
): ExpirationDateRelation | null {
  const target = targetAt instanceof Date ? targetAt : new Date(targetAt)
  const targetTime = target.getTime()
  const nowTime = now.getTime()

  if (!Number.isFinite(targetTime) || !Number.isFinite(nowTime)) return null
  if (targetTime <= nowTime) return 'expired'

  const targetDay = Date.UTC(target.getFullYear(), target.getMonth(), target.getDate())
  const currentDay = Date.UTC(now.getFullYear(), now.getMonth(), now.getDate())
  const calendarDays = Math.round((targetDay - currentDay) / ONE_DAY_MS)

  if (calendarDays === 0) return 'today'
  if (calendarDays === 1) return 'tomorrow'
  return 'later'
}

export function getRemainingExpiryDuration(
  targetAt: Date | string,
  now: Date = new Date()
): RemainingExpiryDuration | null {
  const targetTime = targetAt instanceof Date ? targetAt.getTime() : new Date(targetAt).getTime()
  const nowTime = now.getTime()

  if (!Number.isFinite(targetTime) || !Number.isFinite(nowTime)) return null

  const diffMs = targetTime - nowTime
  if (diffMs <= 0) return null
  if (diffMs >= ONE_DAY_MS) {
    return { unit: 'days', days: Math.ceil(diffMs / ONE_DAY_MS) }
  }

  const totalMinutes = Math.ceil(diffMs / (60 * 1000))
  return {
    unit: 'hoursMinutes',
    hours: Math.floor(totalMinutes / 60),
    minutes: totalMinutes % 60
  }
}

export function getQuotaPercentage(
  used: number | null | undefined,
  limit: number | null | undefined
): number {
  if (!limit || limit <= 0) return 0
  return Math.max(0, ((used ?? 0) / limit) * 100)
}

export function getQuotaProgressWidth(
  used: number | null | undefined,
  limit: number | null | undefined
): string {
  if (!limit || limit <= 0) return '0%'
  const percentage = Math.min(getQuotaPercentage(used, limit), 100)
  return `${percentage}%`
}

export function getQuotaProgressBarClass(
  used: number | null | undefined,
  limit: number | null | undefined
): string {
  if (!limit || limit <= 0) return 'bg-gray-400'
  const percentage = getQuotaPercentage(used, limit)
  if (percentage >= 90) return 'bg-red-500'
  if (percentage >= 70) return 'bg-orange-500'
  return 'bg-green-500'
}

export function isUnlimitedSubscription(
  subscription: Pick<UserSubscription, 'group'>
): boolean {
  return (
    !subscription.group?.daily_limit_usd &&
    !subscription.group?.weekly_limit_usd &&
    !subscription.group?.monthly_limit_usd
  )
}

export function getMaxQuotaPercentage(
  subscription: Pick<
    UserSubscription,
    'daily_usage_usd' | 'weekly_usage_usd' | 'monthly_usage_usd' | 'group'
  >
): number {
  const percentages: number[] = []
  if (subscription.group?.daily_limit_usd) {
    percentages.push(
      getQuotaPercentage(subscription.daily_usage_usd, subscription.group.daily_limit_usd)
    )
  }
  if (subscription.group?.weekly_limit_usd) {
    percentages.push(
      getQuotaPercentage(subscription.weekly_usage_usd, subscription.group.weekly_limit_usd)
    )
  }
  if (subscription.group?.monthly_limit_usd) {
    percentages.push(
      getQuotaPercentage(subscription.monthly_usage_usd, subscription.group.monthly_limit_usd)
    )
  }
  return percentages.length > 0 ? Math.max(...percentages) : 0
}

export function getDaysRemaining(
  expiresAt: string | null | undefined,
  now: Date = new Date()
): number | null {
  if (!expiresAt) return null
  const expiresTime = new Date(expiresAt).getTime()
  const nowTime = now.getTime()
  if (!Number.isFinite(expiresTime) || !Number.isFinite(nowTime)) return null
  const diff = expiresTime - nowTime
  if (diff <= 0) return null
  return Math.ceil(diff / ONE_DAY_MS)
}

export function isSubscriptionExpiringSoon(
  expiresAt: string | null | undefined,
  withinDays: number = 7,
  now: Date = new Date()
): boolean {
  const days = getDaysRemaining(expiresAt, now)
  return days !== null && days <= withinDays
}
