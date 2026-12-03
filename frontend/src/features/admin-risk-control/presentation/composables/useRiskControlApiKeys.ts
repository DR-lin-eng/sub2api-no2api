import { computed, ref, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  riskControlAPI,
  type ContentModerationAPIKeyStatus,
  type ContentModerationRuntimeStatus,
  type ContentModerationTestAuditResult,
  type ModerationEngine,
} from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'
import {
  buildRiskThresholdPayload,
  parseApiKeys,
} from '@/features/admin-risk-control/presentation/composables/riskControlFormResolvers'
import { useModerationTestImages } from '@/features/admin-risk-control/presentation/composables/useModerationTestImages'
import { useAppStore } from '@/core/stores/appStore'
import { extractApiErrorMessage } from '@/core/utils/apiError'

export type APIKeysWriteMode = 'append' | 'replace'

export interface ModerationScoreRow {
  category: string
  score: number
  threshold: number
  hit: boolean
}

export interface RiskControlApiKeyFormSlice {
  engine: ModerationEngine
  base_url: string
  model: string
  proxy_id: number | null
  timeout_ms: number
  thresholds: Record<string, number>
  api_keys_text: string
  api_key_configured: boolean
  api_key_count: number
  api_key_statuses: ContentModerationAPIKeyStatus[]
  api_keys_mode: APIKeysWriteMode
  clear_api_key: boolean
}

const MAX_VISIBLE_API_KEY_ROWS = 3

export function getApiKeyStatusLabel(
  statusValue: ContentModerationAPIKeyStatus['status'],
  t: (key: string) => string,
): string {
  const labels: Record<ContentModerationAPIKeyStatus['status'], string> = {
    ok: t('admin.riskControl.apiKeyStatusOk'),
    error: t('admin.riskControl.apiKeyStatusError'),
    frozen: t('admin.riskControl.apiKeyStatusFrozen'),
    unknown: t('admin.riskControl.apiKeyStatusUnknown'),
  }
  return labels[statusValue] ?? labels.unknown
}

export function buildApiKeyHealthSummary(
  rows: ContentModerationAPIKeyStatus[],
  effectiveStoredCount: number,
  configured: boolean,
  t: (key: string) => string,
): string {
  if (!configured) return ''
  const counts: Record<ContentModerationAPIKeyStatus['status'], number> = {
    ok: 0,
    error: 0,
    frozen: 0,
    unknown: 0,
  }
  for (const row of rows) {
    counts[row.status] = (counts[row.status] ?? 0) + 1
  }
  if (rows.length === 0 && effectiveStoredCount > 0) {
    counts.unknown = effectiveStoredCount
  }
  const badges = (['ok', 'frozen', 'error', 'unknown'] as Array<ContentModerationAPIKeyStatus['status']>)
    .map((status) => ({ status, count: counts[status] }))
    .filter((item) => item.count > 0)
  if (badges.length === 0) return t('admin.riskControl.apiKeyStatusUnknown')
  return badges.map((badge) => `${getApiKeyStatusLabel(badge.status, t)} ${badge.count}`).join(' · ')
}

export function useRiskControlApiKeys(options: {
  draftForm: RiskControlApiKeyFormSlice
  savedEngine: Ref<ModerationEngine>
  status: Ref<ContentModerationRuntimeStatus | null>
  pendingDeleteApiKeyHashes?: Ref<string[]>
  refreshStatus: (silent: boolean) => Promise<void>
}) {
  const { t } = useI18n()
  const appStore = useAppStore()

  const apiKeyTesting = ref(false)
  const testedApiKeyStatuses = ref<ContentModerationAPIKeyStatus[]>([])
  const pendingDeleteApiKeyHashes = options.pendingDeleteApiKeyHashes ?? ref<string[]>([])
  const apiKeyRowsExpanded = ref(false)
  const moderationTestPrompt = ref('')
  const moderationTestResult = ref<ContentModerationTestAuditResult | null>(null)

  const {
    moderationTestImages,
    moderationTestImageDataUrls,
    removeModerationTestImage,
    clearModerationTestImages,
    handleModerationImageUpload,
    handleModerationImageDrop,
    handleModerationImagePaste,
  } = useModerationTestImages()

  const inputApiKeyCount = computed(() => parseApiKeys(options.draftForm.api_keys_text).length)
  const pendingDeletedApiKeyCount = computed(() => pendingDeleteApiKeyHashes.value.length)
  const effectiveStoredApiKeyCount = computed(() =>
    Math.max(0, options.draftForm.api_key_count - pendingDeletedApiKeyCount.value),
  )

  const apiKeysPlaceholder = computed(() =>
    options.draftForm.api_keys_mode === 'replace'
      ? t('admin.riskControl.apiKeysPlaceholderReplace')
      : t('admin.riskControl.apiKeysPlaceholder'),
  )

  const apiKeysModeHint = computed(() =>
    options.draftForm.api_keys_mode === 'replace'
      ? t('admin.riskControl.apiKeysModeReplaceHint')
      : t('admin.riskControl.apiKeysModeAppendHint'),
  )

  const hasModerationAuditInput = computed(
    () => moderationTestPrompt.value.trim() !== '' || moderationTestImages.value.length > 0,
  )

  const storedApiKeyTestButtonText = computed(() => {
    if (apiKeyTesting.value) return t('admin.riskControl.testingApiKeys')
    if (hasModerationAuditInput.value) return t('admin.riskControl.testContentWithStoredApiKey')
    return t('admin.riskControl.testStoredApiKeys')
  })

  const savedApiKeyRows = computed<ContentModerationAPIKeyStatus[]>(() => {
    const rows =
      options.draftForm.engine === options.savedEngine.value && options.status.value?.api_key_statuses?.length
        ? options.status.value.api_key_statuses
        : options.draftForm.api_key_statuses
    return Array.isArray(rows) ? rows : []
  })

  const apiKeyRows = computed<ContentModerationAPIKeyStatus[]>(() => [
    ...savedApiKeyRows.value,
    ...testedApiKeyStatuses.value,
  ])

  const visibleApiKeyRows = computed<ContentModerationAPIKeyStatus[]>(() => {
    if (apiKeyRowsExpanded.value) return apiKeyRows.value
    return apiKeyRows.value.slice(0, MAX_VISIBLE_API_KEY_ROWS)
  })

  const hiddenApiKeyRowCount = computed(() =>
    Math.max(0, apiKeyRows.value.length - visibleApiKeyRows.value.length),
  )

  const canToggleApiKeyRows = computed(() => apiKeyRows.value.length > MAX_VISIBLE_API_KEY_ROWS)

  const moderationScoreRows = computed<ModerationScoreRow[]>(() => {
    const result = moderationTestResult.value
    if (!result) return []
    return Object.entries(result.category_scores || {})
      .map(([category, score]) => {
        const threshold = result.thresholds?.[category] ?? 1
        return {
          category,
          score,
          threshold,
          hit: score >= threshold,
        }
      })
      .sort((a, b) => b.score - a.score)
  })

  function isStoredApiKeyPendingDelete(row: ContentModerationAPIKeyStatus): boolean {
    return row.configured && row.key_hash !== '' && pendingDeleteApiKeyHashes.value.includes(row.key_hash)
  }

  function toggleClearApiKey() {
    options.draftForm.clear_api_key = !options.draftForm.clear_api_key
    if (options.draftForm.clear_api_key) {
      options.draftForm.api_keys_text = ''
      options.draftForm.api_keys_mode = 'append'
      testedApiKeyStatuses.value = []
      pendingDeleteApiKeyHashes.value = []
    }
  }

  function setAPIKeysMode(mode: APIKeysWriteMode) {
    options.draftForm.api_keys_mode = mode
    if (mode === 'replace') {
      pendingDeleteApiKeyHashes.value = []
    }
  }

  function toggleDeleteStoredApiKey(row: ContentModerationAPIKeyStatus) {
    if (!row.configured || !row.key_hash) return
    const index = pendingDeleteApiKeyHashes.value.indexOf(row.key_hash)
    if (index >= 0) {
      pendingDeleteApiKeyHashes.value.splice(index, 1)
      return
    }
    pendingDeleteApiKeyHashes.value.push(row.key_hash)
  }

  function prunePendingDeleteAPIKeyHashes() {
    const currentHashes = new Set(savedApiKeyRows.value.map((row) => row.key_hash).filter(Boolean))
    pendingDeleteApiKeyHashes.value = pendingDeleteApiKeyHashes.value.filter((hash) => currentHashes.has(hash))
  }

  function mergeConfiguredAPIKeyStatuses(items: ContentModerationAPIKeyStatus[]) {
    if (!hasModerationAuditInput.value || options.draftForm.api_key_statuses.length === 0) {
      options.draftForm.api_key_statuses = items
      return
    }
    const updates = new Map(items.map((item) => [item.key_hash, item]))
    options.draftForm.api_key_statuses = options.draftForm.api_key_statuses.map(
      (item) => updates.get(item.key_hash) ?? item,
    )
  }

  async function testApiKeys(useInputKeys: boolean) {
    const keys = useInputKeys ? parseApiKeys(options.draftForm.api_keys_text) : []
    if (useInputKeys && keys.length === 0) {
      appStore.showError(t('admin.riskControl.apiKeyTestNoInput'))
      return
    }
    apiKeyTesting.value = true
    try {
      const result = await riskControlAPI.testAPIKeys({
        engine: options.draftForm.engine,
        thresholds: buildRiskThresholdPayload(options.draftForm.thresholds),
        api_keys: keys,
        base_url: options.draftForm.base_url,
        model: options.draftForm.model,
        timeout_ms: Number(options.draftForm.timeout_ms) || 3000,
        proxy_id: options.draftForm.proxy_id ?? 0,
        prompt: moderationTestPrompt.value,
        images: moderationTestImageDataUrls.value,
      })
      moderationTestResult.value = result.audit_result ?? null
      if (useInputKeys) {
        testedApiKeyStatuses.value = result.items.map((item) => ({ ...item, configured: false }))
      } else {
        mergeConfiguredAPIKeyStatuses(result.items)
        testedApiKeyStatuses.value = []
        await options.refreshStatus(true)
      }
      appStore.showSuccess(t('admin.riskControl.apiKeyTestDone', { count: result.items.length }))
    } catch (err: unknown) {
      appStore.showError(extractApiErrorMessage(err, t('admin.riskControl.apiKeyTestFailed')))
    } finally {
      apiKeyTesting.value = false
    }
  }

  function clearModerationTestInput() {
    moderationTestPrompt.value = ''
    clearModerationTestImages()
    moderationTestResult.value = null
  }

  function resetTransientState(clearTestResult = false) {
    pendingDeleteApiKeyHashes.value = []
    testedApiKeyStatuses.value = []
    apiKeyRowsExpanded.value = false
    if (clearTestResult) {
      moderationTestResult.value = null
    }
  }

  return {
    apiKeyTesting,
    testedApiKeyStatuses,
    pendingDeleteApiKeyHashes,
    apiKeyRowsExpanded,
    moderationTestPrompt,
    moderationTestImages,
    moderationTestImageDataUrls,
    moderationTestResult,
    inputApiKeyCount,
    pendingDeletedApiKeyCount,
    effectiveStoredApiKeyCount,
    apiKeysPlaceholder,
    apiKeysModeHint,
    hasModerationAuditInput,
    storedApiKeyTestButtonText,
    savedApiKeyRows,
    apiKeyRows,
    visibleApiKeyRows,
    hiddenApiKeyRowCount,
    canToggleApiKeyRows,
    moderationScoreRows,
    removeModerationTestImage,
    handleModerationImageUpload,
    handleModerationImageDrop,
    handleModerationImagePaste,
    isStoredApiKeyPendingDelete,
    toggleClearApiKey,
    setAPIKeysMode,
    toggleDeleteStoredApiKey,
    prunePendingDeleteAPIKeyHashes,
    testApiKeys,
    clearModerationTestInput,
    resetTransientState,
  }
}
