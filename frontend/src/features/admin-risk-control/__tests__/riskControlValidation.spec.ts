import { describe, expect, it } from 'vitest'
import { riskThresholdDefaults } from '@/features/admin-risk-control/presentation/composables/riskControlFormResolvers'
import {
  BLOCKED_KEYWORD_MAX,
  riskThresholdPresets,
  validateRiskControlForm,
  type RiskControlValidatableForm,
} from '@/features/admin-risk-control/presentation/composables/riskControlValidation'

const t = (key: string, params?: Record<string, string | number>) =>
  key.replace(/\{(\w+)\}/g, (_, token) => String(params?.[token] ?? `{${token}}`))

function validForm(): RiskControlValidatableForm {
  return {
    base_url: 'https://api.openai.com',
    timeout_ms: 3000,
    retry_count: 2,
    sample_rate: 100,
    api_keys_text: '',
    api_keys_mode: 'append',
    clear_api_key: false,
    worker_count: 4,
    queue_size: 32768,
    block_status: 403,
    auto_ban_enabled: true,
    ban_threshold: 10,
    violation_window_hours: 720,
    hit_retention_days: 180,
    non_hit_retention_days: 3,
    thresholds: { ...riskThresholdDefaults },
    blocked_keywords_text: '',
    keyword_blocking_mode: 'keyword_and_api',
    model_filter_type: 'all',
    model_filter_models: [],
  }
}

describe('validateRiskControlForm', () => {
  it('accepts valid defaults including sample_rate=0 and retry_count=0', () => {
    const form = validForm()
    form.sample_rate = 0
    form.retry_count = 0

    const result = validateRiskControlForm(form, t)
    expect(result.valid).toBe(true)
    expect(result.errors).toEqual({})
    expect(result.errorTabs.size).toBe(0)
  })

  it('catches numeric out-of-range fields and reports firstErrorTab in tab order', () => {
    const form = validForm()
    form.timeout_ms = 100
    form.sample_rate = 120
    form.worker_count = 64
    form.queue_size = 50
    form.block_status = 200
    form.non_hit_retention_days = 10

    const result = validateRiskControlForm(form, t)
    expect(result.valid).toBe(false)
    expect(result.errors.timeout_ms).toBeDefined()
    expect(result.errors.sample_rate).toBeDefined()
    expect(result.errors.worker_count).toBeDefined()
    expect(result.errors.queue_size).toBeDefined()
    expect(result.errors.block_status).toBeDefined()
    expect(result.errors.non_hit_retention_days).toBeDefined()
    expect(result.firstErrorTab).toBe('basic')
    expect(Array.from(result.errorTabs)).toEqual(
      expect.arrayContaining(['basic', 'runtime', 'response', 'retention']),
    )
  })

  it('skips ban_threshold and violation_window_hours validation when auto_ban_enabled is false', () => {
    const form = validForm()
    form.auto_ban_enabled = false
    form.ban_threshold = 0
    form.violation_window_hours = 0

    const result = validateRiskControlForm(form, t)
    expect(result.valid).toBe(true)
  })

  it('rejects blocked keywords exceeding BLOCKED_KEYWORD_MAX or max rune length', () => {
    const form = validForm()
    form.blocked_keywords_text = Array.from({ length: BLOCKED_KEYWORD_MAX + 1 }, (_, i) => `kw-${i}`).join('\n')

    const overMax = validateRiskControlForm(form, t)
    expect(overMax.valid).toBe(false)
    expect(overMax.errors.blocked_keywords_text).toBeDefined()
    expect(overMax.firstErrorTab).toBe('keywords')

    const tooLongForm = validForm()
    tooLongForm.blocked_keywords_text = 'a'.repeat(201)
    const tooLong = validateRiskControlForm(tooLongForm, t)
    expect(tooLong.valid).toBe(false)
    expect(tooLong.errors.blocked_keywords_text).toBeDefined()
  })

  it('provides strict, balanced, and relaxed threshold presets clamped within [0, 100]', () => {
    expect(riskThresholdPresets.balanced).toEqual(riskThresholdDefaults)
    expect(riskThresholdPresets.strict.harassment).toBeLessThan(riskThresholdDefaults.harassment)
    expect(riskThresholdPresets.relaxed.sexual).toBeGreaterThan(riskThresholdDefaults.sexual)
    for (const preset of Object.values(riskThresholdPresets)) {
      for (const value of Object.values(preset)) {
        expect(value).toBeGreaterThanOrEqual(0)
        expect(value).toBeLessThanOrEqual(100)
      }
    }
  })
})
