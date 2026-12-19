import { inject, provide, type CSSProperties, type ComputedRef, type InjectionKey, type Ref } from 'vue'
import type DataTable from '@/common/widgets/data/DataTable.vue'
import type { Column } from '@/common/types/uiTypes'
import type {
  Account,
  AccountSchedulerGroupScore,
  AdminGroup,
  Proxy as AccountProxy,
  UpstreamQuotaQueryResult,
  WindowStats
} from '@/types'
import type { AccountStatusSummary } from '@/features/admin-accounts/data/datasources/adminAccountQueries'
import type { OpenAIQuotaRefreshResult, OpenAIQuotaUsage } from '@/features/admin-accounts/data/dtos/openAIQuotaDtos'
import type { OpenAIUsageLiveTransport } from '@/features/admin-accounts/presentation/composables/useAccountsOpenAIUsagePush'
import type { AccountTableDensity, AccountViewPreset } from '@/features/admin-accounts/presentation/composables/useAccountColumnPreferences'

type UpstreamFeedback = 'success' | 'error'

export interface AccountTableParams extends Record<string, unknown> {
  search: string
  platform: string
  status: string
  type: string
  oauth_quota: string
  plan_type: string
  excel_bps: '' | 'enabled' | 'disabled'
  privacy_mode: string
  group: string
}

export interface AccountTablePagination {
  page: number
  page_size: number
  total: number
}

export interface AccountToolsDropdownPosition {
  top: number | null
  bottom: number | null
  left: number
  width: number
  maxHeight: number
}

export interface AccountTableViewContext {
  filters: {
    params: AccountTableParams
    groups: Ref<AdminGroup[]>
    debouncedReload: () => void
    resetAllFilters: () => void
    statusSummary: Ref<AccountStatusSummary | null>
    statusSummaryLoading: Ref<boolean>
    selectStatusFromSummary: (status: string) => void
  }
  toolbar: {
    loading: Ref<boolean>
    handleManualRefresh: () => Promise<void>
    openCreate: () => void
    autoRefreshDropdownRef: Ref<HTMLElement | null>
    showAutoRefreshDropdown: Ref<boolean>
    autoRefreshEnabled: Ref<boolean>
    autoRefreshCountdown: Ref<number>
    autoRefreshIntervals: readonly [5, 10, 15, 30]
    autoRefreshIntervalSeconds: Ref<5 | 10 | 15 | 30>
    autoRefreshIntervalLabel: (seconds: number) => string
    setAutoRefreshEnabled: (enabled: boolean) => void
    setAutoRefreshInterval: (seconds: 5 | 10 | 15 | 30) => void
    viewSettingsDropdownRef: Ref<HTMLElement | null>
    showViewSettingsPopover: Ref<boolean>
    toggleViewSettingsPopover: () => void
    toggleableColumns: ComputedRef<Column[]>
    toggleColumn: (key: string) => void
    isColumnVisible: (key: string) => boolean
    activeViewPreset: ComputedRef<AccountViewPreset>
    applyViewPreset: (preset: Exclude<AccountViewPreset, 'custom'>) => void
    rowDensity: Ref<AccountTableDensity>
    setRowDensity: (density: AccountTableDensity) => void
    resetColumnPreferences: () => void
    accountToolsDropdownRef: Ref<HTMLElement | null>
    accountToolsTriggerRef: Ref<HTMLElement | null>
    showAccountToolsDropdown: Ref<boolean>
    accountToolsDropdownStyle: ComputedRef<CSSProperties>
    accountToolsDropdownPosition: AccountToolsDropdownPosition
    toggleAccountToolsDropdown: () => void
    openSyncFromCrs: () => void
    openImportData: () => void
    openExportDataDialogFromMenu: () => void
    openErrorPassthrough: () => void
    openTLSFingerprintProfiles: () => void
    openBulkEditFilteredFromMenu: () => Promise<void>
    hasPendingListSync: Ref<boolean>
    syncPendingListChanges: () => Promise<void>
  }
  selection: {
    selIds: ComputedRef<number[]>
    selectingAllResults: Ref<boolean>
    allResultsSelected: ComputedRef<boolean>
    allVisibleSelected: ComputedRef<boolean>
    toggleSelectAllVisible: (event: Event) => void
    isSelected: (accountID: number) => boolean
    toggleSel: (accountID: number) => void
    clearSelection: () => void
    selectPage: () => void
    handleSelectAllResults: () => Promise<void>
  }
  bulk: {
    bulkQueryingUpstreamQuota: Ref<boolean>
    bulkQueryingOpenAIQuota: Ref<boolean>
    bulkResettingOpenAIQuota: Ref<boolean>
    syncingUpstreamModels: Ref<boolean>
    handleBulkDelete: () => Promise<void>
    handleBulkResetStatus: () => Promise<void>
    handleBulkRefreshToken: () => Promise<void>
    handleBulkSyncUpstreamModels: () => Promise<void>
    handleBulkQueryUpstreamQuota: () => Promise<void>
    handleBulkQueryOpenAIQuota: () => Promise<void>
    handleBulkResetOpenAIQuota: () => Promise<void>
    handleBulkProbeUpstreamBilling: () => Promise<void>
    openBulkEditSelected: () => void
    openBulkEditFiltered: () => Promise<void>
    handleBulkToggleSchedulable: (schedulable: boolean) => Promise<void>
  }
  table: {
    accountTableRef: Ref<HTMLElement | null>
    dataTableRef: Ref<InstanceType<typeof DataTable> | null>
    cols: ComputedRef<Column[]>
    accounts: Ref<Account[]>
    accountSortStorageKey: string
    rowDensity: Ref<AccountTableDensity>
    estimateRowHeight: ComputedRef<number>
    handleSort: (key: string, order: 'asc' | 'desc') => void
    pagination: AccountTablePagination
    handlePageChange: (page: number) => void
    handlePageSizeChange: (pageSize: number) => void
    inspectedAccountId: Ref<number | null>
    openInspector: (account: Account) => void
  }
  presentation: {
    accountHomepageUrl: (account: Account) => string
    accountDisplayEmail: (account: Account) => string
    getOpenAIAuthMode: (account: Account) => string | undefined
    getAccountPlanType: (account: Account) => string | undefined
    getAntigravityTierLabel: (account: Account) => string | null
    getAntigravityTierClass: (account: Account) => string
    getOpenAICompactMeta: (account: Account) => { label: string; className: string; dotClass: string } | null
    getOpenAICompactTitle: (account: Account) => string
    proxyExpiryBadge: (proxy: AccountProxy) => string
    proxyExpiryText: (proxy: AccountProxy) => string
    getSchedulerScoreRows: (account: Account) => AccountSchedulerGroupScore[]
    formatSchedulerScoreGroup: (score: AccountSchedulerGroupScore) => string
    formatSchedulerScore: (value: unknown) => string
    formatStickySchedulerScore: (score: AccountSchedulerGroupScore) => string
    formatExpiresAt: (value: number | null) => string
    isExpired: (value: number | null) => boolean
  }
  upstream: {
    todayStatsByAccountId: Ref<Record<string, WindowStats>>
    todayStatsLoading: Ref<boolean>
    todayStatsError: Ref<string | null>
    usageManualRefreshToken: Ref<number>
    bulkOpenAIQuotaResults: Map<number, OpenAIQuotaRefreshResult>
    liveOpenAIQuotaResults: Map<number, OpenAIQuotaUsage>
    liveOpenAIQuotaTransports: Map<number, OpenAIUsageLiveTransport>
    upstreamQuotaResults: Map<number, UpstreamQuotaQueryResult>
    upstreamBillingNow: Ref<number>
    upstreamBillingProbeGloballyEnabled: Ref<boolean | undefined>
    probingUpstreamBilling: Set<number>
    upstreamQuotaErrors: Map<number, string>
    queryingUpstreamQuota: Map<number, symbol>
    upstreamBillingFeedback: Map<number, UpstreamFeedback>
    upstreamQuotaFeedback: Map<number, UpstreamFeedback>
    handleProbeUpstreamBilling: (account: Account) => Promise<void>
    handleQueryUpstreamQuota: (account: Account) => Promise<boolean>
  }
  rowActions: {
    handleShowTempUnsched: (account: Account) => void
    togglingSchedulable: Ref<number | null>
    handleToggleSchedulable: (account: Account) => Promise<void>
    handleAccountError: (failure: { id: number; message: string }) => void
    handleAccountUpdated: (account: Account) => void
    onRevertFallback: (account: Account) => Promise<void>
    handleEdit: (account: Account) => void
    handleDelete: (account: Account) => void
    openMenu: (account: Account, event: MouseEvent) => void
  }
}

export const ACCOUNT_TABLE_VIEW_CONTEXT_KEY: InjectionKey<AccountTableViewContext> = Symbol(
  'AccountTableViewContext'
)

export function provideAccountTableViewContext(context: AccountTableViewContext) {
  provide(ACCOUNT_TABLE_VIEW_CONTEXT_KEY, context)
}

export function useAccountTableViewContext(): AccountTableViewContext {
  const context = inject(ACCOUNT_TABLE_VIEW_CONTEXT_KEY)
  if (!context) {
    throw new Error('useAccountTableViewContext must be called within AccountsPage')
  }
  return context
}
