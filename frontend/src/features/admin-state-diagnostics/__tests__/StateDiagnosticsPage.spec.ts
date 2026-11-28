import { describe, expect, it, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import type { Account } from '@/types'

const { apiGet, getStateDiagnostics, listStatePoolAccounts } = vi.hoisted(() => ({
  apiGet: vi.fn(),
  getStateDiagnostics: vi.fn(),
  listStatePoolAccounts: vi.fn(),
}))

vi.mock('@/core/networks/client', () => ({
  apiClient: { get: apiGet },
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

function makeAccount(id: number): Account {
  return {
    id,
    name: `acct-${String(id).padStart(4, '0')}`,
    platform: 'openai',
    type: 'oauth',
    proxy_id: null,
    concurrency: 4,
    priority: 0,
    status: 'active',
    error_message: null,
    last_used_at: null,
    expires_at: null,
    auto_pause_on_expired: false,
    created_at: '',
    updated_at: '',
    schedulable: true,
    rate_limited_at: null,
    rate_limit_reset_at: null,
    overload_until: null,
    temp_unschedulable_until: null,
    temp_unschedulable_reason: null,
    session_window_start: null,
    session_window_end: null,
    session_window_status: null,
  }
}

describe('listStatePoolAccounts multi-page fetch', () => {
  beforeEach(() => {
    apiGet.mockReset()
  })

  it('walks all pages beyond 1000 accounts and deduplicates by id', async () => {
    const { listStatePoolAccounts: realList } = await import('../data/datasources/stateDiagnosticsQueries')
    apiGet
      .mockResolvedValueOnce({
        data: { items: [makeAccount(1), makeAccount(2)], total: 3, page: 1, page_size: 1000, pages: 2 },
      })
      .mockResolvedValueOnce({
        data: { items: [makeAccount(2), makeAccount(3)], total: 3, page: 2, page_size: 1000, pages: 2 },
      })

    const accounts = await realList()
    expect(apiGet).toHaveBeenCalledTimes(2)
    expect(apiGet.mock.calls[0][1].params.page).toBe(1)
    expect(apiGet.mock.calls[1][1].params.page).toBe(2)
    expect(accounts.map((a) => a.id)).toEqual([1, 2, 3])
  })
})

describe('StateDiagnosticsPage pagination', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    getStateDiagnostics.mockReset()
    listStatePoolAccounts.mockReset()
  })

  it('paginates large account pools and resets to page 1 on filter change', async () => {
    vi.doMock('../data/datasources/stateDiagnosticsQueries', () => ({
      getStateDiagnostics,
      listStatePoolAccounts,
    }))

    const manyAccounts = Array.from({ length: 120 }, (_, i) => makeAccount(i + 1))
    getStateDiagnostics.mockResolvedValue({
      enabled: true,
      target_length: 292,
      generated_at: '2026-11-28T00:00:00Z',
      items: [],
    })
    listStatePoolAccounts.mockResolvedValue(manyAccounts)

    const { default: StateDiagnosticsPage } = await import('../presentation/pages/StateDiagnosticsPage.vue')
    const wrapper = mount(StateDiagnosticsPage, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          Icon: { template: '<span />' },
          Toggle: { template: '<button />' },
          Select: {
            props: ['modelValue', 'options'],
            emits: ['update:modelValue'],
            template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', Number($event.target.value))"><option v-for="o in options" :key="o.value" :value="o.value">{{ o.label }}</option></select>',
          },
        },
      },
    })
    await flushPromises()

    // Default page size respects table preference (20), so only 20 rows render on page 1.
    expect(wrapper.findAll('tbody tr')).toHaveLength(20)
    expect(wrapper.text()).toContain('acct-0001')
    expect(wrapper.text()).not.toContain('acct-0021')

    // Go to page 2
    const page2Btn = wrapper.findAll('nav[aria-label="Pagination"] button').find((b) => b.text().trim() === '2')
    expect(page2Btn).toBeDefined()
    await page2Btn!.trigger('click')
    expect(wrapper.findAll('tbody tr')).toHaveLength(20)
    expect(wrapper.text()).toContain('acct-0021')

    // Filtering resets back to page 1
    await wrapper.get('[data-testid="state-diagnostics-search"]').setValue('acct-0001')
    expect(wrapper.findAll('tbody tr')).toHaveLength(1)
    expect(wrapper.text()).toContain('acct-0001')

    wrapper.unmount()
    vi.doUnmock('../data/datasources/stateDiagnosticsQueries')
  })
})
