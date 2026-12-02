import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Column } from '@/common/types/uiTypes'

const USER_COLUMN_MODE_KEY = 'subscription-user-column-mode'
const HIDDEN_COLUMNS_KEY = 'subscription-hidden-columns'

export function useSubscriptionColumnSettings() {
  const { t } = useI18n()

  const userColumnMode = ref<'email' | 'username'>('email')
  const hiddenColumns = reactive<Set<string>>(new Set())

  const loadPreferences = () => {
    try {
      const savedMode = localStorage.getItem(USER_COLUMN_MODE_KEY)
      if (savedMode === 'email' || savedMode === 'username') {
        userColumnMode.value = savedMode
      }
      const savedHidden = localStorage.getItem(HIDDEN_COLUMNS_KEY)
      if (savedHidden) {
        ;(JSON.parse(savedHidden) as string[]).forEach((k) => hiddenColumns.add(k))
      }
    } catch (error) {
      console.error('Failed to load subscription column preferences:', error)
    }
  }

  const setUserColumnMode = (mode: 'email' | 'username') => {
    userColumnMode.value = mode
    try {
      localStorage.setItem(USER_COLUMN_MODE_KEY, mode)
    } catch (error) {
      console.error('Failed to save user column mode:', error)
    }
  }

  const toggleColumn = (key: string) => {
    if (hiddenColumns.has(key)) {
      hiddenColumns.delete(key)
    } else {
      hiddenColumns.add(key)
    }
    try {
      localStorage.setItem(HIDDEN_COLUMNS_KEY, JSON.stringify([...hiddenColumns]))
    } catch (error) {
      console.error('Failed to save hidden columns:', error)
    }
  }

  const isColumnVisible = (key: string) => !hiddenColumns.has(key)

  const allColumns = computed<Column[]>(() => [
    {
      key: 'user',
      label:
        userColumnMode.value === 'email'
          ? t('admin.subscriptions.columns.user')
          : t('admin.users.columns.username'),
      sortable: false
    },
    { key: 'group', label: t('admin.subscriptions.columns.group'), sortable: false },
    { key: 'usage', label: t('admin.subscriptions.columns.usage'), sortable: false },
    { key: 'expires_at', label: t('admin.subscriptions.columns.expires'), sortable: true },
    { key: 'status', label: t('admin.subscriptions.columns.status'), sortable: true },
    { key: 'actions', label: t('admin.subscriptions.columns.actions'), sortable: false }
  ])

  const toggleableColumns = computed(() =>
    allColumns.value.filter((col) => col.key !== 'user' && col.key !== 'actions')
  )

  const columns = computed<Column[]>(() =>
    allColumns.value.filter(
      (col) => col.key === 'user' || col.key === 'actions' || !hiddenColumns.has(col.key)
    )
  )

  return {
    userColumnMode,
    columns,
    toggleableColumns,
    loadPreferences,
    setUserColumnMode,
    toggleColumn,
    isColumnVisible
  }
}
