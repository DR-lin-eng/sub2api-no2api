import { describe, expect, it } from 'vitest'

import {
  normalizeNonNegativeNumberOnBlur,
  normalizePositiveIntOnBlur,
  resolveNonNegativeNumberInput,
  resolveOptionalPositiveIntInput,
  resolvePositiveIntInput,
} from '../numberInput'

describe('account numeric input helpers', () => {
  it('keeps cleared fields blank through blur and resolves defaults at submission', () => {
    expect(normalizePositiveIntOnBlur('')).toBeNull()
    expect(normalizeNonNegativeNumberOnBlur('')).toBeNull()
    expect(resolvePositiveIntInput('', 1)).toBe(1)
    expect(resolveNonNegativeNumberInput('', 1)).toBe(1)
  })

  it('normalizes positive integers and preserves a literal zero multiplier', () => {
    expect(normalizePositiveIntOnBlur('3.9')).toBe(3)
    expect(resolveOptionalPositiveIntInput('0')).toBeNull()
    expect(resolveNonNegativeNumberInput('0')).toBe(0)
  })
})
