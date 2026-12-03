import { describe, expect, it } from 'vitest'
import {
  isSameCPACapacity,
  shouldReplaceAutoRefreshRow
} from '@/features/admin-accounts/presentation/composables/useAccountsAutoRefresh'
import type { Account, CPACapacityStatus } from '@/types'

const baseCapacity: CPACapacityStatus = {
  total_credentials: 10,
  enabled_credentials: 8,
  abnormal_credentials: 1,
  available_credentials: 7,
  capacity_credentials: 7,
  effective_concurrency: 14,
  concurrency_per_credential: 2,
  exclude_abnormal_credentials: true,
  fetched_at: '2026-12-03T10:00:00Z',
  state: 'fresh'
}

const baseAccount = {
  id: 1,
  name: 'acc-1',
  platform: 'openai',
  type: 'oauth',
  status: 'active',
  schedulable: true,
  updated_at: '2026-12-03T10:00:00Z',
  current_concurrency: 1,
  cpa_capacity: { ...baseCapacity }
} as unknown as Account

describe('useAccountsAutoRefresh shallow comparisons', () => {
  it('compares CPACapacityStatus fields without JSON.stringify', () => {
    expect(isSameCPACapacity(undefined, undefined)).toBe(true)
    expect(isSameCPACapacity(baseCapacity, { ...baseCapacity })).toBe(true)
    expect(isSameCPACapacity(baseCapacity, { ...baseCapacity, available_credentials: 6 })).toBe(false)
    expect(isSameCPACapacity(baseCapacity, { ...baseCapacity, state: 'stale' })).toBe(false)
    expect(isSameCPACapacity(baseCapacity, null)).toBe(false)
  })

  it('detects row changes accurately for incremental auto-refresh merges', () => {
    expect(shouldReplaceAutoRefreshRow(baseAccount, { ...baseAccount, cpa_capacity: { ...baseCapacity } })).toBe(false)
    expect(
      shouldReplaceAutoRefreshRow(baseAccount, {
        ...baseAccount,
        cpa_capacity: { ...baseCapacity, abnormal_credentials: 2 }
      })
    ).toBe(true)
    expect(shouldReplaceAutoRefreshRow(baseAccount, { ...baseAccount, current_concurrency: 2 })).toBe(true)
  })
})
