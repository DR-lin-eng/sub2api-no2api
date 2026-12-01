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
  useI18n: () => ({ t: (key: string) => key }),
}))

function mountForm() {
  return mount(AdminAffiliateWithdrawForm, { props: { userId: 9, availableQuota: 10 } })
}

describe('AdminAffiliateWithdrawForm', () => {
  beforeEach(() => {
    withdrawUserQuota.mockReset()
    showError.mockReset()
    showSuccess.mockReset()
  })

  it('blocks amounts above the available quota', async () => {
    const wrapper = mountForm()
    await wrapper.find('[data-testid="affiliate-withdraw-amount"]').setValue('12')
    expect(wrapper.find('[data-testid="affiliate-withdraw-submit"]').attributes('disabled')).toBeDefined()
  })

  it('reuses the idempotency key when retrying a failed submission', async () => {
    withdrawUserQuota.mockRejectedValueOnce(new Error('network')).mockResolvedValueOnce({ ledger_id: 1 })
    const wrapper = mountForm()
    await wrapper.find('[data-testid="affiliate-withdraw-amount"]').setValue('5')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(showError).toHaveBeenCalledOnce()
    await wrapper.find('form').trigger('submit')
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
