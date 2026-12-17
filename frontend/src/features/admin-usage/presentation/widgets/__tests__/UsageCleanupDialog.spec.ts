import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import UsageCleanupDialog from '@/features/admin-usage/presentation/widgets/UsageCleanupDialog.vue'
import Pagination from '@/common/widgets/data/Pagination.vue'

const { listCleanupTasks, createCleanupTask, showError } = vi.hoisted(() => ({
  listCleanupTasks: vi.fn(), createCleanupTask: vi.fn(), showError: vi.fn()
}))
vi.mock('@/features/admin-usage/presentation/widgets/UsageFilters.vue', () => ({ default: { template: '<div />' } }))
vi.mock('@/features/admin-usage/data/datasources/adminUsageDatasource', () => ({ listCleanupTasks, createCleanupTask }))
vi.mock('@/core/stores/appStore', () => ({ useAppStore: () => ({ showError, showSuccess: vi.fn() }) }))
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

  it('submits exactly the edited scope shown in the confirmation', async () => {
    listCleanupTasks.mockResolvedValue(page(1))
    const wrapper = mount(UsageCleanupDialog, {
      props: {
        show: false, startDate: '2026-09-01', endDate: '2026-09-02',
        filters: { model: 'private', request_type: 'sync', native_compaction_v2: true, billing_mode: 'token' }
      },
      global: { stubs: {
        BaseDialog: { template: '<div><slot/><slot name="footer"/></div>' },
        UsageFilters: {
          props: ['mode', 'modelValue', 'modelOptions'],
          template: `<button class="edit" @click="$emit('update:modelValue', { ...modelValue, model: 'edited', request_type: 'ws_v2', billing_type: 0 })">{{ mode }} {{ modelOptions }}</button>`
        },
        ConfirmDialog: {
          props: ['show'],
          template: `<button v-if="show" class="confirm" @click="$emit('confirm')"><slot /></button>`
        },
        Pagination: true
      } }
    })
    await wrapper.setProps({ show: true })
    await flushPromises()
    expect(wrapper.get('.edit').text()).toContain('cleanup')
    expect(wrapper.get('.edit').text()).toContain('private')
    await wrapper.get('.edit').trigger('click')
    await wrapper.get('.btn-danger').trigger('click')
    const scope = wrapper.get('[data-test="cleanup-scope"]').text()
    expect(wrapper.get('.confirm').text()).toBe(scope)
    expect(scope).toContain('edited')
    expect(scope).toContain('usage.ws')
    expect(scope).toContain('admin.usage.billingTypeBalance')
    await wrapper.get('.confirm').trigger('click')
    expect(createCleanupTask).toHaveBeenCalledTimes(1)
    const payload = createCleanupTask.mock.calls[0][0]
    expect(payload).toEqual({
      start_date: '2026-09-01', end_date: '2026-09-02', timezone: expect.any(String),
      model: 'edited', request_type: 'ws_v2', stream: true, billing_type: 0
    })
    expect(scope).toContain(payload.timezone)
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
