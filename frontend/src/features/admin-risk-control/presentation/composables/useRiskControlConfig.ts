import { computed, reactive, ref, type Ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  riskControlAPI,
  type ContentModerationAPIKeyStatus,
  type ContentModerationConfig,
  type ContentModerationModelFilterType,
  type KeywordBlockingMode,
  type ModerationEngine,
  type ModerationMode,
  type UpdateContentModerationConfig,
} from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'
import {
  moderationEngineDefaults,
  normalizeModerationEngine,
  useModerationEngineDrafts,
} from '@/features/admin-risk-control/presentation/composables/moderationEngineDrafts'
import {
  buildModelFilterPayload,
  buildRiskThresholdPayload,
  normalizeKeywordBlockingMode,
  normalizeModelFilter,
  parseApiKeys,
  riskThresholdCategories,
  riskThresholdDefaults,
  riskThresholdsFromConfig,
} from '@/features/admin-risk-control/presentation/composables/riskControlFormResolvers'
import {
  riskThresholdPresets,
  validateRiskControlForm,
  type RiskControlFieldErrors,
  type RiskThresholdPreset,
} from '@/features/admin-risk-control/presentation/composables/riskControlValidation'
import type { RiskControlSettingsTab } from '@/features/admin-risk-control/presentation/composables/useRiskControlOptions'
import type { APIKeysWriteMode } from '@/features/admin-risk-control/presentation/composables/useRiskControlApiKeys'
import { useAppStore } from '@/core/stores/appStore'
import { extractApiErrorMessage } from '@/core/utils/apiError'

export interface RiskControlDraftForm {
  enabled: boolean
  mode: ModerationMode
  engine: ModerationEngine
  base_url: string
  model: string
  proxy_id: number | null
  api_keys_text: string
  api_key_configured: boolean
  api_key_masked: string
  api_key_count: number
  api_key_masks: string[]
  api_key_statuses: ContentModerationAPIKeyStatus[]
  api_keys_mode: APIKeysWriteMode
  clear_api_key: boolean
  timeout_ms: number
  retry_count: number
  sample_rate: number
  all_groups: boolean
  group_ids: number[]
  record_non_hits: boolean
  worker_count: number
  queue_size: number
  block_status: number
  block_message: string
  email_on_hit: boolean
  auto_ban_enabled: boolean
  cyber_policy_exclude_from_ban_count: boolean
  ban_threshold: number
  violation_window_hours: number
  hit_retention_days: number
  non_hit_retention_days: number
  pre_hash_check_enabled: boolean
  thresholds: Record<string, number>
  blocked_keywords_text: string
  keyword_blocking_mode: KeywordBlockingMode
  model_filter_type: ContentModerationModelFilterType
  model_filter_models: string[]
}

export interface RiskControlSavedSnapshot {
  enabled: boolean
  mode: ModerationMode
  engine: ModerationEngine
  base_url: string
  model: string
  proxy_id: number | null
  api_key_configured: boolean
  api_key_masked: string
  api_key_count: number
  api_key_masks: string[]
  api_key_statuses: ContentModerationAPIKeyStatus[]
  timeout_ms: number
  retry_count: number
  sample_rate: number
  all_groups: boolean
  group_ids: number[]
  record_non_hits: boolean
  worker_count: number
  queue_size: number
  block_status: number
  block_message: string
  email_on_hit: boolean
  auto_ban_enabled: boolean
  cyber_policy_exclude_from_ban_count: boolean
  ban_threshold: number
  violation_window_hours: number
  hit_retention_days: number
  non_hit_retention_days: number
  pre_hash_check_enabled: boolean
  thresholds: Record<string, number>
  blocked_keywords_text: string
  keyword_blocking_mode: KeywordBlockingMode
  model_filter_type: ContentModerationModelFilterType
  model_filter_models: string[]
}

function createDefaultSnapshot(defaultBlockMessage: string): RiskControlSavedSnapshot {
  return {
    enabled: false,
    mode: 'pre_block',
    engine: 'openai',
    base_url: moderationEngineDefaults.openai.base_url,
    model: moderationEngineDefaults.openai.model,
    proxy_id: null,
    api_key_configured: false,
    api_key_masked: '',
    api_key_count: 0,
    api_key_masks: [],
    api_key_statuses: [],
    timeout_ms: 3000,
    retry_count: 2,
    sample_rate: 100,
    all_groups: true,
    group_ids: [],
    record_non_hits: false,
    worker_count: 4,
    queue_size: 32768,
    block_status: 403,
    block_message: defaultBlockMessage,
    email_on_hit: true,
    auto_ban_enabled: true,
    cyber_policy_exclude_from_ban_count: false,
    ban_threshold: 10,
    violation_window_hours: 720,
    hit_retention_days: 180,
    non_hit_retention_days: 3,
    pre_hash_check_enabled: false,
    thresholds: { ...riskThresholdDefaults },
    blocked_keywords_text: '',
    keyword_blocking_mode: 'keyword_and_api',
    model_filter_type: 'all',
    model_filter_models: [],
  }
}

function normalizeConfigToSnapshot(
  config: ContentModerationConfig,
  defaultBlockMessage: string,
): RiskControlSavedSnapshot {
  const engine = normalizeModerationEngine(config.engine)
  const engineDefaults = moderationEngineDefaults[engine]
  const modelFilter = normalizeModelFilter(config.model_filter)
  return {
    enabled: Boolean(config.enabled),
    mode: config.mode || 'pre_block',
    engine,
    base_url: config.base_url || engineDefaults.base_url,
    model: config.model || engineDefaults.model,
    proxy_id: config.proxy_id || null,
    api_key_configured: Boolean(config.api_key_configured),
    api_key_masked: config.api_key_masked || '',
    api_key_count: config.api_key_count || 0,
    api_key_masks: Array.isArray(config.api_key_masks) ? [...config.api_key_masks] : [],
    api_key_statuses: Array.isArray(config.api_key_statuses) ? [...config.api_key_statuses] : [],
    timeout_ms: config.timeout_ms || 3000,
    retry_count: config.retry_count ?? 2,
    sample_rate: config.sample_rate ?? 100,
    all_groups: Boolean(config.all_groups),
    group_ids: Array.isArray(config.group_ids) ? [...config.group_ids] : [],
    record_non_hits: Boolean(config.record_non_hits),
    worker_count: config.worker_count || 4,
    queue_size: config.queue_size || 32768,
    block_status: config.block_status || 403,
    block_message: config.block_message || defaultBlockMessage,
    email_on_hit: config.email_on_hit ?? true,
    auto_ban_enabled: config.auto_ban_enabled ?? true,
    cyber_policy_exclude_from_ban_count: config.cyber_policy_exclude_from_ban_count ?? false,
    ban_threshold: config.ban_threshold || 10,
    violation_window_hours: config.violation_window_hours || 720,
    hit_retention_days: config.hit_retention_days || 180,
    non_hit_retention_days: Math.min(Math.max(config.non_hit_retention_days || 3, 1), 3),
    pre_hash_check_enabled: config.pre_hash_check_enabled ?? false,
    thresholds: riskThresholdsFromConfig(config.thresholds),
    blocked_keywords_text: Array.isArray(config.blocked_keywords) ? config.blocked_keywords.join('\n') : '',
    keyword_blocking_mode: normalizeKeywordBlockingMode(config.keyword_blocking_mode),
    model_filter_type: modelFilter.type,
    model_filter_models: [...modelFilter.models],
  }
}

function hydrateDraft(draft: RiskControlDraftForm, snapshot: RiskControlSavedSnapshot) {
  draft.enabled = snapshot.enabled
  draft.mode = snapshot.mode
  draft.engine = snapshot.engine
  draft.base_url = snapshot.base_url
  draft.model = snapshot.model
  draft.proxy_id = snapshot.proxy_id
  draft.api_keys_text = ''
  draft.api_key_configured = snapshot.api_key_configured
  draft.api_key_masked = snapshot.api_key_masked
  draft.api_key_count = snapshot.api_key_count
  draft.api_key_masks = [...snapshot.api_key_masks]
  draft.api_key_statuses = [...snapshot.api_key_statuses]
  draft.api_keys_mode = 'append'
  draft.clear_api_key = false
  draft.timeout_ms = snapshot.timeout_ms
  draft.retry_count = snapshot.retry_count
  draft.sample_rate = snapshot.sample_rate
  draft.all_groups = snapshot.all_groups
  draft.group_ids = [...snapshot.group_ids]
  draft.record_non_hits = snapshot.record_non_hits
  draft.worker_count = snapshot.worker_count
  draft.queue_size = snapshot.queue_size
  draft.block_status = snapshot.block_status
  draft.block_message = snapshot.block_message
  draft.email_on_hit = snapshot.email_on_hit
  draft.auto_ban_enabled = snapshot.auto_ban_enabled
  draft.cyber_policy_exclude_from_ban_count = snapshot.cyber_policy_exclude_from_ban_count
  draft.ban_threshold = snapshot.ban_threshold
  draft.violation_window_hours = snapshot.violation_window_hours
  draft.hit_retention_days = snapshot.hit_retention_days
  draft.non_hit_retention_days = snapshot.non_hit_retention_days
  draft.pre_hash_check_enabled = snapshot.pre_hash_check_enabled
  draft.thresholds = { ...snapshot.thresholds }
  draft.blocked_keywords_text = snapshot.blocked_keywords_text
  draft.keyword_blocking_mode = snapshot.keyword_blocking_mode
  draft.model_filter_type = snapshot.model_filter_type
  draft.model_filter_models = [...snapshot.model_filter_models]
}

function sameSortedNumberList(a: number[], b: number[]): boolean {
  if (a.length !== b.length) return false
  const sortedA = [...a].sort((x, y) => x - y)
  const sortedB = [...b].sort((x, y) => x - y)
  return sortedA.every((value, idx) => value === sortedB[idx])
}

function sameStringList(a: string[], b: string[]): boolean {
  if (a.length !== b.length) return false
  return a.every((value, idx) => value === b[idx])
}

export function useRiskControlConfig(options: {
  pendingDeleteApiKeyHashes: Ref<string[]>
  onEngineSwitch: () => void
  onResetTransientApiKeys: (clearTestResult?: boolean) => void
}) {
  const { t } = useI18n()
  const appStore = useAppStore()
  const defaultBlockMessage = () => t('admin.riskControl.defaultBlockMessage')

  const initialSnapshot = createDefaultSnapshot(defaultBlockMessage())
  const rawSavedConfig = ref<ContentModerationConfig | null>(null)
  const savedConfig = ref<RiskControlSavedSnapshot>(initialSnapshot)
  const saving = ref(false)
  const fieldErrors = ref<RiskControlFieldErrors>({})
  const errorTabs = ref<Set<RiskControlSettingsTab>>(new Set())

  const draftForm = reactive<RiskControlDraftForm>({
    ...initialSnapshot,
    api_keys_text: '',
    api_keys_mode: 'append',
    clear_api_key: false,
    api_key_masks: [...initialSnapshot.api_key_masks],
    api_key_statuses: [...initialSnapshot.api_key_statuses],
    group_ids: [...initialSnapshot.group_ids],
    thresholds: { ...initialSnapshot.thresholds },
    model_filter_models: [...initialSnapshot.model_filter_models],
  })

  const {
    savedEngine,
    loadEngineDrafts,
    switchEngine: switchModerationEngine,
    inactiveEnginePayload,
    hasInactiveDraftChanges,
  } = useModerationEngineDrafts(draftForm, {
    normalizeThresholds: riskThresholdsFromConfig,
    parseKeys: parseApiKeys,
    buildThresholds: buildRiskThresholdPayload,
    onSwitch: () => {
      draftForm.clear_api_key = false
      draftForm.api_keys_mode = 'append'
      fieldErrors.value = {}
      errorTabs.value = new Set()
      options.onEngineSwitch()
    },
  })

  const activeEngineDefaults = computed(() => moderationEngineDefaults[draftForm.engine])

  const dirtyTabs = computed<Set<RiskControlSettingsTab>>(() => {
    const saved = savedConfig.value
    const dirty = new Set<RiskControlSettingsTab>()

    if (
      draftForm.enabled !== saved.enabled ||
      draftForm.mode !== saved.mode ||
      draftForm.engine !== saved.engine ||
      draftForm.base_url !== saved.base_url ||
      draftForm.model !== saved.model ||
      draftForm.proxy_id !== saved.proxy_id ||
      Number(draftForm.timeout_ms) !== Number(saved.timeout_ms) ||
      Number(draftForm.retry_count) !== Number(saved.retry_count) ||
      Number(draftForm.sample_rate) !== Number(saved.sample_rate) ||
      draftForm.api_keys_text.trim() !== '' ||
      draftForm.clear_api_key ||
      options.pendingDeleteApiKeyHashes.value.length > 0 ||
      hasInactiveDraftChanges()
    ) {
      dirty.add('basic')
    }

    if (
      draftForm.all_groups !== saved.all_groups ||
      (!draftForm.all_groups && !sameSortedNumberList(draftForm.group_ids, saved.group_ids)) ||
      draftForm.model_filter_type !== saved.model_filter_type ||
      !sameStringList(draftForm.model_filter_models, saved.model_filter_models)
    ) {
      dirty.add('scope')
    }

    if (
      Number(draftForm.worker_count) !== Number(saved.worker_count) ||
      Number(draftForm.queue_size) !== Number(saved.queue_size) ||
      draftForm.record_non_hits !== saved.record_non_hits ||
      draftForm.pre_hash_check_enabled !== saved.pre_hash_check_enabled
    ) {
      dirty.add('runtime')
    }

    if (
      Number(draftForm.block_status) !== Number(saved.block_status) ||
      draftForm.block_message !== saved.block_message ||
      draftForm.email_on_hit !== saved.email_on_hit ||
      draftForm.auto_ban_enabled !== saved.auto_ban_enabled ||
      draftForm.cyber_policy_exclude_from_ban_count !== saved.cyber_policy_exclude_from_ban_count ||
      Number(draftForm.ban_threshold) !== Number(saved.ban_threshold) ||
      Number(draftForm.violation_window_hours) !== Number(saved.violation_window_hours)
    ) {
      dirty.add('response')
    }

    const thresholdsChanged = riskThresholdCategories.some(
      (category) => Number(draftForm.thresholds[category]) !== Number(saved.thresholds[category]),
    )
    if (thresholdsChanged) {
      dirty.add('riskThresholds')
    }

    if (
      draftForm.keyword_blocking_mode !== saved.keyword_blocking_mode ||
      draftForm.blocked_keywords_text !== saved.blocked_keywords_text
    ) {
      dirty.add('keywords')
    }

    if (
      Number(draftForm.hit_retention_days) !== Number(saved.hit_retention_days) ||
      Number(draftForm.non_hit_retention_days) !== Number(saved.non_hit_retention_days)
    ) {
      dirty.add('retention')
    }

    return dirty
  })

  const isDirty = computed(() => dirtyTabs.value.size > 0)

  function clearValidationErrors() {
    fieldErrors.value = {}
    errorTabs.value = new Set()
  }

  function applySavedConfig(config: ContentModerationConfig) {
    rawSavedConfig.value = config
    const snapshot = normalizeConfigToSnapshot(config, defaultBlockMessage())
    savedConfig.value = snapshot
    loadEngineDrafts(config)
    hydrateDraft(draftForm, snapshot)
    clearValidationErrors()
    options.onResetTransientApiKeys(false)
  }

  function resetDraftFromSaved() {
    if (rawSavedConfig.value) {
      loadEngineDrafts(rawSavedConfig.value)
    }
    hydrateDraft(draftForm, savedConfig.value)
    clearValidationErrors()
    options.onResetTransientApiKeys(true)
  }

  function toggleGroup(groupID: number) {
    const index = draftForm.group_ids.indexOf(groupID)
    if (index >= 0) {
      draftForm.group_ids.splice(index, 1)
    } else {
      draftForm.group_ids.push(groupID)
    }
  }

  function isGroupSelected(groupID: number): boolean {
    return draftForm.group_ids.includes(groupID)
  }

  function selectGroups(groupIDs: number[]) {
    const merged = new Set(draftForm.group_ids)
    for (const id of groupIDs) {
      merged.add(id)
    }
    draftForm.group_ids = Array.from(merged)
  }

  function clearSelectedGroups() {
    draftForm.group_ids = []
  }

  function setModelFilterType(type: ContentModerationModelFilterType) {
    draftForm.model_filter_type = type
    if (type === 'all') {
      draftForm.model_filter_models = []
    }
  }

  function resetRiskThresholds() {
    draftForm.thresholds = { ...riskThresholdDefaults }
  }

  function applyThresholdPreset(preset: RiskThresholdPreset) {
    draftForm.thresholds = { ...riskThresholdPresets[preset] }
  }

  function resetSingleThreshold(category: string) {
    if (category in riskThresholdDefaults) {
      draftForm.thresholds[category] = riskThresholdDefaults[category]
    }
  }

  async function saveConfig(): Promise<{ ok: boolean; firstErrorTab?: RiskControlSettingsTab }> {
    const validation = validateRiskControlForm(draftForm, t)
    fieldErrors.value = validation.errors
    errorTabs.value = validation.errorTabs

    if (!validation.valid) {
      const firstMessage = Object.values(validation.errors)[0] || t('admin.riskControl.validation.fixErrors')
      appStore.showError(firstMessage)
      return { ok: false, firstErrorTab: validation.firstErrorTab }
    }

    saving.value = true
    try {
      const modelFilterPayload = buildModelFilterPayload(
        draftForm.model_filter_type,
        draftForm.model_filter_models,
      )
      const payload: UpdateContentModerationConfig = {
        enabled: draftForm.enabled,
        mode: draftForm.mode,
        engine: draftForm.engine,
        base_url: draftForm.base_url,
        model: draftForm.model,
        proxy_id: draftForm.proxy_id ?? 0,
        timeout_ms: Number(draftForm.timeout_ms),
        retry_count: Number(draftForm.retry_count),
        sample_rate: Number(draftForm.sample_rate),
        all_groups: draftForm.all_groups,
        group_ids: draftForm.all_groups ? [] : [...draftForm.group_ids],
        record_non_hits: draftForm.record_non_hits,
        clear_api_key: draftForm.clear_api_key,
        worker_count: Number(draftForm.worker_count),
        queue_size: Number(draftForm.queue_size),
        block_status: Number(draftForm.block_status),
        block_message: draftForm.block_message || defaultBlockMessage(),
        email_on_hit: draftForm.email_on_hit,
        auto_ban_enabled: draftForm.auto_ban_enabled,
        cyber_policy_exclude_from_ban_count: draftForm.cyber_policy_exclude_from_ban_count,
        ban_threshold: Number(draftForm.ban_threshold) || 10,
        violation_window_hours: Number(draftForm.violation_window_hours) || 720,
        hit_retention_days: Number(draftForm.hit_retention_days),
        non_hit_retention_days: Number(draftForm.non_hit_retention_days),
        pre_hash_check_enabled: draftForm.pre_hash_check_enabled,
        thresholds: buildRiskThresholdPayload(draftForm.thresholds),
        blocked_keywords: validation.parsedKeywords,
        keyword_blocking_mode: draftForm.keyword_blocking_mode,
        model_filter: modelFilterPayload,
      }

      if (validation.parsedApiKeys.length > 0) {
        payload.api_keys = validation.parsedApiKeys
        payload.api_keys_mode = draftForm.api_keys_mode
        payload.clear_api_key = false
      }
      if (
        !payload.clear_api_key &&
        draftForm.api_keys_mode !== 'replace' &&
        options.pendingDeleteApiKeyHashes.value.length > 0
      ) {
        payload.delete_api_key_hashes = [...options.pendingDeleteApiKeyHashes.value]
      }

      const engineConfigs = inactiveEnginePayload()
      if (engineConfigs) {
        payload.engine_configs = engineConfigs
      }

      const updated = await riskControlAPI.updateConfig(payload)
      applySavedConfig(updated)
      appStore.showSuccess(t('admin.riskControl.saved'))
      return { ok: true }
    } catch (err: unknown) {
      appStore.showError(extractApiErrorMessage(err, t('admin.riskControl.saveFailed')))
      return { ok: false }
    } finally {
      saving.value = false
    }
  }

  return {
    savedConfig,
    draftForm,
    saving,
    savedEngine,
    activeEngineDefaults,
    fieldErrors,
    errorTabs,
    dirtyTabs,
    isDirty,
    applySavedConfig,
    resetDraftFromSaved,
    switchModerationEngine,
    toggleGroup,
    isGroupSelected,
    selectGroups,
    clearSelectedGroups,
    setModelFilterType,
    resetRiskThresholds,
    applyThresholdPreset,
    resetSingleThreshold,
    saveConfig,
  }
}
