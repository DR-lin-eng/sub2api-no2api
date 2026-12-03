import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useAccountColumnPreferences } from '@/features/admin-accounts/presentation/composables/useAccountColumnPreferences'

describe('useAccountColumnPreferences', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('defaults to operations preset and standard row density', () => {
    const params: Record<string, unknown> = {}
    const prefs = useAccountColumnPreferences({
      getParams: () => params,
      refreshTodayStats: vi.fn().mockResolvedValue(undefined),
      reloadAccounts: vi.fn().mockResolvedValue(undefined)
    })
    prefs.loadSavedColumns()

    expect(prefs.activeViewPreset.value).toBe('operations')
    expect(prefs.rowDensity.value).toBe('standard')
    expect(prefs.estimateRowHeight.value).toBe(120)
    expect(prefs.isColumnVisible('status')).toBe(true)
    expect(prefs.isColumnVisible('usage')).toBe(true)
    expect(prefs.isColumnVisible('scheduler_score')).toBe(false)
    expect(prefs.isColumnVisible('upstream_billing_rate')).toBe(false)
  })

  it('applies quota and billing presets and reloads when server-backed columns change', () => {
    const params: Record<string, unknown> = {}
    const refreshTodayStats = vi.fn().mockResolvedValue(undefined)
    const reloadAccounts = vi.fn().mockResolvedValue(undefined)
    const prefs = useAccountColumnPreferences({
      getParams: () => params,
      refreshTodayStats,
      reloadAccounts
    })
    prefs.loadSavedColumns()

    prefs.applyViewPreset('quota')
    expect(prefs.activeViewPreset.value).toBe('quota')
    expect(prefs.isColumnVisible('hourly_usage')).toBe(true)
    expect(params.include_hourly_usage).toBe('1')
    expect(reloadAccounts).toHaveBeenCalledTimes(1)

    prefs.applyViewPreset('billing')
    expect(prefs.activeViewPreset.value).toBe('billing')
    expect(prefs.isColumnVisible('upstream_billing_rate')).toBe(true)
    expect(prefs.isColumnVisible('rate_multiplier')).toBe(true)
    expect(params.include_hourly_usage).toBe('0')
    expect(reloadAccounts).toHaveBeenCalledTimes(2)

    prefs.toggleColumn('proxy')
    expect(prefs.activeViewPreset.value).toBe('custom')

    prefs.setRowDensity('compact')
    expect(prefs.rowDensity.value).toBe('compact')
    expect(prefs.estimateRowHeight.value).toBe(88)
    expect(localStorage.getItem('account-table-density')).toBe('compact')

    prefs.resetColumnPreferences()
    expect(prefs.activeViewPreset.value).toBe('operations')
    expect(prefs.rowDensity.value).toBe('standard')
  })
})
