import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter, type LocationQueryValue } from 'vue-router'
import { useAppStore } from '@/core/stores/appStore'
import adminSubscriptionsAPI from '@/features/admin-subscriptions/data/datasources/adminSubscriptionsDatasource'
import type { Group, UserSubscription } from '@/types'
import type { SimpleUser } from '@/features/admin-usage/data/datasources/adminUsageDatasource'
import { PLATFORMS, platformLabel } from '@/core/utils/platformColors'
import { safeLocalStorage } from '@/core/utils/safeStorage'
import { normalizeTablePageSize } from '@/core/utils/tablePreferences'
import { getPersistedPageSize } from '@/common/composables/usePersistedPageSize'
import { useTableLoader } from '@/common/composables/useTableLoader'
import { useTableSelection } from '@/common/composables/useTableSelection'
import { adminSubscriptionStatusOptions } from '@/features/admin-subscriptions/subscriptionStatus'

const PAGE_SIZE_STORAGE_KEY = 'admin-subscriptions-page-size'

function resolveInitialPageSize(queryPageSize: string): number {
  const fromQuery = Number(queryPageSize)
  if (Number.isInteger(fromQuery) && fromQuery > 0) {
    return normalizeTablePageSize(fromQuery)
  }
  if (typeof window !== 'undefined') {
    const stored = safeLocalStorage.getItem(PAGE_SIZE_STORAGE_KEY)
    if (stored !== null) {
      const parsed = Number(stored)
      if (Number.isInteger(parsed) && parsed > 0) {
        return normalizeTablePageSize(parsed)
      }
    }
  }
  return getPersistedPageSize()
}

export interface SubscriptionFilterParams {
  status: string
  group_id: string
  platform: string
  user_id: number | null
  sort_by: string
  sort_order: 'asc' | 'desc'
}

function queryString(value: LocationQueryValue | LocationQueryValue[] | undefined): string {
  return Array.isArray(value) ? (value[0] ?? '') : (value ?? '')
}

export function useAdminSubscriptionsQuery() {
  const { t } = useI18n()
  const appStore = useAppStore()
  const route = useRoute()
  const router = useRouter()

  const parseInitialState = () => {
    const q = route?.query ?? {}
    const rawStatus = queryString(q.status)
    const status = rawStatus === 'all' ? '' : rawStatus || 'active'
    const rawUserId = Number(queryString(q.user_id))
    const userId = Number.isInteger(rawUserId) && rawUserId > 0 ? rawUserId : null
    const rawPage = Number(queryString(q.page))
    const page = Number.isInteger(rawPage) && rawPage > 0 ? rawPage : 1
    const pageSize = resolveInitialPageSize(queryString(q.page_size))
    const expiringSoon = queryString(q.expiring_soon) === '1'
    const rawSortOrder = queryString(q.sort_order)
    const sortOrder = rawSortOrder === 'asc' || (!rawSortOrder && expiringSoon) ? 'asc' : 'desc'

    return {
      params: {
        status: expiringSoon ? 'active' : status,
        group_id: queryString(q.group_id),
        platform: queryString(q.platform),
        user_id: userId,
        sort_by: queryString(q.sort_by) || (expiringSoon ? 'expires_at' : 'created_at'),
        sort_order: sortOrder
      } satisfies SubscriptionFilterParams,
      page,
      pageSize,
      expiringSoon
    }
  }

  const initial = parseInitialState()
  const expiringSoonOnly = ref(initial.expiringSoon)
  const groups = ref<Group[]>([])
  const selectedFilterUser = ref<SimpleUser | null>(
    initial.params.user_id
      ? { id: initial.params.user_id, email: `#${initial.params.user_id}`, deleted: false }
      : null
  )

  const {
    items: subscriptions,
    loading,
    params,
    pagination,
    load
  } = useTableLoader<UserSubscription, SubscriptionFilterParams>({
    initialParams: initial.params,
    pageSize: initial.pageSize,
    fetchFn: (page, pageSize, filterParams, options) =>
      adminSubscriptionsAPI.list(
        page,
        pageSize,
        {
          status: expiringSoonOnly.value
            ? 'expiring_soon'
            : (filterParams.status as 'active' | 'expired' | 'revoked' | 'suspended') || undefined,
          group_id: filterParams.group_id ? parseInt(filterParams.group_id, 10) : undefined,
          platform: filterParams.platform || undefined,
          user_id: filterParams.user_id || undefined,
          sort_by: filterParams.sort_by,
          sort_order: filterParams.sort_order
        },
        options
      )
  })

  pagination.page = initial.page

  const selection = useTableSelection<UserSubscription>({
    rows: subscriptions,
    getId: (row) => row.id
  })

  const hasActiveFilters = computed(
    () =>
      params.status !== 'active' ||
      params.group_id !== '' ||
      params.platform !== '' ||
      params.user_id !== null ||
      expiringSoonOnly.value
  )

  const statusOptions = computed(() => [
    { value: '', label: t('admin.subscriptions.allStatus') },
    ...adminSubscriptionStatusOptions(t)
  ])

  const groupOptions = computed(() => [
    { value: '', label: t('admin.subscriptions.allGroups') },
    ...groups.value.map((g) => ({ value: g.id.toString(), label: g.name }))
  ])

  const platformFilterOptions = computed(() => {
    const seen = new Set<string>(PLATFORMS)
    for (const g of groups.value) {
      if (g.platform) seen.add(g.platform)
    }
    return [
      { value: '', label: t('admin.subscriptions.allPlatforms') },
      ...Array.from(seen).map((p) => ({ value: p, label: platformLabel(p) }))
    ]
  })

  let syncingRoute = false

  function syncQueryToRoute() {
    if (!router?.replace) return
    const query: Record<string, string> = {}
    if (params.status === '') query.status = 'all'
    else if (params.status !== 'active') query.status = params.status
    if (params.group_id) query.group_id = params.group_id
    if (params.platform) query.platform = params.platform
    if (params.user_id) query.user_id = String(params.user_id)
    if (expiringSoonOnly.value) query.expiring_soon = '1'
    if (params.sort_by !== (expiringSoonOnly.value ? 'expires_at' : 'created_at')) {
      query.sort_by = params.sort_by
    }
    if (params.sort_order !== (expiringSoonOnly.value ? 'asc' : 'desc')) {
      query.sort_order = params.sort_order
    }
    if (pagination.page > 1) query.page = String(pagination.page)
    if (queryString(route?.query.page_size)) query.page_size = String(pagination.page_size)
    syncingRoute = true
    Promise.resolve(router.replace({ query }))
      .catch(() => {})
      .finally(() => {
        syncingRoute = false
      })
  }

  watch(
    () => route?.query,
    () => {
      if (syncingRoute) return
      const next = parseInitialState()
      const changed =
        params.status !== next.params.status ||
        params.group_id !== next.params.group_id ||
        params.platform !== next.params.platform ||
        params.user_id !== next.params.user_id ||
        params.sort_by !== next.params.sort_by ||
        params.sort_order !== next.params.sort_order ||
        expiringSoonOnly.value !== next.expiringSoon ||
        pagination.page !== next.page ||
        pagination.page_size !== next.pageSize

      if (!changed) return

      params.status = next.params.status
      params.group_id = next.params.group_id
      params.platform = next.params.platform
      params.user_id = next.params.user_id
      params.sort_by = next.params.sort_by
      params.sort_order = next.params.sort_order
      expiringSoonOnly.value = next.expiringSoon
      pagination.page = next.page
      pagination.page_size = next.pageSize
      if (next.params.user_id === null) {
        selectedFilterUser.value = null
      } else if (selectedFilterUser.value?.id !== next.params.user_id) {
        selectedFilterUser.value = {
          id: next.params.user_id,
          email: `#${next.params.user_id}`,
          deleted: false
        }
      }
      selection.clear()
      loadSubscriptions()
    }
  )

  async function loadSubscriptions() {
    try {
      await load()
    } catch {
      appStore.showError(t('admin.subscriptions.failedToLoad'))
    }
  }

  function applyFilters() {
    pagination.page = 1
    selection.clear()
    syncQueryToRoute()
    loadSubscriptions()
  }

  function handleStatusFilterChange() {
    if (params.status !== 'active' && expiringSoonOnly.value) {
      expiringSoonOnly.value = false
    }
    applyFilters()
  }

  function toggleExpiringSoon() {
    expiringSoonOnly.value = !expiringSoonOnly.value
    if (expiringSoonOnly.value) {
      params.status = 'active'
      params.sort_by = 'expires_at'
      params.sort_order = 'asc'
    } else {
      params.sort_by = 'created_at'
      params.sort_order = 'desc'
    }
    applyFilters()
  }

  function resetFilters() {
    params.status = 'active'
    params.group_id = ''
    params.platform = ''
    params.user_id = null
    params.sort_by = 'created_at'
    params.sort_order = 'desc'
    expiringSoonOnly.value = false
    selectedFilterUser.value = null
    applyFilters()
  }

  function handleSelectFilterUser(user: SimpleUser) {
    params.user_id = user.id
    applyFilters()
  }

  function handleClearFilterUser() {
    if (params.user_id !== null) {
      params.user_id = null
      applyFilters()
    }
  }

  function onPageChange(page: number) {
    pagination.page = Math.max(1, Math.min(page, pagination.pages || 1))
    syncQueryToRoute()
    loadSubscriptions()
  }

  function onPageSizeChange(size: number) {
    pagination.page_size = normalizeTablePageSize(size)
    pagination.page = 1
    safeLocalStorage.setItem(PAGE_SIZE_STORAGE_KEY, String(pagination.page_size))
    syncQueryToRoute()
    loadSubscriptions()
  }

  function handleSort(key: string, order: 'asc' | 'desc') {
    params.sort_by = key
    params.sort_order = order
    pagination.page = 1
    syncQueryToRoute()
    loadSubscriptions()
  }

  function updateSelectedSubscriptionIds(keys: Array<string | number>) {
    selection.setSelectedIds(keys.map(Number).filter((id) => Number.isInteger(id) && id > 0))
  }

  async function handleBulkActionUpdated(succeededIds: number[]) {
    selection.removeMany(succeededIds)
    await loadSubscriptions()
  }

  return {
    groups,
    selectedFilterUser,
    expiringSoonOnly,
    subscriptions,
    loading,
    params,
    pagination,
    selection,
    hasActiveFilters,
    statusOptions,
    groupOptions,
    platformFilterOptions,
    loadSubscriptions,
    applyFilters,
    handleStatusFilterChange,
    toggleExpiringSoon,
    resetFilters,
    handleSelectFilterUser,
    handleClearFilterUser,
    onPageChange,
    onPageSizeChange,
    handleSort,
    updateSelectedSubscriptionIds,
    handleBulkActionUpdated
  }
}
