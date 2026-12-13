import { inject, onScopeDispose, provide, ref, watch, type InjectionKey } from 'vue'
import type { AccountUsageInfo } from '@/types'

const ttl = 5 * 60_000

export function createAccountUsageCache(capacity = 512) {
  type Entry = { data: AccountUsageInfo; expires: number }
  const entries = new Map<string, Entry>()
  const pending = new Map<string, Promise<AccountUsageInfo>>()
  const session = ref(0)

  function set(key: string, data: AccountUsageInfo) {
    pending.delete(key)
    entries.delete(key)
    entries.set(key, { data, expires: Date.now() + ttl })
    if (entries.size > capacity) entries.delete(entries.keys().next().value!)
  }

  function get(key: string) {
    const entry = entries.get(key)
    if (!entry) return
    entries.delete(key)
    if (entry.expires <= Date.now()) return
    entries.set(key, entry)
    return entry.data
  }

  function load(key: string, fetch: () => Promise<AccountUsageInfo>) {
    const active = pending.get(key)
    if (active) return active
    const request = Promise.resolve().then(fetch).then(data => {
      if (data != null && pending.get(key) === request) set(key, data)
      return data
    }).finally(() => {
      if (pending.get(key) === request) pending.delete(key)
    })
    pending.set(key, request)
    if (pending.size > capacity) pending.delete(pending.keys().next().value!)
    return request
  }

  function clear() {
    entries.clear()
    pending.clear()
    session.value++
  }
  return { session, get, set, load, clear }
}

export const accountUsageCacheKey: InjectionKey<ReturnType<typeof createAccountUsageCache>> = Symbol('account usage')

export function provideAccountUsageCache(adminID: () => number | undefined) {
  const cache = createAccountUsageCache()
  provide(accountUsageCacheKey, cache)
  watch(adminID, cache.clear, { flush: 'sync' })
  onScopeDispose(cache.clear)
}

export function useAccountUsageCache() {
  return inject(accountUsageCacheKey, createAccountUsageCache, true)
}
