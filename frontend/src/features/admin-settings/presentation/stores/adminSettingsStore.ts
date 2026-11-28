import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getSettings } from '@/features/admin-settings/data/datasources/adminSettingsQueries'
import { getConfig as getAdminPaymentConfig } from '@/features/admin-orders/data/datasources/adminPaymentQueries'
import { safeLocalStorage } from '@/core/utils/safeStorage'
import type { CustomMenuItem } from '@/types'

const OPS_MONITORING_CACHE_KEY = 'ops_monitoring_enabled_cached'
const OPS_REALTIME_CACHE_KEY = 'ops_realtime_monitoring_enabled_cached'
const OPS_QUERY_MODE_CACHE_KEY = 'ops_query_mode_default_cached'
const PAYMENT_ENABLED_CACHE_KEY = 'payment_enabled_cached'

export const useAdminSettingsStore = defineStore('adminSettings', () => {
  const loaded = ref(false)
  const loading = ref(false)

  const readCachedBool = (key: string, defaultValue: boolean): boolean => {
    const raw = safeLocalStorage.getItem(key)
    if (raw === 'true') return true
    if (raw === 'false') return false
    return defaultValue
  }

  const writeCachedBool = (key: string, value: boolean) => {
    safeLocalStorage.setItem(key, value ? 'true' : 'false')
  }

  const readCachedString = (key: string, defaultValue: string): string => {
    const raw = safeLocalStorage.getItem(key)
    if (typeof raw === 'string' && raw.length > 0) return raw
    return defaultValue
  }

  const writeCachedString = (key: string, value: string) => {
    safeLocalStorage.setItem(key, value)
  }

  // Default open, but honor cached value to reduce UI flicker on first paint.
  const opsMonitoringEnabled = ref(readCachedBool(OPS_MONITORING_CACHE_KEY, true))
  const opsRealtimeMonitoringEnabled = ref(readCachedBool(OPS_REALTIME_CACHE_KEY, true))
  const opsQueryModeDefault = ref(readCachedString(OPS_QUERY_MODE_CACHE_KEY, 'auto'))
  const paymentEnabled = ref(readCachedBool(PAYMENT_ENABLED_CACHE_KEY, false))
  const customMenuItems = ref<CustomMenuItem[]>([])

  async function fetch(force = false): Promise<void> {
    if (loaded.value && !force) return
    if (loading.value) return

    loading.value = true
    try {
      const [settings, paymentConfigResp] = await Promise.all([
        getSettings(),
        getAdminPaymentConfig()
      ])
      opsMonitoringEnabled.value = settings.ops_monitoring_enabled ?? true
      writeCachedBool('ops_monitoring_enabled_cached', opsMonitoringEnabled.value)

      opsRealtimeMonitoringEnabled.value = settings.ops_realtime_monitoring_enabled ?? true
      writeCachedBool('ops_realtime_monitoring_enabled_cached', opsRealtimeMonitoringEnabled.value)

      opsQueryModeDefault.value = settings.ops_query_mode_default || 'auto'
      writeCachedString('ops_query_mode_default_cached', opsQueryModeDefault.value)

      customMenuItems.value = Array.isArray(settings.custom_menu_items) ? settings.custom_menu_items : []

      paymentEnabled.value = paymentConfigResp.data?.enabled ?? false
      writeCachedBool('payment_enabled_cached', paymentEnabled.value)

      loaded.value = true
    } catch (err) {
      // Keep cached/default value: do not "flip" the UI based on a transient fetch failure.
      console.error('[adminSettings] Failed to fetch settings:', err)
    } finally {
      loading.value = false
    }
  }

  function setOpsMonitoringEnabledLocal(value: boolean) {
    opsMonitoringEnabled.value = value
    writeCachedBool('ops_monitoring_enabled_cached', value)
    loaded.value = true
  }

  function setOpsRealtimeMonitoringEnabledLocal(value: boolean) {
    opsRealtimeMonitoringEnabled.value = value
    writeCachedBool('ops_realtime_monitoring_enabled_cached', value)
    loaded.value = true
  }

  function setPaymentEnabledLocal(value: boolean) {
    paymentEnabled.value = value
    writeCachedBool('payment_enabled_cached', value)
    loaded.value = true
  }

  function setOpsQueryModeDefaultLocal(value: string) {
    opsQueryModeDefault.value = value || 'auto'
    writeCachedString(OPS_QUERY_MODE_CACHE_KEY, opsQueryModeDefault.value)
    loaded.value = true
  }

  function reset() {
    loaded.value = false
    loading.value = false
    opsMonitoringEnabled.value = true
    opsRealtimeMonitoringEnabled.value = true
    opsQueryModeDefault.value = 'auto'
    paymentEnabled.value = false
    customMenuItems.value = []
    safeLocalStorage.removeItem(OPS_MONITORING_CACHE_KEY)
    safeLocalStorage.removeItem(OPS_REALTIME_CACHE_KEY)
    safeLocalStorage.removeItem(OPS_QUERY_MODE_CACHE_KEY)
    safeLocalStorage.removeItem(PAYMENT_ENABLED_CACHE_KEY)
  }

  // Keep UI consistent if we learn that ops is disabled via feature-gated 404s.
  // (event is dispatched from the axios interceptor)
  let eventHandlerCleanup: (() => void) | null = null

  function initializeEventListeners() {
    if (eventHandlerCleanup) return

    try {
      const handler = () => {
        setOpsMonitoringEnabledLocal(false)
      }
      window.addEventListener('ops-monitoring-disabled', handler)
      eventHandlerCleanup = () => {
        window.removeEventListener('ops-monitoring-disabled', handler)
      }
    } catch {
      // ignore window access failures (SSR)
    }
  }

  if (typeof window !== 'undefined') {
    initializeEventListeners()
  }

  return {
    loaded,
    loading,
    opsMonitoringEnabled,
    opsRealtimeMonitoringEnabled,
    opsQueryModeDefault,
    paymentEnabled,
    customMenuItems,
    fetch,
    setOpsMonitoringEnabledLocal,
    setOpsRealtimeMonitoringEnabledLocal,
    setPaymentEnabledLocal,
    setOpsQueryModeDefaultLocal,
    reset
  }
})
