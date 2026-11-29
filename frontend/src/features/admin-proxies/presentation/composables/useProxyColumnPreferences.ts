import { computed, reactive, type ComputedRef } from 'vue'
import type { Column } from '@/common/types/uiTypes'

const ALWAYS_VISIBLE_COLUMNS = new Set(['select', 'name', 'actions'])
const DEFAULT_HIDDEN_COLUMNS = ['auth', 'created_at']
const HIDDEN_COLUMNS_KEY = 'proxy-hidden-columns'

export function useProxyColumnPreferences(allColumns: ComputedRef<Column[]>) {
  const toggleableColumns = computed(() =>
    allColumns.value.filter((col) => !ALWAYS_VISIBLE_COLUMNS.has(col.key))
  )

  const hiddenColumns = reactive<Set<string>>(new Set())

  const getValidKeys = () => new Set(toggleableColumns.value.map((col) => col.key))

  const saveColumns = () => {
    try {
      const valid = getValidKeys()
      const keys = [...hiddenColumns].filter((key) => valid.has(key))
      localStorage.setItem(HIDDEN_COLUMNS_KEY, JSON.stringify(keys))
    } catch {
      // Ignore storage errors
    }
  }

  const loadSavedColumns = () => {
    hiddenColumns.clear()
    try {
      const saved = localStorage.getItem(HIDDEN_COLUMNS_KEY)
      const valid = getValidKeys()
      if (saved) {
        const parsed: unknown = JSON.parse(saved)
        if (Array.isArray(parsed)) {
          parsed
            .filter((key): key is string => typeof key === 'string' && valid.has(key))
            .forEach((key) => hiddenColumns.add(key))
          return
        }
      }
      DEFAULT_HIDDEN_COLUMNS.forEach((key) => {
        if (valid.has(key)) hiddenColumns.add(key)
      })
    } catch {
      DEFAULT_HIDDEN_COLUMNS.forEach((key) => hiddenColumns.add(key))
    }
  }

  loadSavedColumns()

  const isColumnVisible = (key: string) => !hiddenColumns.has(key)

  const toggleColumn = (key: string) => {
    if (ALWAYS_VISIBLE_COLUMNS.has(key)) return
    if (hiddenColumns.has(key)) {
      hiddenColumns.delete(key)
    } else {
      hiddenColumns.add(key)
    }
    saveColumns()
  }

  const visibleColumns = computed<Column[]>(() =>
    allColumns.value.filter((col) => !hiddenColumns.has(col.key))
  )

  return {
    toggleableColumns,
    visibleColumns,
    isColumnVisible,
    toggleColumn,
  }
}
