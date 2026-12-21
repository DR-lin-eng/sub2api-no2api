import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from '@/core/routes'
import i18n, { initI18n } from '@/core/i18n'
import { isAssetLoadError } from '@/core/services/frontendAssets'
import { useAppStore } from '@/core/stores/appStore'
import { updateFavicon } from '@/core/services/branding'
import { isIOSDevice } from '@/core/utils/device'
import { installSafeStorageGuards, safeLocalStorage, safeSessionStorage } from '@/core/utils/safeStorage'
import '@/core/themes/style.css'

function initIOSViewportZoomFix() {
  // iOS Safari 在输入框字号小于 16px 时聚焦会自动放大页面，且失焦后不会恢复。
  // 限制 maximum-scale 可阻止该行为；iOS 10+ 用户仍可双指手动缩放，不影响可访问性。
  // 仅在 iOS 设备上注入，避免影响 Android Chrome 的手动缩放能力。
  if (!isIOSDevice()) return

  const viewport = document.querySelector('meta[name="viewport"]')
  if (!viewport) return

  const content = viewport.getAttribute('content') || ''
  if (/maximum-scale/i.test(content)) return
  viewport.setAttribute('content', `${content}, maximum-scale=1.0`)
}

function initThemeClass() {
  const savedTheme = safeLocalStorage.getItem('theme')
  const shouldUseDark =
    savedTheme === 'dark' ||
    (!savedTheme && window.matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.classList.toggle('dark', shouldUseDark)
}

// After startup, a lazy chunk can belong to the previous worker. Share the
// router cooldown and leave the regional fallback in charge during bootstrap.
function recoverStalePreload(event: Event) {
  const key = 'chunk_reload_attempted'
  const now = Date.now()
  if (event.defaultPrevented || now - Number(safeSessionStorage.getItem(key)) < 10000) return
  safeSessionStorage.setItem(key, String(now))
  event.preventDefault()
  window.location.reload()
}

async function bootstrap() {
  // Cloudflare challenge/opaque documents may deny Web Storage synchronously.
  // Install the process-wide fallback before mounting any route component.
  installSafeStorageGuards()

  // Apply theme class globally before app mount to keep all routes consistent.
  initThemeClass()
  initIOSViewportZoomFix()

  const app = createApp(App)
  const pinia = createPinia()
  app.use(pinia)

  // Initialize settings from injected config BEFORE mounting (prevents flash)
  // This must happen after pinia is installed but before router and i18n
  const appStore = useAppStore()
  appStore.initFromInjectedConfig()

  // Set document title immediately after config is loaded
  if (appStore.siteName && appStore.siteName !== 'Sub2API') {
    document.title = `${appStore.siteName} - AI API Gateway`
  }
  updateFavicon(appStore.siteLogo)

  const delivery = window.__S2A_ASSETS__
  delivery?.loading(true)
  try {
    await initI18n()
  } finally {
    delivery?.loading(false)
  }

  app.use(router)
  app.use(i18n)

  // 等待路由器完成初始导航后再挂载，避免竞态条件导致的空白渲染
  await router.isReady()
  app.mount('#app')
  window.addEventListener('vite:preloadError', recoverStalePreload)
  window.__S2A_ASSETS__?.mounted()
}

bootstrap().catch((error) => {
  if (error instanceof Error && isAssetLoadError(error) && window.__S2A_ASSETS__?.recoverStartup()) return
  throw error
})
