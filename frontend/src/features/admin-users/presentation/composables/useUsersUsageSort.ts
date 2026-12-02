import { computed, ref, type Ref } from 'vue'
import type { AdminUser } from '@/types'
import type { BatchUserUsageStats } from '@/features/admin-dashboard/data/datasources/adminDashboardDatasource'
import { USAGE_COLUMN_KEYS, USAGE_COLUMN_PLATFORMS } from './useUsersColumnSettings'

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

export function useUsersUsageSort(
  users: Ref<AdminUser[]>,
  usageStats: Ref<Record<string, BatchUserUsageStats>>
) {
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

  const getUsageValue = (userId: number, key: string, metric: UsageMetric): number => {
    const stats = usageStats.value[userId]
    if (!stats) return 0
    const platform = USAGE_COLUMN_PLATFORMS[key]
    if (platform === null) {
      return metric === 'today' ? (stats.today_actual_cost ?? 0) : (stats.total_actual_cost ?? 0)
    }
    const p = stats.by_platform?.find((x) => x.platform === platform)
    if (!p) return 0
    return metric === 'today' ? (p.today_actual_cost ?? 0) : (p.total_actual_cost ?? 0)
  }

  const sortedUsers = computed(() => {
    const s = usageSort.value
    if (!s) return users.value
    return users.value
      .map((row, index) => ({
        row,
        index,
        value: getUsageValue(row.id, s.key, s.metric),
      }))
      .sort((a, b) => {
        if (a.value !== b.value) {
          return s.order === 'asc' ? a.value - b.value : b.value - a.value
        }
        return a.index - b.index
      })
      .map((item) => item.row)
  })

  return {
    usageSort,
    openUsageSortMenu,
    sortedUsers,
    clearUsageSort,
    closeUsageSortMenu,
    toggleUsageSort,
    toggleUsageSortMenu,
  }
}
