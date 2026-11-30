import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import AdminAffiliateDashboardPage from '../presentation/pages/AdminAffiliateDashboardPage.vue'

const { getDashboard, getUserOverview, showError } = vi.hoisted(() => ({
  getDashboard: vi.fn(),
  getUserOverview: vi.fn(),
  showError: vi.fn(),
}))

vi.mock('@/features/affiliate/data/datasources/adminAffiliatesDatasource', () => ({
  affiliatesAPI: {
    getDashboard,
    getUserOverview,
  },
}))

vi.mock('@/core/stores/appStore', () => ({
  useAppStore: () => ({
    showError,
    showSuccess: vi.fn(),
  }),
}))

vi.mock('vue-chartjs', () => ({
  Line: { name: 'Line', props: ['data', 'options'], template: '<div data-testid="chart-line" />' },
  Bar: { name: 'Bar', props: ['data', 'options'], template: '<div data-testid="chart-bar" />' },
  Doughnut: { name: 'Doughnut', props: ['data', 'options'], template: '<div data-testid="chart-doughnut" />' },
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

describe('AdminAffiliateDashboardPage', () => {
  const sampleDashboard = {
    days: 30,
    timezone: 'Asia/Shanghai',
    global_rebate_rate: 20,
    summary: {
      total_invites: 42,
      total_active_inviters: 9,
      total_rebated_invitees: 18,
      rebate_conversion_rate: 42.9,
      total_history_quota: 580.5,
      total_available_quota: 120.25,
      total_frozen_quota: 45.0,
      total_transferred_amount: 400.25,
      total_refunded_amount: 15.0,
      total_debt: 0,
      transfer_rate: 68.9,
      custom_users_count: 3,
      period_invites: 16,
      today_invites: 2,
      period_rebate_amount: 210.5,
      today_rebate_amount: 35.0,
      period_rebate_count: 14,
      period_transfer_amount: 160.0,
      period_transfer_count: 4,
      period_refunded_amount: 15.0,
      period_refunded_count: 1,
      period_order_amount: 1052.5,
    },
    daily_series: [
      {
        date: '2026-11-29',
        invite_count: 3,
        rebate_amount: 40,
        rebate_count: 2,
        transfer_amount: 25,
        transfer_count: 1,
        refund_amount: 0,
      },
      {
        date: '2026-11-30',
        invite_count: 2,
        rebate_amount: 35,
        rebate_count: 2,
        transfer_amount: 10,
        transfer_count: 1,
        refund_amount: 5,
      },
    ],
    top_inviters_by_rebate: [
      {
        user_id: 101,
        email: 'vip@example.com',
        username: 'vip',
        aff_code: 'VIP2026',
        aff_code_custom: true,
        effective_rebate_rate: 30,
        custom_rebate_rate: 30,
        invited_count: 15,
        rebated_invitee_count: 10,
        period_invites: 5,
        period_rebate_amount: 120.5,
        history_quota: 320.0,
        available_quota: 80.0,
        frozen_quota: 20.0,
        debt: 0,
      },
    ],
    top_inviters_by_invites: [
      {
        user_id: 101,
        email: 'vip@example.com',
        username: 'vip',
        aff_code: 'VIP2026',
        aff_code_custom: true,
        effective_rebate_rate: 30,
        custom_rebate_rate: 30,
        invited_count: 15,
        rebated_invitee_count: 10,
        period_invites: 5,
        period_rebate_amount: 120.5,
        history_quota: 320.0,
        available_quota: 80.0,
        frozen_quota: 20.0,
        debt: 0,
      },
    ],
  }

  beforeEach(() => {
    vi.clearAllMocks()
    getDashboard.mockResolvedValue(sampleDashboard)
    getUserOverview.mockResolvedValue({
      user_id: 101,
      email: 'vip@example.com',
      username: 'vip',
      aff_code: 'VIP2026',
      rebate_rate_percent: 30,
      invited_count: 15,
      rebated_invitee_count: 10,
      available_quota: 80,
      debt: 0,
      history_quota: 320,
    })
  })

  function mountPage() {
    return mount(AdminAffiliateDashboardPage, {
      global: {
        stubs: {
          AppLayout: { template: '<main><slot /></main>' },
          RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' },
          Icon: true,
          LoadingSpinner: true,
          BaseDialog: { props: ['show', 'title'], template: '<div v-if="show" data-testid="overview-dialog"><slot /></div>' },
        },
      },
    })
  }

  it('renders KPIs, charts, quota breakdown, and leaderboard, and reloads on day switch', async () => {
    const wrapper = mountPage()
    await flushPromises()

    expect(getDashboard).toHaveBeenCalledWith(expect.objectContaining({ days: 30, top_limit: 10 }))
    expect(wrapper.get('[data-testid="affiliate-kpi-invites"]').text()).toContain('42')
    expect(wrapper.get('[data-testid="affiliate-kpi-rebates"]').text()).toContain('$210.50')
    expect(wrapper.get('[data-testid="affiliate-kpi-transfers"]').text()).toContain('$160.00')
    expect(wrapper.get('[data-testid="affiliate-kpi-pool"]').text()).toContain('$120.25')
    expect(wrapper.find('[data-testid="chart-line"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="chart-bar"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="chart-doughnut"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('vip@example.com')

    await wrapper.get('[data-testid="affiliate-days-7"]').trigger('click')
    await flushPromises()
    expect(getDashboard).toHaveBeenLastCalledWith(expect.objectContaining({ days: 7, top_limit: 10 }))

    wrapper.unmount()
  })
})
