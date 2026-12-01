import { createPinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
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
  it('stays hidden when ranking is disabled for the viewer', async () => {
    const fetchRanking = vi.fn().mockResolvedValue({ enabled: false, window: '24h', items: [] })
    const wrapper = mountRanking(fetchRanking)
    await flushPromises()
    expect(fetchRanking).toHaveBeenCalledWith(3, '24h', expect.anything())
    expect(wrapper.find('[data-testid="monitor-user-ranking"]').exists()).toBe(false)
  })

  it('renders masked rows, highlights self and reloads on window change', async () => {
    const fetchRanking = vi.fn().mockResolvedValue({
      enabled: true,
      window: '24h',
      items: [
        { rank: 1, display_label: 'a***', is_self: false, request_count: 10, success_count: 9, failure_count: 1, success_rate: 90, avg_ttft_ms: null },
        { rank: 2, display_label: 'bob', is_self: true, request_count: 3, success_count: 3, failure_count: 0, success_rate: 100, avg_ttft_ms: 800 },
      ],
    })
    const wrapper = mountRanking(fetchRanking)
    await flushPromises()
    const text = wrapper.text()
    expect(text).toContain('a***')
    expect(text).toContain('channelStatus.ranking.self')
    await wrapper.findAll('button')[0].trigger('click')
    await flushPromises()
    expect(fetchRanking).toHaveBeenLastCalledWith(3, '1h', expect.anything())
  })
})
