import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import UsageCleanupDialog from '@/features/admin-usage/presentation/widgets/UsageCleanupDialog.vue'
import Pagination from '@/common/widgets/data/Pagination.vue'

const { listCleanupTasks, showError } = vi.hoisted(() => ({ listCleanupTasks: vi.fn(), showError: vi.fn() }))
vi.mock('@/features/admin-usage/presentation/widgets/UsageFilters.vue', () => ({ default: { template: '<div />' } }))
vi.mock('@/features/admin-usage/data/datasources/adminUsageDatasource', () => ({ listCleanupTasks }))
vi.mock('@/core/stores/appStore', () => ({ useAppStore: () => ({ showError }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
enableAutoUnmount(afterEach)
beforeEach(() => { vi.clearAllMocks(); vi.spyOn(console, 'error').mockImplementation(() => {}) })
afterEach(() => { vi.restoreAllMocks() })
const page = (number: number) => ({ items: [{ id: number, status: 'succeeded', deleted_rows: number, filters: {} }], total: 15, page: number, page_size: 5 })
async function openDialog() {
  listCleanupTasks.mockResolvedValueOnce(page(1))
  const wrapper = mount(UsageCleanupDialog, {
    props: { show: false, filters: {}, startDate: '2026-09-01', endDate: '2026-09-02' },
    global: { stubs: { BaseDialog: { template: '<div><slot/><slot name="footer"/></div>' }, UsageFilters: true, ConfirmDialog: true, Pagination: true } },
  })
  await wrapper.setProps({ show: true })
  await flushPromises()
  return wrapper
}

describe('cleanup task pagination', () => {
  it('shows the exact cleanup scope without carrying unsupported filters', async () => {
    listCleanupTasks.mockResolvedValueOnce(page(1))
    const wrapper = mount(UsageCleanupDialog, {
      props: {
        show: false,
        filters: {
          user_id: 12,
          group_id: 4,
          model: 'gpt-5.4',
          billing_mode: 'flex',
          upstream_model_mismatch: true,
          native_compaction_v2: true
        },
        modelOptions: ['gpt-5.4', 'gpt-5.5'],
        startDate: '2026-09-01',
        endDate: '2026-09-02'
      },
      global: { stubs: { BaseDialog: { template: '<div><slot/><slot name="footer"/></div>' }, UsageFilters: true, ConfirmDialog: true, Pagination: true } }
    })
    await wrapper.setProps({ show: true })
    await flushPromises()
    const scope = wrapper.get('[data-test="cleanup-scope"]').text()
    expect(scope).toContain('2026-09-01')
    expect(scope).toContain('2026-09-02')
    expect(scope).toContain('gpt-5.4')
    expect(scope).toContain('#12')
    expect(scope).toContain('#4')
    expect(scope).not.toContain('compaction')
    expect(scope).not.toContain('upstreamModelAudit')
  })

  it.each(['success', 'failure'])('ignores an older page request that completes with %s', async (outcome) => {
    const wrapper = await openDialog()
    let resolve!: (value: object) => void
    let reject!: (error: Error) => void
    listCleanupTasks.mockImplementationOnce(() => new Promise((res, rej) => { resolve = res; reject = rej }))
    wrapper.findComponent(Pagination).vm.$emit('update:page', 2)
    await flushPromises()
    listCleanupTasks.mockResolvedValueOnce(page(3))
    wrapper.findComponent(Pagination).vm.$emit('update:page', 3)
    await flushPromises()
    if (outcome === 'success') resolve(page(2))
    else reject(new Error('old failure'))
    await flushPromises()
    expect(wrapper.findComponent(Pagination).props('page')).toBe(3)
    expect(wrapper.text()).toContain('#3')
    expect(showError).not.toHaveBeenCalled()
  })

  it('ignores a pending result after the dialog is closed and reopened', async () => {
    const wrapper = await openDialog()
    let resolve!: (value: object) => void
    listCleanupTasks.mockImplementationOnce(() => new Promise(res => { resolve = res }))
    wrapper.findComponent(Pagination).vm.$emit('update:page', 2)
    await flushPromises()
    await wrapper.setProps({ show: false })
    listCleanupTasks.mockResolvedValueOnce(page(1))
    await wrapper.setProps({ show: true })
    await flushPromises()
    resolve(page(2))
    await flushPromises()
    expect(wrapper.findComponent(Pagination).props('page')).toBe(1)
    expect(wrapper.text()).toContain('#1')
  })
})
