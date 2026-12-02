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
        <DataTable
          :columns="columns"
          :data="sortedUsers"
          :loading="loading"
          row-key="id"
          selectable
          :selected-keys="selectedIds"
          :selection-label="getUserSelectionLabel"
          :actions-count="7"
          :server-side-sort="true"
          default-sort-key="created_at"
          default-sort-order="desc"
          :sort-storage-key="USER_SORT_STORAGE_KEY"
          @sort="handleSort"
          @update:selected-keys="handleSelectedKeysUpdate"
        >
          <template #cell-email="{ value }">
            <div class="flex items-center gap-2">
              <div
                class="flex h-8 w-8 items-center justify-center rounded-full bg-primary-100 dark:bg-primary-900/30"
              >
                <span class="text-sm font-medium text-primary-700 dark:text-primary-300">
                  {{ (value || '?').charAt(0).toUpperCase() }}
                </span>
              </div>
              <span class="font-medium text-gray-900 dark:text-white">{{ value }}</span>
            </div>
          </template>

          <template #cell-username="{ value }">
            <span class="text-sm text-gray-700 dark:text-gray-300">{{ value || '-' }}</span>
          </template>

          <template #cell-notes="{ value }">
            <div class="max-w-xs">
              <span
                v-if="value"
                :title="value"
                class="block truncate text-sm text-gray-600 dark:text-gray-400"
              >
                {{ value }}
              </span>
              <span v-else class="text-sm text-gray-400">-</span>
            </div>
          </template>

          <!-- Dynamic attribute columns -->
          <template
            v-for="def in enabledAttributeDefinitions"
            :key="def.id"
            #[`cell-attr_${def.id}`]="{ row }"
          >
            <div class="max-w-xs">
              <span
                class="block truncate text-sm text-gray-700 dark:text-gray-300"
                :title="getAttributeValue(row.id, def.id)"
              >
                {{ getAttributeValue(row.id, def.id) }}
              </span>
            </div>
          </template>

          <template #cell-role="{ value }">
            <span :class="['badge', value === 'admin' ? 'badge-purple' : 'badge-gray']">
              {{ adminUserRoleLabel(t, value, permissionGroupLabels) }}
            </span>
          </template>

          <template #cell-scheduling_tier="{ value }">
            <span :class="['badge', schedulingTierBadgeClass(value)]">
              {{ t(`admin.users.schedulingTiers.${schedulingTierKey(value)}`) }}
            </span>
          </template>

          <template #cell-groups="{ row }">
            <UserGroupsCell
              :user="row"
              :groups="userGroupsMap.get(row.id) ?? EMPTY_USER_GROUPS"
              :has-any-groups="allGroups.length > 0"
              :expanded="expandedGroupUserId === row.id"
              @toggle-expand="toggleExpandedGroup"
              @replace-group="openGroupReplace"
            />
          </template>

          <template #cell-subscriptions="{ row }">
            <div
              v-if="row.subscriptions && row.subscriptions.length > 0"
              class="flex flex-wrap gap-1.5"
            >
              <GroupBadge
                v-for="sub in row.subscriptions"
                :key="sub.id"
                :name="sub.group?.name || ''"
                :platform="sub.group?.platform"
                :subscription-type="sub.group?.subscription_type"
                :rate-multiplier="sub.group?.rate_multiplier"
                :days-remaining="sub.expires_at ? getDaysRemaining(sub.expires_at) : null"
                :title="sub.expires_at ? formatDateTime(sub.expires_at) : ''"
              />
            </div>
            <span
              v-else
              class="inline-flex items-center gap-1.5 rounded-md bg-gray-50 px-2 py-1 text-xs text-gray-400 dark:bg-dark-700/50 dark:text-dark-500"
            >
              <Icon name="ban" size="xs" class="h-3.5 w-3.5" />
              <span>{{ t('admin.users.noSubscription') }}</span>
            </span>
          </template>

          <template #cell-balance="{ value, row }">
            <div class="flex items-center gap-2">
              <div class="group relative">
                <button
                  type="button"
                  class="font-medium text-gray-900 underline decoration-dashed decoration-gray-300 underline-offset-4 transition-colors hover:text-primary-600 dark:text-white dark:decoration-dark-500 dark:hover:text-primary-400"
                  @click="handleBalanceHistory(row)"
                >
                  ${{ (value ?? 0).toFixed(2) }}
                </button>
                <div class="pointer-events-none absolute bottom-full left-1/2 z-50 mb-1.5 -translate-x-1/2 whitespace-nowrap rounded bg-gray-900 px-2 py-1 text-xs text-white opacity-0 shadow-lg transition-opacity duration-75 group-hover:opacity-100 dark:bg-dark-600">
                  {{ t('admin.users.balanceHistoryTip') }}
                  <div class="absolute left-1/2 top-full -translate-x-1/2 border-4 border-transparent border-t-gray-900 dark:border-t-dark-600"></div>
                </div>
              </div>
              <button
                type="button"
                @click.stop="handleDeposit(row)"
                class="rounded px-2 py-0.5 text-xs font-medium text-emerald-600 transition-colors hover:bg-emerald-50 dark:text-emerald-400 dark:hover:bg-emerald-900/20"
                :title="t('admin.users.deposit')"
              >
                {{ t('admin.users.deposit') }}
              </button>
            </div>
          </template>

          <template #cell-balance_platform_quota="{ row }">
            <button
              type="button"
              class="block text-left underline decoration-dashed decoration-gray-300 underline-offset-4 transition-colors hover:decoration-primary-400 dark:decoration-dark-500"
              :title="t('admin.users.platformQuota.cellColumnTooltip')"
              @click="handlePlatformQuota(row)"
            >
              <UserPlatformQuotaCell :quotas="platformQuotaStats[row.id]" />
            </button>
          </template>

          <template
            v-for="usageKey in USAGE_COLUMN_KEYS"
            :key="usageKey"
            #[`header-${usageKey}`]="{ column }"
          >
            <UserUsageSortHeader
              :usage-key="usageKey"
              :label="column.label"
              :usage-sort="usageSort"
              :is-menu-open="openUsageSortMenu === usageKey"
              @toggle-menu="toggleUsageSortMenu"
              @toggle-sort="toggleUsageSort"
            />
          </template>

          <template #cell-usage="{ row }">
            <PlatformUsageBreakdown
              :today="usageStats[row.id]?.today_actual_cost ?? 0"
              :total="usageStats[row.id]?.total_actual_cost ?? 0"
              :by-platform="usageStats[row.id]?.by_platform"
            />
          </template>

          <template #cell-usage_anthropic="{ row }">
            <PlatformCostCell :usage="getPlatformUsage(row.id, 'anthropic')" />
          </template>

          <template #cell-usage_openai="{ row }">
            <PlatformCostCell :usage="getPlatformUsage(row.id, 'openai')" />
          </template>

          <template #cell-usage_gemini="{ row }">
            <PlatformCostCell :usage="getPlatformUsage(row.id, 'gemini')" />
          </template>

          <template #cell-usage_antigravity="{ row }">
            <PlatformCostCell :usage="getPlatformUsage(row.id, 'antigravity')" />
          </template>

          <template #cell-concurrency="{ row }">
            <UserConcurrencyCell
              :current="row.current_concurrency ?? 0"
              :max="row.concurrency"
            />
          </template>

          <template #cell-status="{ value }">
            <div class="flex items-center gap-1.5">
              <span
                :class="[
                  'inline-block h-2 w-2 rounded-full',
                  value === 'active' ? 'bg-green-500' : 'bg-red-500'
                ]"
              ></span>
              <span class="text-sm text-gray-700 dark:text-gray-300">
                {{ value === 'active' ? t('common.active') : t('admin.users.disabled') }}
              </span>
            </div>
          </template>

          <template #cell-created_at="{ value }">
            <span class="text-sm text-gray-500 dark:text-dark-400">{{ formatDateTime(value) }}</span>
          </template>

          <template #cell-last_used_at="{ value }">
            <span class="text-sm text-gray-500 dark:text-dark-400">
              {{ value ? formatDateTime(value) : '-' }}
            </span>
          </template>

          <template #cell-last_active_at="{ value }">
            <span class="text-sm text-gray-500 dark:text-dark-400">
              {{ value ? formatDateTime(value) : '-' }}
            </span>
          </template>

          <template #cell-actions="{ row }">
            <div class="flex items-center gap-1">
              <button
                type="button"
                @click="handleEdit(row)"
                class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-gray-100 hover:text-primary-600 dark:hover:bg-dark-700 dark:hover:text-primary-400"
              >
                <Icon name="edit" size="sm" />
                <span class="text-xs">{{ t('common.edit') }}</span>
              </button>

              <button
                v-if="row.role !== 'admin'"
                type="button"
                :disabled="togglingStatusIds.has(row.id)"
                @click="handleToggleStatus(row)"
                :class="[
                  'flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors disabled:cursor-not-allowed disabled:opacity-50',
                  row.status === 'active'
                    ? 'hover:bg-orange-50 hover:text-orange-600 dark:hover:bg-orange-900/20 dark:hover:text-orange-400'
                    : 'hover:bg-green-50 hover:text-green-600 dark:hover:bg-green-900/20 dark:hover:text-green-400'
                ]"
              >
                <Icon v-if="row.status === 'active'" name="ban" size="sm" />
                <Icon v-else name="checkCircle" size="sm" />
                <span class="text-xs">{{ row.status === 'active' ? t('admin.users.disable') : t('admin.users.enable') }}</span>
              </button>

              <button
                type="button"
                :aria-expanded="activeMenuId === row.id"
                aria-haspopup="menu"
                @click="openActionMenu(row, $event)"
                class="action-menu-trigger flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-900 dark:hover:bg-dark-700 dark:hover:text-white"
                :class="{ 'bg-gray-100 text-gray-900 dark:bg-dark-700 dark:text-white': activeMenuId === row.id }"
              >
                <Icon name="more" size="sm" />
                <span class="text-xs">{{ t('common.more') }}</span>
              </button>
            </div>
          </template>

          <template #empty>
            <EmptyState
              :title="t('admin.users.noUsersYet')"
              :description="t('admin.users.createFirstUser')"
              :action-text="t('admin.users.createUser')"
              @action="showCreateModal = true"
            />
          </template>
        </DataTable>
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

    <UserRowActionMenu
      :user="activeMenuUser"
      :position="menuPosition"
      @close="closeActionMenu"
      @view-api-keys="handleViewApiKeys"
      @allowed-groups="handleAllowedGroups"
      @deposit="handleDeposit"
      @withdraw="handleWithdraw"
      @platform-quota="handlePlatformQuota"
      @balance-history="handleBalanceHistory"
      @delete="handleDelete"
    />

    <ConfirmDialog :show="showDeleteDialog" :title="t('admin.users.deleteUser')" :message="t('admin.users.deleteConfirm', { email: deletingUser?.email })" :danger="true" @confirm="confirmDelete" @cancel="showDeleteDialog = false" />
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
    <UserAllowedGroupsModal :show="showAllowedGroupsModal" :user="allowedGroupsUser" @close="closeAllowedGroupsModal" @success="loadUsers" />
    <UserBalanceModal :show="showBalanceModal" :user="balanceUser" :operation="balanceOperation" @close="closeBalanceModal" @success="loadUsers" />
    <UserBalanceHistoryModal :show="showBalanceHistoryModal" :user="balanceHistoryUser" @close="closeBalanceHistoryModal" @deposit="handleDepositFromHistory" @withdraw="handleWithdrawFromHistory" />
    <GroupReplaceModal :show="showGroupReplaceModal" :user="groupReplaceUser" :old-group="groupReplaceOldGroup" :all-groups="allGroups" @close="closeGroupReplaceModal" @success="loadUsers" />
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
import { formatDateTime } from '@/core/utils/format'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { AdminUser, AdminGroup, RequestSchedulingTier, UserAttributeDefinition } from '@/types'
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
import DataTable from '@/common/widgets/data/DataTable.vue'
import Pagination from '@/common/widgets/data/Pagination.vue'
import ConfirmDialog from '@/common/widgets/feedback/ConfirmDialog.vue'
import EmptyState from '@/common/widgets/feedback/EmptyState.vue'
import GroupBadge from '@/common/widgets/data/GroupBadge.vue'
import { buildApiKeyGroupFilterOptions } from '@/features/admin-groups/presentation/apiKeyGroupFilterOptionsSignals'
import UserAttributesConfigModal from '@/features/admin-users/presentation/widgets/UserAttributesConfigDialog.vue'
import UserConcurrencyCell from '@/features/admin-users/presentation/widgets/UserConcurrencyCell.vue'
import UserGroupsCell, { type ResolvedUserGroups } from '@/features/admin-users/presentation/widgets/UserGroupsCell.vue'
import UserRowActionMenu from '@/features/admin-users/presentation/widgets/UserRowActionMenu.vue'
import UsersTableToolbar from '@/features/admin-users/presentation/widgets/UsersTableToolbar.vue'
import UserUsageSortHeader from '@/features/admin-users/presentation/widgets/UserUsageSortHeader.vue'
import PlatformUsageBreakdown from '@/features/subscriptions/presentation/widgets/PlatformUsageBreakdown.vue'
import PlatformCostCell from '@/features/subscriptions/presentation/widgets/PlatformCostCell.vue'
import UserPlatformQuotaCell from '@/features/subscriptions/presentation/widgets/UserPlatformQuotaCell.vue'
import UserCreateModal from '@/features/admin-users/presentation/widgets/UserCreateDialog.vue'
import UserEditModal from '@/features/admin-users/presentation/widgets/UserEditDialog.vue'
import BulkEditUserModal from '@/features/admin-users/presentation/widgets/BulkEditUserDialog.vue'
import UserPlatformQuotaModal from '@/features/admin-users/presentation/widgets/UserPlatformQuotaDialog.vue'
import UserApiKeysModal from '@/features/admin-users/presentation/widgets/UserApiKeysDialog.vue'
import UserAllowedGroupsModal from '@/features/admin-users/presentation/widgets/UserAllowedGroupsDialog.vue'
import UserBalanceModal from '@/features/admin-users/presentation/widgets/UserBalanceDialog.vue'
import UserBalanceHistoryModal from '@/features/admin-users/presentation/widgets/UserBalanceHistoryDialog.vue'
import GroupReplaceModal from '@/features/admin-users/presentation/widgets/GroupReplaceDialog.vue'
import { adminUserRoleLabel } from '@/features/admin-users/presentation/adminUserLocale'
import {
  FORCED_VISIBLE_COLUMNS,
  USAGE_COLUMN_KEYS,
  useUsersColumnSettings,
} from '@/features/admin-users/presentation/composables/useUsersColumnSettings'
import { useUsersFilterPreferences } from '@/features/admin-users/presentation/composables/useUsersFilterPreferences'
import { useUsersUsageSort } from '@/features/admin-users/presentation/composables/useUsersUsageSort'

interface UsersTableToolbarExposed {
  closeDropdownsOnOutsideClick: (target: HTMLElement) => void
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

const EMPTY_USER_GROUPS: ResolvedUserGroups = { exclusive: [], publicGroups: [] }
const USER_SORT_STORAGE_KEY = 'admin-users-table-sort'

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()

const toolbarRef = ref<UsersTableToolbarExposed | null>(null)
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

const schedulingTierKey = (tier: RequestSchedulingTier | number): 'priority' | 'normal' | 'low' => {
  if (tier === 0) return 'priority'
  if (tier === 2) return 'low'
  return 'normal'
}

const schedulingTierBadgeClass = (tier: RequestSchedulingTier | number): string => {
  if (tier === 0) return 'badge-primary'
  if (tier === 2) return 'badge-warning'
  return 'badge-gray'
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
  sortedUsers,
  clearUsageSort,
  closeUsageSortMenu,
  toggleUsageSort,
  toggleUsageSortMenu,
} = useUsersUsageSort(users, usageStats)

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

const activeStandardGroups = computed(() =>
  allGroups.value.filter((g) => g.status === 'active' && g.subscription_type === 'standard')
)

const userGroupsMap = computed(() => {
  const map = new Map<number, ResolvedUserGroups>()
  const groups = activeStandardGroups.value
  for (const user of users.value) {
    const allowedSet = user.allowed_groups?.length ? new Set(user.allowed_groups) : null
    const exclusive: AdminGroup[] = []
    const publicGroups: AdminGroup[] = []
    for (const g of groups) {
      if (g.is_exclusive) {
        if (allowedSet?.has(g.id)) exclusive.push(g)
      } else if (!user.restrict_public_groups || allowedSet?.has(g.id)) {
        publicGroups.push(g)
      }
    }
    map.set(user.id, { exclusive, publicGroups })
  }
  return map
})

const apiKeyGroupFilterOptions = computed(() =>
  buildApiKeyGroupFilterOptions(allGroupsForApiKeyFilter.value, {
    all: t('admin.users.allApiKeyGroups'),
    exclusive: t('admin.users.apiKeyGroupExclusive'),
    public: t('admin.users.apiKeyGroupPublic'),
    subscription: t('admin.users.apiKeyGroupSubscription'),
    disabled: t('admin.users.apiKeyGroupDisabled'),
  }) as SelectOption[]
)

const getPlatformUsage = (userId: number, platform: string) =>
  usageStats.value[userId]?.by_platform?.find((p) => p.platform === platform)

const {
  selectedIds,
  selectedCount,
  setSelectedIds,
  clear: clearSelection,
} = useTableSelection<AdminUser>({
  rows: sortedUsers,
  getId: (user) => user.id,
})

const handleSelectedKeysUpdate = (keys: Array<string | number>) => {
  setSelectedIds(keys.filter((key): key is number => typeof key === 'number'))
}

const getUserSelectionLabel = (user: AdminUser) =>
  t('admin.users.bulkLimits.selectUser', { email: user.email })

// Modal states
const showCreateModal = ref(false)
const showEditModal = ref(false)
const showBulkEditModal = ref(false)
const showDeleteDialog = ref(false)
const showApiKeysModal = ref(false)
const showAttributesModal = ref(false)
const showPlatformQuotaModal = ref(false)
const showAllowedGroupsModal = ref(false)
const showGroupReplaceModal = ref(false)
const showBalanceModal = ref(false)
const showBalanceHistoryModal = ref(false)

const editingUser = ref<AdminUser | null>(null)
const deletingUser = ref<AdminUser | null>(null)
const viewingUser = ref<AdminUser | null>(null)
const platformQuotaUser = ref<AdminUser | null>(null)
const allowedGroupsUser = ref<AdminUser | null>(null)
const groupReplaceUser = ref<AdminUser | null>(null)
const groupReplaceOldGroup = ref<{ id: number; name: string } | null>(null)
const balanceUser = ref<AdminUser | null>(null)
const balanceOperation = ref<'add' | 'subtract'>('add')
const balanceHistoryUser = ref<AdminUser | null>(null)

// Action Menu & Expanded Group state
const activeMenuId = ref<number | null>(null)
const menuPosition = ref<{ top: number; left: number } | null>(null)
const expandedGroupUserId = ref<number | null>(null)

const activeMenuUser = computed(() =>
  activeMenuId.value === null
    ? null
    : (users.value.find((u) => u.id === activeMenuId.value) ?? null)
)

const toggleExpandedGroup = (userId: number) => {
  expandedGroupUserId.value = expandedGroupUserId.value === userId ? null : userId
}

const openActionMenu = (user: AdminUser, e: MouseEvent) => {
  if (activeMenuId.value === user.id) {
    closeActionMenu()
    return
  }
  const target = e.currentTarget as HTMLElement | null
  if (!target) {
    closeActionMenu()
    return
  }

  const rect = target.getBoundingClientRect()
  const menuWidth = 200
  const menuHeight = user.role === 'admin' ? 276 : 320
  const padding = 8
  const viewportWidth = window.innerWidth
  const viewportHeight = window.innerHeight

  let left: number
  let top: number

  if (viewportWidth < 768) {
    left = Math.max(
      padding,
      Math.min(rect.left + rect.width / 2 - menuWidth / 2, viewportWidth - menuWidth - padding)
    )
    top = rect.bottom + 4
    if (top + menuHeight > viewportHeight - padding) {
      top = rect.top - menuHeight - 4
      if (top < padding) top = padding
    }
  } else {
    left = Math.max(padding, Math.min(e.clientX - menuWidth, viewportWidth - menuWidth - padding))
    top = e.clientY
    if (top + menuHeight > viewportHeight - padding) {
      top = Math.max(padding, viewportHeight - menuHeight - padding)
    }
  }

  menuPosition.value = { top, left }
  activeMenuId.value = user.id
}

const closeActionMenu = () => {
  activeMenuId.value = null
  menuPosition.value = null
}

const handleClickOutside = (event: MouseEvent) => {
  const target = event.target as HTMLElement
  if (!target.closest('.action-menu-trigger') && !target.closest('.action-menu-content')) {
    closeActionMenu()
  }
  toolbarRef.value?.closeDropdownsOnOutsideClick(target)
  if (openUsageSortMenu.value !== null && !target.closest('.usage-sort-trigger')) {
    closeUsageSortMenu()
  }
  if (expandedGroupUserId.value !== null && !target.closest('.user-groups-dropdown')) {
    expandedGroupUserId.value = null
  }
}

const handleKeydown = (event: KeyboardEvent) => {
  if (event.key !== 'Escape') return
  closeActionMenu()
  closeUsageSortMenu()
  expandedGroupUserId.value = null
}

const handleScroll = () => {
  closeActionMenu()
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

const getDaysRemaining = (expiresAt: string): number => {
  const diffMs = new Date(expiresAt).getTime() - Date.now()
  return Math.ceil(diffMs / (1000 * 60 * 60 * 24))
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
        sort_by: sortState.sort_by,
        sort_order: sortState.sort_order,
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

// Row action handlers
const handleEdit = (user: AdminUser) => {
  editingUser.value = user
  showEditModal.value = true
}
const closeEditModal = () => {
  showEditModal.value = false
  editingUser.value = null
}

const handlePlatformQuota = (user: AdminUser) => {
  platformQuotaUser.value = user
  showPlatformQuotaModal.value = true
}
const closePlatformQuotaModal = () => {
  showPlatformQuotaModal.value = false
  platformQuotaUser.value = null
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

const handleViewApiKeys = (user: AdminUser) => {
  viewingUser.value = user
  showApiKeysModal.value = true
}
const closeApiKeysModal = () => {
  showApiKeysModal.value = false
  viewingUser.value = null
}

const handleAllowedGroups = (user: AdminUser) => {
  allowedGroupsUser.value = user
  showAllowedGroupsModal.value = true
}
const closeAllowedGroupsModal = () => {
  showAllowedGroupsModal.value = false
  allowedGroupsUser.value = null
}

const openGroupReplace = (user: AdminUser, group: { id: number; name: string }) => {
  expandedGroupUserId.value = null
  groupReplaceUser.value = user
  groupReplaceOldGroup.value = group
  showGroupReplaceModal.value = true
}
const closeGroupReplaceModal = () => {
  showGroupReplaceModal.value = false
  groupReplaceUser.value = null
  groupReplaceOldGroup.value = null
}

const handleDelete = (user: AdminUser) => {
  deletingUser.value = user
  showDeleteDialog.value = true
}
const confirmDelete = async () => {
  if (!deletingUser.value) return
  try {
    await deleteUser(deletingUser.value.id)
    appStore.showSuccess(t('common.success'))
    showDeleteDialog.value = false
    deletingUser.value = null
    loadUsers()
  } catch (error: unknown) {
    appStore.showError(getErrorMessage(error, t('admin.users.failedToDelete')))
    console.error('Error deleting user:', error)
  }
}

const handleDeposit = (user: AdminUser) => {
  balanceUser.value = user
  balanceOperation.value = 'add'
  showBalanceModal.value = true
}
const handleWithdraw = (user: AdminUser) => {
  balanceUser.value = user
  balanceOperation.value = 'subtract'
  showBalanceModal.value = true
}
const closeBalanceModal = () => {
  showBalanceModal.value = false
  balanceUser.value = null
}

const handleBalanceHistory = (user: AdminUser) => {
  balanceHistoryUser.value = user
  showBalanceHistoryModal.value = true
}
const closeBalanceHistoryModal = () => {
  showBalanceHistoryModal.value = false
  balanceHistoryUser.value = null
}
const handleDepositFromHistory = () => {
  if (balanceHistoryUser.value) handleDeposit(balanceHistoryUser.value)
}
const handleWithdrawFromHistory = () => {
  if (balanceHistoryUser.value) handleWithdraw(balanceHistoryUser.value)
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
