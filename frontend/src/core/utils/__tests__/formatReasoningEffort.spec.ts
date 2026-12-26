import { describe, expect, it } from 'vitest'
import { formatReasoningEffort } from '@/core/utils/format'

describe('formatReasoningEffort', () => {
  it('renders the persistent GPT-6.3 effort label consistently', () => {
    expect(formatReasoningEffort('persistent')).toBe('Persistent')
    expect(formatReasoningEffort('PERSISTENT')).toBe('Persistent')
    expect(formatReasoningEffort('')).toBe('-')
  })
})
