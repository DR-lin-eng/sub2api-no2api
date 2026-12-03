import type {
  ContentModerationModelFilterType,
  KeywordBlockingMode,
} from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'
import type { RiskControlSettingsTab } from '@/features/admin-risk-control/presentation/composables/useRiskControlOptions'
import {
  buildModelFilterPayload,
  clampPercent,
  parseApiKeys,
  parseBlockedKeywords,
  riskThresholdCategories,
  riskThresholdDefaults,
} from '@/features/admin-risk-control/presentation/composables/riskControlFormResolvers'

export const BLOCKED_KEYWORD_MAX = 10000
export const BLOCKED_KEYWORD_MAX_LENGTH = 200
export const MODEL_FILTER_MAX_MODELS = 1000

export type RiskThresholdPreset = 'strict' | 'balanced' | 'relaxed'

export const riskThresholdPresets: Record<RiskThresholdPreset, Record<string, number>> = {
  strict: Object.fromEntries(
    riskThresholdCategories.map((category) => [
      category,
      Number(clampPercent(Math.max(5, riskThresholdDefaults[category] - 15)).toFixed(1)),
    ]),
  ),
  balanced: { ...riskThresholdDefaults },
  relaxed: Object.fromEntries(
    riskThresholdCategories.map((category) => [
      category,
      Number(clampPercent(Math.min(99, riskThresholdDefaults[category] + 15)).toFixed(1)),
    ]),
  ),
}

export interface RiskControlValidatableForm {
  base_url: string
  timeout_ms: number
  retry_count: number
  sample_rate: number
  api_keys_text: string
  api_keys_mode: 'append' | 'replace'
  clear_api_key: boolean
  worker_count: number
  queue_size: number
  block_status: number
  auto_ban_enabled: boolean
  ban_threshold: number
  violation_window_hours: number
  hit_retention_days: number
  non_hit_retention_days: number
  thresholds: Record<string, number>
  blocked_keywords_text: string
  keyword_blocking_mode: KeywordBlockingMode
  model_filter_type: ContentModerationModelFilterType
  model_filter_models: string[]
}

export type RiskControlFieldErrors = Partial<Record<string, string>>

export interface RiskControlValidationResult {
  valid: boolean
  errors: RiskControlFieldErrors
  errorTabs: Set<RiskControlSettingsTab>
  firstErrorTab?: RiskControlSettingsTab
  parsedKeywords: string[]
  parsedApiKeys: string[]
}

type TranslateFn = (key: string, params?: Record<string, string | number>) => string

const TAB_ORDER: RiskControlSettingsTab[] = [
  'basic',
  'sandbox',
  'scope',
  'runtime',
  'response',
  'riskThresholds',
  'keywords',
  'retention',
]

function isIntegerInRange(value: unknown, min: number, max: number): boolean {
  if (value === '' || value === null || value === undefined) return false
  const num = Number(value)
  return Number.isInteger(num) && num >= min && num <= max
}

function isValidHttpUrl(value: string): boolean {
  try {
    const parsed = new URL(value)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:'
  } catch {
    return false
  }
}

export function validateRiskControlForm(
  form: RiskControlValidatableForm,
  t: TranslateFn,
): RiskControlValidationResult {
  const errors: RiskControlFieldErrors = {}
  const errorTabs = new Set<RiskControlSettingsTab>()

  const addError = (tab: RiskControlSettingsTab, field: string, message: string) => {
    if (!errors[field]) {
      errors[field] = message
    }
    errorTabs.add(tab)
  }

  const trimmedBaseUrl = form.base_url.trim()
  if (trimmedBaseUrl !== '' && !isValidHttpUrl(trimmedBaseUrl)) {
    addError('basic', 'base_url', t('admin.riskControl.validation.invalidUrl'))
  }

  if (!isIntegerInRange(form.timeout_ms, 500, 30000)) {
    addError('basic', 'timeout_ms', t('admin.riskControl.validation.integerRange', { min: 500, max: 30000 }))
  }
  if (!isIntegerInRange(form.retry_count, 0, 5)) {
    addError('basic', 'retry_count', t('admin.riskControl.validation.integerRange', { min: 0, max: 5 }))
  }
  if (!isIntegerInRange(form.sample_rate, 0, 100)) {
    addError('basic', 'sample_rate', t('admin.riskControl.validation.integerRange', { min: 0, max: 100 }))
  }

  const parsedApiKeys = parseApiKeys(form.api_keys_text)
  if (!form.clear_api_key && form.api_keys_mode === 'replace' && parsedApiKeys.length === 0) {
    addError('basic', 'api_keys_text', t('admin.riskControl.apiKeysReplaceNoInput'))
  }

  const modelFilter = buildModelFilterPayload(form.model_filter_type, form.model_filter_models)
  if (modelFilter.type !== 'all' && modelFilter.models.length === 0) {
    addError('scope', 'model_filter_models', t('admin.riskControl.modelFilterModelsRequired'))
  } else if (modelFilter.models.length > MODEL_FILTER_MAX_MODELS) {
    addError(
      'scope',
      'model_filter_models',
      t('admin.riskControl.validation.modelFilterMax', { max: MODEL_FILTER_MAX_MODELS }),
    )
  }

  if (!isIntegerInRange(form.worker_count, 1, 32)) {
    addError('runtime', 'worker_count', t('admin.riskControl.validation.integerRange', { min: 1, max: 32 }))
  }
  if (!isIntegerInRange(form.queue_size, 100, 100000)) {
    addError('runtime', 'queue_size', t('admin.riskControl.validation.integerRange', { min: 100, max: 100000 }))
  }

  if (!isIntegerInRange(form.block_status, 400, 599)) {
    addError('response', 'block_status', t('admin.riskControl.validation.integerRange', { min: 400, max: 599 }))
  }
  if (form.auto_ban_enabled) {
    if (!isIntegerInRange(form.ban_threshold, 1, 1000)) {
      addError('response', 'ban_threshold', t('admin.riskControl.validation.integerRange', { min: 1, max: 1000 }))
    }
    if (!isIntegerInRange(form.violation_window_hours, 1, 8760)) {
      addError(
        'response',
        'violation_window_hours',
        t('admin.riskControl.validation.integerRange', { min: 1, max: 8760 }),
      )
    }
  }

  for (const category of riskThresholdCategories) {
    const raw = form.thresholds[category]
    const num = Number(raw)
    if (raw === undefined || raw === null || (raw as unknown) === '' || !Number.isFinite(num) || num < 0 || num > 100) {
      addError(
        'riskThresholds',
        `threshold:${category}`,
        t('admin.riskControl.validation.numberRange', { min: 0, max: 100 }),
      )
    }
  }

  const parsedKeywords = parseBlockedKeywords(form.blocked_keywords_text)
  if (parsedKeywords.length > BLOCKED_KEYWORD_MAX) {
    addError(
      'keywords',
      'blocked_keywords_text',
      t('admin.riskControl.validation.blockedKeywordsMax', { max: BLOCKED_KEYWORD_MAX }),
    )
  } else {
    const tooLong = parsedKeywords.find((keyword) => Array.from(keyword).length > BLOCKED_KEYWORD_MAX_LENGTH)
    if (tooLong) {
      addError(
        'keywords',
        'blocked_keywords_text',
        t('admin.riskControl.validation.blockedKeywordTooLong', { max: BLOCKED_KEYWORD_MAX_LENGTH }),
      )
    }
  }

  if (!isIntegerInRange(form.hit_retention_days, 1, 3650)) {
    addError('retention', 'hit_retention_days', t('admin.riskControl.validation.integerRange', { min: 1, max: 3650 }))
  }
  if (!isIntegerInRange(form.non_hit_retention_days, 1, 3)) {
    addError('retention', 'non_hit_retention_days', t('admin.riskControl.validation.integerRange', { min: 1, max: 3 }))
  }

  const firstErrorTab = TAB_ORDER.find((tab) => errorTabs.has(tab))
  return {
    valid: errorTabs.size === 0,
    errors,
    errorTabs,
    firstErrorTab,
    parsedKeywords,
    parsedApiKeys,
  }
}
