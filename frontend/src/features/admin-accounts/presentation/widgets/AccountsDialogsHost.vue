<template>
  <!-- Always-mounted lightweight row action menu -->
  <AccountActionMenu
    :show="dialogs.menu.show"
    :account="dialogs.menu.acc"
    :anchor-rect="dialogs.menu.anchorRect"
    @close="dialogs.closeMenu"
    @test="rowActions.handleTest"
    @sync-cpa="rowActions.handleSyncCPA"
    @stats="rowActions.handleViewStats"
    @schedule="rowActions.handleSchedule"
    @duplicate="rowActions.handleDuplicateAccount"
    @reauth="rowActions.handleReAuth"
    @refresh-token="rowActions.handleRefresh"
    @recover-state="rowActions.handleRecoverState"
    @reset-quota="rowActions.handleResetQuota"
    @set-privacy="rowActions.handleSetPrivacy"
    @create-spark-shadow="rowActions.handleCreateSparkShadow"
  />

  <!-- Right-side Account Inspector Drawer -->
  <AccountInspectorDrawer
    v-if="inspectedAccount"
    :show="Boolean(inspectedAccount)"
    :account="inspectedAccount"
    :presentation="tableViewContext.presentation"
    :upstream="tableViewContext.upstream"
    :row-actions="tableViewContext.rowActions"
    :is-blocked-by-modal="dialogs.isAnyModalOpen.value"
    @close="dialogs.closeInspector"
    @edit="rowActions.handleEdit"
    @test="rowActions.handleTest"
    @refresh-token="rowActions.handleRefresh"
    @stats="rowActions.handleViewStats"
    @recover-state="rowActions.handleRecoverState"
    @delete="rowActions.handleDelete"
  />

  <!-- Lazy-mounted modals & async dialogs -->
  <UpstreamModelSyncResultsDialog
    v-if="bulkActions.showModelSyncResults.value"
    :show="bulkActions.showModelSyncResults.value"
    :running="bulkActions.syncingUpstreamModels.value"
    :results="bulkActions.modelSyncResults.value"
    :completed="bulkActions.modelSyncCompleted.value"
    :total="bulkActions.modelSyncTotal.value"
    @close="bulkActions.closeModelSyncResults"
  />
  <CreateAccountModal
    v-if="dialogs.showCreate.value"
    :show="dialogs.showCreate.value"
    :proxies="proxies"
    :groups="groups"
    @close="dialogs.closeCreate"
    @created="$emit('accounts-created')"
  />
  <EditAccountModal
    v-if="dialogs.showEdit.value"
    :show="dialogs.showEdit.value"
    :account="dialogs.edAcc.value"
    :proxies="proxies"
    :groups="groups"
    @close="dialogs.closeEdit"
    @updated="rowActions.handleAccountUpdated"
  />
  <ReAuthAccountModal
    v-if="dialogs.showReAuth.value"
    :show="dialogs.showReAuth.value"
    :account="dialogs.reAuthAcc.value"
    @close="dialogs.closeReAuthModal"
    @reauthorized="rowActions.handleAccountUpdated"
  />
  <AccountTestModal
    v-if="dialogs.showTest.value"
    :show="dialogs.showTest.value"
    :account="dialogs.testingAcc.value"
    @close="dialogs.closeTestModal"
  />
  <AccountStatsModal
    v-if="dialogs.showStats.value"
    :show="dialogs.showStats.value"
    :account="dialogs.statsAcc.value"
    @close="dialogs.closeStatsModal"
  />
  <ScheduledTestsPanel
    v-if="dialogs.showSchedulePanel.value"
    :show="dialogs.showSchedulePanel.value"
    :account-id="dialogs.scheduleAcc.value?.id ?? null"
    :model-options="dialogs.scheduleModelOptions.value"
    @close="dialogs.closeSchedulePanel"
  />
  <SyncFromCrsModal
    v-if="dialogs.showSync.value"
    :show="dialogs.showSync.value"
    @close="dialogs.closeSync"
    @synced="$emit('sync-completed')"
  />
  <ImportDataModal
    v-if="dialogs.showImportData.value"
    :show="dialogs.showImportData.value"
    @close="dialogs.closeImportData"
    @imported="bulkActions.handleDataImported"
  />
  <BulkEditAccountModal
    v-if="dialogs.showBulkEdit.value"
    :show="dialogs.showBulkEdit.value"
    :account-ids="selectedIds"
    :selected-platforms="bulkActions.selPlatforms.value"
    :selected-types="bulkActions.selTypes.value"
    :target="dialogs.bulkEditTarget.value ?? undefined"
    :proxies="proxies"
    :groups="groups"
    @close="dialogs.closeBulkEdit"
    @updated="bulkActions.handleBulkUpdated"
  />
  <TempUnschedStatusModal
    v-if="dialogs.showTempUnsched.value"
    :show="dialogs.showTempUnsched.value"
    :account="dialogs.tempUnschedAcc.value"
    @close="dialogs.closeTempUnsched"
    @reset="rowActions.handleTempUnschedReset"
  />
  <ConfirmDialog
    v-if="dialogs.showDeleteDialog.value"
    :show="dialogs.showDeleteDialog.value"
    :title="t('admin.accounts.deleteAccount')"
    :message="t('admin.accounts.deleteConfirm', { name: dialogs.deletingAcc.value?.name })"
    :confirm-text="t('common.delete')"
    :cancel-text="t('common.cancel')"
    :danger="true"
    :loading="rowActions.deletingAccount.value"
    @confirm="rowActions.confirmDelete"
    @cancel="dialogs.closeDeleteDialog"
  />
  <ConfirmDialog
    v-if="dialogs.showCreateShadowDialog.value"
    :show="dialogs.showCreateShadowDialog.value"
    :title="t('admin.accounts.createSparkShadow')"
    :message="t('admin.accounts.createSparkShadowConfirm', { name: dialogs.creatingShadowAcc.value?.name })"
    @confirm="rowActions.confirmCreateSparkShadow"
    @cancel="dialogs.closeCreateShadowDialog"
  />
  <ConfirmDialog
    v-if="dialogs.showExportDataDialog.value"
    :show="dialogs.showExportDataDialog.value"
    :title="t('admin.accounts.dataExport')"
    :message="t('admin.accounts.dataExportConfirmMessage')"
    :confirm-text="t('admin.accounts.dataExportConfirm')"
    :cancel-text="t('common.cancel')"
    :loading="bulkActions.exportingData.value"
    @confirm="bulkActions.handleExportData"
    @cancel="dialogs.closeExportDataDialog"
  >
    <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
      <input
        :checked="dialogs.includeProxyOnExport.value"
        type="checkbox"
        class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
        @change="dialogs.setIncludeProxyOnExport(($event.target as HTMLInputElement).checked)"
      />
      <span>{{ t('admin.accounts.dataExportIncludeProxies') }}</span>
    </label>
  </ConfirmDialog>
  <ConfirmDialog
    v-if="dialogs.actionConfirm.show"
    :show="dialogs.actionConfirm.show"
    :title="dialogs.actionConfirm.title"
    :message="dialogs.actionConfirm.message"
    :confirm-text="dialogs.actionConfirm.confirmText"
    :cancel-text="dialogs.actionConfirm.cancelText"
    :danger="dialogs.actionConfirm.danger"
    :loading="dialogs.actionConfirm.loading"
    @confirm="dialogs.handleActionConfirm"
    @cancel="dialogs.closeActionConfirm"
  />
  <TotpStepUpDialog :controller="bulkActions.accountExportStepUp" />
</template>

<script setup lang="ts">
import { defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import TotpStepUpDialog from '@/features/auth/totpStepUpDialog'
import ConfirmDialog from '@/common/widgets/feedback/ConfirmDialog.vue'
import { CreateAccountModal, EditAccountModal, BulkEditAccountModal, TempUnschedStatusModal } from '@/features/admin-accounts/presentation/widgets'
import AccountInspectorDrawer from '@/features/admin-accounts/presentation/widgets/AccountInspectorDrawer.vue'
import UpstreamModelSyncResultsDialog from '@/features/admin-accounts/presentation/widgets/UpstreamModelSyncResultsDialog.vue'
import AccountActionMenu from '@/features/admin-accounts/presentation/widgets/AccountActionMenu.vue'
import ReAuthAccountModal from '@/features/admin-accounts/presentation/widgets/AdminReAuthAccountDialog.vue'
import AccountTestModal from '@/features/admin-accounts/presentation/widgets/AdminAccountTestDialog.vue'
import AccountStatsModal from '@/features/admin-accounts/presentation/widgets/AdminAccountStatsDialog.vue'
import ScheduledTestsPanel from '@/features/admin-accounts/presentation/widgets/ScheduledTestsPanel.vue'
import type { Account, AdminGroup, Proxy as AccountProxy } from '@/types'
import type { AccountTableViewContext } from '@/features/admin-accounts/presentation/accountTableViewContext'
import type { useAccountsDialogs } from '@/features/admin-accounts/presentation/composables/useAccountsDialogs'
import type { useAccountsBulkActions } from '@/features/admin-accounts/presentation/composables/useAccountsBulkActions'
import type { useAccountsRowActions } from '@/features/admin-accounts/presentation/composables/useAccountsRowActions'

// Split heavy low-frequency modals into async chunks.
const SyncFromCrsModal = defineAsyncComponent(() => import('@/features/admin-accounts/presentation/widgets/SyncFromCrsDialog.vue'))
const ImportDataModal = defineAsyncComponent(() => import('@/features/admin-accounts/presentation/widgets/ImportDataDialog.vue'))

defineProps<{
  dialogs: ReturnType<typeof useAccountsDialogs>
  bulkActions: ReturnType<typeof useAccountsBulkActions>
  rowActions: ReturnType<typeof useAccountsRowActions>
  tableViewContext: AccountTableViewContext
  inspectedAccount: Account | null
  selectedIds: number[]
  proxies: AccountProxy[]
  groups: AdminGroup[]
}>()

defineEmits<{
  'accounts-created': []
  'sync-completed': []
}>()

const { t } = useI18n()
</script>
