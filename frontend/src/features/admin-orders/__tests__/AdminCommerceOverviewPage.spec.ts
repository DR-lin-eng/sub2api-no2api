import { describe, expect, it, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import AdminCommerceOverviewPage from '../presentation/pages/AdminCommerceOverviewPage.vue'
import type { CommerceOverview } from '../data/dtos/adminPaymentDtos'

const getCommerceOverviewMock = vi.hoisted(() => vi.fn())
const showErrorMock = vi.hoisted(() => vi.fn())

vi.mock('@/features/admin-orders/data/datasources/adminPaymentQueries', () => ({
  getCommerceOverview: getCommerceOverviewMock,
}))

vi.mock('@/core/stores/appStore', () => ({
  useAppStore: () => ({
    showError: showErrorMock,
    cachedPublicSettings: { payment_enabled: true },
  }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) =>
        params ? `${key}:${JSON.stringify(params)}` : key,
    }),
  }
})

function buildSampleOverview(overrides: Partial<CommerceOverview> = {}): CommerceOverview {
  return {
    days: 30,
    orders: {
      total_created: 20,
      today_created: 3,
      completed_count: 15,
      today_completed_count: 2,
      paid_count: 16,
      processing_count: 0,
      pending_in_window: 1,
      current_pending_orders: 2,
      current_refund_requested: 1,
      expired_count: 2,
      cancelled_count: 1,
      failed_count: 0,
      refunded_count: 1,
      completion_rate: 75,
      paid_rate: 80,
      refund_rate: 6.25,
      today_paid_amount_by_currency: { CNY: 200 },
      total_paid_amount_by_currency: { CNY: 1500, USD: 40 },
      avg_paid_amount_by_currency: { CNY: 100, USD: 40 },
      refunded_amount_by_currency: { CNY: 50 },
      today_credited_usd: 30,
      total_credited_usd: 260,
      total_bonus_usd: 15,
      status_breakdown: [
        { status: 'COMPLETED', count: 15, ratio: 75 },
        { status: 'EXPIRED', count: 2, ratio: 10 },
        { status: 'REFUNDED', count: 1, ratio: 5 },
      ],
      order_types: [
        {
          order_type: 'balance',
          created_count: 16,
          completed_count: 12,
          completion_rate: 75,
          paid_amount_by_currency: { CNY: 1200 },
          credited_usd: 260,
          bonus_usd: 15,
        },
        {
          order_type: 'subscription',
          created_count: 4,
          completed_count: 3,
          completion_rate: 75,
          paid_amount_by_currency: { CNY: 300, USD: 40 },
          credited_usd: 0,
          bonus_usd: 0,
        },
      ],
      payment_methods: [
        {
          type: 'alipay',
          created_count: 12,
          completed_count: 10,
          completion_rate: 83.33,
          paid_amount_by_currency: { CNY: 1000 },
        },
      ],
      daily_series: [
        {
          date: '2026-11-28',
          created_count: 3,
          completed_count: 2,
          uncompleted_count: 1,
          completion_rate: 66.67,
          paid_amount_by_currency: { CNY: 200 },
          credited_usd: 30,
        },
      ],
      top_users_by_currency: {
        CNY: [{ user_id: 7, email: 'vip@example.com', amount: 800, order_count: 5 }],
      },
    },
    redeem_codes: {
      total_codes: 100,
      used_codes: 45,
      unused_codes: 50,
      expired_codes: 5,
      disabled_codes: 0,
      pool_redemption_rate: 45,
      today_redemptions: 4,
      today_balance_usd: 80,
      period_redemptions: 22,
      period_balance_usd: 420,
      period_unique_users: 14,
      period_generated_codes: 30,
      by_type: [
        {
          type: 'balance',
          total_codes: 80,
          used_codes: 40,
          unused_codes: 35,
          expired_codes: 5,
          redemption_rate: 50,
          period_redemptions: 20,
          period_value: 420,
          total_redeemed_value: 900,
        },
      ],
      daily_series: [
        {
          date: '2026-11-28',
          redemptions: 4,
          balance_usd: 80,
          subscription_count: 0,
          concurrency_count: 0,
          invitation_count: 0,
        },
      ],
      recent_redemptions: [
        {
          code_masked: 'BAL****XYZ',
          type: 'balance',
          value: 20,
          user_id: 9,
          user_email: 'redeemer@example.com',
          used_at: '2026-11-28T10:00:00Z',
        },
      ],
    },
    promo_codes: {
      total_codes: 5,
      active_codes: 3,
      total_usages: 18,
      period_usages: 6,
      period_bonus_usd: 25,
    },
    admin_adjustments: {
      today_count: 1,
      today_balance_usd: 50,
      period_count: 3,
      period_balance_usd: 120,
    },
    ...overrides,
  }
}

function mountPage() {
  return mount(AdminCommerceOverviewPage, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        RouterLink: { props: ['to'], template: '<a :href="String(to)"><slot /></a>' },
        Icon: { template: '<span />' },
        LoadingSpinner: { template: '<div data-testid="spinner" />' },
        CommerceOrderTrendChart: { template: '<div data-testid="order-trend-chart" />' },
        CommerceRedeemTrendChart: { template: '<div data-testid="redeem-trend-chart" />' },
      },
    },
  })
}

describe('AdminCommerceOverviewPage', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    getCommerceOverviewMock.mockReset()
    showErrorMock.mockReset()
  })

  it('renders order completion rate, payment channel conversion, redeem code stats, and activity tabs', async () => {
    getCommerceOverviewMock.mockResolvedValue({ data: buildSampleOverview() })

    const wrapper = mountPage()
    await flushPromises()

    expect(getCommerceOverviewMock).toHaveBeenCalledWith(30)
    expect(wrapper.text()).toContain('75.0%')
    expect(wrapper.text()).toContain('83.3%')
    expect(wrapper.text()).toContain('$420.00')
    expect(wrapper.text()).toContain('BAL****XYZ')
    expect(wrapper.text()).toContain('redeemer@example.com')

    await wrapper.get('[data-testid="commerce-activity-top-users"]').trigger('click')
    expect(wrapper.text()).toContain('vip@example.com')
  })

  it('ignores stale responses when switching day range quickly', async () => {
    let resolveFirst!: (value: { data: CommerceOverview }) => void
    let resolveSecond!: (value: { data: CommerceOverview }) => void

    getCommerceOverviewMock
      .mockImplementationOnce(() => new Promise((r) => { resolveFirst = r }))
      .mockImplementationOnce(() => new Promise((r) => { resolveSecond = r }))

    const wrapper = mountPage()
    await wrapper.get('[data-testid="commerce-days-7"]').trigger('click')

    const sevenDay = buildSampleOverview({ days: 7 })
    sevenDay.orders.completion_rate = 91.5
    resolveSecond({ data: sevenDay })
    await flushPromises()

    const thirtyDay = buildSampleOverview({ days: 30 })
    thirtyDay.orders.completion_rate = 12.3
    resolveFirst({ data: thirtyDay })
    await flushPromises()

    expect(wrapper.text()).toContain('91.5%')
    expect(wrapper.text()).not.toContain('12.3%')
  })
})
