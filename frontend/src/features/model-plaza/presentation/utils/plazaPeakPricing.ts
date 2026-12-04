import { BILLING_MODE_TOKEN } from '@/core/constants/channel'
import { formatPeakRateWindow, hasPeakRate, serverTimezoneLabel } from '@/core/utils/peak-rate'
import type { UserChannelTimePricing } from '@/features/channels-user/data/datasources/channelsUserDatasource'
import type { ModelPlazaGroup, PlazaModel } from '../../data/datasources/modelPlazaDatasource'

export interface PeakPricingOptions {
  realtimePeak?: boolean
  serverUtcOffset?: string | null
  now?: Date
}

export interface PeakOffPeakSchedule {
  /** True when group peak_rate or model time_pricing produces distinct time-based pricing. */
  hasPeakOffPeak: boolean
  hasGroupPeak: boolean
  hasTimePricing: boolean
  isGroupPeakActive: boolean
  isTimePricingActive: boolean
  liveTimePricingMultiplier: number
  /** Combined live time-of-day multiplier factor right now (groupPeakFactor * timePricingFactor). */
  liveFactor: number
  /** True when currently in a peak (higher-priced) period. */
  isPeakActiveNow: boolean
  /** True when currently in a discounted (< 1x) off-peak period. */
  isOffPeakDiscountNow: boolean
  /** Lowest recurring factor (off-peak / valley). */
  offPeakFactor: number
  /** Highest recurring factor (peak). */
  peakFactor: number
  groupPeakWindowText: string
  timePricingWindowText: string
  /** Combined human-readable schedule summary. */
  summaryText: string
}

const WEEKEND_SHORT_NAMES = new Set(['sat', 'sun'])

/** Parses "+08:00" / "-05:30" / "Z" into UTC offset minutes. */
export function parseUtcOffsetMinutes(utcOffset?: string | null): number | null {
  if (!utcOffset) return null
  const trimmed = utcOffset.trim().toUpperCase()
  if (trimmed === 'Z' || trimmed === '+00:00' || trimmed === '-00:00') return 0
  const m = /^([+-])(\d{2}):?(\d{2})$/.exec(trimmed)
  if (!m) return null
  const sign = m[1] === '-' ? -1 : 1
  const hours = Number(m[2])
  const mins = Number(m[3])
  if (Number.isNaN(hours) || Number.isNaN(mins) || hours > 14 || mins >= 60) return null
  return sign * (hours * 60 + mins)
}

export function parseHHMMToMinutes(hhmm?: string | null, allowEndMidnight = false): number | null {
  if (!hhmm) return null
  const trimmed = hhmm.trim()
  if (allowEndMidnight && (trimmed === '00:00' || trimmed === '24:00')) {
    return 24 * 60
  }
  const m = /^(\d{1,2}):(\d{2})$/.exec(trimmed)
  if (!m) return null
  const h = Number(m[1])
  const min = Number(m[2])
  if (h < 0 || h > 23 || min < 0 || min > 59) return null
  return h * 60 + min
}

function roundFactor(n: number): number {
  return Math.round(n * 10000) / 10000
}

/**
 * Evaluates whether a group's peak window [peak_start, peak_end) is currently active
 * in the server timezone (`server_utc_offset`). Falls back to local time if offset is absent.
 */
export function isPeakRateActiveNow(
  group: Pick<ModelPlazaGroup, 'peak_rate_enabled' | 'peak_start' | 'peak_end' | 'peak_rate_multiplier'>,
  serverUtcOffset?: string | null,
  now: Date = new Date()
): boolean {
  if (!hasPeakRate(group)) return false
  const startMin = parseHHMMToMinutes(group.peak_start)
  const endMin = parseHHMMToMinutes(group.peak_end)
  if (startMin == null || endMin == null || endMin <= startMin) return false

  const offsetMinutes = parseUtcOffsetMinutes(serverUtcOffset)
  let currentMinutes: number
  if (offsetMinutes != null) {
    const shifted = new Date(now.getTime() + offsetMinutes * 60_000)
    currentMinutes = shifted.getUTCHours() * 60 + shifted.getUTCMinutes()
  } else {
    currentMinutes = now.getHours() * 60 + now.getMinutes()
  }
  return currentMinutes >= startMin && currentMinutes < endMin
}

export function hasModelTimePricing(model?: Pick<PlazaModel, 'pricing'> | null): boolean {
  return Boolean(model?.pricing?.time_pricing?.periods?.length)
}

function zonedClockAt(timezone: string, now: Date): { weekday: string; seconds: number } | null {
  const tz = timezone?.trim()
  if (!tz) return null
  try {
    const fmt = new Intl.DateTimeFormat('en-US', {
      timeZone: tz,
      weekday: 'short',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
      hourCycle: 'h23'
    })
    const parts = fmt.formatToParts(now)
    let weekday = ''
    let hour = 0
    let minute = 0
    let second = 0
    for (const part of parts) {
      if (part.type === 'weekday') weekday = part.value.toLowerCase()
      else if (part.type === 'hour') hour = Number(part.value) % 24
      else if (part.type === 'minute') minute = Number(part.value)
      else if (part.type === 'second') second = Number(part.value)
    }
    if (Number.isNaN(hour) || Number.isNaN(minute) || Number.isNaN(second)) return null
    return { weekday, seconds: hour * 3600 + minute * 60 + second }
  } catch {
    return null
  }
}

/**
 * Evaluates a model's `time_pricing` multiplier at `now` in its configured IANA timezone.
 * Mirrors backend `ChannelTimePricing.MultiplierAt`: half-open [start, end), end=00:00 means 24:00,
 * weekdays_only skips Saturday/Sunday.
 */
export function getTimePricingMultiplierAt(
  tp?: UserChannelTimePricing | null,
  now: Date = new Date()
): number {
  if (!tp || !tp.periods?.length) return 1
  const clock = zonedClockAt(tp.timezone, now)
  if (!clock) return 1
  if (tp.weekdays_only && WEEKEND_SHORT_NAMES.has(clock.weekday)) {
    return 1
  }
  for (const period of tp.periods) {
    const startMin = parseHHMMToMinutes(period.start_time, false)
    const endMin = parseHHMMToMinutes(period.end_time, true)
    if (startMin == null || endMin == null || endMin <= startMin) continue
    if (clock.seconds >= startMin * 60 && clock.seconds < endMin * 60) {
      return Math.max(0, period.multiplier)
    }
  }
  return 1
}

export function formatTimePricingSummary(
  tp?: UserChannelTimePricing | null,
  weekdaysOnlyLabel?: string
): string {
  if (!tp || !tp.periods?.length) return ''
  const periods = tp.periods.map((p) => `${p.start_time}-${p.end_time} ×${p.multiplier}`).join(', ')
  const scope = tp.weekdays_only && weekdaysOnlyLabel ? ` ${weekdaysOnlyLabel}` : ''
  return `${periods} (${tp.timezone})${scope}`
}

function timePricingBounds(tp: UserChannelTimePricing): { min: number; max: number } {
  const values: number[] = []
  let coveredMinutes = 0
  for (const period of tp.periods) {
    const startMin = parseHHMMToMinutes(period.start_time, false)
    const endMin = parseHHMMToMinutes(period.end_time, true)
    if (startMin == null || endMin == null || endMin <= startMin) continue
    coveredMinutes += endMin - startMin
    values.push(Math.max(0, period.multiplier))
  }
  if (values.length === 0) return { min: 1, max: 1 }
  // Outside configured periods (or on weekends when weekdays_only=true), multiplier defaults to 1x.
  if (tp.weekdays_only || coveredMinutes < 24 * 60) {
    values.push(1)
  }
  return {
    min: Math.min(...values),
    max: Math.max(...values)
  }
}

export function resolvePeakOffPeakSchedule(
  group: Pick<ModelPlazaGroup, 'peak_rate_enabled' | 'peak_start' | 'peak_end' | 'peak_rate_multiplier'>,
  model?: Pick<PlazaModel, 'pricing'> | null,
  options?: PeakPricingOptions,
  weekdaysOnlyLabel?: string
): PeakOffPeakSchedule {
  const mode = model?.pricing?.billing_mode || BILLING_MODE_TOKEN
  const isToken = mode === BILLING_MODE_TOKEN
  const now = options?.now ?? new Date()

  const hasGroupPeak = isToken && hasPeakRate(group)
  const isGroupPeakActive = hasGroupPeak && isPeakRateActiveNow(group, options?.serverUtcOffset, now)
  const groupMult = hasGroupPeak ? Math.max(0, group.peak_rate_multiplier ?? 1) : 1
  const groupOffPeakFactor = hasGroupPeak ? Math.min(1, groupMult) : 1
  const groupPeakFactor = hasGroupPeak ? Math.max(1, groupMult) : 1
  const liveGroupFactor = isGroupPeakActive ? groupMult : 1
  const groupPeakWindowText = hasGroupPeak
    ? formatPeakRateWindow(group, serverTimezoneLabel(options?.serverUtcOffset))
    : ''

  const tp = isToken ? model?.pricing?.time_pricing ?? null : null
  const hasTimePricing = Boolean(tp && tp.periods?.length)
  const liveTimePricingMultiplier = hasTimePricing ? getTimePricingMultiplierAt(tp, now) : 1
  const isTimePricingActive = hasTimePricing && Math.abs(liveTimePricingMultiplier - 1) > 1e-9
  const tpBounds = hasTimePricing && tp ? timePricingBounds(tp) : { min: 1, max: 1 }
  const timePricingWindowText = hasTimePricing ? formatTimePricingSummary(tp, weekdaysOnlyLabel) : ''

  const offPeakFactor = roundFactor(groupOffPeakFactor * tpBounds.min)
  const peakFactor = roundFactor(groupPeakFactor * tpBounds.max)
  const liveFactor = roundFactor(liveGroupFactor * liveTimePricingMultiplier)
  const hasPeakOffPeak = (hasGroupPeak || hasTimePricing) && Math.abs(peakFactor - offPeakFactor) > 1e-9

  const isPeakActiveNow =
    hasPeakOffPeak &&
    ((isGroupPeakActive && groupMult > 1 + 1e-9) ||
      (isTimePricingActive && liveTimePricingMultiplier > 1 + 1e-9) ||
      (liveFactor >= peakFactor - 1e-9 && liveFactor > offPeakFactor + 1e-9))

  const isOffPeakDiscountNow = !isPeakActiveNow && hasPeakOffPeak && liveFactor < 1 - 1e-9

  const parts = [groupPeakWindowText, timePricingWindowText].filter(Boolean)
  return {
    hasPeakOffPeak,
    hasGroupPeak,
    hasTimePricing,
    isGroupPeakActive,
    isTimePricingActive,
    liveTimePricingMultiplier,
    liveFactor,
    isPeakActiveNow,
    isOffPeakDiscountNow,
    offPeakFactor,
    peakFactor,
    groupPeakWindowText,
    timePricingWindowText,
    summaryText: parts.join(' · ')
  }
}

export function groupHasAnyPeakPricing(group: ModelPlazaGroup): boolean {
  if (hasPeakRate(group)) return true
  return (group.models ?? []).some(
    (m) => (m.pricing?.billing_mode || BILLING_MODE_TOKEN) === BILLING_MODE_TOKEN && hasModelTimePricing(m)
  )
}

export function groupHasAnyPeakActiveNow(group: ModelPlazaGroup, options?: PeakPricingOptions): boolean {
  const now = options?.now ?? new Date()
  if (
    isPeakRateActiveNow(group, options?.serverUtcOffset, now) &&
    (group.peak_rate_multiplier ?? 1) > 1 + 1e-9
  ) {
    return true
  }
  return (group.models ?? []).some((m) => {
    if ((m.pricing?.billing_mode || BILLING_MODE_TOKEN) !== BILLING_MODE_TOKEN) return false
    if (!hasModelTimePricing(m)) return false
    return getTimePricingMultiplierAt(m.pricing!.time_pricing!, now) > 1 + 1e-9
  })
}
