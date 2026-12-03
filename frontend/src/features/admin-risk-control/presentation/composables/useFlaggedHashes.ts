import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { riskControlAPI } from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'
import { useAppStore } from '@/core/stores/appStore'
import { extractApiErrorMessage } from '@/core/utils/apiError'

export function useFlaggedHashes(options: { refreshStatus: (silent: boolean) => Promise<void> }) {
  const { t } = useI18n()
  const appStore = useAppStore()

  const flaggedHashInput = ref('')
  const hashActionLoading = ref(false)
  const clearConfirmOpen = ref(false)

  const isFlaggedHashInputValid = computed(() => /^[a-fA-F0-9]{64}$/.test(flaggedHashInput.value.trim()))

  async function deleteFlaggedHash() {
    if (!isFlaggedHashInputValid.value || hashActionLoading.value) return
    hashActionLoading.value = true
    try {
      const result = await riskControlAPI.deleteFlaggedHash(flaggedHashInput.value.trim())
      flaggedHashInput.value = ''
      await options.refreshStatus(true)
      appStore.showSuccess(
        result.deleted ? t('admin.riskControl.flaggedHashDeleted') : t('admin.riskControl.flaggedHashNotFound'),
      )
    } catch (err: unknown) {
      appStore.showError(extractApiErrorMessage(err, t('admin.riskControl.flaggedHashDeleteFailed')))
    } finally {
      hashActionLoading.value = false
    }
  }

  function requestClearFlaggedHashes() {
    if (hashActionLoading.value) return
    clearConfirmOpen.value = true
  }

  function cancelClearFlaggedHashes() {
    if (hashActionLoading.value) return
    clearConfirmOpen.value = false
  }

  async function confirmClearFlaggedHashes() {
    if (hashActionLoading.value) return
    hashActionLoading.value = true
    try {
      const result = await riskControlAPI.clearFlaggedHashes()
      clearConfirmOpen.value = false
      await options.refreshStatus(true)
      appStore.showSuccess(t('admin.riskControl.flaggedHashesCleared', { count: result.deleted }))
    } catch (err: unknown) {
      appStore.showError(extractApiErrorMessage(err, t('admin.riskControl.flaggedHashesClearFailed')))
    } finally {
      hashActionLoading.value = false
    }
  }

  return {
    flaggedHashInput,
    isFlaggedHashInputValid,
    hashActionLoading,
    clearConfirmOpen,
    deleteFlaggedHash,
    requestClearFlaggedHashes,
    cancelClearFlaggedHashes,
    confirmClearFlaggedHashes,
  }
}
