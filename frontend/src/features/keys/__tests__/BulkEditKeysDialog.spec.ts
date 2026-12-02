import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const { bulkUpdate, showError, showSuccess } = vi.hoisted(() => ({
  bulkUpdate: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('@/features/keys/data/datasources/keysDatasource', () => ({
  keysAPI: { bulkUpdate },
}))

vi.mock('@/core/stores/appStore', () => ({
  useAppStore: () => ({ showError, showSuccess }),
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, params: Record<string, unknown> = {}) =>
      Object.keys(params).length ? `${key}:${JSON.stringify(params)}` : key,
  }),
}))

import BulkEditKeysDialog from '../presentation/widgets/BulkEditKeysDialog.vue'

const mountDialog = () => mount(BulkEditKeysDialog, {
  props: {
    show: true,
    selectedKeys: [{ id: 1, name: 'alpha' }, { id: 2, name: 'beta' }],
    groupOptions: [],
  },
  global: {
    stubs: {
      BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' },
      Select: true,
      KeyGroupBindingsEditor: {
        props: ['modelValue'],
        emits: ['update:modelValue'],
        template: '<button type="button" data-test="pick-group" @click="$emit(\'update:modelValue\', [{ group_id: 9, max_rate_multiplier: null }])" />',
      },
    },
  },
})

describe('BulkEditKeysDialog', () => {
  beforeEach(() => {
    bulkUpdate.mockReset()
    showError.mockReset()
    showSuccess.mockReset()
  })

  it('requires at least one checked field before submitting', async () => {
    const wrapper = mountDialog()
    expect(wrapper.get('[data-test="bulk-edit-submit"]').attributes('disabled')).toBeDefined()
  })

  it('sends only checked fields and replaces group bindings with the legacy primary group', async () => {
    bulkUpdate.mockResolvedValue({ succeededIds: [1, 2], failures: [] })
    const wrapper = mountDialog()

    await wrapper.get('[data-test="enable-group-bindings"]').setValue(true)
    await wrapper.get('[data-test="pick-group"]').trigger('click')
    await wrapper.get('[data-test="enable-quota"]').setValue(true)
    await wrapper.get('[data-test="quota-input"]').setValue('12.5')
    await wrapper.get('[data-test="enable-ip_whitelist"]').setValue(true)
    await wrapper.get('[data-test="ip_whitelist-input"]').setValue(' 10.0.0.1 \n\n10.0.0.0/8')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(bulkUpdate).toHaveBeenCalledTimes(1)
    const [ids, updatesFor] = bulkUpdate.mock.calls[0]
    expect(ids).toEqual([1, 2])
    expect(updatesFor(1)).toEqual({
      group_id: 9,
      group_bindings: [{ group_id: 9, max_rate_multiplier: null }],
      quota: 12.5,
      ip_whitelist: ['10.0.0.1', '10.0.0.0/8'],
    })
    expect(updatesFor(1).group_bindings).not.toBe(updatesFor(2).group_bindings)
    expect(wrapper.emitted('updated')?.[0]).toEqual([[1, 2]])
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('keeps failed keys pending and reports partial failure', async () => {
    bulkUpdate.mockResolvedValue({
      succeededIds: [1],
      failures: [{ id: 2, error: new Error('quota too low') }],
    })
    const wrapper = mountDialog()

    await wrapper.get('[data-test="enable-rate_limit_5h"]').setValue(true)
    await wrapper.get('[data-test="rate_limit_5h-input"]').setValue('3')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.emitted('updated')?.[0]).toEqual([[1]])
    expect(wrapper.emitted('close')).toBeUndefined()
    expect(showError).toHaveBeenCalledWith('keys.bulkEdit.partialFailure:{"success":1,"failed":1}')
    expect(wrapper.text()).toContain('#2 beta: quota too low')
    expect(wrapper.text()).toContain('keys.bulkEdit.selectedCount:{"count":1}')
  })

  it('rejects negative limits', async () => {
    const wrapper = mountDialog()
    await wrapper.get('[data-test="enable-rate_limit_1d"]').setValue(true)
    await wrapper.get('[data-test="rate_limit_1d-input"]').setValue('-1')
    expect(wrapper.text()).toContain('keys.bulkEdit.invalidLimit')
    expect(wrapper.get('[data-test="bulk-edit-submit"]').attributes('disabled')).toBeDefined()
  })

  it('validates and submits concurrency_limit as a non-negative integer', async () => {
    bulkUpdate.mockResolvedValue({ succeededIds: [1, 2], failures: [] })
    const wrapper = mountDialog()

    await wrapper.get('[data-test="enable-concurrency_limit"]').setValue(true)
    await wrapper.get('[data-test="concurrency_limit-input"]').setValue('1.5')
    expect(wrapper.text()).toContain('keys.bulkEdit.invalidConcurrencyLimit')
    expect(wrapper.get('[data-test="bulk-edit-submit"]').attributes('disabled')).toBeDefined()

    await wrapper.get('[data-test="concurrency_limit-input"]').setValue('-2')
    expect(wrapper.text()).toContain('keys.bulkEdit.invalidConcurrencyLimit')

    await wrapper.get('[data-test="concurrency_limit-input"]').setValue('4')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(bulkUpdate).toHaveBeenCalledTimes(1)
    const [, updatesFor] = bulkUpdate.mock.calls[0]
    expect(updatesFor(1)).toEqual({ concurrency_limit: 4 })
  })
})
