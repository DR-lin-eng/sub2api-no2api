import type { Account } from '@/types'

// Mirror account probe routing for form fields. The request still sends the
// public model ID so the backend resolves the mapping against current data.
export function resolveOpenAIAccountTestModel(account: Account | null, model: string): string {
  const id = model.trim()
  if (!id || account?.platform !== 'openai') return id

  const passthrough = account.extra?.openai_passthrough
  if (typeof passthrough === 'boolean' ? passthrough : account.extra?.openai_oauth_passthrough === true) {
    return id
  }

  const rawMapping = account.credentials?.model_mapping
  if (!rawMapping || typeof rawMapping !== 'object' || Array.isArray(rawMapping)) return id
  const mapping = rawMapping as Record<string, unknown>
  const exact = mapping[id]
  if (typeof exact === 'string') return exact.trim() || id

  let longestMatch = 0
  let mapped = ''
  for (const [pattern, target] of Object.entries(mapping)) {
    if (typeof target === 'string' && pattern.length > longestMatch && pattern.endsWith('*') && id.startsWith(pattern.slice(0, -1))) {
      longestMatch = pattern.length
      mapped = target.trim()
    }
  }
  return mapped || id
}
