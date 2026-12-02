import { createPinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params: Record<string, unknown> = {}) =>
        Object.keys(params).length ? `${key}:${JSON.stringify(params)}` : key,
    }),
  }
})

import MonitorUserRanking from '@/features/channel-monitor-user/presentation/widgets/MonitorUserRanking.vue'
import type { MonitorUserRanking as Ranking } from '@/features/channel-monitor-user/data/datasources/channelMonitorUserDatasource'

function mountRanking(fetchRanking: (...args: any[]) => Promise<Ranking>) {
  return mount(MonitorUserRanking, {
    props: { monitorId: 3, fetchRanking },
    global: { plugins: [createPinia()] },
  })
}

describe('MonitorUserRanking', () => {
  it('stays hidden while initial request is pending and when ranking is disabled (no flash)', async () => {
    let resolvePending!: (val: Ranking) => void
    const fetchRanking = vi.fn().mockImplementation(
      () => new Promise<Ranking>((resolve) => { resolvePending = resolve }),
    )
    const wrapper = mountRanking(fetchRanking)
    expect(wrapper.find('[data-testid="monitor-user-ranking"]').exists()).toBe(false)

    resolvePending({ enabled: false, window: '24h', items: [] })
    await flushPromises()
    expect(fetchRanking).toHaveBeenCalledWith(3, '24h', expect.anything())
    expect(wrapper.find('[data-testid="monitor-user-ranking"]').exists()).toBe(false)
  })

  it('renders user_id sub-label, request breakdown tooltip, self pill, and inline loading when switching window', async () => {
    let resolveSwitch!: (val: Ranking) => void
    const fetchRanking = vi.fn()
      .mockResolvedValueOnce({
        enabled: true,
        window: '24h',
        items: [
          { rank: 1, user_id: 42, display_label: 'alice', is_self: false, request_count: 10, success_count: 9, failure_count: 1, success_rate: 90, avg_ttft_ms: null },
          { rank: 2, display_label: 'bob', is_self: true, request_count: 3, success_count: 3, failure_count: 0, success_rate: 100, avg_ttft_ms: 800 },
        ],
      })
      .mockImplementationOnce(
        () => new Promise<Ranking>((resolve) => { resolveSwitch = resolve }),
      )

    const wrapper = mountRanking(fetchRanking)
    await flushPromises()

    const text = wrapper.text()
    expect(text).toContain('alice')
    expect(text).toContain('#42')
    expect(text).toContain('channelStatus.ranking.self')
    expect(wrapper.find('[role="group"]').attributes('aria-label')).toBe('channelStatus.ranking.windowGroupLabel')

    const firstRequestCell = wrapper.findAll('tbody tr')[0].findAll('td')[2]
    expect(firstRequestCell.attributes('title')).toBe(
      'channelStatus.ranking.requestBreakdown:{"success":9,"failed":1}',
    )

    const buttons = wrapper.findAll('button')
    await buttons[0].trigger('click')
    expect(wrapper.find('[data-testid="monitor-user-ranking"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="monitor-user-ranking-inline-loading"]').exists()).toBe(true)
    expect(buttons[0].attributes('disabled')).toBeDefined()

    resolveSwitch({ enabled: true, window: '1h', items: [] })
    await flushPromises()
    expect(fetchRanking).toHaveBeenLastCalledWith(3, '1h', expect.anything())
    expect(wrapper.find('[data-testid="monitor-user-ranking-inline-loading"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('channelStatus.ranking.empty')
  })
})
