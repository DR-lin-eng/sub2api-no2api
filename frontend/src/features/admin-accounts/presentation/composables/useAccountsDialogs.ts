import { computed, reactive, ref } from 'vue'
import type { SelectOption } from '@/common/widgets/forms/Select.vue'
import type { Account, AccountPlatform, AccountType } from '@/types'
import type { AccountSortOrder } from '@/features/admin-accounts/presentation/accountSortState'

export type AccountBulkEditTarget =
  | {
      mode: 'selected'
      accountIds: number[]
      selectedPlatforms: AccountPlatform[]
      selectedTypes: AccountType[]
    }
  | {
      mode: 'filtered'
      filters: {
        platform?: string
        type?: string
        status?: string
        oauth_quota?: string
        plan_type?: string
        excel_bps?: 'enabled' | 'disabled' | ''
        group?: string
        search?: string
        privacy_mode?: string
        sort_by?: string
        sort_order?: AccountSortOrder
      }
      previewCount: number
      selectedPlatforms: AccountPlatform[]
      selectedTypes: AccountType[]
    }

export interface AccountActionConfirmOptions {
  title: string
  message: string
  confirmText?: string
  cancelText?: string
  danger?: boolean
  onConfirm: () => Promise<void> | void
}

export function useAccountsDialogs() {
  const showCreate = ref(false)
  const showEdit = ref(false)
  const showSync = ref(false)
  const showImportData = ref(false)
  const showExportDataDialog = ref(false)
  const includeProxyOnExport = ref(true)
  const showBulkEdit = ref(false)
  const bulkEditTarget = ref<AccountBulkEditTarget | null>(null)
  const showTempUnsched = ref(false)
  const showDeleteDialog = ref(false)
  const showCreateShadowDialog = ref(false)
  const showReAuth = ref(false)
  const showTest = ref(false)
  const showStats = ref(false)
  const showErrorPassthrough = ref(false)
  const showTLSFingerprintProfiles = ref(false)
  const showSchedulePanel = ref(false)

  const edAcc = ref<Account | null>(null)
  const tempUnschedAcc = ref<Account | null>(null)
  const deletingAcc = ref<Account | null>(null)
  const creatingShadowAcc = ref<Account | null>(null)
  const reAuthAcc = ref<Account | null>(null)
  const testingAcc = ref<Account | null>(null)
  const statsAcc = ref<Account | null>(null)
  const scheduleAcc = ref<Account | null>(null)
  const scheduleModelOptions = ref<SelectOption[]>([])

  const menu = reactive<{ show: boolean; acc: Account | null; anchorRect: DOMRect | null }>({
    show: false,
    acc: null,
    anchorRect: null
  })

  // P3 Inspector drawer state (read-only drawer does not pause auto-refresh).
  const inspectedAccountId = ref<number | null>(null)
  const openInspector = (account: Account) => {
    inspectedAccountId.value = account.id
  }
  const closeInspector = () => {
    inspectedAccountId.value = null
  }

  // Unified confirmation modal controller replacing native window.confirm().
  const actionConfirm = reactive<{
    show: boolean
    title: string
    message: string
    confirmText?: string
    cancelText?: string
    danger: boolean
    loading: boolean
  }>({
    show: false,
    title: '',
    message: '',
    confirmText: undefined,
    cancelText: undefined,
    danger: false,
    loading: false
  })
  let pendingConfirmHandler: (() => Promise<void> | void) | null = null

  const openActionConfirm = (options: AccountActionConfirmOptions) => {
    actionConfirm.title = options.title
    actionConfirm.message = options.message
    actionConfirm.confirmText = options.confirmText
    actionConfirm.cancelText = options.cancelText
    actionConfirm.danger = options.danger ?? false
    actionConfirm.loading = false
    pendingConfirmHandler = options.onConfirm
    actionConfirm.show = true
  }

  const closeActionConfirm = () => {
    if (actionConfirm.loading) return
    actionConfirm.show = false
    pendingConfirmHandler = null
  }

  const handleActionConfirm = async () => {
    if (!pendingConfirmHandler || actionConfirm.loading) return
    const handler = pendingConfirmHandler
    actionConfirm.loading = true
    try {
      await handler()
      actionConfirm.show = false
      pendingConfirmHandler = null
    } finally {
      actionConfirm.loading = false
    }
  }

  const closeTestModal = () => {
    showTest.value = false
    testingAcc.value = null
  }
  const closeStatsModal = () => {
    showStats.value = false
    statsAcc.value = null
  }
  const closeReAuthModal = () => {
    showReAuth.value = false
    reAuthAcc.value = null
  }
  const closeSchedulePanel = () => {
    showSchedulePanel.value = false
    scheduleAcc.value = null
    scheduleModelOptions.value = []
  }
  const closeMenu = () => { menu.show = false }
  const closeCreate = () => { showCreate.value = false }
  const closeEdit = () => { showEdit.value = false }
  const closeSync = () => { showSync.value = false }
  const closeImportData = () => { showImportData.value = false }
  const closeBulkEdit = () => { showBulkEdit.value = false }
  const closeTempUnsched = () => { showTempUnsched.value = false }
  const closeDeleteDialog = () => { showDeleteDialog.value = false }
  const closeCreateShadowDialog = () => { showCreateShadowDialog.value = false }
  const closeExportDataDialog = () => { showExportDataDialog.value = false }
  const setIncludeProxyOnExport = (value: boolean) => { includeProxyOnExport.value = value }

  const isAnyModalOpen = computed(() => {
    return (
      showCreate.value ||
      showEdit.value ||
      showSync.value ||
      showImportData.value ||
      showExportDataDialog.value ||
      showBulkEdit.value ||
      showTempUnsched.value ||
      showDeleteDialog.value ||
      showCreateShadowDialog.value ||
      showReAuth.value ||
      showTest.value ||
      showStats.value ||
      showSchedulePanel.value ||
      showErrorPassthrough.value ||
      showTLSFingerprintProfiles.value ||
      actionConfirm.show
    )
  })

  const syncAccountRefs = (nextAccount: Account) => {
    if (edAcc.value?.id === nextAccount.id) edAcc.value = nextAccount
    if (reAuthAcc.value?.id === nextAccount.id) reAuthAcc.value = nextAccount
    if (tempUnschedAcc.value?.id === nextAccount.id) tempUnschedAcc.value = nextAccount
    if (deletingAcc.value?.id === nextAccount.id) deletingAcc.value = nextAccount
    if (creatingShadowAcc.value?.id === nextAccount.id) creatingShadowAcc.value = nextAccount
    if (testingAcc.value?.id === nextAccount.id) testingAcc.value = nextAccount
    if (statsAcc.value?.id === nextAccount.id) statsAcc.value = nextAccount
    if (scheduleAcc.value?.id === nextAccount.id) scheduleAcc.value = nextAccount
    if (menu.acc?.id === nextAccount.id) menu.acc = nextAccount
  }

  return {
    showCreate,
    showEdit,
    showSync,
    showImportData,
    showExportDataDialog,
    includeProxyOnExport,
    showBulkEdit,
    bulkEditTarget,
    showTempUnsched,
    showDeleteDialog,
    showCreateShadowDialog,
    showReAuth,
    showTest,
    showStats,
    showErrorPassthrough,
    showTLSFingerprintProfiles,
    showSchedulePanel,
    edAcc,
    tempUnschedAcc,
    deletingAcc,
    creatingShadowAcc,
    reAuthAcc,
    testingAcc,
    statsAcc,
    scheduleAcc,
    scheduleModelOptions,
    menu,
    inspectedAccountId,
    openInspector,
    closeInspector,
    actionConfirm,
    openActionConfirm,
    closeActionConfirm,
    handleActionConfirm,
    closeTestModal,
    closeStatsModal,
    closeReAuthModal,
    closeSchedulePanel,
    closeMenu,
    closeCreate,
    closeEdit,
    closeSync,
    closeImportData,
    closeBulkEdit,
    closeTempUnsched,
    closeDeleteDialog,
    closeCreateShadowDialog,
    closeExportDataDialog,
    setIncludeProxyOnExport,
    isAnyModalOpen,
    syncAccountRefs
  }
}
