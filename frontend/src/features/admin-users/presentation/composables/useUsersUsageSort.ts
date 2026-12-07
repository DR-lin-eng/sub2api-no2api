import { ref } from 'vue'
import { USAGE_COLUMN_KEYS } from './useUsersColumnSettings'

export type UsageMetric = 'today' | 'total'
export type UsageSortState = { key: string; metric: UsageMetric; order: 'asc' | 'desc' } | null

const USAGE_SORT_STORAGE_KEY = 'admin-users-usage-sort'

const loadInitialUsageSort = (): UsageSortState => {
  try {
    const raw = localStorage.getItem(USAGE_SORT_STORAGE_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Partial<{ key: string; metric: string; order: string }>
    if (!parsed.key || !USAGE_COLUMN_KEYS.includes(parsed.key)) return null
    const metric: UsageMetric = parsed.metric === 'total' ? 'total' : 'today'
    const order: 'asc' | 'desc' = parsed.order === 'asc' ? 'asc' : 'desc'
    return { key: parsed.key, metric, order }
  } catch {
    return null
  }
}

export function useUsersUsageSort() {
  const usageSort = ref<UsageSortState>(loadInitialUsageSort())
  const openUsageSortMenu = ref<string | null>(null)

  const persistUsageSort = () => {
    try {
      if (usageSort.value) {
        localStorage.setItem(USAGE_SORT_STORAGE_KEY, JSON.stringify(usageSort.value))
      } else {
        localStorage.removeItem(USAGE_SORT_STORAGE_KEY)
      }
    } catch (e) {
      console.error('Failed to persist usage sort:', e)
    }
  }

  const closeUsageSortMenu = () => {
    openUsageSortMenu.value = null
  }

  const clearUsageSort = () => {
    if (!usageSort.value) return
    usageSort.value = null
    openUsageSortMenu.value = null
    persistUsageSort()
  }

  const toggleUsageSort = (key: string, metric: UsageMetric) => {
    const cur = usageSort.value
    if (cur && cur.key === key && cur.metric === metric) {
      usageSort.value = cur.order === 'desc' ? { key, metric, order: 'asc' } : null
    } else {
      usageSort.value = { key, metric, order: 'desc' }
    }
    persistUsageSort()
    openUsageSortMenu.value = null
  }

  const toggleUsageSortMenu = (key: string) => {
    openUsageSortMenu.value = openUsageSortMenu.value === key ? null : key
  }

  return {
    usageSort,
    openUsageSortMenu,
    clearUsageSort,
    closeUsageSortMenu,
    toggleUsageSort,
    toggleUsageSortMenu,
  }
}
