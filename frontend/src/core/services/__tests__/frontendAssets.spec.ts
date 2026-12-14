import { afterEach, describe, expect, it, vi } from 'vitest'
import { assetRetryURL, handleAssetNavigationError, isAssetLoadError } from '../frontendAssets'

function useRecovery(starting: boolean) {
  window.__S2A_ASSETS__ = {
    localRetry: false, loading: vi.fn(), mounted: vi.fn(),
    recoverStartup: vi.fn(() => starting),
  }
}

describe('regional asset recovery', () => {
  afterEach(() => {
    assetRetryURL.value = ''
    delete window.__S2A_ASSETS__
  })

  it('only intercepts module and stylesheet errors', () => {
    for (const message of ['Failed to fetch dynamically imported module', 'Unable to preload CSS for /assets/a.css', 'Importing a module script failed.', 'Loading chunk 19 failed']) {
      expect(isAssetLoadError(new Error(message))).toBe(true)
    }
    expect(isAssetLoadError(new Error('Request failed with status code 401'))).toBe(false)
    expect(isAssetLoadError(new Error('Network Error'))).toBe(false)
    expect(handleAssetNavigationError('/home')).toBe(false)
  })

  it('uses the guarded startup fallback once and leaves mounted drafts in place', () => {
    useRecovery(true)
    expect(handleAssetNavigationError('/login')).toBe(true)
    expect(assetRetryURL.value).toBe('')
    useRecovery(false)
    expect(handleAssetNavigationError('/admin/settings?tab=general#site')).toBe(true)
    const retry = new URL(assetRetryURL.value)
    expect(retry.origin).toBe(window.location.origin)
    expect(retry.pathname).toBe('/admin/settings')
    expect(retry.searchParams.get('tab')).toBe('general')
    expect(retry.searchParams.get('__asset_try')).toBe('local')
    expect(retry.hash).toBe('#site')
  })

  it.each(['https://external.example/home', '//external.example', '/\\external.example', 'javascript:bad()'])(
    'does not send recovery to %s', target => {
      useRecovery(false)
      expect(handleAssetNavigationError(target)).toBe(true)
      expect(new URL(assetRetryURL.value).origin).toBe(window.location.origin)
      expect(new URL(assetRetryURL.value).pathname).toBe(window.location.pathname)
    },
  )
})
