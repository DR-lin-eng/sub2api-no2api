import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

import AdminAffiliateWithdrawForm from '../presentation/widgets/AdminAffiliateWithdrawForm.vue'

const { withdrawUserQuota, showError, showSuccess } = vi.hoisted(() => ({
  withdrawUserQuota: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('@/features/affiliate/data/datasources/adminAffiliatesDatasource', () => ({
  affiliatesAPI: { withdrawUserQuota },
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

function mountForm(availableQuota = 10) {
  return mount(AdminAffiliateWithdrawForm, {
    props: { userId: 9, availableQuota },
    global: {
      stubs: {
        ConfirmDialog: {
          props: ['show', 'title', 'message', 'confirmText', 'cancelText', 'danger'],
          emits: ['confirm', 'cancel'],
          template: `
            <div v-if="show" data-testid="withdraw-confirm-dialog">
              <p>{{ message }}</p>
              <button type="button" data-testid="confirm-withdraw" @click="$emit('confirm')">confirm</button>
              <button type="button" data-testid="cancel-withdraw" @click="$emit('cancel')">cancel</button>
            </div>
          `,
        },
      },
    },
  })
}

describe('AdminAffiliateWithdrawForm', () => {
  beforeEach(() => {
    withdrawUserQuota.mockReset()
    showError.mockReset()
    showSuccess.mockReset()
  })

  it('shows inline hint when available quota is zero and disables inputs', () => {
    const wrapper = mountForm(0)
    expect(wrapper.find('[data-testid="affiliate-withdraw-no-quota"]').text()).toContain(
      'admin.affiliates.withdraw.noAvailableQuota',
    )
    expect(wrapper.find('[data-testid="affiliate-withdraw-amount"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-testid="affiliate-withdraw-fill-max"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-testid="affiliate-withdraw-submit"]').attributes('disabled')).toBeDefined()
  })

  it('blocks amounts above the available quota and shows inline validation hint', async () => {
    const wrapper = mountForm(10)
    await wrapper.find('[data-testid="affiliate-withdraw-amount"]').setValue('12')
    expect(wrapper.find('[data-testid="affiliate-withdraw-submit"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('[data-testid="affiliate-withdraw-validation"]').text()).toContain(
      'admin.affiliates.withdraw.exceedsQuota',
    )
  })

  it('fills maximum available quota when clicking the Max button', async () => {
    const wrapper = mountForm(12.345)
    await wrapper.find('[data-testid="affiliate-withdraw-fill-max"]').trigger('click')
    const input = wrapper.find('[data-testid="affiliate-withdraw-amount"]')
    expect((input.element as HTMLInputElement).value).toBe('12.345')
    expect(input.attributes('step')).toBe('any')
    expect(wrapper.find('[data-testid="affiliate-withdraw-submit"]').attributes('disabled')).toBeUndefined()
  })

  it('requires confirmation before calling withdrawUserQuota and reuses the idempotency key on retry', async () => {
    withdrawUserQuota.mockRejectedValueOnce(new Error('network')).mockResolvedValueOnce({ ledger_id: 1 })
    const wrapper = mountForm(10)
    await wrapper.find('[data-testid="affiliate-withdraw-amount"]').setValue('5')
    await wrapper.find('form').trigger('submit')
    expect(withdrawUserQuota).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="withdraw-confirm-dialog"]').exists()).toBe(true)

    await wrapper.find('[data-testid="cancel-withdraw"]').trigger('click')
    expect(wrapper.find('[data-testid="withdraw-confirm-dialog"]').exists()).toBe(false)
    expect(withdrawUserQuota).not.toHaveBeenCalled()

    await wrapper.find('form').trigger('submit')
    await wrapper.find('[data-testid="confirm-withdraw"]').trigger('click')
    await flushPromises()
    expect(showError).toHaveBeenCalledOnce()

    await wrapper.find('form').trigger('submit')
    await wrapper.find('[data-testid="confirm-withdraw"]').trigger('click')
    await flushPromises()

    expect(withdrawUserQuota).toHaveBeenCalledTimes(2)
    const [firstCall, secondCall] = withdrawUserQuota.mock.calls
    expect(firstCall[0]).toBe(9)
    expect(firstCall[1]).toBe(5)
    expect(secondCall[2]).toBe(firstCall[2])
    expect(wrapper.emitted('withdrawn')).toEqual([[9]])
    expect(showSuccess).toHaveBeenCalledWith('admin.affiliates.withdraw.success')
  })
})
