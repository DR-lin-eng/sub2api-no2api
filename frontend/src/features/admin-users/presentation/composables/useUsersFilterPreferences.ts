import { computed, reactive, type Ref } from 'vue'
import type { AdminGroup, RequestSchedulingTier, UserAttributeDefinition } from '@/types'

export type UserStatusFilter = '' | 'active' | 'disabled'

export interface UserFilterValues {
  role: string
  schedulingTier: RequestSchedulingTier | null
  status: UserStatusFilter
  group: string
  apiKeyGroup: number | null
}

const FILTER_VALUES_KEY = 'user-filter-values'
const VISIBLE_FILTERS_KEY = 'user-visible-filters'

export function useUsersFilterPreferences(
  t: (key: string) => string,
  allGroups: Ref<AdminGroup[]>
) {
  const filters = reactive<UserFilterValues>({
    role: '',
    schedulingTier: null,
    status: '',
    group: '',
    apiKeyGroup: null,
  })

  const activeAttributeFilters = reactive<Record<number, string>>({})
  const visibleFilters = reactive<Set<string>>(new Set())

  const groupFilterOptions = computed(() => {
    const options: { value: string; label: string }[] = [
      { value: '', label: t('admin.users.allAuthorizedGroups') },
    ]
    for (const g of allGroups.value) {
      if (g.status !== 'active' || !g.is_exclusive || g.subscription_type !== 'standard') continue
      options.push({ value: g.name, label: g.name })
    }
    return options
  })

  const loadSavedFilters = () => {
    try {
      const savedVisible = localStorage.getItem(VISIBLE_FILTERS_KEY)
      if (savedVisible) {
        const parsed = JSON.parse(savedVisible) as string[]
        parsed.forEach((key) => visibleFilters.add(key))
      }
      const savedValues = localStorage.getItem(FILTER_VALUES_KEY)
      if (savedValues) {
        const parsed = JSON.parse(savedValues)
        if (typeof parsed.role === 'string' && parsed.role) filters.role = parsed.role
        if ([0, 1, 2].includes(parsed.schedulingTier)) {
          filters.schedulingTier = parsed.schedulingTier
        }
        if (parsed.status === 'active' || parsed.status === 'disabled') {
          filters.status = parsed.status
        }
        if (typeof parsed.group === 'string' && parsed.group) filters.group = parsed.group
        if (typeof parsed.apiKeyGroup === 'number') filters.apiKeyGroup = parsed.apiKeyGroup
        if (parsed.attributes && typeof parsed.attributes === 'object') {
          Object.assign(activeAttributeFilters, parsed.attributes)
        }
      }
    } catch (e) {
      console.error('Failed to load saved filters:', e)
    }
  }

  const saveFiltersToStorage = () => {
    try {
      localStorage.setItem(VISIBLE_FILTERS_KEY, JSON.stringify([...visibleFilters]))
      const values = {
        role: filters.role,
        schedulingTier: filters.schedulingTier,
        status: filters.status,
        group: filters.group,
        apiKeyGroup: filters.apiKeyGroup,
        attributes: activeAttributeFilters,
      }
      localStorage.setItem(FILTER_VALUES_KEY, JSON.stringify(values))
    } catch (e) {
      console.error('Failed to save filters:', e)
    }
  }

  const toggleBuiltInFilterState = (key: string): { added: boolean; hadValue: boolean } => {
    if (visibleFilters.has(key)) {
      let hadValue = false
      visibleFilters.delete(key)
      if (key === 'role') {
        hadValue = Boolean(filters.role)
        filters.role = ''
      }
      if (key === 'schedulingTier') {
        hadValue = filters.schedulingTier !== null
        filters.schedulingTier = null
      }
      if (key === 'status') {
        hadValue = Boolean(filters.status)
        filters.status = ''
      }
      if (key === 'group') {
        hadValue = Boolean(filters.group)
        filters.group = ''
      }
      if (key === 'apiKeyGroup') {
        hadValue = filters.apiKeyGroup !== null
        filters.apiKeyGroup = null
      }
      saveFiltersToStorage()
      return { added: false, hadValue }
    }
    visibleFilters.add(key)
    saveFiltersToStorage()
    return { added: true, hadValue: false }
  }

  const toggleAttributeFilterState = (
    attr: UserAttributeDefinition
  ): { added: boolean; hadValue: boolean } => {
    const key = `attr_${attr.id}`
    if (visibleFilters.has(key)) {
      const hadValue = Boolean(activeAttributeFilters[attr.id])
      visibleFilters.delete(key)
      delete activeAttributeFilters[attr.id]
      saveFiltersToStorage()
      return { added: false, hadValue }
    }
    visibleFilters.add(key)
    activeAttributeFilters[attr.id] = ''
    saveFiltersToStorage()
    return { added: true, hadValue: false }
  }

  const updateAttributeFilter = (attrId: number, value: string) => {
    activeAttributeFilters[attrId] = value
  }

  const buildAttributeFiltersParam = (): Record<number, string> | undefined => {
    const attrFilters: Record<number, string> = {}
    for (const [attrId, value] of Object.entries(activeAttributeFilters)) {
      if (value) {
        attrFilters[Number(attrId)] = value
      }
    }
    return Object.keys(attrFilters).length > 0 ? attrFilters : undefined
  }

  return {
    filters,
    activeAttributeFilters,
    visibleFilters,
    groupFilterOptions,
    loadSavedFilters,
    saveFiltersToStorage,
    toggleBuiltInFilterState,
    toggleAttributeFilterState,
    updateAttributeFilter,
    buildAttributeFiltersParam,
  }
}
