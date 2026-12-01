import { describe, expect, it } from 'vitest'
import {
  WEEKLY_WINDOW_MINUTES,
  estimateWeeklyWindowTotalCost,
  estimateWindowTotalCost,
} from '@/features/admin-accounts/presentation/usageWindowCostEstimate'

const stats = (cost: number) => ({ requests: 10, tokens: 1000, cost })

describe('usageWindowCostEstimate', () => {
  it('projects cost at full utilization', () => {
    expect(estimateWindowTotalCost(25, stats(5))).toBeCloseTo(20)
  })

  it('returns null for missing or non-positive inputs', () => {
    expect(estimateWindowTotalCost(0, stats(5))).toBeNull()
    expect(estimateWindowTotalCost(50, stats(0))).toBeNull()
    expect(estimateWindowTotalCost(undefined, stats(5))).toBeNull()
    expect(estimateWindowTotalCost(50, null)).toBeNull()
    expect(estimateWindowTotalCost(Number.NaN, stats(5))).toBeNull()
  })

  it('only estimates weekly windows', () => {
    expect(estimateWeeklyWindowTotalCost(WEEKLY_WINDOW_MINUTES, 50, stats(3))).toBeCloseTo(6)
    expect(estimateWeeklyWindowTotalCost(300, 50, stats(3))).toBeNull()
  })
})
