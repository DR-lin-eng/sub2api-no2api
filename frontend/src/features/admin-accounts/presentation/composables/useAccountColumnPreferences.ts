import { computed, reactive, ref } from 'vue'

export type AccountViewPreset = 'operations' | 'quota' | 'billing' | 'custom'
export type AccountTableDensity = 'standard' | 'compact'

const TOGGLEABLE_COLUMN_KEYS = [
  'id',
  'platform_type',
  'capacity',
  'status',
  'schedulable',
  'today_stats',
  'hourly_usage',
  'groups',
  'usage',
  'proxy',
  'priority',
  'scheduler_score',
  'rate_multiplier',
  'upstream_billing_rate',
  'last_used_at',
  'created_at',
  'expires_at',
  'notes'
] as const

export const ACCOUNT_VIEW_PRESET_VISIBLE_COLUMNS: Record<Exclude<AccountViewPreset, 'custom'>, readonly string[]> = {
  operations: ['platform_type', 'status', 'schedulable', 'usage', 'capacity', 'groups'],
  quota: ['platform_type', 'status', 'usage', 'today_stats', 'hourly_usage', 'capacity', 'expires_at'],
  billing: ['platform_type', 'status', 'rate_multiplier', 'upstream_billing_rate', 'today_stats', 'groups']
}

const hiddenColumnsForPreset = (preset: Exclude<AccountViewPreset, 'custom'>): string[] => {
  const visible = new Set(ACCOUNT_VIEW_PRESET_VISIBLE_COLUMNS[preset])
  return TOGGLEABLE_COLUMN_KEYS.filter(key => !visible.has(key))
}

const DEFAULT_HIDDEN_COLUMNS = hiddenColumnsForPreset('operations')
const HIDDEN_COLUMNS_KEY = 'account-hidden-columns'
const HIDDEN_COLUMNS_VERSION_KEY = 'account-hidden-columns-version'
const HIDDEN_COLUMNS_CURRENT_VERSION = 'scheduler-score-hidden-by-default'
const HOURLY_USAGE_COLUMN_VERSION_KEY = 'account-hourly-usage-column-version'
const HOURLY_USAGE_COLUMN_CURRENT_VERSION = 'hidden-by-default-v1'
const TABLE_DENSITY_KEY = 'account-table-density'

interface AccountColumnPreferencesOptions {
  getParams: () => Record<string, unknown>
  refreshTodayStats: () => Promise<void>
  reloadAccounts: () => Promise<void>
}

export function useAccountColumnPreferences(options: AccountColumnPreferencesOptions) {
  const hiddenColumns = reactive<Set<string>>(new Set())
  const rowDensity = ref<AccountTableDensity>('standard')

  const loadSavedDensity = () => {
    try {
      const saved = localStorage.getItem(TABLE_DENSITY_KEY)
      rowDensity.value = saved === 'compact' ? 'compact' : 'standard'
    } catch {
      rowDensity.value = 'standard'
    }
  }

  const saveDensityToStorage = () => {
    try {
      localStorage.setItem(TABLE_DENSITY_KEY, rowDensity.value)
    } catch (error) {
      console.error('Failed to save table density:', error)
    }
  }

  const setRowDensity = (density: AccountTableDensity) => {
    if (rowDensity.value === density) return
    rowDensity.value = density
    saveDensityToStorage()
  }

  const estimateRowHeight = computed(() => (rowDensity.value === 'compact' ? 88 : 120))

  const loadSavedColumns = () => {
    loadSavedDensity()
    try {
      const saved = localStorage.getItem(HIDDEN_COLUMNS_KEY)
      if (saved) {
        const parsed = JSON.parse(saved) as string[]
        parsed.forEach(key => hiddenColumns.add(key))
        const savedVersion = localStorage.getItem(HIDDEN_COLUMNS_VERSION_KEY)
        if (savedVersion !== HIDDEN_COLUMNS_CURRENT_VERSION) {
          hiddenColumns.add('scheduler_score')
          localStorage.setItem(HIDDEN_COLUMNS_KEY, JSON.stringify([...hiddenColumns]))
          localStorage.setItem(HIDDEN_COLUMNS_VERSION_KEY, HIDDEN_COLUMNS_CURRENT_VERSION)
        }
        if (localStorage.getItem(HOURLY_USAGE_COLUMN_VERSION_KEY) !== HOURLY_USAGE_COLUMN_CURRENT_VERSION) {
          hiddenColumns.add('hourly_usage')
          localStorage.setItem(HIDDEN_COLUMNS_KEY, JSON.stringify([...hiddenColumns]))
          localStorage.setItem(HOURLY_USAGE_COLUMN_VERSION_KEY, HOURLY_USAGE_COLUMN_CURRENT_VERSION)
        }
      } else {
        DEFAULT_HIDDEN_COLUMNS.forEach(key => hiddenColumns.add(key))
        localStorage.setItem(HIDDEN_COLUMNS_VERSION_KEY, HIDDEN_COLUMNS_CURRENT_VERSION)
        localStorage.setItem(HOURLY_USAGE_COLUMN_VERSION_KEY, HOURLY_USAGE_COLUMN_CURRENT_VERSION)
      }
    } catch (error) {
      console.error('Failed to load saved columns:', error)
      DEFAULT_HIDDEN_COLUMNS.forEach(key => hiddenColumns.add(key))
    }
  }

  const saveColumnsToStorage = () => {
    try {
      localStorage.setItem(HIDDEN_COLUMNS_KEY, JSON.stringify([...hiddenColumns]))
      localStorage.setItem(HIDDEN_COLUMNS_VERSION_KEY, HIDDEN_COLUMNS_CURRENT_VERSION)
      localStorage.setItem(HOURLY_USAGE_COLUMN_VERSION_KEY, HOURLY_USAGE_COLUMN_CURRENT_VERSION)
    } catch (error) {
      console.error('Failed to save columns:', error)
    }
  }

  const isColumnVisible = (key: string) => !hiddenColumns.has(key)
  const shouldIncludeSchedulerScore = () => isColumnVisible('scheduler_score')
  const shouldIncludeHourlyUsage = () => isColumnVisible('hourly_usage')

  const activeViewPreset = computed<AccountViewPreset>(() => {
    for (const preset of ['operations', 'quota', 'billing'] as const) {
      const expectedVisible = new Set(ACCOUNT_VIEW_PRESET_VISIBLE_COLUMNS[preset])
      const matches = TOGGLEABLE_COLUMN_KEYS.every((key) => isColumnVisible(key) === expectedVisible.has(key))
      if (matches) return preset
    }
    return 'custom'
  })

  const syncAccountListDerivedParams = () => {
    const requestParams = options.getParams()
    requestParams.include_scheduler_score = shouldIncludeSchedulerScore() ? '1' : '0'
    requestParams.include_hourly_usage = shouldIncludeHourlyUsage() ? '1' : '0'
  }

  const applyViewPreset = (preset: Exclude<AccountViewPreset, 'custom'>) => {
    const prevNeedScheduler = shouldIncludeSchedulerScore()
    const prevNeedHourly = shouldIncludeHourlyUsage()
    const prevNeedToday = isColumnVisible('today_stats') || isColumnVisible('usage')

    hiddenColumns.clear()
    hiddenColumnsForPreset(preset).forEach(key => hiddenColumns.add(key))
    saveColumnsToStorage()

    const nextNeedScheduler = shouldIncludeSchedulerScore()
    const nextNeedHourly = shouldIncludeHourlyUsage()
    const nextNeedToday = isColumnVisible('today_stats') || isColumnVisible('usage')

    if (!prevNeedToday && nextNeedToday) {
      options.refreshTodayStats().catch(error => {
        console.error('Failed to load account today stats after switching preset:', error)
      })
    } else if (preset === 'quota' || preset === 'billing') {
      options.refreshTodayStats().catch(error => {
        console.error('Failed to refresh account today stats for preset:', error)
      })
    }

    if (prevNeedScheduler !== nextNeedScheduler || prevNeedHourly !== nextNeedHourly) {
      syncAccountListDerivedParams()
      options.reloadAccounts().catch(error => {
        console.error('Failed to reload accounts after switching view preset:', error)
      })
    }
  }

  const resetColumnPreferences = () => {
    setRowDensity('standard')
    applyViewPreset('operations')
  }

  const toggleColumn = (key: string) => {
    const wasHidden = hiddenColumns.has(key)
    if (wasHidden) hiddenColumns.delete(key)
    else hiddenColumns.add(key)
    saveColumnsToStorage()
    if ((key === 'today_stats' || key === 'usage') && wasHidden) {
      options.refreshTodayStats().catch(error => {
        console.error('Failed to load account today stats after showing column:', error)
      })
    }
    if (key === 'scheduler_score' || key === 'hourly_usage') {
      syncAccountListDerivedParams()
      options.reloadAccounts().catch(error => {
        console.error('Failed to reload accounts after toggling a server-backed column:', error)
      })
    }
  }

  return {
    hiddenColumns,
    rowDensity,
    estimateRowHeight,
    activeViewPreset,
    loadSavedColumns,
    toggleColumn,
    isColumnVisible,
    applyViewPreset,
    setRowDensity,
    resetColumnPreferences,
    shouldIncludeSchedulerScore,
    shouldIncludeHourlyUsage,
    syncAccountListDerivedParams
  }
}
