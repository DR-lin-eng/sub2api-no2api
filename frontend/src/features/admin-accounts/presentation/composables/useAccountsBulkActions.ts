import { computed, ref, toRaw, type ComputedRef, type Ref } from 'vue'
import * as accountQueries from '@/features/admin-accounts/data/datasources/adminAccountQueries'
import * as accountActions from '@/features/admin-accounts/data/datasources/adminAccountActions'
import { fetchAllAccountIds } from '@/features/admin-accounts/presentation/composables/accountSelection'
import { useAccountUpstreamModelSync } from '@/features/admin-accounts/presentation/composables/useAccountUpstreamModelSync'
import { useStepUp, isStepUpBlocked, isStepUpCancelled, stepUpBlockReason } from '@/common/composables/useStepUp'
import type { AccountSortOrder } from '@/features/admin-accounts/presentation/accountSortState'
import type { AccountActionConfirmOptions, AccountBulkEditTarget } from './useAccountsDialogs'
import type { Account, AccountPlatform, AccountType } from '@/types'

export interface UseAccountsBulkActionsOptions {
  accounts: Ref<Account[]>
  params: Record<string, unknown>
  pagination: { total: number }
  selIds: ComputedRef<number[]>
  selectedSet: Ref<Set<number>>
  isSelected: (id: number) => boolean
  setSelectedIds: (ids: number[]) => void
  clearSelectedIds: () => void
  selectCurrentPage: () => void
  showBulkEdit: Ref<boolean>
  bulkEditTarget: Ref<AccountBulkEditTarget | null>
  showImportData: Ref<boolean>
  showExportDataDialog: Ref<boolean>
  includeProxyOnExport: Ref<boolean>
  openActionConfirm: (options: AccountActionConfirmOptions) => void
  invalidateUpstreamQuotaState: (accountId?: number) => void
  buildAccountQueryFilters: () => Record<string, unknown>
  loadAccounts: () => Promise<void>
  reloadAccounts: () => Promise<void>
  onStatusSummaryInvalidated?: () => void
  showError: (message: string) => void
  showSuccess: (message: string) => void
  showWarning: (message: string) => void
  t: (key: string, params?: Record<string, unknown>) => string
}

export function normalizeBulkSchedulableResult(
  result: {
    success?: number
    failed?: number
    success_ids?: number[]
    failed_ids?: number[]
    results?: Array<{ account_id: number; success: boolean }>
  },
  accountIds: number[]
) {
  const responseSuccessIds = Array.isArray(result.success_ids) ? result.success_ids : []
  const responseFailedIds = Array.isArray(result.failed_ids) ? result.failed_ids : []
  if (responseSuccessIds.length > 0 || responseFailedIds.length > 0) {
    return {
      successIds: responseSuccessIds,
      failedIds: responseFailedIds,
      successCount: typeof result.success === 'number' ? result.success : responseSuccessIds.length,
      failedCount: typeof result.failed === 'number' ? result.failed : responseFailedIds.length,
      hasIds: true,
      hasCounts: true
    }
  }

  const results = Array.isArray(result.results) ? result.results : []
  if (results.length > 0) {
    const successIds = results.filter(item => item.success).map(item => item.account_id)
    const failedIds = results.filter(item => !item.success).map(item => item.account_id)
    return {
      successIds,
      failedIds,
      successCount: typeof result.success === 'number' ? result.success : successIds.length,
      failedCount: typeof result.failed === 'number' ? result.failed : failedIds.length,
      hasIds: true,
      hasCounts: true
    }
  }

  const hasExplicitCounts = typeof result.success === 'number' || typeof result.failed === 'number'
  const successCount = typeof result.success === 'number' ? result.success : 0
  const failedCount = typeof result.failed === 'number' ? result.failed : 0
  if (hasExplicitCounts && failedCount === 0 && successCount === accountIds.length && accountIds.length > 0) {
    return {
      successIds: accountIds,
      failedIds: [],
      successCount,
      failedCount,
      hasIds: true,
      hasCounts: true
    }
  }

  return {
    successIds: [],
    failedIds: [],
    successCount,
    failedCount,
    hasIds: false,
    hasCounts: hasExplicitCounts
  }
}

export function useAccountsBulkActions(options: UseAccountsBulkActionsOptions) {
  const { t } = options

  const selectingAllResults = ref(false)
  const selectedAllResultIDs = ref<Set<number> | null>(null)
  const selectionRequestVersion = ref(0)
  const exportingData = ref(false)
  const accountExportStepUp = useStepUp()

  const allResultsSelected = computed(() => {
    const snapshot = selectedAllResultIDs.value
    if (!snapshot || snapshot.size === 0 || snapshot.size !== options.selectedSet.value.size) return false
    return Array.from(snapshot).every(id => options.selectedSet.value.has(id))
  })

  const selPlatforms = computed<AccountPlatform[]>(() => {
    const platforms = new Set(
      options.accounts.value
        .filter(a => options.isSelected(a.id))
        .map(a => a.platform)
    )
    return [...platforms]
  })

  const selTypes = computed<AccountType[]>(() => {
    const types = new Set(
      options.accounts.value
        .filter(a => options.isSelected(a.id))
        .map(a => a.type)
    )
    return [...types]
  })

  const clearSelection = () => {
    selectionRequestVersion.value++
    selectingAllResults.value = false
    selectedAllResultIDs.value = null
    options.clearSelectedIds()
  }

  const selectPage = () => {
    options.selectCurrentPage()
  }

  const updateSchedulableInList = (accountIds: number[], schedulable: boolean) => {
    if (accountIds.length === 0) return
    const idSet = new Set(accountIds)
    options.accounts.value = options.accounts.value.map((account) =>
      idSet.has(account.id) ? { ...account, schedulable } : account
    )
  }

  const executeBulkDelete = async (accountIDs: number[]) => {
    try {
      const result = await accountActions.batchDelete(accountIDs)
      const successIDs = result.success_ids ?? []
      successIDs.forEach(id => options.invalidateUpstreamQuotaState(id))
      if (result.failed > 0) {
        options.showError(t('admin.accounts.bulkDeletePartial', { success: result.success, failed: result.failed }))
        selectedAllResultIDs.value = null
        options.setSelectedIds(result.failed_ids?.length ? result.failed_ids : accountIDs)
      } else {
        options.showSuccess(t('admin.accounts.bulkDeleteSuccess', { count: result.success }))
        clearSelection()
      }
      await options.reloadAccounts()
      options.onStatusSummaryInvalidated?.()
    } catch (error) {
      console.error('Failed to bulk delete accounts:', error)
      options.showError(t('admin.accounts.bulkDeleteFailed'))
    }
  }

  const handleBulkDelete = async () => {
    const accountIDs = [...options.selIds.value]
    if (accountIDs.length === 0) return
    options.openActionConfirm({
      title: t('admin.accounts.bulkDeleteTitle'),
      message: t('admin.accounts.bulkDeleteConfirm', { count: accountIDs.length }),
      confirmText: t('common.delete'),
      cancelText: t('common.cancel'),
      danger: true,
      onConfirm: () => executeBulkDelete(accountIDs)
    })
  }

  const executeBulkResetStatus = async (accountIDs: number[]) => {
    try {
      const result = await accountActions.batchClearError(accountIDs)
      if (result.failed > 0) {
        options.showError(t('admin.accounts.bulkActions.partialSuccess', { success: result.success, failed: result.failed }))
      } else {
        options.showSuccess(t('admin.accounts.bulkActions.resetStatusSuccess', { count: result.success }))
        clearSelection()
      }
      void options.reloadAccounts()
      options.onStatusSummaryInvalidated?.()
    } catch (error) {
      console.error('Failed to bulk reset status:', error)
      options.showError(String(error))
    }
  }

  const handleBulkResetStatus = async () => {
    const accountIDs = [...options.selIds.value]
    if (accountIDs.length === 0) return
    options.openActionConfirm({
      title: t('admin.accounts.bulkActions.resetStatusConfirmTitle'),
      message: t('admin.accounts.bulkActions.resetStatusConfirmMessage', { count: accountIDs.length }),
      confirmText: t('common.confirm'),
      cancelText: t('common.cancel'),
      danger: false,
      onConfirm: () => executeBulkResetStatus(accountIDs)
    })
  }

  const {
    syncingUpstreamModels,
    showModelSyncResults,
    modelSyncResults,
    modelSyncCompleted,
    modelSyncTotal,
    syncAccountModels
  } = useAccountUpstreamModelSync(results => {
    options.setSelectedIds(results.filter(result => result.status !== 'success').map(result => result.account_id))
    void options.reloadAccounts()
  })

  const handleBulkSyncUpstreamModels = () => syncAccountModels([...options.selIds.value])
  const closeModelSyncResults = () => { showModelSyncResults.value = false }

  const executeBulkRefreshToken = async (accountIds: number[]) => {
    try {
      const result = await accountActions.batchRefresh(accountIds)
      if (result.failed > 0) {
        options.showError(t('admin.accounts.bulkActions.partialSuccess', { success: result.success, failed: result.failed }))
        const failedIds = result.errors?.map((error) => error.account_id) ?? result.failed_ids ?? []
        options.setSelectedIds(failedIds.length > 0 ? failedIds : accountIds)
      } else {
        options.showSuccess(t('admin.accounts.bulkActions.refreshTokenSuccess', { count: result.success }))
        clearSelection()
      }
      void options.reloadAccounts()
      options.onStatusSummaryInvalidated?.()
    } catch (error) {
      console.error('Failed to bulk refresh token:', error)
      options.showError(String(error))
    }
  }

  const handleBulkRefreshToken = async () => {
    const accountIds = [...options.selIds.value]
    if (accountIds.length === 0) return
    options.openActionConfirm({
      title: t('admin.accounts.bulkActions.refreshTokenConfirmTitle'),
      message: t('admin.accounts.bulkActions.refreshTokenConfirmMessage', { count: accountIds.length }),
      confirmText: t('common.confirm'),
      cancelText: t('common.cancel'),
      danger: false,
      onConfirm: () => executeBulkRefreshToken(accountIds)
    })
  }

  const handleBulkToggleSchedulable = async (schedulable: boolean) => {
    const accountIds = [...options.selIds.value]
    try {
      const result = await accountActions.bulkUpdate(accountIds, { schedulable })
      const { successIds, failedIds, successCount, failedCount, hasIds, hasCounts } =
        normalizeBulkSchedulableResult(result, accountIds)
      if (!hasIds && !hasCounts) {
        options.showError(t('admin.accounts.bulkSchedulableResultUnknown'))
        options.setSelectedIds(accountIds)
        options.loadAccounts().catch((error) => {
          console.error('Failed to refresh accounts:', error)
        })
        return
      }
      if (successIds.length > 0) {
        updateSchedulableInList(successIds, schedulable)
        options.onStatusSummaryInvalidated?.()
      }
      if (successCount > 0 && failedCount === 0) {
        const message = schedulable
          ? t('admin.accounts.bulkSchedulableEnabled', { count: successCount })
          : t('admin.accounts.bulkSchedulableDisabled', { count: successCount })
        options.showSuccess(message)
      }
      if (failedCount > 0) {
        const message = hasCounts || hasIds
          ? t('admin.accounts.bulkSchedulablePartial', { success: successCount, failed: failedCount })
          : t('admin.accounts.bulkSchedulableResultUnknown')
        options.showError(message)
        options.setSelectedIds(failedIds.length > 0 ? failedIds : accountIds)
      } else if (hasIds) {
        clearSelection()
      } else {
        options.setSelectedIds(accountIds)
      }
    } catch (error) {
      console.error('Failed to bulk toggle schedulable:', error)
      options.showError(t('common.error'))
    }
  }

  const buildBulkEditFilterSnapshot = () => {
    const rawParams = toRaw(options.params) as Record<string, unknown>
    const sortOrder: AccountSortOrder = rawParams.sort_order === 'desc' ? 'desc' : 'asc'
    const excelBps: '' | 'enabled' | 'disabled' =
      rawParams.excel_bps === 'enabled' || rawParams.excel_bps === 'disabled'
        ? rawParams.excel_bps
        : ''
    return {
      platform: typeof rawParams.platform === 'string' ? rawParams.platform : '',
      type: typeof rawParams.type === 'string' ? rawParams.type : '',
      status: typeof rawParams.status === 'string' ? rawParams.status : '',
      oauth_quota: typeof rawParams.oauth_quota === 'string' ? rawParams.oauth_quota : '',
      plan_type: typeof rawParams.plan_type === 'string' ? rawParams.plan_type : '',
      excel_bps: excelBps,
      group: typeof rawParams.group === 'string' ? rawParams.group : '',
      search: typeof rawParams.search === 'string' ? rawParams.search : '',
      privacy_mode: typeof rawParams.privacy_mode === 'string' ? rawParams.privacy_mode : '',
      sort_by: typeof rawParams.sort_by === 'string' ? rawParams.sort_by : '',
      sort_order: sortOrder
    }
  }

  const handleSelectAllResults = async () => {
    if (selectingAllResults.value || options.pagination.total === 0) return

    const requestVersion = ++selectionRequestVersion.value
    const filters = buildBulkEditFilterSnapshot()
    selectingAllResults.value = true
    try {
      const ids = await fetchAllAccountIds(
        (page, pageSize, requestFilters) =>
          accountQueries.list(
            page,
            pageSize,
            requestFilters as Parameters<typeof accountQueries.list>[2]
          ),
        filters
      )
      if (requestVersion !== selectionRequestVersion.value) return
      options.setSelectedIds(ids)
      selectedAllResultIDs.value = new Set(ids)
    } catch (error) {
      if (requestVersion !== selectionRequestVersion.value) return
      console.error('Failed to select all account results:', error)
      options.showError(t('admin.accounts.bulkActions.selectAllFailed'))
    } finally {
      if (requestVersion === selectionRequestVersion.value) {
        selectingAllResults.value = false
      }
    }
  }

  const collectSelectionMetadata = (rows: Account[]) => {
    const selectedPlatforms = Array.from(new Set(rows.map(account => account.platform)))
    const selectedTypes = Array.from(new Set(rows.map(account => account.type)))
    return { selectedPlatforms, selectedTypes }
  }

  const openBulkEditSelected = () => {
    options.bulkEditTarget.value = {
      mode: 'selected',
      accountIds: [...options.selIds.value],
      selectedPlatforms: [...selPlatforms.value],
      selectedTypes: [...selTypes.value]
    }
    options.showBulkEdit.value = true
  }

  const openBulkEditFiltered = async () => {
    try {
      const filters = buildBulkEditFilterSnapshot()
      const preview = await accountQueries.list(1, 100, filters)
      const { selectedPlatforms, selectedTypes } = collectSelectionMetadata(preview.items)
      options.bulkEditTarget.value = {
        mode: 'filtered',
        filters,
        previewCount: preview.total,
        selectedPlatforms,
        selectedTypes
      }
      options.showBulkEdit.value = true
    } catch (error: any) {
      console.error('Failed to load filtered accounts for bulk edit:', error)
      options.showError(error?.message || t('common.error'))
    }
  }

  const handleBulkUpdated = () => {
    options.invalidateUpstreamQuotaState()
    options.showBulkEdit.value = false
    options.bulkEditTarget.value = null
    clearSelection()
    void options.reloadAccounts()
    options.onStatusSummaryInvalidated?.()
  }

  const handleDataImported = () => {
    options.invalidateUpstreamQuotaState()
    options.showImportData.value = false
    void options.reloadAccounts()
    options.onStatusSummaryInvalidated?.()
  }

  const formatExportTimestamp = () => {
    const now = new Date()
    const pad2 = (value: number) => String(value).padStart(2, '0')
    return `${now.getFullYear()}${pad2(now.getMonth() + 1)}${pad2(now.getDate())}${pad2(now.getHours())}${pad2(now.getMinutes())}${pad2(now.getSeconds())}`
  }

  const openExportDataDialog = () => {
    options.includeProxyOnExport.value = true
    options.showExportDataDialog.value = true
  }

  const handleExportData = async () => {
    if (exportingData.value) return
    exportingData.value = true
    try {
      const dataPayload = await accountExportStepUp.run(() =>
        accountActions.exportData(
          options.selIds.value.length > 0
            ? { ids: options.selIds.value, includeProxies: options.includeProxyOnExport.value }
            : {
                includeProxies: options.includeProxyOnExport.value,
                filters: options.buildAccountQueryFilters()
              }
        )
      )
      const timestamp = formatExportTimestamp()
      const filename = `sub2api-account-${timestamp}.json`
      const blob = new Blob([JSON.stringify(dataPayload, null, 2)], { type: 'application/json' })
      const url = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = url
      link.download = filename
      link.click()
      URL.revokeObjectURL(url)
      if (dataPayload.skipped_shadows && dataPayload.skipped_shadows > 0) {
        options.showWarning(t('admin.accounts.dataExportedSkippedShadows', { count: dataPayload.skipped_shadows }))
      } else {
        options.showSuccess(t('admin.accounts.dataExported'))
      }
    } catch (error: any) {
      if (isStepUpCancelled(error)) {
        // User cancelled step-up verification; stay silent.
      } else if (isStepUpBlocked(error)) {
        options.showError(
          stepUpBlockReason(error) === 'STEP_UP_ADMIN_API_KEY_FORBIDDEN'
            ? t('stepUp.adminApiKeyForbidden')
            : t('stepUp.notEnabled')
        )
      } else {
        options.showError(error?.message || t('admin.accounts.dataExportFailed'))
      }
    } finally {
      exportingData.value = false
      options.showExportDataDialog.value = false
    }
  }

  return {
    selPlatforms,
    selTypes,
    selectingAllResults,
    allResultsSelected,
    clearSelection,
    selectPage,
    updateSchedulableInList,
    syncingUpstreamModels,
    showModelSyncResults,
    modelSyncResults,
    modelSyncCompleted,
    modelSyncTotal,
    closeModelSyncResults,
    handleBulkDelete,
    handleBulkResetStatus,
    handleBulkSyncUpstreamModels,
    handleBulkRefreshToken,
    handleBulkToggleSchedulable,
    handleSelectAllResults,
    openBulkEditSelected,
    openBulkEditFiltered,
    handleBulkUpdated,
    handleDataImported,
    exportingData,
    accountExportStepUp,
    openExportDataDialog,
    handleExportData
  }
}
