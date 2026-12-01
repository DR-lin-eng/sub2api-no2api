export interface OpenAICredits {
  has_credits: boolean
  unlimited: boolean
  balance: string | null
}

export interface OpenAICreditsSnapshot {
  credits: OpenAICredits
  fetched_at: number
}

// Codex reports the spendable credit balance as a nullable decimal string.
// Anything else is treated as unknown rather than shown as zero.
export function readOpenAICredits(raw: unknown): OpenAICredits | null {
  if (!raw || typeof raw !== 'object') return null
  const value = raw as Record<string, unknown>
  if (typeof value.has_credits !== 'boolean' || typeof value.unlimited !== 'boolean') return null
  let balance: string | null = null
  if (typeof value.balance === 'string') balance = value.balance
  else if (typeof value.balance === 'number' && Number.isFinite(value.balance)) balance = String(value.balance)
  else if (value.balance != null) return null
  return { has_credits: value.has_credits, unlimited: value.unlimited, balance }
}
