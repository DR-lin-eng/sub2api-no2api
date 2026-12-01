import { describe, expect, it } from 'vitest'

import {
  isValidHeaderOverrideTemplate,
  validateHeaderOverrideRows,
} from '@/features/admin-accounts/presentation/credentialsBuilder'

describe('header override identity variables', () => {
  it('accepts known variables and rejects malformed or unknown ones', () => {
    expect(isValidHeaderOverrideTemplate('u={{ user_id }};r={{request_id}}')).toBe(true)
    expect(isValidHeaderOverrideTemplate('{{email}}')).toBe(false)
    expect(isValidHeaderOverrideTemplate('{{user_id')).toBe(false)
    expect(validateHeaderOverrideRows([{ name: 'x-user', value: '{{user_id}}' }])).toBeNull()
    expect(validateHeaderOverrideRows([{ name: 'x-user', value: '{{uid}}' }])).toBe('invalidVariable')
  })

  it('rejects variables when the account type cannot report identity', () => {
    expect(
      validateHeaderOverrideRows([{ name: 'x-user', value: '{{user_id}}' }], { allowVariables: false }),
    ).toBe('variableNotAllowed')
    expect(validateHeaderOverrideRows([{ name: 'x-a', value: 'fixed' }], { allowVariables: false })).toBeNull()
  })
})
