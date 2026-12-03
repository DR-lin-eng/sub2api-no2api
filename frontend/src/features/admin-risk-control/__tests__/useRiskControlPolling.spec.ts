import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import { mount } from '@vue/test-utils'
import { useRiskControlPolling } from '@/features/admin-risk-control/presentation/composables/useRiskControlPolling'

function mountPolling(options: {
  loadInitial: () => void | Promise<void>
  refreshStatus: (silent: boolean) => void | Promise<void>
  intervalMs?: number
}) {
  const Comp = defineComponent({
    setup() {
      useRiskControlPolling(options)
      return () => null
    },
  })
  return mount(Comp)
}

describe('useRiskControlPolling', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    Object.defineProperty(document, 'hidden', {
      configurable: true,
      get: () => false,
    })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('prevents overlapping status polls while an in-flight request is pending', async () => {
    let resolveFirst!: () => void
    const loadInitial = vi.fn()
    const refreshStatus = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          resolveFirst = resolve
        }),
    )

    const wrapper = mountPolling({ loadInitial, refreshStatus, intervalMs: 15_000 })
    expect(loadInitial).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(15_000)
    expect(refreshStatus).toHaveBeenCalledTimes(1)

    // Still in-flight: subsequent ticks must be skipped
    await vi.advanceTimersByTimeAsync(30_000)
    expect(refreshStatus).toHaveBeenCalledTimes(1)

    resolveFirst()
    await Promise.resolve()
    await Promise.resolve()

    await vi.advanceTimersByTimeAsync(15_000)
    expect(refreshStatus).toHaveBeenCalledTimes(2)

    wrapper.unmount()
  })

  it('pauses polling while document is hidden and refreshes immediately upon returning visible', async () => {
    let hidden = false
    Object.defineProperty(document, 'hidden', {
      configurable: true,
      get: () => hidden,
    })

    const loadInitial = vi.fn()
    const refreshStatus = vi.fn().mockResolvedValue(undefined)
    const wrapper = mountPolling({ loadInitial, refreshStatus, intervalMs: 15_000 })

    hidden = true
    document.dispatchEvent(new Event('visibilitychange'))

    await vi.advanceTimersByTimeAsync(60_000)
    expect(refreshStatus).toHaveBeenCalledTimes(0)

    hidden = false
    document.dispatchEvent(new Event('visibilitychange'))
    await Promise.resolve()
    expect(refreshStatus).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(15_000)
    expect(refreshStatus).toHaveBeenCalledTimes(2)

    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(30_000)
    expect(refreshStatus).toHaveBeenCalledTimes(2)
  })
})
