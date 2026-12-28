import {
  BILLING_MODE_IMAGE,
  BILLING_MODE_TOKEN,
  BILLING_MODE_VIDEO,
  type BillingMode
} from '@/core/constants/channel'
import { formatScaled } from '@/core/utils/pricing'
import {
  isPeakRateActiveNow,
  resolvePeakOffPeakSchedule,
  type PeakOffPeakSchedule,
  type PeakPricingOptions
} from './plazaPeakPricing'
import type {
  ModelPlazaGroup,
  PlazaModel,
  PlazaModelCapabilities,
  PlazaOfficialPricing
} from '../../data/datasources/modelPlazaDatasource'

export {
  formatTimePricingSummary,
  getTimePricingMultiplierAt,
  groupHasAnyPeakActiveNow,
  groupHasAnyPeakPricing,
  hasModelTimePricing,
  isPeakRateActiveNow,
  parseUtcOffsetMinutes,
  resolvePeakOffPeakSchedule,
  type PeakOffPeakSchedule,
  type PeakPricingOptions
} from './plazaPeakPricing'

export const PER_MILLION = 1_000_000
export const MIN_PRICE_DECIMALS = 2

export type CatalogVendor = 'claude' | 'openai' | 'gemini' | 'deepseek' | 'media' | 'other'
export type RateBucket = 'all' | 'lte05' | 'lte10' | 'gt10'

export interface CatalogGroupOffer {
  group: ModelPlazaGroup
  model: PlazaModel
  baseRate: number
  effectiveRate: number
  isIndependentRate: boolean
  hasCustomRate: boolean
  isPeakActive: boolean
  hasPeakOffPeak: boolean
  offPeakRate: number
  peakRate: number
  offPeakDisplayPrice: string | null
  peakDisplayPrice: string | null
  peakSchedule: PeakOffPeakSchedule
  billingMode: BillingMode
  currency: string
  /** Paid token prices per 1M tokens (already multiplied by effectiveRate). */
  paidInputPerMillion: number | null
  paidOutputPerMillion: number | null
  paidCacheWritePerMillion: number | null
  paidCacheWrite1hPerMillion: number | null
  paidCacheWrite12hPerMillion: number | null
  paidCacheReadPerMillion: number | null
  /** Paid per-request / per-image / per-video-second unit price (lowest tier if intervals exist). */
  paidUnitPrice: number | null
  /** Formatted primary display price for compact lists. */
  displayPrice: string
  /** Numeric key for ascending comparison (lower is cheaper; null = unpriced). */
  comparablePrice: number | null
  isLowest: boolean
}

export interface ModelCatalogEntry {
  key: string
  name: string
  vendor: CatalogVendor
  supportsVideo: boolean
  billingMode: BillingMode
  platforms: string[]
  capabilities: PlazaModelCapabilities | null
  officialPricing: PlazaOfficialPricing | null
  offers: CatalogGroupOffer[]
  bestOffer: CatalogGroupOffer
  minRate: number
  groupCount: number
  hasPeakActive: boolean
  hasPeakOffPeak: boolean
  hasCNY: boolean
  hasUSD: boolean
}

export function effectiveGroupBaseRate(group: Pick<ModelPlazaGroup, 'rate_multiplier' | 'user_rate_multiplier'>): number {
  return group.user_rate_multiplier ?? group.rate_multiplier
}

export function effectiveGroupDisplayRate(
  group: ModelPlazaGroup,
  options?: PeakPricingOptions
): { rate: number; baseRate: number; isPeakActive: boolean; peakMultiplier: number } {
  const baseRate = effectiveGroupBaseRate(group)
  const isPeakActive = isPeakRateActiveNow(group, options?.serverUtcOffset, options?.now)
  const peakMultiplier =
    options?.realtimePeak && isPeakActive && group.peak_rate_multiplier > 0
      ? group.peak_rate_multiplier
      : 1
  return {
    rate: roundRate(baseRate * peakMultiplier),
    baseRate,
    isPeakActive,
    peakMultiplier
  }
}

export function modelBillingMode(model: PlazaModel): BillingMode {
  return (model.pricing?.billing_mode || BILLING_MODE_TOKEN) as BillingMode
}

export function supportsVideo(model: PlazaModel): boolean {
  return model.supports_video === true || modelBillingMode(model) === BILLING_MODE_VIDEO
}

export function matchesPlazaMode(model: PlazaModel, mode: 'all' | BillingMode): boolean {
  if (mode === 'all') return true
  if (mode === BILLING_MODE_VIDEO) return supportsVideo(model)
  if (supportsVideo(model) && !model.pricing) return false
  return modelBillingMode(model) === mode
}

export function effectiveModelRate(
  group: ModelPlazaGroup,
  model: PlazaModel,
  options?: PeakPricingOptions,
  weekdaysOnlyLabel?: string
): {
  rate: number
  baseRate: number
  offPeakRate: number
  peakRate: number
  isIndependent: boolean
  isPeakActive: boolean
  hasCustomRate: boolean
  peakSchedule: PeakOffPeakSchedule
} {
  const mode = modelBillingMode(model)
  const independentVideo = supportsVideo(model) && group.video_rate_independent === true
  const peakSchedule = resolvePeakOffPeakSchedule(
    independentVideo ? { ...group, peak_rate_enabled: false } : group, model, options, weekdaysOnlyLabel
  )
  if (mode === BILLING_MODE_IMAGE && group.image_rate_independent === true) {
    const rate = Math.max(0, group.image_rate_multiplier ?? 1)
    return {
      rate,
      baseRate: rate,
      offPeakRate: rate,
      peakRate: rate,
      isIndependent: true,
      isPeakActive: false,
      hasCustomRate: false,
      peakSchedule
    }
  }
  const baseRate = independentVideo ? Math.max(0, group.video_rate_multiplier ?? 1) : effectiveGroupBaseRate(group)
  const appliedFactor = options?.realtimePeak ? peakSchedule.liveFactor : 1
  const hasCustomRate =
    !independentVideo && group.user_rate_multiplier != null && group.user_rate_multiplier !== group.rate_multiplier
  return {
    rate: roundRate(baseRate * appliedFactor),
    baseRate,
    offPeakRate: roundRate(baseRate * peakSchedule.offPeakFactor),
    peakRate: roundRate(baseRate * peakSchedule.peakFactor),
    isIndependent: independentVideo,
    isPeakActive: peakSchedule.isPeakActiveNow,
    hasCustomRate,
    peakSchedule
  }
}

export function inferModelVendor(model: PlazaModel): CatalogVendor {
  const mode = modelBillingMode(model)
  const lower = model.name.trim().toLowerCase()
  if (
    mode === BILLING_MODE_IMAGE ||
    supportsVideo(model) ||
    lower.includes('image') ||
    lower.includes('dall-e') ||
    lower.includes('imagen') ||
    lower.includes('sora') ||
    lower.includes('veo') ||
    lower.includes('flux') ||
    lower.includes('midjourney')
  ) {
    return 'media'
  }
  if (lower.includes('claude') || model.platform === 'anthropic') {
    return 'claude'
  }
  if (
    lower.startsWith('gpt') ||
    lower.startsWith('o1') ||
    lower.startsWith('o3') ||
    lower.startsWith('o4') ||
    lower.includes('codex') ||
    lower.includes('chatgpt') ||
    model.platform === 'openai'
  ) {
    return 'openai'
  }
  if (lower.includes('gemini') || lower.includes('gemma') || model.platform === 'gemini') {
    return 'gemini'
  }
  if (lower.includes('deepseek') || model.platform === 'deepseek') {
    return 'deepseek'
  }
  return 'other'
}

export function matchesRateBucket(rate: number, bucket: RateBucket): boolean {
  if (bucket === 'all') return true
  if (bucket === 'lte05') return rate <= 0.5 + 1e-9
  if (bucket === 'lte10') return rate <= 1.0 + 1e-9
  if (bucket === 'gt10') return rate > 1.0 + 1e-9
  return true
}

export function formatContextThreshold(tokens?: number | null): string {
  if (!tokens || tokens <= 0) return ''
  if (tokens >= 1_000_000) {
    return `${trimTrailingZeros(tokens / 1_000_000)}M`
  }
  if (tokens >= 1_000) {
    return `${trimTrailingZeros(tokens / 1_000)}K`
  }
  return String(tokens)
}

function trimTrailingZeros(n: number): string {
  return String(Math.round(n * 100) / 100)
}

function roundRate(n: number): number {
  return Math.round(n * 10000) / 10000
}

function resolvePrimaryTokenPrices(model: PlazaModel): {
  input: number | null
  output: number | null
} {
  const pricing = model.pricing
  if (!pricing) return { input: null, output: null }
  if (pricing.intervals && pricing.intervals.length > 0) {
    const first = pricing.intervals[0]
    return {
      input: first.input_price ?? pricing.input_price ?? null,
      output: first.output_price ?? pricing.output_price ?? null
    }
  }
  return {
    input: pricing.input_price ?? null,
    output: pricing.output_price ?? null
  }
}

function resolvePrimaryUnitPrice(model: PlazaModel): number | null {
  const pricing = model.pricing
  if (!pricing) return null
  const intervalPrices = (pricing.intervals ?? [])
    .map((iv) => iv.per_request_price)
    .filter((v): v is number => v != null)
  if (intervalPrices.length > 0) {
    return Math.min(...intervalPrices)
  }
  return pricing.per_request_price ?? null
}

function formatOfferPrice(
  mode: BillingMode,
  currency: string,
  paidInput: number | null,
  paidOutput: number | null,
  paidUnit: number | null,
  unitSuffixes?: { image: string; video: string; request: string }
): string {
  if (mode === BILLING_MODE_TOKEN) {
    if (paidInput == null && paidOutput == null) return '-'
    const inStr = paidInput != null ? formatScaled(paidInput, 1, MIN_PRICE_DECIMALS, currency) : '-'
    const outStr = paidOutput != null ? formatScaled(paidOutput, 1, MIN_PRICE_DECIMALS, currency) : '-'
    return `${inStr} / ${outStr}`
  }
  if (paidUnit == null) return '-'
  const suffix =
    mode === BILLING_MODE_VIDEO
      ? (unitSuffixes?.video ?? '/s')
      : mode === BILLING_MODE_IMAGE
        ? (unitSuffixes?.image ?? '/img')
        : (unitSuffixes?.request ?? '/req')
  return `${formatScaled(paidUnit, 1, MIN_PRICE_DECIMALS, currency)} ${suffix}`.trim()
}

/**
 * Builds the deduplicated Model-First Catalog by merging same-name models across all
 * visible groups (case-insensitive key) and ranking group offers by paid price ascending.
 */
export function buildModelCatalog(
  groups: ModelPlazaGroup[],
  capabilitiesMap?: Record<string, PlazaModelCapabilities | null> | null,
  options?: PeakPricingOptions & {
    unitSuffixes?: { image: string; video: string; request: string }
    weekdaysOnlyLabel?: string
  }
): ModelCatalogEntry[] {
  const bucketMap = new Map<
    string,
    {
      name: string
      platforms: Set<string>
      vendor: CatalogVendor
      officialPricing: PlazaOfficialPricing | null
      offers: CatalogGroupOffer[]
    }
  >()

  for (const group of groups) {
    for (const model of group.models) {
      const key = model.name.trim().toLowerCase()
      if (!key) continue
      const mode = modelBillingMode(model)
      const rateInfo = effectiveModelRate(group, model, options, options?.weekdaysOnlyLabel)
      const currency = model.currency || ''

      let paidInputPerMillion: number | null = null
      let paidOutputPerMillion: number | null = null
      let paidCacheWritePerMillion: number | null = null
      let paidCacheWrite1hPerMillion: number | null = null
      let paidCacheWrite12hPerMillion: number | null = null
      let paidCacheReadPerMillion: number | null = null
      let paidUnitPrice: number | null = null
      let comparablePrice: number | null = null
      let offPeakDisplayPrice: string | null = null
      let peakDisplayPrice: string | null = null

      if (mode === BILLING_MODE_TOKEN) {
        const primary = resolvePrimaryTokenPrices(model)
        if (primary.input != null) {
          paidInputPerMillion = primary.input * rateInfo.rate * PER_MILLION
        }
        if (primary.output != null) {
          paidOutputPerMillion = primary.output * rateInfo.rate * PER_MILLION
        }
        if (model.pricing?.cache_write_price != null) {
          paidCacheWritePerMillion = model.pricing.cache_write_price * rateInfo.rate * PER_MILLION
        }
        if (model.pricing?.cache_write_1h_price != null) {
          paidCacheWrite1hPerMillion = model.pricing.cache_write_1h_price * rateInfo.rate * PER_MILLION
        }
        if (model.pricing?.cache_write_12h_price != null) {
          paidCacheWrite12hPerMillion = model.pricing.cache_write_12h_price * rateInfo.rate * PER_MILLION
        }
        if (model.pricing?.cache_read_price != null) {
          paidCacheReadPerMillion = model.pricing.cache_read_price * rateInfo.rate * PER_MILLION
        }
        if (rateInfo.peakSchedule.hasPeakOffPeak && (primary.input != null || primary.output != null)) {
          offPeakDisplayPrice = formatOfferPrice(
            mode,
            currency,
            primary.input != null ? primary.input * rateInfo.offPeakRate * PER_MILLION : null,
            primary.output != null ? primary.output * rateInfo.offPeakRate * PER_MILLION : null,
            null,
            options?.unitSuffixes
          )
          peakDisplayPrice = formatOfferPrice(
            mode,
            currency,
            primary.input != null ? primary.input * rateInfo.peakRate * PER_MILLION : null,
            primary.output != null ? primary.output * rateInfo.peakRate * PER_MILLION : null,
            null,
            options?.unitSuffixes
          )
        }
        // Standard blended comparison metric (input + output) for sorting offers of the same model.
        if (paidInputPerMillion != null || paidOutputPerMillion != null) {
          comparablePrice = (paidInputPerMillion ?? 0) + (paidOutputPerMillion ?? 0)
        }
      } else {
        const rawUnit = resolvePrimaryUnitPrice(model)
        if (rawUnit != null) {
          paidUnitPrice = rawUnit * rateInfo.rate
          comparablePrice = paidUnitPrice
        }
      }

      const offer: CatalogGroupOffer = {
        group,
        model,
        baseRate: rateInfo.baseRate,
        effectiveRate: rateInfo.rate,
        isIndependentRate: rateInfo.isIndependent,
        hasCustomRate: rateInfo.hasCustomRate,
        isPeakActive: rateInfo.isPeakActive,
        hasPeakOffPeak: rateInfo.peakSchedule.hasPeakOffPeak,
        offPeakRate: rateInfo.offPeakRate,
        peakRate: rateInfo.peakRate,
        offPeakDisplayPrice,
        peakDisplayPrice,
        peakSchedule: rateInfo.peakSchedule,
        billingMode: mode,
        currency,
        paidInputPerMillion,
        paidOutputPerMillion,
        paidCacheWritePerMillion,
        paidCacheWrite1hPerMillion,
        paidCacheWrite12hPerMillion,
        paidCacheReadPerMillion,
        paidUnitPrice,
        displayPrice: formatOfferPrice(
          mode,
          currency,
          paidInputPerMillion,
          paidOutputPerMillion,
          paidUnitPrice,
          options?.unitSuffixes
        ),
        comparablePrice,
        isLowest: false
      }

      let bucket = bucketMap.get(key)
      if (!bucket) {
        bucket = {
          name: model.name,
          platforms: new Set<string>(),
          vendor: inferModelVendor(model),
          officialPricing: model.official_pricing ?? null,
          offers: []
        }
        bucketMap.set(key, bucket)
      }
      bucket.platforms.add(model.platform)
      if (supportsVideo(model)) bucket.vendor = 'media'
      if (!bucket.officialPricing && model.official_pricing) {
        bucket.officialPricing = model.official_pricing
      }
      // Avoid duplicate entry for the exact same (group.id, model.platform)
      const existingIdx = bucket.offers.findIndex(
        (o) => o.group.id === group.id && o.model.platform === model.platform
      )
      if (existingIdx === -1) {
        bucket.offers.push(offer)
      }
    }
  }

  const entries: ModelCatalogEntry[] = []
  for (const [key, bucket] of bucketMap.entries()) {
    // Keep like units together. A per-second price cannot undercut a token quote.
    bucket.offers.sort((a, b) => {
      const aPriced = a.comparablePrice != null
      const bPriced = b.comparablePrice != null
      if (aPriced !== bPriced) return aPriced ? -1 : 1
      if (a.billingMode !== b.billingMode) return a.billingMode.localeCompare(b.billingMode)
      if (a.currency === b.currency && a.comparablePrice != null && b.comparablePrice != null) {
        if (Math.abs(a.comparablePrice - b.comparablePrice) > 1e-9) {
          return a.comparablePrice - b.comparablePrice
        }
      }
      if (Math.abs(a.effectiveRate - b.effectiveRate) > 1e-9) {
        return a.effectiveRate - b.effectiveRate
      }
      return a.group.name.localeCompare(b.group.name)
    })

    // Only compare prices expressed in the same unit and currency.
    const lowestMarked = new Set<string>()
    for (const offer of bucket.offers) {
      const curKey = `${offer.billingMode}:${offer.currency || 'USD'}`
      if (offer.comparablePrice != null && !lowestMarked.has(curKey)) {
        offer.isLowest = true
        lowestMarked.add(curKey)
      }
    }
    const bestOffer = bucket.offers[0]
    const minRate = Math.min(...bucket.offers.map((o) => o.effectiveRate))
    const uniqueGroupIds = new Set(bucket.offers.map((o) => o.group.id))
    const hasCNY = bucket.offers.some((o) => o.currency === 'CNY')
    const hasUSD = bucket.offers.some((o) => o.currency !== 'CNY')

    entries.push({
      key,
      name: bucket.name,
      vendor: bucket.vendor,
      supportsVideo: bucket.offers.some((offer) => supportsVideo(offer.model)),
      billingMode: bestOffer.billingMode,
      platforms: [...bucket.platforms].sort(),
      capabilities: capabilitiesMap?.[key] ?? null,
      officialPricing: bucket.officialPricing,
      offers: bucket.offers,
      bestOffer,
      minRate,
      groupCount: uniqueGroupIds.size,
      hasPeakActive: bucket.offers.some((o) => o.isPeakActive),
      hasPeakOffPeak: bucket.offers.some((o) => o.hasPeakOffPeak),
      hasCNY,
      hasUSD
    })
  }

  return entries
}

export type CatalogSortMode = 'recommended' | 'price_asc' | 'groups_desc' | 'name_asc'

export function sortModelCatalog(entries: ModelCatalogEntry[], sortMode: CatalogSortMode): ModelCatalogEntry[] {
  return [...entries].sort((a, b) => {
    if (sortMode === 'name_asc') {
      return a.name.localeCompare(b.name)
    }
    if (sortMode === 'groups_desc') {
      if (b.groupCount !== a.groupCount) return b.groupCount - a.groupCount
      return a.name.localeCompare(b.name)
    }
    if (sortMode === 'price_asc') {
      const ta = a.billingMode === BILLING_MODE_TOKEN
      const tb = b.billingMode === BILLING_MODE_TOKEN
      if (ta !== tb) return ta ? -1 : 1
      const pa = a.bestOffer.comparablePrice
      const pb = b.bestOffer.comparablePrice
      if (pa != null && pb != null && Math.abs(pa - pb) > 1e-9) return pa - pb
      if (pa != null && pb == null) return -1
      if (pa == null && pb != null) return 1
      return a.name.localeCompare(b.name)
    }
    // recommended: token models first, then higher official output price (flagship first),
    // then more available groups, then name desc.
    const ta = a.billingMode === BILLING_MODE_TOKEN
    const tb = b.billingMode === BILLING_MODE_TOKEN
    if (ta !== tb) return ta ? -1 : 1
    const oa = a.officialPricing?.output_price ?? null
    const ob = b.officialPricing?.output_price ?? null
    if (oa != null && ob != null && oa !== ob) return ob - oa
    if (oa != null && ob == null) return -1
    if (oa == null && ob != null) return 1
    if (b.groupCount !== a.groupCount) return b.groupCount - a.groupCount
    return a.name.localeCompare(b.name)
  })
}

export function sortPlazaGroupsForSidebar(
  groups: ModelPlazaGroup[],
  options?: PeakPricingOptions
): ModelPlazaGroup[] {
  return [...groups].sort((a, b) => {
    const sa = a.sort_order ?? 0
    const sb = b.sort_order ?? 0
    if (sa !== sb) return sa - sb
    const ra = effectiveGroupDisplayRate(a, options).rate
    const rb = effectiveGroupDisplayRate(b, options).rate
    if (Math.abs(ra - rb) > 1e-9) return ra - rb
    return a.name.localeCompare(b.name)
  })
}
