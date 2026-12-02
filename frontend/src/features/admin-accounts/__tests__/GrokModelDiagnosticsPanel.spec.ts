import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
const mocks = vi.hoisted(() => ({ getById: vi.fn(), syncUpstreamModels: vi.fn() }))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})
vi.mock('../data/datasources/adminAccountQueries', () => ({ getById: mocks.getById }))
vi.mock('../data/datasources/adminAccountActions', () => ({ syncUpstreamModels: mocks.syncUpstreamModels }))
import Panel from '../presentation/widgets/GrokModelDiagnosticsPanel.vue'

const diag = {
  state: 'fresh',
  fetched_at: '2026-07-17T08:30:00Z',
  models: ['grok-4.6'],
  mappings: [{ requested: 'alias', upstream: 'grok-4.5', status: 'not_listed' }],
}

describe('Grok catalog diagnostics', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    mocks.getById.mockResolvedValue({ grok_model_diagnostics: diag })
  })

  it('shows saved diagnostics, formats fetched_at, refreshes explicitly and preserves the old snapshot on failure', async () => {
    const wrapper = mount(Panel, {
      props: { accountId: 1 },
      global: { stubs: { Icon: true } },
    })
    await flushPromises()
    expect(mocks.getById).toHaveBeenCalledWith(1)
    expect(mocks.syncUpstreamModels).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('grok-4.6')
    expect(wrapper.get('[data-testid="catalog-fetched-at"]').text()).not.toContain('2026-07-17T08:30:00Z')

    mocks.syncUpstreamModels.mockRejectedValue(new Error('offline'))
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('grok-4.6')
  })

  it('supports older servers and ignores late responses from a different account', async () => {
    let resolveOld!: (value: unknown) => void
    mocks.getById.mockReturnValueOnce(new Promise(resolve => { resolveOld = resolve })).mockResolvedValueOnce({})
    const wrapper = mount(Panel, {
      props: { accountId: 1 },
      global: { stubs: { Icon: true } },
    })
    await wrapper.setProps({ accountId: 2 })
    await flushPromises()
    resolveOld({ grok_model_diagnostics: diag })
    await flushPromises()
    expect(wrapper.find('[data-testid="catalog-state"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('grokCatalog.unavailable')
  })
})
