import type { Account } from '@/types'

// Account toggles hydrated into the edit dialog from stored extra/credentials.

/** Grok Free OAuth client-tool cache defaults on unless explicitly disabled. */
export function grokClientToolCacheEnabledFor(account: Account, extraKey: string): boolean {
  if (account.platform !== 'grok' || account.type !== 'oauth') return false
  const setting = account.extra?.[extraKey]
  return setting === undefined || setting === true
}

/** Gemini third-party API key opt-in for /v1beta/cachedContents. */
export function geminiExplicitCacheUpstreamFor(account: Account): boolean {
  return account.platform === 'gemini' && account.type === 'apikey' && account.credentials?.explicit_cache_upstream === true
}
