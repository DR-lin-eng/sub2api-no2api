<template>
  <DataTable
    :columns="columns"
    :data="users"
    :loading="loading"
    row-key="id"
    selectable
    :selected-keys="selectedKeys"
    :selection-label="getUserSelectionLabel"
    :actions-count="7"
    :server-side-sort="true"
    default-sort-key="created_at"
    default-sort-order="desc"
    :sort-storage-key="sortStorageKey"
    @sort="(key, order) => emit('sort', key, order)"
    @update:selected-keys="(keys) => emit('update:selectedKeys', keys)"
  >
    <template #cell-email="{ value }">
      <div class="flex items-center gap-2">
        <div
          class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-primary-100 dark:bg-primary-900/30"
        >
          <span class="text-sm font-medium text-primary-700 dark:text-primary-300">
            {{ (value || '?').charAt(0).toUpperCase() }}
          </span>
        </div>
        <span class="min-w-0 [overflow-wrap:anywhere] font-medium text-gray-900 dark:text-white">{{ value }}</span>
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
        @replace-group="handleReplaceGroup"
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
            @click="emit('balance-history', row)"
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
          @click.stop="emit('deposit', row)"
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
        @click="emit('platform-quota', row)"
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
        @toggle-menu="(key) => emit('toggle-usage-sort-menu', key)"
        @toggle-sort="(key, metric) => emit('toggle-usage-sort', key, metric)"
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
            value === 'active' ? 'bg-green-500' : 'bg-red-500',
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
          @click="emit('edit', row)"
          class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-gray-100 hover:text-primary-600 dark:hover:bg-dark-700 dark:hover:text-primary-400"
        >
          <Icon name="edit" size="sm" />
          <span class="text-xs">{{ t('common.edit') }}</span>
        </button>

        <button
          v-if="row.role !== 'admin'"
          type="button"
          :disabled="togglingStatusIds.has(row.id)"
          @click="emit('toggle-status', row)"
          :class="[
            'flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors disabled:cursor-not-allowed disabled:opacity-50',
            row.status === 'active'
              ? 'hover:bg-orange-50 hover:text-orange-600 dark:hover:bg-orange-900/20 dark:hover:text-orange-400'
              : 'hover:bg-green-50 hover:text-green-600 dark:hover:bg-green-900/20 dark:hover:text-green-400',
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
        @action="emit('create-user')"
      />
    </template>
  </DataTable>

  <UserRowActionMenu
    :user="activeMenuUser"
    :position="menuPosition"
    @close="closeActionMenu"
    @view-api-keys="(user) => emit('view-api-keys', user)"
    @allowed-groups="(user) => emit('allowed-groups', user)"
    @deposit="(user) => emit('deposit', user)"
    @withdraw="(user) => emit('withdraw', user)"
    @platform-quota="(user) => emit('platform-quota', user)"
    @balance-history="(user) => emit('balance-history', user)"
    @delete="(user) => emit('delete', user)"
  />
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatDateTime } from '@/core/utils/format'
import type { Column } from '@/common/types/uiTypes'
import type { AdminGroup, AdminUser, RequestSchedulingTier, UserAttributeDefinition } from '@/types'
import type { BatchUserUsageStats } from '@/features/admin-dashboard/data/datasources/adminDashboardDatasource'
import type { PlatformQuotaItem } from '@/features/admin-users/data/dtos/adminUserDtos'
import DataTable from '@/common/widgets/data/DataTable.vue'
import EmptyState from '@/common/widgets/feedback/EmptyState.vue'
import GroupBadge from '@/common/widgets/data/GroupBadge.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import {
  PlatformCostCell,
  PlatformUsageBreakdown,
  UserPlatformQuotaCell,
} from '@/features/subscriptions/usageQuotaCells'
import UserConcurrencyCell from '@/features/admin-users/presentation/widgets/UserConcurrencyCell.vue'
import UserGroupsCell, { type ResolvedUserGroups } from '@/features/admin-users/presentation/widgets/UserGroupsCell.vue'
import UserRowActionMenu from '@/features/admin-users/presentation/widgets/UserRowActionMenu.vue'
import UserUsageSortHeader from '@/features/admin-users/presentation/widgets/UserUsageSortHeader.vue'
import { adminUserRoleLabel } from '@/features/admin-users/presentation/adminUserLocale'
import { USAGE_COLUMN_KEYS } from '@/features/admin-users/presentation/composables/useUsersColumnSettings'
import type { UsageMetric, UsageSortState } from '@/features/admin-users/presentation/composables/useUsersUsageSort'

const EMPTY_USER_GROUPS: ResolvedUserGroups = { exclusive: [], publicGroups: [] }

const props = defineProps<{
  columns: Column[]
  users: AdminUser[]
  loading: boolean
  selectedKeys: number[]
  sortStorageKey: string
  allGroups: AdminGroup[]
  enabledAttributeDefinitions: UserAttributeDefinition[]
  getAttributeValue: (userId: number, attrId: number) => string
  permissionGroupLabels: Record<string, string>
  usageStats: Record<string, BatchUserUsageStats>
  platformQuotaStats: Record<number, PlatformQuotaItem[]>
  usageSort: UsageSortState
  openUsageSortMenu: string | null
  togglingStatusIds: Set<number>
}>()

const emit = defineEmits<{
  sort: [key: string, order: 'asc' | 'desc']
  'update:selectedKeys': [keys: Array<string | number>]
  'toggle-usage-sort-menu': [key: string]
  'toggle-usage-sort': [key: string, metric: UsageMetric]
  'create-user': []
  edit: [user: AdminUser]
  'toggle-status': [user: AdminUser]
  'view-api-keys': [user: AdminUser]
  'allowed-groups': [user: AdminUser]
  'replace-group': [user: AdminUser, group: { id: number; name: string }]
  deposit: [user: AdminUser]
  withdraw: [user: AdminUser]
  'platform-quota': [user: AdminUser]
  'balance-history': [user: AdminUser]
  delete: [user: AdminUser]
}>()

const { t } = useI18n()

const activeMenuId = ref<number | null>(null)
const menuPosition = ref<{ top: number; left: number } | null>(null)
const expandedGroupUserId = ref<number | null>(null)

const activeMenuUser = computed(() =>
  activeMenuId.value === null
    ? null
    : (props.users.find((u) => u.id === activeMenuId.value) ?? null)
)

const activeStandardGroups = computed(() =>
  props.allGroups.filter((g) => g.status === 'active' && g.subscription_type === 'standard')
)

const userGroupsMap = computed(() => {
  const map = new Map<number, ResolvedUserGroups>()
  const groups = activeStandardGroups.value
  for (const user of props.users) {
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

const getDaysRemaining = (expiresAt: string): number => {
  const diffMs = new Date(expiresAt).getTime() - Date.now()
  return Math.ceil(diffMs / (1000 * 60 * 60 * 24))
}

const getPlatformUsage = (userId: number, platform: string) =>
  props.usageStats[userId]?.by_platform?.find((p) => p.platform === platform)

const getUserSelectionLabel = (user: AdminUser) =>
  t('admin.users.bulkLimits.selectUser', { email: user.email })

const toggleExpandedGroup = (userId: number) => {
  expandedGroupUserId.value = expandedGroupUserId.value === userId ? null : userId
}

const handleReplaceGroup = (user: AdminUser, group: { id: number; name: string }) => {
  expandedGroupUserId.value = null
  emit('replace-group', user, group)
}

const closeActionMenu = () => {
  activeMenuId.value = null
  menuPosition.value = null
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

const closeFloatingMenusOnOutsideClick = (target: HTMLElement) => {
  if (!target.closest('.action-menu-trigger') && !target.closest('.action-menu-content')) {
    closeActionMenu()
  }
  if (expandedGroupUserId.value !== null && !target.closest('.user-groups-dropdown')) {
    expandedGroupUserId.value = null
  }
}

const closeAllFloatingMenus = () => {
  closeActionMenu()
  expandedGroupUserId.value = null
}

defineExpose({
  closeActionMenu,
  closeFloatingMenusOnOutsideClick,
  closeAllFloatingMenus,
})
</script>
