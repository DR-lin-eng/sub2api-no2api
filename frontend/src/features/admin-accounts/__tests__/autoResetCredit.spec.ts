import { describe, expect, it } from 'vitest'
import type { Account } from '@/types'
import { applyAutoResetCredit, autoResetCreditError, readAutoResetCredit } from '../presentation/accountAutoResetCredit'

describe('automatic reset credit settings', () => {
  it('keeps old accounts disabled with both windows selected', () => {
    expect(readAutoResetCredit()).toEqual({ enabled: false, selected5h: true, selected7d: true, threshold5h: 100, threshold7d: 100 })
  })
  it('requires a selected window and only validates selected thresholds', () => {
    const draft = { ...readAutoResetCredit(), enabled: true, selected5h: false, selected7d: false }
    expect(autoResetCreditError(draft)).toBe('conditionRequired')
    draft.selected7d = true
    draft.threshold5h = Number.NaN
    expect(autoResetCreditError(draft)).toBeNull()
    draft.threshold7d = 100.1
    expect(autoResetCreditError(draft)).toBe('thresholdInvalid')
  })
  it('saves 7d-only without persisting stale runtime or an invalid disabled draft', () => {
    const account = { platform: 'openai', type: 'oauth', extra: { auto_reset_credit_5h_threshold: 0.95 } } as Account
    const draft = { ...readAutoResetCredit(account.extra), enabled: true, selected5h: false, threshold5h: Number.NaN }
    const extra: Record<string, unknown> = { codex_auto_reset_credit_state: { status: 'success' }, untouched: true }
    applyAutoResetCredit(extra, account, draft)
    expect(extra).toMatchObject({ auto_reset_credit_enabled: true, auto_reset_credit_5h_disabled: true, auto_reset_credit_7d_disabled: false, auto_reset_credit_5h_threshold: 0.95, auto_reset_credit_7d_threshold: 1, untouched: true })
    expect(extra).not.toHaveProperty('codex_auto_reset_credit_state')
  })
  it.each([{ platform: 'openai', type: 'apikey' }, { platform: 'anthropic', type: 'oauth' }, { platform: 'openai', type: 'oauth', parent_account_id: 9 }])('strips automatic state from ineligible accounts %j', (shape) => {
    const extra = { auto_reset_credit_enabled: true, codex_auto_reset_credit_state: { status: 'checking' }, untouched: true }
    applyAutoResetCredit(extra, shape as Account, readAutoResetCredit())
    expect(extra).toEqual({ untouched: true })
  })
})
