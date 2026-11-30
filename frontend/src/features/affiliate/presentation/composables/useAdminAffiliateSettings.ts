import { computed, onUnmounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  affiliatesAPI,
  type AffiliateAdminEntry,
  type AffiliateSettings,
  type SimpleUser as AffiliateSimpleUser,
} from '@/features/affiliate/data/datasources/adminAffiliatesDatasource'
import { extractApiErrorMessage } from '@/core/utils/apiError'
import { useAppStore } from '@/core/stores/appStore'

export function useAdminAffiliateSettings() {
  const { t } = useI18n()
  const appStore = useAppStore()

  // =========================
  // 全局返利策略设置
  // =========================
  const settingsLoading = ref(false)
  const settingsSaving = ref(false)
  const settings = reactive<AffiliateSettings>({
    affiliate_enabled: false,
    affiliate_admin_recharge_enabled: false,
    affiliate_rebate_rate: 20,
    affiliate_rebate_freeze_hours: 0,
    affiliate_rebate_duration_days: 0,
    affiliate_rebate_per_invitee_cap: 0,
  })

  function applySettings(data: AffiliateSettings) {
    settings.affiliate_enabled = Boolean(data.affiliate_enabled)
    settings.affiliate_admin_recharge_enabled = Boolean(data.affiliate_admin_recharge_enabled)
    settings.affiliate_rebate_rate = Number(data.affiliate_rebate_rate ?? 20)
    settings.affiliate_rebate_freeze_hours = Number(data.affiliate_rebate_freeze_hours ?? 0)
    settings.affiliate_rebate_duration_days = Number(data.affiliate_rebate_duration_days ?? 0)
    settings.affiliate_rebate_per_invitee_cap = Number(data.affiliate_rebate_per_invitee_cap ?? 0)
  }

  async function loadSettings() {
    settingsLoading.value = true
    try {
      const data = await affiliatesAPI.getSettings()
      applySettings(data)
    } catch (err) {
      appStore.showError(extractApiErrorMessage(err, t('common.error')))
    } finally {
      settingsLoading.value = false
    }
  }

  async function saveSettings() {
    const rate = Number(settings.affiliate_rebate_rate)
    if (Number.isNaN(rate) || rate < 0 || rate > 100) {
      appStore.showError(t('admin.settings.features.affiliate.modal.errorBadRate'))
      return
    }

    settingsSaving.value = true
    try {
      const updated = await affiliatesAPI.updateSettings({
        affiliate_admin_recharge_enabled: settings.affiliate_admin_recharge_enabled,
        affiliate_rebate_rate: Math.min(100, Math.max(0, rate || 0)),
        affiliate_rebate_freeze_hours: Math.max(
          0,
          Math.min(720, Math.floor(Number(settings.affiliate_rebate_freeze_hours) || 0)),
        ),
        affiliate_rebate_duration_days: Math.max(
          0,
          Math.min(3650, Math.floor(Number(settings.affiliate_rebate_duration_days) || 0)),
        ),
        affiliate_rebate_per_invitee_cap: Math.max(
          0,
          Number(settings.affiliate_rebate_per_invitee_cap) || 0,
        ),
      })
      applySettings(updated)
      appStore.showSuccess(t('common.saved'))
    } catch (err) {
      appStore.showError(extractApiErrorMessage(err, t('common.error')))
    } finally {
      settingsSaving.value = false
    }
  }

  // =========================
  // 专属用户配置管理
  // =========================
  interface AffiliateState {
    loading: boolean
    entries: AffiliateAdminEntry[]
    total: number
    page: number
    pageSize: number
    search: string
    selected: number[]
    searchTimer: number | null
  }

  const affiliateState = reactive<AffiliateState>({
    loading: false,
    entries: [],
    total: 0,
    page: 1,
    pageSize: 20,
    search: '',
    selected: [],
    searchTimer: null,
  })

  interface AffiliateModalState {
    open: boolean
    mode: 'add' | 'edit'
    saving: boolean
    userQuery: string
    userResults: AffiliateSimpleUser[]
    selectedUser: AffiliateSimpleUser | null
    editingEntry: AffiliateAdminEntry | null
    code: string
    rate: string | number
    searchTimer: number | null
  }

  const affiliateModal = reactive<AffiliateModalState>({
    open: false,
    mode: 'add',
    saving: false,
    userQuery: '',
    userResults: [],
    selectedUser: null,
    editingEntry: null,
    code: '',
    rate: '',
    searchTimer: null,
  })

  const affiliateBatchModal = reactive<{
    open: boolean
    saving: boolean
    rate: string | number
  }>({
    open: false,
    saving: false,
    rate: '',
  })

  const affiliateConfirmDialog = reactive<{
    show: boolean
    title: string
    message: string
    confirmText: string
    pending: (() => Promise<unknown>) | null
  }>({
    show: false,
    title: '',
    message: '',
    confirmText: '',
    pending: null,
  })

  function openAffiliateConfirm(
    title: string,
    message: string,
    confirmText: string,
    fn: () => Promise<unknown>,
  ) {
    affiliateConfirmDialog.title = title
    affiliateConfirmDialog.message = message
    affiliateConfirmDialog.confirmText = confirmText
    affiliateConfirmDialog.pending = fn
    affiliateConfirmDialog.show = true
  }

  async function handleAffiliateConfirm() {
    const fn = affiliateConfirmDialog.pending
    affiliateConfirmDialog.show = false
    affiliateConfirmDialog.pending = null
    if (!fn) return
    try {
      await fn()
      appStore.showSuccess(t('common.saved'))
      await loadAffiliateUsers()
    } catch (err) {
      appStore.showError(extractApiErrorMessage(err, t('common.error')))
    }
  }

  function cancelAffiliateConfirm() {
    affiliateConfirmDialog.show = false
    affiliateConfirmDialog.pending = null
  }

  function debounceTimer(slot: { searchTimer: number | null }, delayMs: number, run: () => void) {
    if (slot.searchTimer != null) window.clearTimeout(slot.searchTimer)
    slot.searchTimer = window.setTimeout(run, delayMs)
  }

  function parseRebateRate(raw: unknown): number | null | undefined {
    const s = String(raw ?? '').trim()
    if (s === '') return null
    const parsed = Number(s)
    if (Number.isNaN(parsed) || parsed < 0 || parsed > 100) {
      appStore.showError(t('admin.settings.features.affiliate.modal.errorBadRate'))
      return undefined
    }
    return parsed
  }

  async function loadAffiliateUsers() {
    affiliateState.loading = true
    try {
      const res = await affiliatesAPI.listUsers({
        page: affiliateState.page,
        page_size: affiliateState.pageSize,
        search: affiliateState.search,
      })
      affiliateState.entries = res.items ?? []
      affiliateState.total = res.total ?? 0
      const visibleIds = new Set(affiliateState.entries.map((e) => e.user_id))
      affiliateState.selected = affiliateState.selected.filter((id) => visibleIds.has(id))
    } catch (err) {
      appStore.showError(extractApiErrorMessage(err, t('common.error')))
    } finally {
      affiliateState.loading = false
    }
  }

  function onAffiliateSearchInput() {
    debounceTimer(affiliateState, 300, () => {
      affiliateState.page = 1
      void loadAffiliateUsers()
    })
  }

  function changeAffiliatePage(page: number) {
    if (page < 1) return
    affiliateState.page = page
    void loadAffiliateUsers()
  }

  function toggleAffiliateSelectAll(e: Event) {
    const checked = (e.target as HTMLInputElement).checked
    affiliateState.selected = checked ? affiliateState.entries.map((entry) => entry.user_id) : []
  }

  function toggleAffiliateSelect(userId: number) {
    const idx = affiliateState.selected.indexOf(userId)
    if (idx >= 0) affiliateState.selected.splice(idx, 1)
    else affiliateState.selected.push(userId)
  }

  function openAffiliateModal(entry: AffiliateAdminEntry | null) {
    affiliateModal.open = true
    affiliateModal.mode = entry ? 'edit' : 'add'
    affiliateModal.userQuery = ''
    affiliateModal.userResults = []
    affiliateModal.selectedUser = null
    affiliateModal.editingEntry = entry
    affiliateModal.code = entry?.aff_code_custom ? entry.aff_code : ''
    affiliateModal.rate =
      entry?.aff_rebate_rate_percent != null ? String(entry.aff_rebate_rate_percent) : ''
  }

  function closeAffiliateModal() {
    affiliateModal.open = false
    if (affiliateModal.searchTimer != null) {
      window.clearTimeout(affiliateModal.searchTimer)
      affiliateModal.searchTimer = null
    }
  }

  function onAffiliateUserSearchInput() {
    const q = affiliateModal.userQuery.trim()
    if (!q) {
      affiliateModal.userResults = []
      return
    }
    debounceTimer(affiliateModal, 300, async () => {
      try {
        affiliateModal.userResults = await affiliatesAPI.lookupUsers(q)
      } catch (err) {
        appStore.showError(extractApiErrorMessage(err, t('common.error')))
      }
    })
  }

  function selectAffiliateUser(user: AffiliateSimpleUser) {
    affiliateModal.selectedUser = user
    affiliateModal.userQuery = ''
    affiliateModal.userResults = []
  }

  function clearSelectedAffiliateUser() {
    affiliateModal.selectedUser = null
  }

  const affiliateModalCanSubmit = computed(() => {
    if (affiliateModal.mode === 'add') {
      if (!affiliateModal.selectedUser) return false
    } else if (!affiliateModal.editingEntry) {
      return false
    }
    const codeFilled = affiliateModal.code.trim() !== ''
    const rateFilled = String(affiliateModal.rate ?? '').trim() !== ''
    if (codeFilled || rateFilled) return true
    return (
      affiliateModal.mode === 'edit' &&
      affiliateModal.editingEntry?.aff_rebate_rate_percent != null
    )
  })

  async function submitAffiliateModal() {
    if (!affiliateModalCanSubmit.value) {
      appStore.showError(t('admin.settings.features.affiliate.modal.errorEmpty'))
      return
    }

    const userId =
      affiliateModal.mode === 'add'
        ? affiliateModal.selectedUser!.id
        : affiliateModal.editingEntry!.user_id

    const payload: Parameters<typeof affiliatesAPI.updateUserSettings>[1] = {}
    const codeRaw = affiliateModal.code.trim()
    if (codeRaw) payload.aff_code = codeRaw.toUpperCase()

    const rateInput = parseRebateRate(affiliateModal.rate)
    if (rateInput === undefined) return
    if (rateInput === null) {
      if (affiliateModal.mode === 'edit' && affiliateModal.editingEntry?.aff_rebate_rate_percent != null) {
        payload.clear_rebate_rate = true
      }
    } else {
      payload.aff_rebate_rate_percent = rateInput
    }

    affiliateModal.saving = true
    try {
      await affiliatesAPI.updateUserSettings(userId, payload)
      appStore.showSuccess(t('common.saved'))
      closeAffiliateModal()
      affiliateState.page = 1
      await loadAffiliateUsers()
    } catch (err) {
      appStore.showError(extractApiErrorMessage(err, t('common.error')))
    } finally {
      affiliateModal.saving = false
    }
  }

  function askResetAffiliateUser(entry: AffiliateAdminEntry) {
    openAffiliateConfirm(
      t('admin.settings.features.affiliate.customUsers.resetTitle'),
      t('admin.settings.features.affiliate.customUsers.resetMessage', {
        email: entry.email || `#${entry.user_id}`,
      }),
      t('common.delete'),
      () => affiliatesAPI.clearUserSettings(entry.user_id),
    )
  }

  function openAffiliateBatchModal() {
    if (affiliateState.selected.length === 0) return
    affiliateBatchModal.open = true
    affiliateBatchModal.rate = ''
  }

  async function submitAffiliateBatchModal() {
    const rateInput = parseRebateRate(affiliateBatchModal.rate)
    if (rateInput === undefined) return
    const userIDs = [...affiliateState.selected]
    const payload: Parameters<typeof affiliatesAPI.batchSetRate>[0] =
      rateInput === null
        ? { user_ids: userIDs, clear: true }
        : { user_ids: userIDs, aff_rebate_rate_percent: rateInput }

    affiliateBatchModal.saving = true
    try {
      await affiliatesAPI.batchSetRate(payload)
      appStore.showSuccess(t('common.saved'))
      affiliateBatchModal.open = false
      affiliateState.selected = []
      await loadAffiliateUsers()
    } catch (err) {
      appStore.showError(extractApiErrorMessage(err, t('common.error')))
    } finally {
      affiliateBatchModal.saving = false
    }
  }

  onUnmounted(() => {
    if (affiliateState.searchTimer != null) window.clearTimeout(affiliateState.searchTimer)
    if (affiliateModal.searchTimer != null) window.clearTimeout(affiliateModal.searchTimer)
  })

  return {
    settings,
    settingsLoading,
    settingsSaving,
    loadSettings,
    saveSettings,
    affiliateBatchModal,
    affiliateConfirmDialog,
    affiliateModal,
    affiliateModalCanSubmit,
    affiliateState,
    askResetAffiliateUser,
    cancelAffiliateConfirm,
    changeAffiliatePage,
    clearSelectedAffiliateUser,
    closeAffiliateModal,
    handleAffiliateConfirm,
    loadAffiliateUsers,
    onAffiliateSearchInput,
    onAffiliateUserSearchInput,
    openAffiliateBatchModal,
    openAffiliateModal,
    selectAffiliateUser,
    submitAffiliateBatchModal,
    submitAffiliateModal,
    toggleAffiliateSelect,
    toggleAffiliateSelectAll,
  }
}
