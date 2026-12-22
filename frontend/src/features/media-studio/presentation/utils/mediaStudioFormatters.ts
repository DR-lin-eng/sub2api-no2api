import type { MediaStudioImagePricing } from '@/features/media-studio/data/datasources/mediaStudioDatasource'
import type { MediaStudioJobErrorCode, MediaStudioMessage } from '@/features/media-studio/presentation/composables/mediaStudioConversation'

export const MAX_MEDIA_PREVIEW_HEIGHT_PX = 384

export function formatMediaStudioMultiplier(value: number): string {
  const numeric = Number.isFinite(value) && value > 0 ? value : 1
  return `${numeric.toFixed(2).replace(/0+$/, '').replace(/\.$/, '')}x`
}

export function formatMediaStudioMultiplierRange(values: number[]): string {
  const valid = values.filter(value => Number.isFinite(value) && value > 0)
  if (valid.length === 0) return '1x'
  const min = Math.min(...valid)
  const max = Math.max(...valid)
  if (Math.abs(max - min) < 0.0001) return formatMediaStudioMultiplier(min)
  return `${formatMediaStudioMultiplier(min)} ~ ${formatMediaStudioMultiplier(max)}`
}

export function formatMediaStudioImagePriceRange(
  pricings: MediaStudioImagePricing[],
  unitSuffix: string,
): string {
  const mins: number[] = []
  const maxs: number[] = []
  let currency = 'USD'
  for (const pricing of pricings) {
    if (pricing.currency) currency = pricing.currency
    if (typeof pricing.min_price === 'number' && Number.isFinite(pricing.min_price)) mins.push(pricing.min_price)
    if (typeof pricing.max_price === 'number' && Number.isFinite(pricing.max_price)) maxs.push(pricing.max_price)
  }
  if (mins.length === 0) return ''
  const min = Math.min(...mins)
  const max = Math.max(...(maxs.length > 0 ? maxs : mins))
  if (Math.abs(max - min) < 0.0001) {
    return `${formatMediaStudioCost(min, currency)}${unitSuffix}`
  }
  return `${formatMediaStudioCost(min, currency)}~${formatMediaStudioCost(max, currency)}${unitSuffix}`
}

export function formatMediaStudioImageTierBreakdown(pricing?: MediaStudioImagePricing): string {
  if (!pricing) return ''
  const currency = pricing.currency || 'USD'
  const tiers: string[] = []
  if (typeof pricing.price_1k === 'number' && Number.isFinite(pricing.price_1k)) {
    tiers.push(`1K ${formatMediaStudioCost(pricing.price_1k, currency)}`)
  }
  if (typeof pricing.price_2k === 'number' && Number.isFinite(pricing.price_2k)) {
    tiers.push(`2K ${formatMediaStudioCost(pricing.price_2k, currency)}`)
  }
  if (typeof pricing.price_4k === 'number' && Number.isFinite(pricing.price_4k)) {
    tiers.push(`4K ${formatMediaStudioCost(pricing.price_4k, currency)}`)
  }
  return tiers.join(' · ')
}

export function formatMediaStudioCost(amount: number, currency?: string): string {
  const value = Number.isFinite(amount) ? amount : 0
  const code = (currency || 'USD').toUpperCase()
  const symbol = code === 'USD' ? '$' : code === 'CNY' ? '¥' : `${code} `
  return `${symbol}${value.toFixed(4).replace(/0+$/, '').replace(/\.$/, '')}`
}

export function formatMediaStudioTime(value: number, locale: string): string {
  try {
    return new Intl.DateTimeFormat(locale, {
      hour: '2-digit',
      minute: '2-digit',
    }).format(new Date(value))
  } catch {
    return ''
  }
}

export function formatMediaStudioElapsed(createdAt: number, completedAt?: number): string {
  if (typeof completedAt !== 'number' || !Number.isFinite(completedAt)) return ''
  const totalSeconds = Math.max(0, (completedAt - createdAt) / 1000)
  if (!Number.isFinite(totalSeconds) || totalSeconds <= 0) return ''
  if (totalSeconds < 60) return `${totalSeconds.toFixed(1)}s`
  const minutes = Math.floor(totalSeconds / 60)
  const seconds = Math.round(totalSeconds % 60)
  return `${minutes}m ${String(seconds).padStart(2, '0')}s`
}

export function formatMediaStudioLiveElapsed(createdAt: number, endAt: number): string {
  const totalSeconds = Math.max(0, Math.round((endAt - createdAt) / 1000))
  if (totalSeconds < 60) return `${totalSeconds}s`
  const minutes = Math.floor(totalSeconds / 60)
  const seconds = totalSeconds % 60
  return `${minutes}m ${String(seconds).padStart(2, '0')}s`
}

export function formatMediaStudioError(
  t: (key: string) => string,
  errorCode?: MediaStudioJobErrorCode,
  fallbackMessage?: string,
  defaultKey = 'mediaStudio.session.failed',
): string {
  switch (errorCode) {
    case 'insufficient_quota':
      return t('mediaStudio.jobs.errorCodes.insufficient_quota')
    case 'unauthorized':
      return t('mediaStudio.jobs.errorCodes.unauthorized')
    case 'rate_limited':
      return t('mediaStudio.jobs.errorCodes.rate_limited')
    case 'content_policy':
      return t('mediaStudio.jobs.errorCodes.content_policy')
    case 'timeout':
      return t('mediaStudio.jobs.errorCodes.timeout')
    case 'upstream':
      return t('mediaStudio.jobs.errorCodes.upstream')
    case 'network':
      return t('mediaStudio.jobs.errorCodes.network')
    case 'unknown':
      return fallbackMessage || t('mediaStudio.jobs.errorCodes.unknown')
    default:
      return fallbackMessage || t(defaultKey)
  }
}

export function ratioNumber(value: string | undefined, fallback: string): number {
  const parse = (input: string): number => {
    const [width, height] = input.replace(/^custom:/, '').split(':').map(part => Number(part))
    return Number.isFinite(width) && Number.isFinite(height) && width > 0 && height > 0
      ? width / height
      : Number.NaN
  }
  const ratio = parse(value || '')
  if (Number.isFinite(ratio)) return ratio
  const fallbackRatio = parse(fallback)
  return Number.isFinite(fallbackRatio) ? fallbackRatio : 1
}

export function imageFrameStyle(aspectRatio: string | undefined, fallback = '1:1') {
  const ratio = ratioNumber(aspectRatio, fallback)
  return {
    aspectRatio: `${ratio}`,
    maxWidth: `min(100%, calc(${MAX_MEDIA_PREVIEW_HEIGHT_PX}px * ${ratio}))`,
  }
}

export function videoFrameStyle(aspectRatio: string | undefined, fallback = '16:9') {
  const ratio = ratioNumber(aspectRatio, fallback)
  return {
    aspectRatio: `${ratio}`,
    maxWidth: `min(100%, calc(${MAX_MEDIA_PREVIEW_HEIGHT_PX}px * ${ratio}))`,
  }
}

export function mediaExtensionForMime(mimeType?: string, fallback: 'png' | 'mp4' = 'png'): string {
  switch ((mimeType || '').toLowerCase()) {
    case 'image/jpeg':
      return 'jpg'
    case 'image/webp':
      return 'webp'
    case 'image/gif':
      return 'gif'
    case 'image/svg+xml':
      return 'svg'
    case 'image/png':
      return 'png'
    case 'video/webm':
      return 'webm'
    case 'video/mp4':
      return 'mp4'
    default:
      return fallback
  }
}

export function downloadMediaSource(src: string, filename: string): void {
  if (!src || typeof document === 'undefined') return
  const link = document.createElement('a')
  link.href = src
  link.download = filename
  link.rel = 'noopener noreferrer'
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
}

export function messageMetaParts(
  message: MediaStudioMessage,
  defaults: {
    model: string
    imageResolution: string
    imageAspectRatio: string
    resolution: string
    videoAspectRatio: string
    duration: number
  },
  t: (key: string, params?: Record<string, unknown>) => string,
): string[] {
  const parts: string[] = [message.model || defaults.model]
  if (message.mode === 'image') {
    const ratio = (message.imageAspectRatio || defaults.imageAspectRatio).replace(/^custom:/, '')
    parts.push(ratio)
    parts.push(message.imageResolution || defaults.imageResolution)
    parts.push(t('mediaStudio.composer.countValue', { count: message.count || 1 }))
  } else if (message.mode === 'video') {
    parts.push(message.aspectRatio || defaults.videoAspectRatio)
    parts.push(message.resolution || defaults.resolution)
    parts.push(t('mediaStudio.composer.durationValue', { count: message.duration || defaults.duration }))
  } else if (message.mode === 'chat') {
    if (message.reasoningEffort) {
      parts.push(`${t('mediaStudio.chat.reasoningEffort')}: ${message.reasoningEffort}`)
    }
    if (message.usage) {
      const promptTokens = message.usage.promptTokens
      const completionTokens = message.usage.completionTokens
      const totalTokens = message.usage.totalTokens
      if (typeof promptTokens === 'number' && typeof completionTokens === 'number') {
        parts.push(`↑${promptTokens} ↓${completionTokens}`)
      } else if (typeof totalTokens === 'number') {
        parts.push(`${totalTokens} tokens`)
      }
    }
  }
  if (message.taskId && message.status !== 'completed') {
    parts.push(message.taskId)
  }
  if (message.cost !== undefined && message.status !== 'failed') {
    parts.push(t(message.status === 'completed' ? 'mediaStudio.session.cost' : 'mediaStudio.session.costHeld', {
      amount: formatMediaStudioCost(message.cost, message.currency),
    }))
  }
  if (message.status === 'completed') {
    const elapsed = formatMediaStudioElapsed(message.createdAt, message.completedAt)
    if (elapsed) parts.push(elapsed)
  }
  return parts.filter(Boolean)
}
