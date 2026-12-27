export type NumericInputValue = number | string | null | undefined

export function isBlankNumericInput(value: NumericInputValue): boolean {
  if (value === null || value === undefined) return true
  if (typeof value === 'string') return value.trim() === ''
  return Number.isNaN(value)
}

export function resolvePositiveIntInput(value: NumericInputValue, fallback = 1): number {
  if (isBlankNumericInput(value)) return fallback
  const parsed = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(parsed) ? Math.max(1, Math.trunc(parsed)) : fallback
}

export function normalizePositiveIntOnBlur(value: NumericInputValue): number | null {
  if (isBlankNumericInput(value)) return null
  const parsed = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(parsed) ? Math.max(1, Math.trunc(parsed)) : null
}

export function resolveOptionalPositiveIntInput(value: NumericInputValue): number | null {
  if (isBlankNumericInput(value)) return null
  const parsed = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(parsed) || parsed < 1) return null
  return Math.trunc(parsed)
}

export function resolveNonNegativeNumberInput(value: NumericInputValue, fallback = 1): number {
  if (isBlankNumericInput(value)) return fallback
  const parsed = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(parsed) ? Math.max(0, parsed) : fallback
}

export function normalizeNonNegativeNumberOnBlur(value: NumericInputValue): number | null {
  if (isBlankNumericInput(value)) return null
  const parsed = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(parsed) ? Math.max(0, parsed) : null
}
