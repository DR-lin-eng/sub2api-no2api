import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const { bulkAction, showError, showSuccess } = vi.hoisted(() => ({
  bulkAction: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn()
}))

vi.mock('@/features/admin-subscriptions/data/datasources/adminSubscriptionsDatasource', () => ({
  subscriptionsAPI: { bulkAction }
}))
vi.mock('@/core/stores/appStore', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, params: Record<string, unknown> = {}) =>
      Object.keys(params).length ? `${key}:${JSON.stringify(params)}` : key
  })
}))

import BulkSubscriptionActionDialog from '../presentation/widgets/BulkSubscriptionActionDialog.vue'

const mountDialog = (selectedIds: number[] = [1, 2, 2]) =>
  mount(BulkSubscriptionActionDialog, {
    props: { show: true, selectedIds },
    global: { stubs: { BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' } } }
  })

describe('BulkSubscriptionActionDialog', () => {
  beforeEach(() => {
    bulkAction.mockReset()
    showError.mockReset()
    showSuccess.mockReset()
  })

  it('sends a deduplicated extend request with an idempotency key', async () => {
    bulkAction.mockResolvedValue({
      success_count: 2,
      failed_count: 0,
      results: [{ subscription_id: 1, success: true }, { subscription_id: 2, success: true }]
    })
    const wrapper = mountDialog()
    await wrapper.find('[data-test="days"]').setValue('7')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(bulkAction).toHaveBeenCalledWith({ subscription_ids: [1, 2], action: 'extend', days: 7 }, expect.any(String))
    expect(wrapper.emitted('updated')?.[0]).toEqual([[1, 2]])
    expect(wrapper.emitted('close')).toBeTruthy()
  })

  it('keeps failed subscriptions pending and reuses the key only for an unanswered retry', async () => {
    bulkAction.mockRejectedValueOnce(new Error('network'))
    bulkAction.mockResolvedValueOnce({
      success_count: 1,
      failed_count: 1,
      results: [{ subscription_id: 1, success: true }, { subscription_id: 2, success: false, error: 'nope' }]
    })
    bulkAction.mockResolvedValueOnce({ success_count: 1, failed_count: 0, results: [{ subscription_id: 2, success: true }] })
    const wrapper = mountDialog()
    await wrapper.find('[data-test="action-revoke"]').setValue(true)
    for (let i = 0; i < 3; i++) {
      await wrapper.find('form').trigger('submit')
      await flushPromises()
    }

    const [first, second, third] = bulkAction.mock.calls
    expect(first[1]).toBe(second[1])
    expect(third[0]).toEqual({ subscription_ids: [2], action: 'revoke' })
    expect(third[1]).not.toBe(second[1])
    expect(wrapper.emitted('updated')).toEqual([[[1]], [[2]]])
  })

  it('preserves per-item failures when parent trims selectedIds on partial failure and resets on reopen', async () => {
    bulkAction.mockResolvedValueOnce({
      success_count: 1,
      failed_count: 1,
      results: [
        { subscription_id: 1, success: true },
        { subscription_id: 2, success: false, error: 'already revoked' }
      ]
    })
    const wrapper = mountDialog([1, 2])
    await wrapper.find('[data-test="action-revoke"]').setValue(true)
    expect(wrapper.find('[data-test="apply"]').classes()).toContain('btn-danger')

    await wrapper.find('form').trigger('submit')
    await flushPromises()

    // Simulate parent trimming succeeded ID from selectedIds while keeping dialog open
    await wrapper.setProps({ selectedIds: [2] })
    await flushPromises()

    const failureHint = wrapper.find('[data-test="failure-hint"]')
    expect(failureHint.exists()).toBe(true)
    expect(failureHint.text()).toContain('#2: already revoked')

    // Reopening dialog resets action and clears failures
    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true, selectedIds: [3] })
    await flushPromises()
    expect(wrapper.find('[data-test="failure-hint"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="apply"]').classes()).toContain('btn-primary')
  })

  it('validates days, quota windows, and the batch limit', async () => {
    const wrapper = mountDialog()
    await wrapper.find('[data-test="days"]').setValue('0')
    expect(wrapper.find('[data-test="apply"]').attributes('disabled')).toBeDefined()
    await wrapper.find('[data-test="action-reset_quota"]').setValue(true)
    await wrapper.find('[data-test="window-daily"]').setValue(false)
    expect(wrapper.find('[data-test="validation-error"]').exists()).toBe(true)

    const tooMany = mountDialog(Array.from({ length: 101 }, (_, i) => i + 1))
    expect(tooMany.find('[data-test="too-many"]').exists()).toBe(true)
    expect(tooMany.find('[data-test="apply"]').attributes('disabled')).toBeDefined()
  })
})
