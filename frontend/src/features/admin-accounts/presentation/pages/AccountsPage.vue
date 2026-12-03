<template>
  <AppLayout>
    <AccountsTableView />
    <AccountsDialogsHost
      :dialogs="dialogs"
      :bulk-actions="bulkActions"
      :row-actions="rowActions"
      :table-view-context="tableViewContext"
      :inspected-account="inspectedAccount"
      :selected-ids="selIds"
      :proxies="proxies"
      :groups="groups"
      @accounts-created="handleAccountsCreated"
      @sync-completed="handleSyncCompleted"
    />
    <ErrorPassthroughRulesModal
      v-if="dialogs.showErrorPassthrough.value"
      :show="dialogs.showErrorPassthrough.value"
      @close="dialogs.showErrorPassthrough.value = false"
    />
    <TLSFingerprintProfilesModal
      v-if="dialogs.showTLSFingerprintProfiles.value"
      :show="dialogs.showTLSFingerprintProfiles.value"
      @close="handleTLSFingerprintProfilesClosed"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, onUnmounted, reactive, ref, toRaw, watch } from 'vue'
import { useIntervalFn } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/core/stores/appStore'
import { useAuthStore } from '@/features/auth'
import * as accountQueries from '@/features/admin-accounts/data/datasources/adminAccountQueries'
import { getAllWithCount as getAllProxies } from '@/features/admin-proxies/data/datasources/adminProxiesDatasource'
import { getAll as getAllGroups } from '@/features/admin-groups/data/datasources/adminGroupQueries'
import { useTableLoader } from '@/common/composables/useTableLoader'
import { useSwipeSelect, type SwipeSelectVirtualContext } from '@/common/composables/useSwipeSelect'
import { useTableSelection } from '@/common/composables/useTableSelection'
import { loadInitialAccountFilterState, saveAccountFilterState } from '../accountFilterState'
import {
  ACCOUNT_SORT_STORAGE_KEY,
  loadInitialAccountSortState,
  type AccountSortOrder,
  type AccountSortState
} from '@/features/admin-accounts/presentation/accountSortState'
import AppLayout from '@/common/widgets/layout/AppLayout.vue'
import type DataTable from '@/common/widgets/data/DataTable.vue'
import AccountsTableView from '@/features/admin-accounts/presentation/widgets/AccountsTableView.vue'
import AccountsDialogsHost from '@/features/admin-accounts/presentation/widgets/AccountsDialogsHost.vue'
import { useAccountsDialogs } from '@/features/admin-accounts/presentation/composables/useAccountsDialogs'
import { useAccountsAutoRefresh } from '@/features/admin-accounts/presentation/composables/useAccountsAutoRefresh'
import { useAccountsBulkActions } from '@/features/admin-accounts/presentation/composables/useAccountsBulkActions'
import { useAccountsRowActions } from '@/features/admin-accounts/presentation/composables/useAccountsRowActions'
import { useAccountToolbarMenus } from '@/features/admin-accounts/presentation/composables/useAccountToolbarMenus'
import { useAccountsUpstreamBilling } from '@/features/admin-accounts/presentation/composables/useAccountsUpstreamBilling'
import { useAccountTablePresentation } from '@/features/admin-accounts/presentation/composables/useAccountTablePresentation'
import { useAccountColumnPreferences } from '@/features/admin-accounts/presentation/composables/useAccountColumnPreferences'
import { useAccountTodayStats } from '@/features/admin-accounts/presentation/composables/useAccountTodayStats'
import { useAccountStatusSummary } from '@/features/admin-accounts/presentation/composables/useAccountStatusSummary'
import { useAccountsOpenAIUsagePush, type OpenAIUsageLiveTransport } from '@/features/admin-accounts/presentation/composables/useAccountsOpenAIUsagePush'
import { provideAccountTableViewContext, type AccountTableViewContext } from '@/features/admin-accounts/presentation/accountTableViewContext'
import { buildAccountQueryFiltersFromState } from '@/features/admin-accounts/presentation/accountListTransforms'
import type { Account, AdminGroup, Proxy as AccountProxy } from '@/types'
import type { OpenAIQuotaUsage } from '@/features/admin-accounts/data/dtos/openAIQuotaDtos'

// Cross-feature settings modals kept on the page owner and split into async chunks.
const ErrorPassthroughRulesModal = defineAsyncComponent(() => import('@/features/admin-settings/presentation/widgets/ErrorPassthroughRulesDialog.vue'))
const TLSFingerprintProfilesModal = defineAsyncComponent(() => import('@/features/admin-settings/presentation/widgets/TLSFingerprintProfilesDialog.vue'))

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()

const proxies = ref<AccountProxy[]>([])
const groups = ref<AdminGroup[]>([])
const accountTableRef = ref<HTMLElement | null>(null)
const dataTableRef = ref<InstanceType<typeof DataTable> | null>(null)

const dialogs = useAccountsDialogs()
const sortState = reactive<AccountSortState>(loadInitialAccountSortState())

const columnPrefs = useAccountColumnPreferences({
  getParams: () => params as Record<string, unknown>,
  refreshTodayStats: () => refreshTodayStatsBatch(),
  reloadAccounts: () => load()
})
if (typeof window !== 'undefined') {
  columnPrefs.loadSavedColumns()
}

const {
  items: accounts,
  loading,
  params,
  pagination,
  load: baseLoad,
  reload: baseReload,
  debouncedReload: baseDebouncedReload,
  handlePageChange: baseHandlePageChange,
  handlePageSizeChange: baseHandlePageSizeChange
} = useTableLoader<Account, any>({
  fetchFn: accountQueries.list,
  initialParams: {
    ...loadInitialAccountFilterState(),
    type: '',
    oauth_quota: '',
    plan_type: '',
    excel_bps: '',
    privacy_mode: '',
    group: '',
    search: '',
    include_scheduler_score: columnPrefs.shouldIncludeSchedulerScore() ? '1' : '0',
    include_hourly_usage: columnPrefs.shouldIncludeHourlyUsage() ? '1' : '0',
    sort_by: sortState.sort_by,
    sort_order: sortState.sort_order
  }
})

const { statusSummary, statusSummaryLoading, refreshStatusSummary } = useAccountStatusSummary({
  getParams: () => params as Record<string, unknown>
})

const {
  todayStatsByAccountId,
  todayStatsLoading,
  todayStatsError,
  pendingTodayStatsRefresh,
  refreshTodayStatsBatch
} = useAccountTodayStats({
  getAccounts: () => accounts.value,
  shouldSkip: () => columnPrefs.hiddenColumns.has('today_stats') && columnPrefs.hiddenColumns.has('usage')
})

const upstreamBilling = useAccountsUpstreamBilling({
  currentAdminID: () => authStore.user?.id ?? null,
  getAccounts: () => accounts.value,
  setAccounts: nextAccounts => { accounts.value = nextAccounts },
  getSelectedAccountIDs: () => selIds.value,
  getPagination: () => pagination,
  getParams: () => params as Record<string, unknown>,
  getSortState: () => sortState,
  isLoading: () => loading.value,
  isAnyModalOpen: () => dialogs.isAnyModalOpen.value,
  isActionMenuOpen: () => dialogs.menu.show,
  isToolsDropdownOpen: () => toolbarMenus.showAccountToolsDropdown.value || toolbarMenus.showViewSettingsPopover.value,
  isAutoRefreshDropdownOpen: () => autoRefresh.showAutoRefreshDropdown.value,
  syncAccountListDerivedParams: () => columnPrefs.syncAccountListDerivedParams(),
  loadAccounts: options => load(options),
  syncAccountRefs: account => dialogs.syncAccountRefs(account),
  patchAccountInList: account => rowActions.patchAccountInList(account),
  showError: message => appStore.showError(message),
  showSuccess: message => appStore.showSuccess(message),
  showProgress: message => appStore.showToast('info', message),
  hideProgress: toastID => appStore.hideToast(toastID),
  clearSelection: () => bulkActions.clearSelection(),
  confirmAction: options => dialogs.openActionConfirm({ ...options, cancelText: t('common.cancel') })
})

const liveOpenAIQuotaResults = reactive(new Map<number, OpenAIQuotaUsage>())
const liveOpenAIQuotaTransports = reactive(new Map<number, OpenAIUsageLiveTransport>())

useAccountsOpenAIUsagePush({
  getAccounts: () => accounts.value,
  onQuota: (accountID, quota) => {
    liveOpenAIQuotaResults.set(accountID, quota)
    upstreamBilling.upstreamBillingNow.value = Date.now()
  },
  onTransport: (accountID, transport) => {
    liveOpenAIQuotaTransports.set(accountID, transport)
  },
  onStopped: (accountID) => {
    liveOpenAIQuotaResults.delete(accountID)
    liveOpenAIQuotaTransports.delete(accountID)
  }
})

// Ordering invariant: registerQuotaHydrationWatch(accounts) must precede useTableSelection<Account>.
upstreamBilling.registerQuotaHydrationWatch(accounts)

const {
  selectedSet,
  selectedIds: selIds,
  allVisibleSelected,
  isSelected,
  setSelectedIds,
  select,
  deselect,
  toggle: toggleSel,
  clear: clearSelectedIds,
  removeMany: removeSelectedAccounts,
  toggleVisible,
  selectVisible: selectCurrentPage,
  batchUpdate
} = useTableSelection<Account>({
  rows: accounts,
  getId: (account) => account.id
})

const swipeVirtualContext: SwipeSelectVirtualContext = {
  getVirtualizer: () => dataTableRef.value?.virtualizer ?? null,
  getSortedData: () => dataTableRef.value?.sortedData ?? accounts.value,
  getRowId: (row: any) => row.id
}
useSwipeSelect(accountTableRef, { isSelected, select, deselect, batchUpdate }, swipeVirtualContext)

const autoRefresh = useAccountsAutoRefresh({
  accounts,
  pagination,
  params: params as Record<string, unknown>,
  isLoading: () => loading.value,
  isAnyModalOpen: () => dialogs.isAnyModalOpen.value,
  isMenuOrPopoverOpen: () =>
    dialogs.menu.show ||
    toolbarMenus.showAccountToolsDropdown.value ||
    toolbarMenus.showViewSettingsPopover.value ||
    autoRefresh.showAutoRefreshDropdown.value,
  syncAccountListDerivedParams: () => columnPrefs.syncAccountListDerivedParams(),
  syncAccountRefs: account => dialogs.syncAccountRefs(account),
  refreshTodayStatsBatch: () => refreshTodayStatsBatch(),
  onUpstreamBillingNowUpdated: now => { upstreamBilling.upstreamBillingNow.value = now },
  onResetUpstreamBillingRateETag: () => { upstreamBilling.upstreamBillingRateETag.value = null },
  onAfterIncrementalRefresh: () => { void refreshStatusSummary() },
  loadAccounts: () => load()
})

const isFirstLoad = ref(true)
type AccountLoadOptions = { refreshTodayStats?: boolean }

const load = async (options: AccountLoadOptions = {}) => {
  const requestParams = params as any
  columnPrefs.syncAccountListDerivedParams()
  autoRefresh.hasPendingListSync.value = false
  autoRefresh.resetAutoRefreshCache()
  pendingTodayStatsRefresh.value = false
  if (isFirstLoad.value) requestParams.lite = '1'
  await baseLoad()
  if (isFirstLoad.value) {
    isFirstLoad.value = false
    delete requestParams.lite
  }
  if (options.refreshTodayStats !== false) await refreshTodayStatsBatch()
}

const reload = async () => {
  columnPrefs.syncAccountListDerivedParams()
  autoRefresh.hasPendingListSync.value = false
  autoRefresh.resetAutoRefreshCache()
  pendingTodayStatsRefresh.value = false
  await baseReload()
  await refreshTodayStatsBatch()
}

const {
  pause: pauseUpstreamBillingRateRefresh,
  resume: resumeUpstreamBillingRateRefresh
} = useIntervalFn(
  () => { void upstreamBilling.refreshUpstreamBillingRates() },
  5 * 60_000,
  { immediate: false }
)

const buildAccountQueryFilters = () => buildAccountQueryFiltersFromState(toRaw(params), sortState)

const bulkActions = useAccountsBulkActions({
  accounts,
  params: params as Record<string, unknown>,
  pagination,
  selIds,
  selectedSet,
  isSelected,
  setSelectedIds,
  clearSelectedIds,
  selectCurrentPage,
  showBulkEdit: dialogs.showBulkEdit,
  bulkEditTarget: dialogs.bulkEditTarget,
  showImportData: dialogs.showImportData,
  showExportDataDialog: dialogs.showExportDataDialog,
  includeProxyOnExport: dialogs.includeProxyOnExport,
  openActionConfirm: dialogs.openActionConfirm,
  invalidateUpstreamQuotaState: upstreamBilling.invalidateUpstreamQuotaState,
  buildAccountQueryFilters,
  loadAccounts: () => load(),
  reloadAccounts: () => reload(),
  onStatusSummaryInvalidated: () => { void refreshStatusSummary() },
  showError: message => appStore.showError(message),
  showSuccess: message => appStore.showSuccess(message),
  showWarning: message => appStore.showWarning(message),
  t
})

const toolbarMenus = useAccountToolbarMenus({
  showAutoRefreshDropdown: autoRefresh.showAutoRefreshDropdown,
  autoRefreshDropdownRef: autoRefresh.autoRefreshDropdownRef,
  closeActionMenu: () => { dialogs.menu.show = false },
  onOpenSyncFromCrs: () => { dialogs.showSync.value = true },
  onOpenImportData: () => { dialogs.showImportData.value = true },
  onOpenExportData: () => bulkActions.openExportDataDialog(),
  onOpenErrorPassthrough: () => { dialogs.showErrorPassthrough.value = true },
  onOpenTLSFingerprintProfiles: () => { dialogs.showTLSFingerprintProfiles.value = true },
  onOpenBulkEditFiltered: () => bulkActions.openBulkEditFiltered()
})

const rowActions = useAccountsRowActions({
  accounts,
  pagination,
  hasPendingListSync: autoRefresh.hasPendingListSync,
  edAcc: dialogs.edAcc,
  showEdit: dialogs.showEdit,
  tempUnschedAcc: dialogs.tempUnschedAcc,
  showTempUnsched: dialogs.showTempUnsched,
  deletingAcc: dialogs.deletingAcc,
  showDeleteDialog: dialogs.showDeleteDialog,
  creatingShadowAcc: dialogs.creatingShadowAcc,
  showCreateShadowDialog: dialogs.showCreateShadowDialog,
  reAuthAcc: dialogs.reAuthAcc,
  showReAuth: dialogs.showReAuth,
  testingAcc: dialogs.testingAcc,
  showTest: dialogs.showTest,
  statsAcc: dialogs.statsAcc,
  showStats: dialogs.showStats,
  scheduleAcc: dialogs.scheduleAcc,
  showSchedulePanel: dialogs.showSchedulePanel,
  scheduleModelOptions: dialogs.scheduleModelOptions,
  inspectedAccountId: dialogs.inspectedAccountId,
  menu: dialogs.menu,
  removeSelectedAccounts,
  updateSchedulableInList: bulkActions.updateSchedulableInList,
  syncAccountRefs: dialogs.syncAccountRefs,
  invalidateUpstreamQuotaState: upstreamBilling.invalidateUpstreamQuotaState,
  enterAutoRefreshSilentWindow: autoRefresh.enterAutoRefreshSilentWindow,
  buildAccountQueryFilters,
  reloadAccounts: () => reload(),
  onStatusSummaryInvalidated: () => { void refreshStatusSummary() },
  showError: message => appStore.showError(message),
  showSuccess: message => appStore.showSuccess(message),
  showWarning: message => appStore.showWarning(message),
  t
})

const presentation = useAccountTablePresentation(columnPrefs.hiddenColumns)

const inspectedAccount = computed<Account | null>(() => {
  if (dialogs.inspectedAccountId.value == null) return null
  return accounts.value.find(account => account.id === dialogs.inspectedAccountId.value) ?? null
})

const prepareListReload = () => {
  columnPrefs.syncAccountListDerivedParams()
  autoRefresh.hasPendingListSync.value = false
  autoRefresh.resetAutoRefreshCache()
  pendingTodayStatsRefresh.value = true
}

const debouncedReload = () => {
  saveAccountFilterState({ platform: params.platform, status: params.status })
  bulkActions.clearSelection()
  prepareListReload()
  baseDebouncedReload()
  void refreshStatusSummary()
}

const resetAllFilters = () => { saveAccountFilterState({ platform: '', status: '' }) }

const selectStatusFromSummary = (status: string) => {
  if (params.status === status) return
  params.status = status
  saveAccountFilterState({ platform: params.platform, status: params.status })
  bulkActions.clearSelection()
  prepareListReload()
  void reload()
}

const handlePageChange = (page: number) => { prepareListReload(); baseHandlePageChange(page) }
const handlePageSizeChange = (size: number) => { prepareListReload(); baseHandlePageSizeChange(size) }

const handleSort = (key: string, order: AccountSortOrder) => {
  sortState.sort_by = key
  sortState.sort_order = order
  const requestParams = params as any
  requestParams.sort_by = key
  requestParams.sort_order = order
  pagination.page = 1
  prepareListReload()
  void load()
}

watch(loading, (isLoading, wasLoading) => {
  if (wasLoading && !isLoading) {
    upstreamBilling.upstreamBillingNow.value = Date.now()
  }
  if (wasLoading && !isLoading && pendingTodayStatsRefresh.value) {
    pendingTodayStatsRefresh.value = false
    refreshTodayStatsBatch().catch((error) => {
      console.error('Failed to refresh account today stats after table load:', error)
    })
  }
})

const loadUpstreamBillingProbeGlobalState = async () => {
  try {
    const settings = await accountQueries.getUpstreamBillingProbeSettings()
    upstreamBilling.upstreamBillingProbeGloballyEnabled.value = settings.enabled
  } catch (error) {
    console.error('Failed to load upstream billing probe settings:', error)
  }
}

const handleManualRefresh = async () => {
  await Promise.all([load(), loadUpstreamBillingProbeGlobalState(), refreshStatusSummary()])
  autoRefresh.usageManualRefreshToken.value += 1
}

const handleSyncCompleted = () => {
  upstreamBilling.invalidateUpstreamQuotaState()
  dialogs.showSync.value = false
  void reload()
  void refreshStatusSummary()
}

const handleTLSFingerprintProfilesClosed = () => {
  upstreamBilling.invalidateUpstreamQuotaState()
  dialogs.showTLSFingerprintProfiles.value = false
}

const toggleSelectAllVisible = (event: Event) => {
  const target = event.target as HTMLInputElement
  toggleVisible(target.checked)
}

const tableViewContext: AccountTableViewContext = {
  filters: { params, groups, debouncedReload, resetAllFilters, statusSummary, statusSummaryLoading, selectStatusFromSummary },
  toolbar: {
    loading,
    handleManualRefresh,
    openCreate: () => { dialogs.showCreate.value = true },
    autoRefreshDropdownRef: autoRefresh.autoRefreshDropdownRef,
    showAutoRefreshDropdown: autoRefresh.showAutoRefreshDropdown,
    autoRefreshEnabled: autoRefresh.autoRefreshEnabled,
    autoRefreshCountdown: autoRefresh.autoRefreshCountdown,
    autoRefreshIntervals: autoRefresh.autoRefreshIntervals,
    autoRefreshIntervalSeconds: autoRefresh.autoRefreshIntervalSeconds,
    autoRefreshIntervalLabel: presentation.autoRefreshIntervalLabel,
    setAutoRefreshEnabled: autoRefresh.setAutoRefreshEnabled,
    setAutoRefreshInterval: autoRefresh.setAutoRefreshInterval,
    toggleableColumns: presentation.toggleableColumns,
    hasPendingListSync: autoRefresh.hasPendingListSync,
    syncPendingListChanges: autoRefresh.syncPendingListChanges,
    ...columnPrefs,
    ...toolbarMenus
  },
  selection: {
    selIds,
    selectingAllResults: bulkActions.selectingAllResults,
    allResultsSelected: bulkActions.allResultsSelected,
    allVisibleSelected,
    toggleSelectAllVisible,
    isSelected,
    toggleSel,
    clearSelection: bulkActions.clearSelection,
    selectPage: bulkActions.selectPage,
    handleSelectAllResults: bulkActions.handleSelectAllResults
  },
  bulk: { ...upstreamBilling, ...bulkActions },
  table: {
    accountTableRef,
    dataTableRef,
    cols: presentation.cols,
    accounts,
    accountSortStorageKey: ACCOUNT_SORT_STORAGE_KEY,
    rowDensity: columnPrefs.rowDensity,
    estimateRowHeight: columnPrefs.estimateRowHeight,
    handleSort,
    pagination,
    handlePageChange,
    handlePageSizeChange,
    inspectedAccountId: dialogs.inspectedAccountId,
    openInspector: dialogs.openInspector
  },
  presentation,
  upstream: {
    todayStatsByAccountId,
    todayStatsLoading,
    todayStatsError,
    usageManualRefreshToken: autoRefresh.usageManualRefreshToken,
    liveOpenAIQuotaResults,
    liveOpenAIQuotaTransports,
    ...upstreamBilling
  },
  rowActions
}

provideAccountTableViewContext(tableViewContext)

let proxyRequest = 0
let appliedProxyRequest = 0
async function loadProxies() {
  const seq = ++proxyRequest
  try {
    const options = await getAllProxies()
    if (seq > appliedProxyRequest) {
      appliedProxyRequest = seq
      proxies.value = options
    }
  } catch (error) {
    console.error('Failed to load proxies:', error)
  }
}

watch([dialogs.showCreate, dialogs.showEdit, dialogs.showBulkEdit], (current, previous) => {
  if (current.some((open, i) => open && !previous[i])) void loadProxies()
})

function handleAccountsCreated() {
  void reload()
  void refreshStatusSummary()
  if (dialogs.showCreate.value) void loadProxies()
}

onMounted(async () => {
  void load()
  void refreshStatusSummary()
  void loadUpstreamBillingProbeGlobalState()
  resumeUpstreamBillingRateRefresh()
  const [, g] = await Promise.allSettled([loadProxies(), getAllGroups()])
  if (g.status === 'fulfilled') groups.value = g.value
  else console.error('Failed to load groups:', g.reason)
  toolbarMenus.attachToolbarListeners()
  autoRefresh.initAutoRefreshOnMount()
})

onUnmounted(() => {
  upstreamBilling.disposeUpstreamBilling()
  pauseUpstreamBillingRateRefresh()
  autoRefresh.pauseAutoRefresh()
  toolbarMenus.detachToolbarListeners()
})
</script>
