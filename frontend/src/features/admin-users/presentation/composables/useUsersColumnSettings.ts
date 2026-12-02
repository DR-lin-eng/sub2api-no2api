import { computed, reactive, type Ref } from 'vue'
import type { Column } from '@/common/types/uiTypes'
import type { UserAttributeDefinition } from '@/types'

export const USAGE_COLUMN_KEYS: readonly string[] = [
  'usage',
  'usage_anthropic',
  'usage_openai',
  'usage_gemini',
  'usage_antigravity',
]

export const USAGE_COLUMN_PLATFORMS: Record<string, string | null> = {
  usage: null,
  usage_anthropic: 'anthropic',
  usage_openai: 'openai',
  usage_gemini: 'gemini',
  usage_antigravity: 'antigravity',
}

const PLATFORM_USAGE_COLUMNS = USAGE_COLUMN_KEYS.filter((k) => k !== 'usage')

const DEFAULT_HIDDEN_COLUMNS = [
  'notes',
  'groups',
  'subscriptions',
  'usage',
  'concurrency',
  'usage_anthropic',
  'usage_openai',
  'usage_gemini',
  'usage_antigravity',
  'balance_platform_quota',
]

const REMOVED_COLUMNS = new Set(['last_login_at'])
export const FORCED_VISIBLE_COLUMNS = new Set<string>()

const HIDDEN_COLUMNS_KEY = 'user-hidden-columns'
const COLUMN_SETTINGS_VERSION_KEY = 'user-column-settings-version'
const COLUMN_SETTINGS_VERSION = 3
const VERSION_NEW_HIDDEN_COLUMNS: Record<number, string[]> = {
  2: ['usage_anthropic', 'usage_openai', 'usage_gemini', 'usage_antigravity'],
  3: ['balance_platform_quota'],
}

export function useUsersColumnSettings(
  t: (key: string) => string,
  attributeDefinitions: Ref<UserAttributeDefinition[]>,
  userAttributeValues: Ref<Record<number, Record<number, string>>>
) {
  const hiddenColumns = reactive<Set<string>>(new Set())

  const enabledAttributeDefinitions = computed(() =>
    attributeDefinitions.value.filter((def) => def.enabled)
  )

  const attributeDefinitionsById = computed(() => {
    const map = new Map<number, UserAttributeDefinition>()
    for (const def of attributeDefinitions.value) {
      map.set(def.id, def)
    }
    return map
  })

  const attributeColumns = computed<Column[]>(() =>
    enabledAttributeDefinitions.value.map((def) => ({
      key: `attr_${def.id}`,
      label: def.name,
      sortable: false,
    }))
  )

  const formattedAttributeValues = computed<Record<number, Record<number, string>>>(() => {
    const defsById = attributeDefinitionsById.value
    const result: Record<number, Record<number, string>> = {}
    for (const [userIdKey, attrs] of Object.entries(userAttributeValues.value)) {
      const userId = Number(userIdKey)
      const formatted: Record<number, string> = {}
      for (const [attrIdKey, rawValue] of Object.entries(attrs)) {
        const attrId = Number(attrIdKey)
        if (!rawValue) {
          formatted[attrId] = '-'
          continue
        }
        const def = defsById.get(attrId)
        if (!def) {
          formatted[attrId] = rawValue
          continue
        }
        if (def.type === 'multi_select') {
          try {
            const arr = JSON.parse(rawValue)
            if (Array.isArray(arr)) {
              const optionLabels = new Map(def.options?.map((o) => [o.value, o.label]) ?? [])
              formatted[attrId] = arr.map((v) => optionLabels.get(v) || v).join(', ')
              continue
            }
          } catch {
            formatted[attrId] = rawValue
            continue
          }
        }
        if (def.type === 'select' && def.options) {
          const opt = def.options.find((o) => o.value === rawValue)
          formatted[attrId] = opt?.label || rawValue
          continue
        }
        formatted[attrId] = rawValue
      }
      result[userId] = formatted
    }
    return result
  })

  const getAttributeValue = (userId: number, attrId: number): string =>
    formattedAttributeValues.value[userId]?.[attrId] ?? '-'

  const allColumns = computed<Column[]>(() => [
    { key: 'email', label: t('admin.users.columns.user'), sortable: true },
    { key: 'id', label: t('admin.users.columns.id'), sortable: true },
    { key: 'username', label: t('admin.users.columns.username'), sortable: true },
    { key: 'notes', label: t('admin.users.columns.notes'), sortable: false },
    ...attributeColumns.value,
    { key: 'role', label: t('admin.users.columns.role'), sortable: true },
    { key: 'scheduling_tier', label: t('admin.users.columns.schedulingTier'), sortable: true },
    { key: 'groups', label: t('admin.users.columns.groups'), sortable: false },
    { key: 'subscriptions', label: t('admin.users.columns.subscriptions'), sortable: false },
    { key: 'balance', label: t('admin.users.columns.balance'), sortable: true },
    { key: 'balance_platform_quota', label: t('admin.users.columns.balancePlatformQuota'), sortable: false },
    { key: 'usage', label: t('admin.users.columns.usage'), sortable: false },
    { key: 'usage_anthropic', label: t('admin.users.columns.usageAnthropic'), sortable: false },
    { key: 'usage_openai', label: t('admin.users.columns.usageOpenAI'), sortable: false },
    { key: 'usage_gemini', label: t('admin.users.columns.usageGemini'), sortable: false },
    { key: 'usage_antigravity', label: t('admin.users.columns.usageAntigravity'), sortable: false },
    { key: 'concurrency', label: t('admin.users.columns.concurrency'), sortable: true },
    { key: 'status', label: t('admin.users.columns.status'), sortable: true },
    { key: 'last_active_at', label: t('admin.users.columns.lastActive'), sortable: true },
    { key: 'last_used_at', label: t('admin.users.columns.lastUsed'), sortable: true },
    { key: 'created_at', label: t('admin.users.columns.created'), sortable: true },
    { key: 'actions', label: t('admin.users.columns.actions'), sortable: false },
  ])

  const toggleableColumns = computed(() =>
    allColumns.value.filter((col) => col.key !== 'email' && col.key !== 'actions')
  )

  const columns = computed<Column[]>(() =>
    allColumns.value.filter(
      (col) => col.key === 'email' || col.key === 'actions' || !hiddenColumns.has(col.key)
    )
  )

  const hasVisibleUsageColumn = computed(
    () => !hiddenColumns.has('usage') || PLATFORM_USAGE_COLUMNS.some((k) => !hiddenColumns.has(k))
  )
  const hasVisibleGroupsColumn = computed(() => !hiddenColumns.has('groups'))
  const hasVisiblePlatformQuotaColumn = computed(() => !hiddenColumns.has('balance_platform_quota'))
  const hasVisibleAttributeColumns = computed(() =>
    enabledAttributeDefinitions.value.some((def) => !hiddenColumns.has(`attr_${def.id}`))
  )

  const saveColumnsToStorage = () => {
    try {
      localStorage.setItem(HIDDEN_COLUMNS_KEY, JSON.stringify([...hiddenColumns]))
      localStorage.setItem(COLUMN_SETTINGS_VERSION_KEY, String(COLUMN_SETTINGS_VERSION))
    } catch (e) {
      console.error('Failed to save columns:', e)
    }
  }

  const loadSavedColumns = () => {
    try {
      const saved = localStorage.getItem(HIDDEN_COLUMNS_KEY)
      if (saved) {
        const parsed = JSON.parse(saved) as string[]
        parsed
          .filter((key) => !REMOVED_COLUMNS.has(key) && !FORCED_VISIBLE_COLUMNS.has(key))
          .forEach((key) => hiddenColumns.add(key))

        const storedVersion = Number(localStorage.getItem(COLUMN_SETTINGS_VERSION_KEY) ?? '1')
        if (storedVersion < COLUMN_SETTINGS_VERSION) {
          let mutated = false
          for (let v = storedVersion + 1; v <= COLUMN_SETTINGS_VERSION; v++) {
            for (const key of VERSION_NEW_HIDDEN_COLUMNS[v] ?? []) {
              if (REMOVED_COLUMNS.has(key) || FORCED_VISIBLE_COLUMNS.has(key)) continue
              if (!hiddenColumns.has(key)) {
                hiddenColumns.add(key)
                mutated = true
              }
            }
          }
          if (mutated) saveColumnsToStorage()
          else localStorage.setItem(COLUMN_SETTINGS_VERSION_KEY, String(COLUMN_SETTINGS_VERSION))
        }
      } else {
        DEFAULT_HIDDEN_COLUMNS.forEach((key) => hiddenColumns.add(key))
        localStorage.setItem(COLUMN_SETTINGS_VERSION_KEY, String(COLUMN_SETTINGS_VERSION))
      }
    } catch (e) {
      console.error('Failed to load saved columns:', e)
      DEFAULT_HIDDEN_COLUMNS.forEach((key) => hiddenColumns.add(key))
    }
  }

  const toggleColumnVisibility = (key: string): { changed: boolean; wasHidden: boolean } => {
    if (FORCED_VISIBLE_COLUMNS.has(key)) {
      return { changed: false, wasHidden: false }
    }
    const wasHidden = hiddenColumns.has(key)
    if (wasHidden) {
      hiddenColumns.delete(key)
    } else {
      hiddenColumns.add(key)
    }
    saveColumnsToStorage()
    return { changed: true, wasHidden }
  }

  return {
    enabledAttributeDefinitions,
    allColumns,
    toggleableColumns,
    columns,
    hiddenColumns,
    hasVisibleUsageColumn,
    hasVisibleGroupsColumn,
    hasVisiblePlatformQuotaColumn,
    hasVisibleAttributeColumns,
    getAttributeValue,
    loadSavedColumns,
    saveColumnsToStorage,
    toggleColumnVisibility,
  }
}
