import { getLocaleScopesForRoute, localeLoaders, type LocaleCode, type LocaleScope } from '@/core/i18n'

export type Messages = Record<string, unknown>

// Resolve the production loaders in isolation. A prior route's merged messages
// must never make a missing dependency pass a cold-navigation test.
async function loadScopes(locale: LocaleCode) {
  const loaders = localeLoaders[locale]
  const entries = await Promise.all(Object.entries(loaders).map(async ([scope, load]) => [scope, await load()]))
  return Object.fromEntries(entries) as Record<LocaleScope, Messages>
}

export const localeScopes = { en: await loadScopes('en'), zh: await loadScopes('zh') }

export function messagesForRoute(locale: LocaleCode, route: string): Messages {
  return mergeMessages(getLocaleScopesForRoute(route).map(scope => localeScopes[locale][scope]))
}

export function mergeMessages(parts: readonly Messages[]): Messages {
  const merged: Messages = {}
  for (const part of parts) {
    for (const [key, value] of Object.entries(part)) {
      if (isRecord(merged[key]) && isRecord(value)) {
        merged[key] = mergeMessages([merged[key] as Messages, value])
      } else {
        merged[key] = value
      }
    }
  }
  return merged
}

export function isRecord(value: unknown): value is Messages {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value)
}
