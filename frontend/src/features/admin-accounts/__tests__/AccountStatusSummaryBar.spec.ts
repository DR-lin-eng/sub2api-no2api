import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import AccountStatusSummaryBar from '@/features/admin-accounts/presentation/widgets/AccountStatusSummaryBar.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key })
}))

describe('AccountStatusSummaryBar', () => {
  const sampleSummary = {
    total: 50,
    active: 35,
    rate_limited: 5,
    temp_unschedulable: 2,
    error: 4,
    unschedulable: 3,
    inactive: 1
  }

  it('renders all 6 KPI status cards with counts and active selection state', () => {
    const wrapper = mount(AccountStatusSummaryBar, {
      props: { summary: sampleSummary, activeStatus: 'error' }
    })

    expect(wrapper.get('[data-test="status-kpi-all"]').text()).toContain('50')
    expect(wrapper.get('[data-test="status-kpi-active"]').text()).toContain('35')
    expect(wrapper.get('[data-test="status-kpi-rate_limited"]').text()).toContain('5')
    expect(wrapper.get('[data-test="status-kpi-temp_unschedulable"]').text()).toContain('2')
    expect(wrapper.get('[data-test="status-kpi-error"]').text()).toContain('4')
    expect(wrapper.get('[data-test="status-kpi-unschedulable"]').text()).toContain('3')
    expect(wrapper.get('[data-test="status-kpi-error"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-test="status-kpi-all"]').attributes('aria-selected')).toBe('false')
  })

  it('emits selected status and toggles back to all when clicking the already active status card', async () => {
    const wrapper = mount(AccountStatusSummaryBar, {
      props: { summary: sampleSummary, activeStatus: '' }
    })

    await wrapper.get('[data-test="status-kpi-rate_limited"]').trigger('click')
    expect(wrapper.emitted('select')?.[0]).toEqual(['rate_limited'])

    await wrapper.setProps({ activeStatus: 'rate_limited' })
    await wrapper.get('[data-test="status-kpi-rate_limited"]').trigger('click')
    expect(wrapper.emitted('select')?.[1]).toEqual([''])
  })
})
