<template>
  <AppLayout>
    <TablePageLayout>
      <!-- Single Row: Search, Filters, and Actions -->
      <template #filters>
        <UsersTableToolbar
          ref="toolbarRef"
          :search-query="searchQuery"
          :loading="loading"
          :selected-count="selectedCount"
          :filters="filters"
          :visible-filters="visibleFilters"
          :active-attribute-filters="activeAttributeFilters"
          :attribute-definitions="attributeDefinitions"
          :group-filter-options="groupFilterOptions"
          :api-key-group-filter-options="apiKeyGroupFilterOptions"
          :toggleable-columns="toggleableColumns"
          :hidden-columns="hiddenColumns"
          :forced-visible-columns="FORCED_VISIBLE_COLUMNS"
          @update-search-query="searchQuery = $event"
          @update-role="filters.role = $event"
          @update-scheduling-tier="filters.schedulingTier = $event"
          @update-status="handleStatusFilterUpdate"
          @update-group="filters.group = $event"
          @update-api-key-group="filters.apiKeyGroup = $event"
          @update-attribute-filter="updateAttributeFilter"
          @search="handleSearch"
          @apply-filter="applyFilter"
          @refresh="loadUsers"
          @toggle-built-in-filter="toggleBuiltInFilter"
          @toggle-attribute-filter="toggleAttributeFilter"
          @toggle-column="toggleColumn"
          @open-attributes="showAttributesModal = true"
          @open-bulk-edit="showBulkEditModal = true"
          @open-create="showCreateModal = true"
        />
      </template>

      <!-- Users Table -->
      <template #table>
        <UsersTable
          ref="tableRef"
          :columns="columns"
          :users="users"
          :loading="loading"
          :selected-keys="selectedIds"
          :sort-storage-key="USER_SORT_STORAGE_KEY"
          :all-groups="allGroups"
          :enabled-attribute-definitions="enabledAttributeDefinitions"
          :get-attribute-value="getAttributeValue"
          :permission-group-labels="permissionGroupLabels"
          :usage-stats="usageStats"
          :platform-quota-stats="platformQuotaStats"
          :usage-sort="usageSort"
          :open-usage-sort-menu="openUsageSortMenu"
          :toggling-status-ids="togglingStatusIds"
          @sort="handleSort"
          @update:selected-keys="handleSelectedKeysUpdate"
          @toggle-usage-sort-menu="toggleUsageSortMenu"
          @toggle-usage-sort="toggleUsageSort"
          @create-user="showCreateModal = true"
          @edit="handleEdit"
          @toggle-status="handleToggleStatus"
          @view-api-keys="handleViewApiKeys"
          @allowed-groups="handleAllowedGroups"
          @replace-group="openGroupReplace"
          @deposit="handleDeposit"
          @withdraw="handleWithdraw"
          @platform-quota="handlePlatformQuota"
          @balance-history="handleBalanceHistory"
          @delete="handleDelete"
        />
      </template>

      <!-- Pagination -->
      <template #pagination>
        <Pagination
          v-if="pagination.total > 0"
          :page="pagination.page"
          :total="pagination.total"
          :page-size="pagination.page_size"
          @update:page="handlePageChange"
          @update:pageSize="handlePageSizeChange"
        />
      </template>
    </TablePageLayout>

    <ConfirmDialog
      :show="showDeleteDialog"
      :title="t('admin.users.deleteUser')"
      :message="t('admin.users.deleteConfirm', { email: deletingUser?.email })"
      :danger="true"
      @confirm="confirmDelete"
      @cancel="closeDeleteDialog"
    />
    <UserCreateModal :show="showCreateModal" @close="showCreateModal = false" @success="loadUsers" />
    <UserEditModal :show="showEditModal" :user="editingUser" @close="closeEditModal" @success="loadUsers" />
    <BulkEditUserModal
      :show="showBulkEditModal"
      :selected-ids="selectedIds"
      @close="showBulkEditModal = false"
      @success="handleBulkLimitsSuccess"
    />
    <UserPlatformQuotaModal
      :show="showPlatformQuotaModal"
      :user="platformQuotaUser"
      @close="closePlatformQuotaModal"
      @success="loadUsers"
    />
    <UserApiKeysModal :show="showApiKeysModal" :user="viewingUser" @close="closeApiKeysModal" />
    <UserAllowedGroupsModal
      :show="showAllowedGroupsModal"
      :user="allowedGroupsUser"
      @close="closeAllowedGroupsModal"
      @success="loadUsers"
    />
    <UserBalanceModal
      :show="showBalanceModal"
      :user="balanceUser"
      :operation="balanceOperation"
      @close="closeBalanceModal"
      @success="loadUsers"
    />
    <UserBalanceHistoryModal
      :show="showBalanceHistoryModal"
      :user="balanceHistoryUser"
      @close="closeBalanceHistoryModal"
      @deposit="handleDepositFromHistory"
      @withdraw="handleWithdrawFromHistory"
    />
    <GroupReplaceModal
      :show="showGroupReplaceModal"
      :user="groupReplaceUser"
      :old-group="groupReplaceOldGroup"
      :all-groups="allGroups"
      @close="closeGroupReplaceModal"
      @success="loadUsers"
    />
    <UserAttributesConfigModal :show="showAttributesModal" @close="handleAttributesModalClose" />
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/core/stores/appStore'
import { useAuthStore } from '@/features/auth'
import { getPersistedPageSize } from '@/common/composables/usePersistedPageSize'
import { useTableSelection } from '@/common/composables/useTableSelection'
import type { AdminUser, AdminGroup, UserAttributeDefinition } from '@/types'
import {
  getBatchUsersUsage,
  type BatchUserUsageStats,
} from '@/features/admin-dashboard/data/datasources/adminDashboardDatasource'
import {
  getAll as getAllAdminGroups,
  getAllIncludingInactive as getAllAdminGroupsIncludingInactive,
} from '@/features/admin-groups/data/datasources/adminGroupQueries'
import {
  deleteUser,
  getBatchPlatformQuotas,
  list as listAdminUsers,
  listPermissionGroups,
  toggleStatus,
} from '@/features/admin-users/data/datasources/adminUsersDatasource'
import {
  getBatchUserAttributes,
  listEnabledDefinitions,
} from '@/features/admin-users/data/datasources/userAttributesDatasource'
import type { PlatformQuotaItem } from '@/features/admin-users/data/dtos/adminUserDtos'
import type { SelectOption } from '@/common/widgets/forms/Select.vue'
import AppLayout from '@/common/widgets/layout/AppLayout.vue'
import TablePageLayout from '@/common/widgets/layout/TablePageLayout.vue'
import Pagination from '@/common/widgets/data/Pagination.vue'
import ConfirmDialog from '@/common/widgets/feedback/ConfirmDialog.vue'
import { buildApiKeyGroupFilterOptions } from '@/features/admin-groups/presentation/apiKeyGroupFilterOptionsSignals'
import UsersTableToolbar from '@/features/admin-users/presentation/widgets/UsersTableToolbar.vue'
import UsersTable from '@/features/admin-users/presentation/widgets/UsersTable.vue'
import UserAttributesConfigModal from '@/features/admin-users/presentation/widgets/UserAttributesConfigDialog.vue'
import UserCreateModal from '@/features/admin-users/presentation/widgets/UserCreateDialog.vue'
import UserEditModal from '@/features/admin-users/presentation/widgets/UserEditDialog.vue'
import BulkEditUserModal from '@/features/admin-users/presentation/widgets/BulkEditUserDialog.vue'
import UserPlatformQuotaModal from '@/features/admin-users/presentation/widgets/UserPlatformQuotaDialog.vue'
import UserApiKeysModal from '@/features/admin-users/presentation/widgets/UserApiKeysDialog.vue'
import UserAllowedGroupsModal from '@/features/admin-users/presentation/widgets/UserAllowedGroupsDialog.vue'
import UserBalanceModal from '@/features/admin-users/presentation/widgets/UserBalanceDialog.vue'
import UserBalanceHistoryModal from '@/features/admin-users/presentation/widgets/UserBalanceHistoryDialog.vue'
import GroupReplaceModal from '@/features/admin-users/presentation/widgets/GroupReplaceDialog.vue'
import {
  FORCED_VISIBLE_COLUMNS,
  useUsersColumnSettings,
} from '@/features/admin-users/presentation/composables/useUsersColumnSettings'
import { useUsersFilterPreferences } from '@/features/admin-users/presentation/composables/useUsersFilterPreferences'
import { useUsersModals } from '@/features/admin-users/presentation/composables/useUsersModals'
import { useUsersUsageSort } from '@/features/admin-users/presentation/composables/useUsersUsageSort'

interface UsersTableToolbarExposed {
  closeDropdownsOnOutsideClick: (target: HTMLElement) => void
}

interface UsersTableExposed {
  closeActionMenu: () => void
  closeFloatingMenusOnOutsideClick: (target: HTMLElement) => void
  closeAllFloatingMenus: () => void
}

interface SecondaryDataScopes {
  usage?: boolean
  attributes?: boolean
  platformQuota?: boolean
}

const ALL_SECONDARY_SCOPES: SecondaryDataScopes = {
  usage: true,
  attributes: true,
  platformQuota: true,
}

const USER_SORT_STORAGE_KEY = 'admin-users-table-sort'

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()

const toolbarRef = ref<UsersTableToolbarExposed | null>(null)
const tableRef = ref<UsersTableExposed | null>(null)
const permissionGroupLabels = ref<Record<string, string>>({})
const users = ref<AdminUser[]>([])
const loading = ref(false)
const searchQuery = ref('')
const allGroups = ref<AdminGroup[]>([])
const allGroupsForApiKeyFilter = ref<AdminGroup[]>([])
const attributeDefinitions = ref<UserAttributeDefinition[]>([])
const userAttributeValues = ref<Record<number, Record<number, string>>>({})
const usageStats = ref<Record<string, BatchUserUsageStats>>({})
const platformQuotaStats = ref<Record<number, PlatformQuotaItem[]>>({})
const togglingStatusIds = reactive<Set<number>>(new Set())

const pagination = reactive({
  page: 1,
  page_size: getPersistedPageSize(),
  total: 0,
  pages: 0,
})

const getErrorMessage = (error: unknown, fallback: string): string => {
  const err = error as { response?: { data?: { detail?: string } }; message?: string }
  return err?.response?.data?.detail || err?.message || fallback
}

const {
  enabledAttributeDefinitions,
  toggleableColumns,
  columns,
  hiddenColumns,
  hasVisibleUsageColumn,
  hasVisibleGroupsColumn,
  hasVisiblePlatformQuotaColumn,
  hasVisibleAttributeColumns,
  getAttributeValue,
  loadSavedColumns,
  toggleColumnVisibility,
} = useUsersColumnSettings(t, attributeDefinitions, userAttributeValues)

const {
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
} = useUsersFilterPreferences(t, allGroups)

const {
  usageSort,
  openUsageSortMenu,
  clearUsageSort,
  closeUsageSortMenu,
  toggleUsageSort: setUsageSort,
  toggleUsageSortMenu,
} = useUsersUsageSort()

const toggleUsageSort = (key: string, metric: 'today' | 'total') => {
  setUsageSort(key, metric)
  pagination.page = 1
  void loadUsers()
}

const {
  showCreateModal,
  showEditModal,
  showBulkEditModal,
  showDeleteDialog,
  showApiKeysModal,
  showAttributesModal,
  showPlatformQuotaModal,
  showAllowedGroupsModal,
  showGroupReplaceModal,
  showBalanceModal,
  showBalanceHistoryModal,
  editingUser,
  deletingUser,
  viewingUser,
  platformQuotaUser,
  allowedGroupsUser,
  groupReplaceUser,
  groupReplaceOldGroup,
  balanceUser,
  balanceOperation,
  balanceHistoryUser,
  handleEdit,
  closeEditModal,
  handlePlatformQuota,
  closePlatformQuotaModal,
  handleViewApiKeys,
  closeApiKeysModal,
  handleAllowedGroups,
  closeAllowedGroupsModal,
  openGroupReplace,
  closeGroupReplaceModal,
  handleDelete,
  closeDeleteDialog,
  handleDeposit,
  handleWithdraw,
  closeBalanceModal,
  handleBalanceHistory,
  closeBalanceHistoryModal,
  handleDepositFromHistory,
  handleWithdrawFromHistory,
} = useUsersModals()

const loadInitialSortState = (): { sort_by: string; sort_order: 'asc' | 'desc' } => {
  const fallback = { sort_by: 'created_at', sort_order: 'desc' as 'asc' | 'desc' }
  const sortable = new Set([
    'email', 'id', 'username', 'role', 'scheduling_tier', 'balance',
    'concurrency', 'status', 'last_used_at', 'last_active_at', 'created_at',
  ])
  try {
    const raw = localStorage.getItem(USER_SORT_STORAGE_KEY)
    if (!raw) return fallback
    const parsed = JSON.parse(raw) as { key?: string; order?: string }
    const key = typeof parsed.key === 'string' ? parsed.key : ''
    if (!sortable.has(key)) return fallback
    return {
      sort_by: key,
      sort_order: parsed.order === 'asc' ? 'asc' : 'desc',
    }
  } catch {
    return fallback
  }
}
const sortState = reactive(loadInitialSortState())

const loadAllGroups = async () => {
  if (allGroups.value.length > 0) return
  try {
    allGroups.value = await getAllAdminGroups()
  } catch (e) {
    console.error('Failed to load groups:', e)
  }
}

const loadAllGroupsForApiKeyFilter = async () => {
  if (allGroupsForApiKeyFilter.value.length > 0) return
  try {
    allGroupsForApiKeyFilter.value = await getAllAdminGroupsIncludingInactive()
  } catch (e) {
    console.error('Failed to load groups for API key filter:', e)
  }
}

const apiKeyGroupFilterOptions = computed(() =>
  buildApiKeyGroupFilterOptions(allGroupsForApiKeyFilter.value, {
    all: t('admin.users.allApiKeyGroups'),
    exclusive: t('admin.users.apiKeyGroupExclusive'),
    public: t('admin.users.apiKeyGroupPublic'),
    subscription: t('admin.users.apiKeyGroupSubscription'),
    disabled: t('admin.users.apiKeyGroupDisabled'),
  }) as SelectOption[]
)

const {
  selectedIds,
  selectedCount,
  setSelectedIds,
  clear: clearSelection,
} = useTableSelection<AdminUser>({
  rows: users,
  getId: (user) => user.id,
})

const handleSelectedKeysUpdate = (keys: Array<string | number>) => {
  setSelectedIds(keys.filter((key): key is number => typeof key === 'number'))
}

const handleClickOutside = (event: MouseEvent) => {
  const target = event.target as HTMLElement
  tableRef.value?.closeFloatingMenusOnOutsideClick(target)
  toolbarRef.value?.closeDropdownsOnOutsideClick(target)
  if (openUsageSortMenu.value !== null && !target.closest('.usage-sort-trigger')) {
    closeUsageSortMenu()
  }
}

const handleKeydown = (event: KeyboardEvent) => {
  if (event.key !== 'Escape') return
  tableRef.value?.closeAllFloatingMenus()
  closeUsageSortMenu()
}

const handleScroll = () => {
  tableRef.value?.closeActionMenu()
}

// Secondary data & main list loading
let abortController: AbortController | null = null
let secondaryDataSeq = 0
let secondaryDataTimeout: ReturnType<typeof setTimeout> | null = null
const loadedSecondaryScopes = new Set<'usage' | 'attributes' | 'platformQuota'>()

const loadUsersSecondaryData = async (
  userIds: number[],
  signal?: AbortSignal,
  expectedSeq?: number,
  scopes: SecondaryDataScopes = ALL_SECONDARY_SCOPES
) => {
  if (userIds.length === 0) return

  const tasks: Promise<void>[] = []

  if (scopes.usage && hasVisibleUsageColumn.value) {
    tasks.push(
      (async () => {
        try {
          const usageResponse = await getBatchUsersUsage(userIds)
          if (signal?.aborted) return
          if (typeof expectedSeq === 'number' && expectedSeq !== secondaryDataSeq) return
          usageStats.value = usageResponse.stats
          loadedSecondaryScopes.add('usage')
        } catch (e) {
          if (signal?.aborted) return
          console.error('Failed to load usage stats:', e)
        }
      })()
    )
  }

  if (scopes.attributes && attributeDefinitions.value.length > 0 && hasVisibleAttributeColumns.value) {
    tasks.push(
      (async () => {
        try {
          const attrResponse = await getBatchUserAttributes(userIds)
          if (signal?.aborted) return
          if (typeof expectedSeq === 'number' && expectedSeq !== secondaryDataSeq) return
          userAttributeValues.value = attrResponse.attributes
          loadedSecondaryScopes.add('attributes')
        } catch (e) {
          if (signal?.aborted) return
          console.error('Failed to load user attribute values:', e)
        }
      })()
    )
  }

  if (scopes.platformQuota && hasVisiblePlatformQuotaColumn.value) {
    tasks.push(
      (async () => {
        try {
          const response = await getBatchPlatformQuotas(userIds)
          if (signal?.aborted) return
          if (typeof expectedSeq === 'number' && expectedSeq !== secondaryDataSeq) return
          platformQuotaStats.value = {
            ...platformQuotaStats.value,
            ...response.platform_quotas,
          }
          loadedSecondaryScopes.add('platformQuota')
        } catch (e) {
          if (signal?.aborted) return
          console.error('Failed to load platform quotas:', e)
        }
      })()
    )
  }

  if (tasks.length > 0) {
    await Promise.allSettled(tasks)
  }
}

const refreshCurrentPageSecondaryData = (scopes: SecondaryDataScopes = ALL_SECONDARY_SCOPES) => {
  const userIds = users.value.map((u) => u.id)
  if (userIds.length === 0) return
  void loadUsersSecondaryData(userIds, undefined, secondaryDataSeq, scopes)
}

const toggleColumn = (key: string) => {
  const { changed, wasHidden } = toggleColumnVisibility(key)
  if (!changed || !wasHidden) return

  if ((key === 'usage' || key.startsWith('usage_')) && !loadedSecondaryScopes.has('usage')) {
    refreshCurrentPageSecondaryData({ usage: true })
  } else if (key.startsWith('attr_') && !loadedSecondaryScopes.has('attributes')) {
    refreshCurrentPageSecondaryData({ attributes: true })
  } else if (key === 'balance_platform_quota' && !loadedSecondaryScopes.has('platformQuota')) {
    refreshCurrentPageSecondaryData({ platformQuota: true })
  }
  if (key === 'groups') {
    void loadAllGroups()
  }
}

const loadPermissionGroups = async () => {
  if (!authStore.isAdmin && !authStore.hasPermission('users.manage')) return
  try {
    const data = await listPermissionGroups()
    permissionGroupLabels.value = Object.fromEntries(data.groups.map((group) => [group.id, group.name]))
  } catch {
    permissionGroupLabels.value = {}
  }
}

const loadAttributeDefinitions = async () => {
  try {
    attributeDefinitions.value = await listEnabledDefinitions()
  } catch (e) {
    console.error('Failed to load attribute definitions:', e)
  }
}

const handleAttributesModalClose = async () => {
  showAttributesModal.value = false
  await Promise.allSettled([loadPermissionGroups(), loadAttributeDefinitions()])
  loadUsers()
}

const loadUsers = async () => {
  abortController?.abort()
  if (secondaryDataTimeout !== null) {
    clearTimeout(secondaryDataTimeout)
    secondaryDataTimeout = null
  }
  const currentAbortController = new AbortController()
  abortController = currentAbortController
  const { signal } = currentAbortController
  loading.value = true
  try {
    const response = await listAdminUsers(
      pagination.page,
      pagination.page_size,
      {
        role: filters.role || undefined,
        scheduling_tier: filters.schedulingTier ?? undefined,
        status: filters.status || undefined,
        search: searchQuery.value || undefined,
        group_name: filters.group || undefined,
        api_key_group_id: filters.apiKeyGroup ?? undefined,
        attributes: buildAttributeFiltersParam(),
        include_subscriptions: true,
        sort_by: usageSort.value ? `${usageSort.value.key}_${usageSort.value.metric}` : sortState.sort_by,
        sort_order: usageSort.value?.order ?? sortState.sort_order,
      },
      { signal }
    )
    if (signal.aborted) return

    users.value = response.items
    pagination.total = response.total
    pagination.pages = response.pages
    usageStats.value = {}
    userAttributeValues.value = {}
    platformQuotaStats.value = {}
    loadedSecondaryScopes.clear()

    if (response.items.length > 0) {
      const userIds = response.items.map((u) => u.id)
      const seq = ++secondaryDataSeq
      secondaryDataTimeout = setTimeout(() => {
        secondaryDataTimeout = null
        if (signal.aborted || seq !== secondaryDataSeq) return
        void loadUsersSecondaryData(userIds, signal, seq, ALL_SECONDARY_SCOPES)
      }, 50)
    }
  } catch (error: unknown) {
    const errorInfo = error as { name?: string; code?: string }
    if (errorInfo?.name === 'AbortError' || errorInfo?.name === 'CanceledError' || errorInfo?.code === 'ERR_CANCELED') {
      return
    }
    appStore.showError(getErrorMessage(error, t('admin.users.failedToLoad')))
    console.error('Error loading users:', error)
  } finally {
    if (abortController === currentAbortController) {
      loading.value = false
    }
  }
}

const handleBulkLimitsSuccess = async () => {
  clearSelection()
  await loadUsers()
}

let searchTimeout: ReturnType<typeof setTimeout> | undefined
const handleSearch = () => {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(() => {
    pagination.page = 1
    loadUsers()
  }, 300)
}

const handlePageChange = (page: number) => {
  pagination.page = Math.max(1, Math.min(page, pagination.pages || 1))
  loadUsers()
}

const handlePageSizeChange = (pageSize: number) => {
  pagination.page_size = pageSize
  pagination.page = 1
  loadUsers()
}

const handleSort = (key: string, order: 'asc' | 'desc') => {
  clearUsageSort()
  sortState.sort_by = key
  sortState.sort_order = order
  pagination.page = 1
  loadUsers()
}

const handleStatusFilterUpdate = (value: string) => {
  filters.status = value === 'active' || value === 'disabled' ? value : ''
}

const toggleBuiltInFilter = (key: string) => {
  const { added, hadValue } = toggleBuiltInFilterState(key)
  if (added) {
    if (key === 'group') void loadAllGroups()
    if (key === 'apiKeyGroup') void loadAllGroupsForApiKeyFilter()
    return
  }
  if (hadValue) {
    pagination.page = 1
    loadUsers()
  }
}

const toggleAttributeFilter = (attr: UserAttributeDefinition) => {
  const { hadValue } = toggleAttributeFilterState(attr)
  if (hadValue) {
    pagination.page = 1
    loadUsers()
  }
}

const applyFilter = () => {
  saveFiltersToStorage()
  pagination.page = 1
  loadUsers()
}

const handleToggleStatus = async (user: AdminUser) => {
  if (togglingStatusIds.has(user.id)) return
  const newStatus = user.status === 'active' ? 'disabled' : 'active'
  togglingStatusIds.add(user.id)
  try {
    const updated = await toggleStatus(user.id, newStatus)
    appStore.showSuccess(
      newStatus === 'active' ? t('admin.users.userEnabled') : t('admin.users.userDisabled')
    )
    if (loading.value) {
      void loadUsers()
      return
    }
    const row = users.value.find((candidate) => candidate.id === user.id)
    if (row) {
      row.status = updated.status
      row.updated_at = updated.updated_at
    }
  } catch (error: unknown) {
    appStore.showError(getErrorMessage(error, t('admin.users.failedToToggle')))
    console.error('Error toggling user status:', error)
  } finally {
    togglingStatusIds.delete(user.id)
  }
}

const confirmDelete = async () => {
  if (!deletingUser.value) return
  try {
    await deleteUser(deletingUser.value.id)
    appStore.showSuccess(t('common.success'))
    closeDeleteDialog()
    loadUsers()
  } catch (error: unknown) {
    appStore.showError(getErrorMessage(error, t('admin.users.failedToDelete')))
    console.error('Error deleting user:', error)
  }
}

onMounted(() => {
  loadSavedFilters()
  loadSavedColumns()
  void loadUsers()
  void loadPermissionGroups()
  void loadAttributeDefinitions().then(() => {
    if (
      users.value.length > 0 &&
      hasVisibleAttributeColumns.value &&
      secondaryDataTimeout === null &&
      !loadedSecondaryScopes.has('attributes')
    ) {
      refreshCurrentPageSecondaryData({ attributes: true })
    }
  })
  if (hasVisibleGroupsColumn.value || visibleFilters.has('group')) {
    void loadAllGroups()
  }
  if (visibleFilters.has('apiKeyGroup')) {
    void loadAllGroupsForApiKeyFilter()
  }
  document.addEventListener('click', handleClickOutside)
  document.addEventListener('keydown', handleKeydown)
  window.addEventListener('scroll', handleScroll, { capture: true, passive: true })
})

onUnmounted(() => {
  document.removeEventListener('click', handleClickOutside)
  document.removeEventListener('keydown', handleKeydown)
  window.removeEventListener('scroll', handleScroll, { capture: true })
  clearTimeout(searchTimeout)
  if (secondaryDataTimeout !== null) {
    clearTimeout(secondaryDataTimeout)
    secondaryDataTimeout = null
  }
  abortController?.abort()
})
</script>
