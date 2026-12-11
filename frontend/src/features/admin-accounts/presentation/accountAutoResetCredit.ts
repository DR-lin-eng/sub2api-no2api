import type { Account } from '@/types'

export interface AutoResetCreditDraft {
  enabled: boolean
  selected5h: boolean
  selected7d: boolean
  threshold5h: number
  threshold7d: number
}
const validThreshold = (value: number) => Number.isFinite(value) && value >= 0.1 && value <= 100

export function readAutoResetCredit(extra?: Account['extra']): AutoResetCreditDraft {
  return {
    enabled: extra?.auto_reset_credit_enabled === true,
    selected5h: extra?.auto_reset_credit_5h_disabled !== true,
    selected7d: extra?.auto_reset_credit_7d_disabled !== true,
    threshold5h: typeof extra?.auto_reset_credit_5h_threshold === 'number' ? extra.auto_reset_credit_5h_threshold * 100 : 100,
    threshold7d: typeof extra?.auto_reset_credit_7d_threshold === 'number' ? extra.auto_reset_credit_7d_threshold * 100 : 100,
  }
}
export function autoResetCreditError(draft: AutoResetCreditDraft): string | null {
  if (!draft.enabled) return null
  if (!draft.selected5h && !draft.selected7d) return 'conditionRequired'
  if ((draft.selected5h && !validThreshold(draft.threshold5h)) || (draft.selected7d && !validThreshold(draft.threshold7d))) return 'thresholdInvalid'
  return null
}
export function applyAutoResetCredit(extra: Record<string, unknown>, account: Account, draft?: AutoResetCreditDraft) {
  delete extra.codex_auto_reset_credit_state
  if (account.platform !== 'openai' || account.type !== 'oauth' || account.parent_account_id != null) {
    for (const key of Object.keys(extra)) if (key.startsWith('auto_reset_credit_')) delete extra[key]
    return
  }
  if (!draft) return
  extra.auto_reset_credit_enabled = draft.enabled
  extra.auto_reset_credit_5h_disabled = !draft.selected5h
  extra.auto_reset_credit_7d_disabled = !draft.selected7d
  for (const [window, value] of [['5h', draft.threshold5h], ['7d', draft.threshold7d]] as const) {
    const key = `auto_reset_credit_${window}_threshold`
    const saved = account.extra?.[key]
    if (validThreshold(value)) extra[key] = value / 100
    else if (typeof saved === 'number' && validThreshold(saved * 100)) extra[key] = saved
    else delete extra[key]
  }
}
