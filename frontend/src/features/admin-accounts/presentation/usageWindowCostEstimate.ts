import type { UsageProgress, WindowStats } from '@/types'

/** Minutes in a 7-day usage window. */
export const WEEKLY_WINDOW_MINUTES = 7 * 24 * 60

/**
 * Projects the account cost at 100% utilization from the locally billed window
 * cost and the upstream-reported utilization. Returns null when either input is
 * missing, non-finite or non-positive so the UI never shows a misleading value.
 */
export function estimateWindowTotalCost(
  utilization: number | null | undefined,
  stats: WindowStats | null | undefined,
): number | null {
  const currentCost = stats?.cost
  if (
    typeof utilization !== 'number' ||
    typeof currentCost !== 'number' ||
    !Number.isFinite(utilization) ||
    !Number.isFinite(currentCost) ||
    utilization <= 0 ||
    currentCost <= 0
  ) {
    return null
  }
  const estimate = (currentCost * 100) / utilization
  return Number.isFinite(estimate) && estimate > 0 ? estimate : null
}

/** Only weekly windows show the estimate, matching the upstream behavior. */
export function estimateWeeklyWindowTotalCost(
  windowDurationMins: number,
  utilization: number | null | undefined,
  stats: WindowStats | null | undefined,
): number | null {
  if (windowDurationMins !== WEEKLY_WINDOW_MINUTES) return null
  return estimateWindowTotalCost(utilization, stats)
}

/** Estimate for a usage window DTO; unknown utilization never yields a value. */
export function estimateUsageWindowTotalCost(
  window: UsageProgress | null | undefined,
): number | null {
  if (!window || window.utilization_unknown) return null
  return estimateWindowTotalCost(window.utilization, window.window_stats)
}
