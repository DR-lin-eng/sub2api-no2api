import { ref, type Ref } from 'vue'
import * as accountQueries from '@/features/admin-accounts/data/datasources/adminAccountQueries'
import * as accountActions from '@/features/admin-accounts/data/datasources/adminAccountActions'
import { accountMatchesFilters } from '@/features/admin-accounts/presentation/composables/accountSelection'
import { mergeRuntimeFields } from '@/features/admin-accounts/presentation/accountListTransforms'
import type { SelectOption } from '@/common/widgets/forms/Select.vue'
import type { ClaudeModel } from '@/features/admin-accounts/data/dtos/adminAccountDtos'
import type { Account } from '@/types'

export interface UseAccountsRowActionsOptions {
  accounts: Ref<Account[]>
  pagination: { page: number; page_size: number; total: number; pages: number }
  hasPendingListSync: Ref<boolean>
  edAcc: Ref<Account | null>
  showEdit: Ref<boolean>
  tempUnschedAcc: Ref<Account | null>
  showTempUnsched: Ref<boolean>
  deletingAcc: Ref<Account | null>
  showDeleteDialog: Ref<boolean>
  creatingShadowAcc: Ref<Account | null>
  showCreateShadowDialog: Ref<boolean>
  reAuthAcc: Ref<Account | null>
  showReAuth: Ref<boolean>
  testingAcc: Ref<Account | null>
  showTest: Ref<boolean>
  statsAcc: Ref<Account | null>
  showStats: Ref<boolean>
  scheduleAcc: Ref<Account | null>
  showSchedulePanel: Ref<boolean>
  scheduleModelOptions: Ref<SelectOption[]>
  inspectedAccountId: Ref<number | null>
  menu: { show: boolean; acc: Account | null; anchorRect: DOMRect | null }
  removeSelectedAccounts: (ids: number[]) => void
  updateSchedulableInList: (ids: number[], schedulable: boolean) => void
  syncAccountRefs: (account: Account) => void
  invalidateUpstreamQuotaState: (accountId?: number) => void
  enterAutoRefreshSilentWindow: () => void
  buildAccountQueryFilters: () => ReturnType<typeof import('@/features/admin-accounts/presentation/accountListTransforms').buildAccountQueryFiltersFromState>
  reloadAccounts: () => Promise<void>
  onStatusSummaryInvalidated?: () => void
  showError: (message: string) => void
  showSuccess: (message: string) => void
  showWarning: (message: string) => void
  t: (key: string, params?: Record<string, unknown>) => string
}

const privacyResultMessageKey = (account: Account): { type: 'success' | 'error'; key: string } => {
  const mode = typeof account.extra?.privacy_mode === 'string' ? account.extra.privacy_mode : ''
  if (account.platform === 'openai') {
    switch (mode) {
      case 'training_off':
        return { type: 'success', key: 'admin.accounts.privacyTrainingOff' }
      case 'training_set_cf_blocked':
        return { type: 'error', key: 'admin.accounts.privacyCfBlocked' }
      default:
        return { type: 'error', key: 'admin.accounts.privacyFailed' }
    }
  }
  if (account.platform === 'antigravity') {
    if (mode === 'privacy_set') {
      return { type: 'success', key: 'admin.accounts.privacyAntigravitySet' }
    }
    return { type: 'error', key: 'admin.accounts.privacyAntigravityFailed' }
  }
  return { type: 'error', key: 'admin.accounts.privacyFailed' }
}

export function useAccountsRowActions(options: UseAccountsRowActionsOptions) {
  const { t } = options
  const togglingSchedulable = ref<number | null>(null)
  const deletingAccount = ref(false)
  const syncingCPAAccountIDs = new Set<number>()
  const duplicatingAccountIDs = new Set<number>()
  const recentTokenRefreshes = new Map<number, number>()
  let editRequestSeq = 0

  const syncPaginationAfterLocalRemoval = () => {
    const nextTotal = Math.max(0, options.pagination.total - 1)
    options.pagination.total = nextTotal
    options.pagination.pages = nextTotal > 0 ? Math.ceil(nextTotal / options.pagination.page_size) : 0

    const maxPage = Math.max(1, options.pagination.pages || 1)
    if (options.pagination.page > maxPage) {
      options.pagination.page = maxPage
    }
    options.hasPendingListSync.value = nextTotal > 0
  }

  const patchAccountInList = (updatedAccount: Account) => {
    const index = options.accounts.value.findIndex(account => account.id === updatedAccount.id)
    if (index === -1) return
    const mergedAccount = mergeRuntimeFields(options.accounts.value[index], updatedAccount)
    if (!accountMatchesFilters(mergedAccount, options.buildAccountQueryFilters())) {
      options.accounts.value = options.accounts.value.filter(account => account.id !== mergedAccount.id)
      syncPaginationAfterLocalRemoval()
      options.removeSelectedAccounts([mergedAccount.id])
      if (options.menu.acc?.id === mergedAccount.id) {
        options.menu.show = false
        options.menu.acc = null
      }
      if (options.inspectedAccountId.value === mergedAccount.id) {
        options.inspectedAccountId.value = null
      }
      return
    }
    const nextAccounts = [...options.accounts.value]
    nextAccounts[index] = mergedAccount
    options.accounts.value = nextAccounts
    options.syncAccountRefs(mergedAccount)
  }

  const handleAccountUpdated = (updatedAccount: Account) => {
    options.invalidateUpstreamQuotaState(updatedAccount.id)
    patchAccountInList(updatedAccount)
    options.enterAutoRefreshSilentWindow()
    options.onStatusSummaryInvalidated?.()
  }

  const handleAccountError = ({ id, message }: { id: number; message: string }) => {
    const owner = options.accounts.value.find(item => item.id === id)
    if (owner) handleAccountUpdated({ ...owner, status: 'error', schedulable: false, error_message: message })
  }

  const handleEdit = async (account: Account) => {
    const reqSeq = ++editRequestSeq
    try {
      const detailed = await accountQueries.getById(account.id)
      if (reqSeq !== editRequestSeq) return
      const resolved = detailed ? mergeRuntimeFields(account, detailed) : account
      if (detailed) {
        const index = options.accounts.value.findIndex(item => item.id === resolved.id)
        if (index !== -1) {
          const nextAccounts = [...options.accounts.value]
          nextAccounts[index] = resolved
          options.accounts.value = nextAccounts
        }
      }
      options.edAcc.value = resolved
      options.showEdit.value = true
    } catch (error: any) {
      if (reqSeq !== editRequestSeq) return
      console.error('Failed to load account details for edit:', error)
      if (account.credentials != null) {
        options.edAcc.value = account
        options.showEdit.value = true
        return
      }
      options.showError(error?.response?.data?.message || error?.message || t('admin.accounts.failedToLoad'))
    }
  }

  const openMenu = (account: Account, event: MouseEvent) => {
    options.menu.acc = account
    const target = event.currentTarget as HTMLElement | null
    options.menu.anchorRect = target?.getBoundingClientRect() ?? new DOMRect(event.clientX, event.clientY, 0, 0)
    options.menu.show = true
  }

  const handleTest = (account: Account) => {
    options.testingAcc.value = account
    options.showTest.value = true
  }

  const handleSyncCPA = async (account: Account) => {
    if (syncingCPAAccountIDs.has(account.id)) return
    syncingCPAAccountIDs.add(account.id)
    try {
      const capacity = await accountActions.syncCPACapacity(account.id)
      patchAccountInList({ ...account, cpa_capacity: capacity })
      options.showSuccess(t('admin.accounts.syncCPASuccess', {
        enabled: capacity.enabled_credentials,
        abnormal: capacity.abnormal_credentials,
        capacity: capacity.capacity_credentials ?? capacity.available_credentials
      }))
    } catch (error: any) {
      options.showError(error?.message || t('admin.accounts.syncCPAFailed'))
    } finally {
      syncingCPAAccountIDs.delete(account.id)
    }
  }

  const handleViewStats = (account: Account) => {
    options.statsAcc.value = account
    options.showStats.value = true
  }

  const handleSchedule = async (account: Account) => {
    options.scheduleAcc.value = account
    options.scheduleModelOptions.value = []
    options.showSchedulePanel.value = true
    try {
      const models = await accountQueries.getAvailableModels(account.id)
      options.scheduleModelOptions.value = models.map((m: ClaudeModel) => ({
        value: m.id,
        label: m.display_name || m.id
      }))
    } catch {
      options.scheduleModelOptions.value = []
    }
  }

  const handleReAuth = (account: Account) => {
    options.reAuthAcc.value = account
    options.showReAuth.value = true
  }

  const handleDuplicateAccount = async (account: Account) => {
    if (duplicatingAccountIDs.has(account.id)) return
    duplicatingAccountIDs.add(account.id)
    try {
      const duplicateAccountResult = await accountActions.duplicate(account.id)
      options.showSuccess(t('admin.accounts.duplicateSuccess', { name: duplicateAccountResult.name }))
      void options.reloadAccounts()
      options.onStatusSummaryInvalidated?.()
    } catch (error: any) {
      console.error('Failed to duplicate account:', error)
      options.showError(error?.message || t('admin.accounts.duplicateFailed'))
    } finally {
      duplicatingAccountIDs.delete(account.id)
    }
  }

  const handleRefresh = async (account: Account) => {
    const now = Date.now()
    for (const [id, started] of recentTokenRefreshes) {
      if (now - started >= 60_000) recentTokenRefreshes.delete(id)
    }
    if (recentTokenRefreshes.has(account.id)) {
      options.showWarning(t('admin.accounts.refreshTokenFrequentWarning'))
    }
    recentTokenRefreshes.set(account.id, now)
    try {
      const result = await accountActions.refreshCredentials(account.id)
      options.invalidateUpstreamQuotaState(account.id)
      patchAccountInList(result.account)
      options.enterAutoRefreshSilentWindow()
      options.onStatusSummaryInvalidated?.()
      if (result.warning) options.showWarning(result.message)
    } catch (error: any) {
      console.error('Failed to refresh credentials:', error)
      options.showError(error?.response?.data?.message || error?.message || t('admin.accounts.refreshTokenFailed'))
    }
  }

  const handleRecoverState = async (account: Account) => {
    try {
      const updated = await accountActions.recoverState(account.id)
      patchAccountInList(updated)
      options.enterAutoRefreshSilentWindow()
      options.onStatusSummaryInvalidated?.()
      options.showSuccess(t('admin.accounts.recoverStateSuccess'))
    } catch (error: any) {
      console.error('Failed to recover account state:', error)
      options.showError(error?.message || t('admin.accounts.recoverStateFailed'))
    }
  }

  const handleResetQuota = async (account: Account) => {
    try {
      const updated = await accountActions.resetAccountQuota(account.id)
      patchAccountInList(updated)
      options.enterAutoRefreshSilentWindow()
      options.onStatusSummaryInvalidated?.()
      options.showSuccess(t('common.success'))
    } catch (error: any) {
      console.error('Failed to reset quota:', error)
      options.showError(error?.response?.data?.message || error?.message || t('admin.accounts.resetQuotaFailed'))
    }
  }

  const handleSetPrivacy = async (account: Account) => {
    try {
      const updated = await accountActions.setPrivacy(account.id)
      patchAccountInList(updated)
      options.enterAutoRefreshSilentWindow()
      const result = privacyResultMessageKey(updated)
      if (result.type === 'success') {
        options.showSuccess(t(result.key))
      } else {
        options.showError(t(result.key))
      }
    } catch (error: any) {
      console.error('Failed to set privacy:', error)
      options.showError(error?.response?.data?.message || t('admin.accounts.privacyFailed'))
    }
  }

  const onRevertFallback = async (account: Account) => {
    try {
      await accountActions.revertProxyFallback(account.id)
      options.invalidateUpstreamQuotaState(account.id)
      options.showSuccess(t('admin.accounts.revertProxySuccess'))
      void options.reloadAccounts()
    } catch (error: any) {
      console.error('Failed to revert proxy fallback:', error)
      options.showError(error?.response?.data?.message || t('admin.accounts.revertProxyFailed'))
    }
  }

  const handleCreateSparkShadow = (account: Account) => {
    options.creatingShadowAcc.value = account
    options.showCreateShadowDialog.value = true
  }

  const confirmCreateSparkShadow = async () => {
    const account = options.creatingShadowAcc.value
    if (!account) return
    try {
      await accountActions.createSparkShadow(account.id, { name: `${account.name} (Spark)` })
      options.showCreateShadowDialog.value = false
      options.creatingShadowAcc.value = null
      options.showSuccess(t('admin.accounts.createSparkShadowSuccess'))
      void options.reloadAccounts()
      options.onStatusSummaryInvalidated?.()
    } catch (error: any) {
      console.error('Failed to create spark shadow:', error)
      options.showError(error?.response?.data?.message || t('admin.accounts.createSparkShadowFailed'))
    }
  }

  const handleDelete = (account: Account) => {
    options.deletingAcc.value = account
    options.showDeleteDialog.value = true
  }

  const confirmDelete = async () => {
    if (!options.deletingAcc.value || deletingAccount.value) return
    const accountID = options.deletingAcc.value.id
    deletingAccount.value = true
    try {
      await accountActions.deleteAccount(accountID)
      options.invalidateUpstreamQuotaState(accountID)
      if (options.inspectedAccountId.value === accountID) {
        options.inspectedAccountId.value = null
      }
      options.showDeleteDialog.value = false
      options.deletingAcc.value = null
      void options.reloadAccounts()
      options.onStatusSummaryInvalidated?.()
    } catch (error: any) {
      console.error('Failed to delete account:', error)
      options.showError(error?.response?.data?.message || error?.message || t('admin.accounts.deleteFailed'))
    } finally {
      deletingAccount.value = false
    }
  }

  const handleToggleSchedulable = async (account: Account) => {
    const nextSchedulable = !account.schedulable
    togglingSchedulable.value = account.id
    try {
      const updated = await accountActions.setSchedulable(account.id, nextSchedulable)
      options.updateSchedulableInList([account.id], updated?.schedulable ?? nextSchedulable)
      options.enterAutoRefreshSilentWindow()
      options.onStatusSummaryInvalidated?.()
    } catch (error) {
      console.error('Failed to toggle schedulable:', error)
      options.showError(t('admin.accounts.failedToToggleSchedulable'))
    } finally {
      togglingSchedulable.value = null
    }
  }

  const handleShowTempUnsched = (account: Account) => {
    options.tempUnschedAcc.value = account
    options.showTempUnsched.value = true
  }

  const handleTempUnschedReset = async (updated: Account) => {
    options.showTempUnsched.value = false
    options.tempUnschedAcc.value = null
    patchAccountInList(updated)
    options.enterAutoRefreshSilentWindow()
    options.onStatusSummaryInvalidated?.()
  }

  return {
    togglingSchedulable,
    deletingAccount,
    patchAccountInList,
    handleAccountUpdated,
    handleAccountError,
    handleEdit,
    openMenu,
    handleTest,
    handleSyncCPA,
    handleViewStats,
    handleSchedule,
    handleReAuth,
    handleDuplicateAccount,
    handleRefresh,
    handleRecoverState,
    handleResetQuota,
    handleSetPrivacy,
    onRevertFallback,
    handleCreateSparkShadow,
    confirmCreateSparkShadow,
    handleDelete,
    confirmDelete,
    handleToggleSchedulable,
    handleShowTempUnsched,
    handleTempUnschedReset
  }
}
