import {
  resolveNonNegativeNumberInput,
  resolveOptionalPositiveIntInput,
  resolvePositiveIntInput,
} from '@/core/utils/numberInput'
import type { CreateAccountFormState } from './accountEditorContext'

export function createAccountNumbers(form: CreateAccountFormState) {
  return {
    concurrency: resolvePositiveIntInput(form.concurrency),
    load_factor: resolveOptionalPositiveIntInput(form.load_factor) ?? undefined,
    priority: resolvePositiveIntInput(form.priority),
    rate_multiplier: resolveNonNegativeNumberInput(form.rate_multiplier),
  }
}
