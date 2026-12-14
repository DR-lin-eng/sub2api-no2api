// Loaded before Vite's tags. Do not retry an API request or start a second Vue app.
(() => {
  const script = document.currentScript
  const prefix = script.dataset.assetPrefix
  const localRetry = !prefix
  const entry = script.dataset.assetEntry
  let timer
  let done = false
  let recovering = false

  function failed() {
    if (done) return false
    if (recovering) return true
    recovering = true
    clearTimeout(timer)
    if (!localRetry && navigator.onLine !== false) {
      const url = new URL(location.href)
      url.searchParams.set('__asset_try', 'local')
      location.replace(url.href)
    } else {
      const show = () => {
        const root = document.getElementById('app')
        if (!root || root.hasAttribute('data-v-app')) return
        const link = document.createElement('a')
        const retry = new URL(location.href)
        retry.searchParams.set('__asset_try', 'local')
        link.href = retry.href
        link.textContent = navigator.language.startsWith('zh') ? '页面资源加载失败，点此重试' : 'Page resources could not load. Retry'
        root.replaceChildren(link)
      }
      if (document.body) show()
      else document.addEventListener('DOMContentLoaded', show, { once: true })
    }
    return true
  }

  function onError(event) {
    const el = event.target
    if (el instanceof HTMLScriptElement && (el.src === entry || (localRetry && el.type === 'module'))) failed()
    if (el instanceof HTMLLinkElement && el.rel === 'stylesheet' && el.href.startsWith(prefix || location.origin + '/assets/')) failed()
  }

  function onPreloadError(event) {
    const message = event.payload?.message || ''
    if (/Failed to fetch dynamically imported module|Unable to preload CSS|Importing a module script failed|error loading dynamically imported module/i.test(message)) failed()
  }

  function onTimeout() {
    if (done || recovering) return
    if (document.hidden) timer = setTimeout(onTimeout, 5000)
    else failed()
  }

  // Time only asset loading. Initial route guards can legitimately spend
  // longer waiting for a session, a setup check or permissions.
  function loading(pending) {
    clearTimeout(timer)
    if (pending && !done && !recovering) timer = setTimeout(onTimeout, localRetry ? 15000 : 6000)
  }
  loading(true)
  window.addEventListener('error', onError, true)
  window.addEventListener('vite:preloadError', onPreloadError)
  window.__S2A_ASSETS__ = {
    localRetry,
    loading,
    recoverStartup: failed,
    mounted() {
      done = true
      clearTimeout(timer)
      window.removeEventListener('error', onError, true)
      window.removeEventListener('vite:preloadError', onPreloadError)
    },
  }
  if (localRetry) {
    const url = new URL(location.href)
    url.searchParams.delete('__asset_try')
    try { history.replaceState(history.state, '', url.href) } catch { /* The local-only URL is safe to keep. */ }
  }
})()
