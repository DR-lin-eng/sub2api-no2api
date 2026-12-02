<template>
  <AppLayout>
    <TablePageLayout>
      <template #filters>
        <SubscriptionsFilterBar
          v-model:selected-filter-user="selectedFilterUser"
          v-model:status="params.status"
          v-model:group-id="params.group_id"
          v-model:platform="params.platform"
          :expiring-soon-only="expiringSoonOnly"
          :has-active-filters="hasActiveFilters"
          :loading="loading"
          :status-options="statusOptions"
          :group-options="groupOptions"
          :platform-filter-options="platformFilterOptions"
          :user-column-mode="userColumnMode"
          :toggleable-columns="toggleableColumns"
          :is-column-visible="isColumnVisible"
          :selected-count="selection.selectedCount.value"
          @select-user="handleSelectFilterUser"
          @clear-user="handleClearFilterUser"
          @status-change="handleStatusFilterChange"
          @filter-change="applyFilters"
          @toggle-expiring-soon="toggleExpiringSoon"
          @reset-filters="resetFilters"
          @refresh="loadSubscriptions"
          @set-user-column-mode="setUserColumnMode"
          @toggle-column="toggleColumn"
          @open-guide="showGuideModal = true"
          @open-assign="showAssignModal = true"
          @open-bulk-action="showBulkActionModal = true"
          @clear-selection="selection.clear()"
        />
      </template>

      <template #table>
        <DataTable
          :columns="columns"
          :data="displayedSubscriptions"
          :loading="loading"
          :server-side-sort="true"
          :default-sort-key="params.sort_by"
          :default-sort-order="params.sort_order"
          row-key="id"
          selectable
          :selected-keys="selection.selectedIds.value"
          :selection-label="(row: UserSubscription) => t('admin.subscriptions.bulkAction.selectSubscription', { id: row.id })"
          @update:selected-keys="updateSelectedSubscriptionIds"
          @sort="handleSort"
        >
          <template #cell-user="{ row }">
            <div class="flex items-center gap-2">
              <div
                class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-primary-100 dark:bg-primary-900/30"
              >
                <span class="text-sm font-medium text-primary-700 dark:text-primary-300">
                  {{
                    userColumnMode === 'email'
                      ? (row.user?.email?.charAt(0).toUpperCase() || '?')
                      : (row.user?.username?.charAt(0).toUpperCase() || '?')
                  }}
                </span>
              </div>
              <RouterLink
                :to="{ path: '/admin/usage', query: { user_id: row.user_id } }"
                class="rounded font-medium text-gray-900 hover:text-primary-600 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:text-white dark:hover:text-primary-400"
              >
                {{
                  userColumnMode === 'email'
                    ? (row.user?.email || t('admin.redeem.userPrefix', { id: row.user_id }))
                    : (row.user?.username || t('admin.redeem.userPrefix', { id: row.user_id }))
                }}
              </RouterLink>
            </div>
          </template>

          <template #cell-group="{ row }">
            <div v-if="row.group" class="max-w-full min-w-0 overflow-hidden">
              <GroupBadge
                class="max-w-full"
                :name="row.group.name"
                :platform="row.group.platform"
                :subscription-type="row.group.subscription_type"
                :rate-multiplier="row.group.rate_multiplier"
                :show-rate="false"
              />
            </div>
            <span v-else class="text-sm text-gray-400 dark:text-dark-500">-</span>
          </template>

          <template #cell-usage="{ row }">
            <SubscriptionQuotaBars :subscription="row" variant="table" />
          </template>

          <template #cell-expires_at="{ value }">
            <div v-if="value">
              <span
                class="text-sm tabular-nums"
                :class="
                  isSubscriptionExpiringSoon(value)
                    ? 'text-orange-600 dark:text-orange-400'
                    : 'text-gray-700 dark:text-gray-300'
                "
              >
                {{ formatDateTimeToMinute(value) }}
              </span>
              <div v-if="formatRemainingExpiry(value)" class="text-xs text-gray-500">
                {{ formatRemainingExpiry(value) }}
              </div>
            </div>
            <span v-else class="text-sm text-gray-500">
              {{ t('admin.subscriptions.noExpiration') }}
            </span>
          </template>

          <template #cell-status="{ value }">
            <span :class="['badge', subscriptionStatusBadgeClass(value)]">
              {{ adminSubscriptionStatusLabel(t, value) }}
            </span>
          </template>

          <template #cell-actions="{ row }">
            <div class="flex items-center gap-1">
              <button
                v-if="row.status === 'active' || row.status === 'expired'"
                type="button"
                class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-blue-50 hover:text-blue-600 dark:hover:bg-blue-900/20 dark:hover:text-blue-400"
                @click="openAdjustModal(row)"
              >
                <Icon name="calendar" size="sm" />
                <span class="text-xs">{{ t('admin.subscriptions.adjust') }}</span>
              </button>
              <button
                v-if="row.status === 'active'"
                type="button"
                class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-orange-50 hover:text-orange-600 dark:hover:bg-orange-900/20 dark:hover:text-orange-400"
                @click="openResetQuotaModal(row)"
              >
                <Icon name="refresh" size="sm" />
                <span class="text-xs">{{ t('admin.subscriptions.resetQuota') }}</span>
              </button>
              <button
                v-if="row.status === 'active'"
                type="button"
                :disabled="revoking && revokingSubscription?.id === row.id"
                class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-red-50 hover:text-red-600 disabled:cursor-not-allowed disabled:opacity-50 dark:hover:bg-red-900/20 dark:hover:text-red-400"
                @click="openRevokeDialog(row)"
              >
                <Icon name="ban" size="sm" />
                <span class="text-xs">{{ t('admin.subscriptions.revoke') }}</span>
              </button>
              <button
                v-if="row.status === 'revoked'"
                type="button"
                :disabled="restoring && restoringSubscription?.id === row.id"
                class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-green-50 hover:text-green-600 disabled:cursor-not-allowed disabled:opacity-50 dark:hover:bg-green-900/20 dark:hover:text-green-400"
                @click="openRestoreDialog(row)"
              >
                <Icon name="refresh" size="sm" />
                <span class="text-xs">{{ t('admin.subscriptions.restore') }}</span>
              </button>
            </div>
          </template>

          <template #empty>
            <EmptyState
              :title="t('admin.subscriptions.noSubscriptionsYet')"
              :description="t('admin.subscriptions.assignFirstSubscription')"
              :action-text="t('admin.subscriptions.assignSubscription')"
              @action="showAssignModal = true"
            />
          </template>
        </DataTable>
      </template>

      <template #pagination>
        <Pagination
          v-if="effectiveTotal > 0"
          :page="pagination.page"
          :total="effectiveTotal"
          :page-size="pagination.page_size"
          @update:page="onPageChange"
          @update:pageSize="onPageSizeChange"
        />
      </template>
    </TablePageLayout>

    <AssignSubscriptionModal
      :show="showAssignModal"
      :groups="groups"
      @close="showAssignModal = false"
      @assigned="loadSubscriptions"
    />

    <AdjustSubscriptionModal
      :show="showExtendModal"
      :subscription="extendingSubscription"
      @close="closeAdjustModal"
      @adjusted="loadSubscriptions"
    />

    <ResetQuotaModal
      :show="showResetQuotaModal"
      :subscription="resettingSubscription"
      @close="closeResetQuotaModal"
      @reset="loadSubscriptions"
    />

    <ConfirmDialog
      :show="showRevokeDialog"
      :title="t('admin.subscriptions.revokeSubscription')"
      :message="t('admin.subscriptions.revokeConfirm', { user: revokingSubscription?.user?.email })"
      :confirm-text="t('admin.subscriptions.revoke')"
      :cancel-text="t('common.cancel')"
      :danger="true"
      :loading="revoking"
      @confirm="confirmRevoke"
      @cancel="closeRevokeDialog"
    />

    <ConfirmDialog
      :show="showRestoreDialog"
      :title="t('admin.subscriptions.restoreSubscription')"
      :message="t('admin.subscriptions.restoreConfirm', { user: restoringSubscription?.user?.email })"
      :confirm-text="t('admin.subscriptions.restore')"
      :cancel-text="t('common.cancel')"
      :loading="restoring"
      @confirm="confirmRestore"
      @cancel="closeRestoreDialog"
    />

    <SubscriptionGuideModal :show="showGuideModal" @close="showGuideModal = false" />

    <BulkSubscriptionActionDialog
      :show="showBulkActionModal"
      :selected-ids="selection.selectedIds.value"
      @close="showBulkActionModal = false"
      @updated="handleBulkActionUpdated"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/core/stores/appStore'
import adminSubscriptionsAPI from '@/features/admin-subscriptions/data/datasources/adminSubscriptionsDatasource'
import { getAll as getAllAdminGroups } from '@/features/admin-groups/data/datasources/adminGroupQueries'
import type { UserSubscription } from '@/types'
import { formatDateTimeToMinute } from '@/core/utils/format'
import { getRemainingExpiryDuration, isSubscriptionExpiringSoon } from '@/core/utils/subscriptionQuota'
import AppLayout from '@/common/widgets/layout/AppLayout.vue'
import TablePageLayout from '@/common/widgets/layout/TablePageLayout.vue'
import DataTable from '@/common/widgets/data/DataTable.vue'
import Pagination from '@/common/widgets/data/Pagination.vue'
import ConfirmDialog from '@/common/widgets/feedback/ConfirmDialog.vue'
import EmptyState from '@/common/widgets/feedback/EmptyState.vue'
import GroupBadge from '@/common/widgets/data/GroupBadge.vue'
import SubscriptionQuotaBars from '@/common/widgets/data/SubscriptionQuotaBars.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import SubscriptionsFilterBar from '@/features/admin-subscriptions/presentation/widgets/SubscriptionsFilterBar.vue'
import BulkSubscriptionActionDialog from '@/features/admin-subscriptions/presentation/widgets/BulkSubscriptionActionDialog.vue'
import AssignSubscriptionModal from '@/features/admin-subscriptions/presentation/widgets/AssignSubscriptionModal.vue'
import AdjustSubscriptionModal from '@/features/admin-subscriptions/presentation/widgets/AdjustSubscriptionModal.vue'
import ResetQuotaModal from '@/features/admin-subscriptions/presentation/widgets/ResetQuotaModal.vue'
import SubscriptionGuideModal from '@/features/admin-subscriptions/presentation/widgets/SubscriptionGuideModal.vue'
import { useSubscriptionColumnSettings } from '@/features/admin-subscriptions/presentation/composables/useSubscriptionColumnSettings'
import { useAdminSubscriptionsQuery } from '@/features/admin-subscriptions/presentation/composables/useAdminSubscriptionsQuery'
import { adminSubscriptionStatusLabel } from '@/features/admin-subscriptions/subscriptionStatus'
import { normalizeSubscriptionStatus } from '@/features/subscriptions/subscriptionStatus'

const { t } = useI18n()
const appStore = useAppStore()

const {
  userColumnMode,
  columns,
  toggleableColumns,
  loadPreferences,
  setUserColumnMode,
  toggleColumn,
  isColumnVisible
} = useSubscriptionColumnSettings()

const {
  groups,
  selectedFilterUser,
  expiringSoonOnly,
  displayedSubscriptions,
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
} = useAdminSubscriptionsQuery()

const showGuideModal = ref(false)

const effectiveTotal = computed(() => {
  if (!expiringSoonOnly.value) return pagination.total
  const shown = displayedSubscriptions.value.length
  if (shown === 0 && pagination.page === 1) return 0
  if (shown < pagination.page_size) {
    return (pagination.page - 1) * pagination.page_size + shown
  }
  return pagination.total
})
const showAssignModal = ref(false)
const showBulkActionModal = ref(false)
const showExtendModal = ref(false)
const showResetQuotaModal = ref(false)
const showRevokeDialog = ref(false)
const showRestoreDialog = ref(false)
const extendingSubscription = ref<UserSubscription | null>(null)
const resettingSubscription = ref<UserSubscription | null>(null)
const revokingSubscription = ref<UserSubscription | null>(null)
const restoringSubscription = ref<UserSubscription | null>(null)
const revoking = ref(false)
const restoring = ref(false)

const openAdjustModal = (sub: UserSubscription) => { extendingSubscription.value = sub; showExtendModal.value = true }
const closeAdjustModal = () => { showExtendModal.value = false; extendingSubscription.value = null }
const openResetQuotaModal = (sub: UserSubscription) => { resettingSubscription.value = sub; showResetQuotaModal.value = true }
const closeResetQuotaModal = () => { showResetQuotaModal.value = false; resettingSubscription.value = null }
const openRevokeDialog = (sub: UserSubscription) => { revokingSubscription.value = sub; showRevokeDialog.value = true }
const closeRevokeDialog = () => { if (!revoking.value) { showRevokeDialog.value = false; revokingSubscription.value = null } }
const openRestoreDialog = (sub: UserSubscription) => { restoringSubscription.value = sub; showRestoreDialog.value = true }
const closeRestoreDialog = () => { if (!restoring.value) { showRestoreDialog.value = false; restoringSubscription.value = null } }

async function confirmRevoke() {
  if (!revokingSubscription.value || revoking.value) return
  const targetId = revokingSubscription.value.id
  revoking.value = true
  try {
    await adminSubscriptionsAPI.revoke(targetId)
    appStore.showSuccess(t('admin.subscriptions.subscriptionRevoked'))
    selection.deselect(targetId)
    showRevokeDialog.value = false
    revokingSubscription.value = null
    await loadSubscriptions()
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.subscriptions.failedToRevoke'))
  } finally {
    revoking.value = false
  }
}

async function confirmRestore() {
  if (!restoringSubscription.value || restoring.value) return
  const targetId = restoringSubscription.value.id
  restoring.value = true
  try {
    await adminSubscriptionsAPI.restore(targetId)
    appStore.showSuccess(t('admin.subscriptions.subscriptionRestored'))
    selection.deselect(targetId)
    showRestoreDialog.value = false
    restoringSubscription.value = null
    await loadSubscriptions()
  } catch (error: any) {
    appStore.showError(error.response?.data?.detail || t('admin.subscriptions.failedToRestore'))
  } finally {
    restoring.value = false
  }
}

function subscriptionStatusBadgeClass(status: unknown): string {
  switch (normalizeSubscriptionStatus(status)) {
    case 'active': return 'badge-success'
    case 'suspended':
    case 'expired': return 'badge-warning'
    case 'revoked': return 'badge-danger'
    default: return 'badge-gray'
  }
}

function formatRemainingExpiry(expiresAt: string): string | null {
  const duration = getRemainingExpiryDuration(expiresAt)
  if (!duration) return null
  if (duration.unit === 'days') return t('admin.subscriptions.daysRemaining', { days: duration.days })
  if (duration.hours) {
    return t('admin.subscriptions.hoursMinutesRemaining', { hours: duration.hours, minutes: duration.minutes })
  }
  return t('admin.subscriptions.minutesRemaining', { minutes: duration.minutes })
}

onMounted(async () => {
  loadPreferences()
  loadSubscriptions()
  try {
    groups.value = await getAllAdminGroups()
  } catch (error) {
    console.error('Error loading groups:', error)
  }
})
</script>
