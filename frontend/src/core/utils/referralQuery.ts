import type { LocationQuery, RouteLocationRaw } from 'vue-router'
import { pickOAuthAffiliateCode, storeAffiliateReferralCode } from '@/core/utils/oauthAffiliate'

export const PROMO_PASSTHROUGH_QUERY_KEYS = [
  'aff',
  'aff_code',
  'ref',
  'code',
  'promo',
  'promo_code',
  'invitation_code',
  'utm_source',
  'utm_medium',
  'utm_campaign',
  'utm_content',
  'utm_term',
] as const

const CODE_RESERVED_PATH_PREFIXES = ['/auth/', '/oauth/', '/reset-password']

export function isCodeReservedPath(path?: string): boolean {
  if (!path) return false
  return CODE_RESERVED_PATH_PREFIXES.some((prefix) => path.startsWith(prefix))
}

function firstNonEmptyString(value: unknown): string {
  const raw = Array.isArray(value) ? value[0] : value
  return typeof raw === 'string' ? raw.trim() : ''
}

/**
 * Normalize query params from Vue Router `route.query`, falling back to
 * `window.location.search` when mounted without a router instance.
 */
export function readQueryRecord(
  routeQuery?: LocationQuery | Record<string, unknown> | null,
): Record<string, string> {
  const result: Record<string, string> = {}

  if (routeQuery && typeof routeQuery === 'object') {
    for (const [key, val] of Object.entries(routeQuery)) {
      const normalized = firstNonEmptyString(val)
      if (normalized) {
        result[key] = normalized
      }
    }
    if (Object.keys(result).length > 0) {
      return result
    }
  }

  if (typeof window !== 'undefined' && typeof window.location?.search === 'string' && window.location.search) {
    const params = new URLSearchParams(window.location.search)
    params.forEach((value, key) => {
      const normalized = value.trim()
      if (normalized && !(key in result)) {
        result[key] = normalized
      }
    })
  }

  return result
}

export function extractReferralCodeFromQuery(
  query: LocationQuery | Record<string, unknown> | null | undefined,
  path?: string,
): string {
  const record = query && typeof query === 'object' ? readQueryRecord(query) : {}
  if (isCodeReservedPath(path)) {
    return pickOAuthAffiliateCode(record.aff, record.aff_code, record.ref)
  }
  return pickOAuthAffiliateCode(record.aff, record.aff_code, record.ref, record.code)
}

export function captureAffiliateReferralFromQuery(
  query: LocationQuery | Record<string, unknown> | null | undefined,
  path?: string,
): string {
  const code = extractReferralCodeFromQuery(query, path)
  if (code) {
    storeAffiliateReferralCode(code)
  }
  return code
}

export function pickPreservedPromoQuery(
  query: LocationQuery | Record<string, unknown> | null | undefined,
  path?: string,
): Record<string, string> {
  const source = query && typeof query === 'object' ? readQueryRecord(query) : {}
  const skipCode = isCodeReservedPath(path)
  const preserved: Record<string, string> = {}

  for (const key of PROMO_PASSTHROUGH_QUERY_KEYS) {
    if (key === 'code' && skipCode) continue
    const val = source[key]
    if (val) {
      preserved[key] = val
    }
  }

  return preserved
}

/**
 * Returns a plain path string when no promotional/referral params exist (keeping
 * `<router-link :to="...">` backward-compatible with string assertions), or
 * `{ path, query }` when passthrough parameters are present.
 */
export function buildPreservedRouteLocation(
  targetPath: string,
  query?: LocationQuery | Record<string, unknown> | null,
  currentPath?: string,
): RouteLocationRaw {
  const preserved = pickPreservedPromoQuery(query, currentPath)
  if (Object.keys(preserved).length === 0) {
    return targetPath
  }
  return {
    path: targetPath,
    query: preserved,
  }
}
