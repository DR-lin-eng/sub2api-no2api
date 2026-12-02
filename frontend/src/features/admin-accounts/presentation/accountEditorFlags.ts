import type { Account } from '@/types'

// Account toggles hydrated into the edit dialog from stored extra/credentials.

/** Grok Free OAuth client-tool cache defaults on unless explicitly disabled. */
export function grokClientToolCacheEnabledFor(account: Account, extraKey: string): boolean {
  if (account.platform !== 'grok' || account.type !== 'oauth') return false
  const setting = account.extra?.[extraKey]
  return setting === undefined || setting === true
}

export const GEMINI_EXPLICIT_CACHE_MAX_TTL_CREDENTIAL_KEY = 'explicit_cache_upstream_max_ttl_seconds'

/** Gemini third-party API key opt-in for /v1beta/cachedContents. */
export function geminiExplicitCacheUpstreamFor(account: Account): boolean {
  return account.platform === 'gemini' && account.type === 'apikey' && account.credentials?.explicit_cache_upstream === true
}

/** Hydrate optional Gemini third-party explicit cache max TTL (positive integer seconds). */
export function geminiExplicitCacheUpstreamMaxTTLFor(account: Account): string {
  if (account.platform !== 'gemini' || account.type !== 'apikey') return ''
  const raw = account.credentials?.[GEMINI_EXPLICIT_CACHE_MAX_TTL_CREDENTIAL_KEY]
  if (typeof raw === 'number' && Number.isInteger(raw) && raw > 0) return String(raw)
  if (typeof raw === 'string' && /^[1-9]\d*$/.test(raw.trim())) return raw.trim()
  return ''
}

/** Validate and parse optional Gemini explicit cache max TTL input (blank = unset, positive integer = valid). */
export function parseGeminiExplicitCacheMaxTTL(
  raw: string | number | null | undefined
): { valid: boolean; value: number | null } {
  if (raw === null || raw === undefined) return { valid: true, value: null }
  const trimmed = String(raw).trim()
  if (!trimmed) return { valid: true, value: null }
  if (!/^[1-9]\d*$/.test(trimmed)) return { valid: false, value: null }
  const parsed = Number(trimmed)
  if (!Number.isSafeInteger(parsed) || parsed <= 0) return { valid: false, value: null }
  return { valid: true, value: parsed }
}
