import { ref } from 'vue'

declare global {
  interface Window {
    __S2A_ASSETS__?: {
      localRetry: boolean
      loading: (pending: boolean) => void
      mounted: () => void
      recoverStartup: () => boolean
    }
  }
}

export const assetRetryURL = ref('')

export function isAssetLoadError(error: Error): boolean {
  return error.name === 'ChunkLoadError' ||
    /Failed to fetch dynamically imported module|Loading (CSS )?chunk|Unable to preload CSS|Importing a module script failed|error loading dynamically imported module/i.test(error.message || '')
}

// After mount a reload could discard a form or replay a payment callback.
// Offer an explicit, same-origin GET instead of reloading from a preload event.
export function handleAssetNavigationError(target?: string, forcePrompt = false): boolean {
  const state = window.__S2A_ASSETS__
  if (!state && !forcePrompt) return false
  if (state?.recoverStartup()) return true
  const url = new URL(window.location.href)
  if (target && /^\/(?![\/\\])/.test(target)) {
    const next = new URL(target, url)
    if (next.origin === url.origin) {
      url.pathname = next.pathname
      url.search = next.search
      url.hash = next.hash
    }
  }
  url.searchParams.set('__asset_try', 'local')
  assetRetryURL.value = url.href
  return true
}
