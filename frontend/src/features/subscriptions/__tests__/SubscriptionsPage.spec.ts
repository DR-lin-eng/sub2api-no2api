import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import UserSubscriptionsPage from '../presentation/pages/SubscriptionsPage.vue'
import type { UserSubscription } from '@/types'

const { getMySubscriptions, routerPush, showError } = vi.hoisted(
  () => ({
    getMySubscriptions: vi.fn(),
    routerPush: vi.fn(),
    showError: vi.fn()
  })
)

vi.mock('@/features/subscriptions/data/datasources/subscriptionsDatasource', () => ({
  default: {
    getMySubscriptions
  }
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: routerPush })
}))

vi.mock('@/core/stores/appStore', () => ({
  useAppStore: () => ({
    showError,
    cachedPublicSettings: { server_utc_offset: 8 }
  })
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) =>
        params ? `${key}:${JSON.stringify(params)}` : key
    })
  }
})

function makeSubscription(overrides: Partial<UserSubscription> = {}): UserSubscription {
  return {
    id: 1,
    user_id: 10,
    group_id: 2,
    status: 'active',
    starts_at: '2026-11-01T00:00:00Z',
    expires_at: new Date(Date.now() + 5 * 24 * 60 * 60 * 1000).toISOString(),
    daily_usage_usd: 2,
    weekly_usage_usd: 5,
    monthly_usage_usd: 10,
    daily_window_start: new Date(Date.now() - 2 * 60 * 60 * 1000).toISOString(),
    weekly_window_start: new Date(Date.now() - 24 * 60 * 60 * 1000).toISOString(),
    monthly_window_start: new Date(Date.now() - 48 * 60 * 60 * 1000).toISOString(),
    created_at: '2026-11-01T00:00:00Z',
    updated_at: '2026-11-01T00:00:00Z',
    group: {
      id: 2,
      name: 'DeepSeek Pro',
      platform: 'deepseek',
      status: 'active',
      subscription_type: 'subscription',
      rate_multiplier: 1,
      daily_limit_usd: 10,
      weekly_limit_usd: 50,
      monthly_limit_usd: 100
    } as any,
    ...overrides
  }
}

const mountPage = () =>
  mount(UserSubscriptionsPage, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        Icon: true
      }
    }
  })

describe('User SubscriptionsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('shows error state with retry button when loading fails instead of empty state', async () => {
    getMySubscriptions.mockRejectedValueOnce(new Error('network error'))

    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.find('[data-test="subscriptions-error-state"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="subscriptions-empty-state"]').exists()).toBe(false)
    expect(showError).toHaveBeenCalledWith('userSubscriptions.failedToLoad')

    getMySubscriptions.mockResolvedValueOnce([])
    await wrapper.find('[data-test="subscriptions-retry-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-test="subscriptions-error-state"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="subscriptions-empty-state"]').exists()).toBe(true)
  })

  it('shows browse plans CTA in empty state linking to /purchase?tab=subscription', async () => {
    getMySubscriptions.mockResolvedValueOnce([])

    const wrapper = mountPage()
    await flushPromises()

    await wrapper.find('[data-test="subscriptions-browse-plans-btn"]').trigger('click')
    expect(routerPush).toHaveBeenCalledWith({
      path: '/purchase',
      query: { tab: 'subscription' }
    })
  })

  it('displays the reset timestamp from the list response', async () => {
    const now = Date.now()
    getMySubscriptions.mockResolvedValueOnce([
      makeSubscription({ daily_resets_at: new Date(now + 18 * 60_000).toISOString() })
    ])
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toMatch(/userSubscriptions\.resetInMinutes:\{"minutes":1[78]\}/)
    wrapper.unmount()
  })

  it('sorts active subscriptions first, renders renew button for expired cards, and applies 15-platform dot colors', async () => {
    const expiredSub = makeSubscription({
      id: 1,
      group_id: 11,
      status: 'expired',
      expires_at: new Date(Date.now() - 24 * 60 * 60 * 1000).toISOString(),
      group: { id: 11, name: 'Expired Plan', platform: 'kimi', rate_multiplier: 1 } as any
    })
    const activeLaterSub = makeSubscription({
      id: 2,
      group_id: 12,
      status: 'active',
      expires_at: new Date(Date.now() + 20 * 24 * 60 * 60 * 1000).toISOString(),
      group: { id: 12, name: 'Active Later', platform: 'deepseek', rate_multiplier: 1, daily_limit_usd: 10 } as any
    })
    const activeSoonSub = makeSubscription({
      id: 3,
      group_id: 13,
      status: 'active',
      expires_at: new Date(Date.now() + 2 * 24 * 60 * 60 * 1000).toISOString(),
      group: { id: 13, name: 'Active Soon', platform: 'zhipu', rate_multiplier: 1, daily_limit_usd: 10 } as any
    })

    getMySubscriptions.mockResolvedValueOnce([expiredSub, activeLaterSub, activeSoonSub])

    const wrapper = mountPage()
    await flushPromises()

    const cards = wrapper.findAll('[data-test="subscription-card"]')
    expect(cards).toHaveLength(3)
    expect(cards[0].text()).toContain('Active Soon')
    expect(cards[1].text()).toContain('Active Later')
    expect(cards[2].text()).toContain('Expired Plan')

    // Expired card also has Renew button
    expect(cards[2].find('[data-test="renew-subscription-btn"]').exists()).toBe(true)
    // Non-core platforms get dedicated colors instead of gray fallback
    expect(cards[0].html()).toContain('bg-indigo-500')
    expect(cards[1].html()).toContain('bg-cyan-500')
    expect(cards[2].html()).toContain('bg-pink-500')
    // Expiring soon summary badge shown
    expect(wrapper.find('[data-test="expiring-soon-summary"]').exists()).toBe(true)

    // Toggle active only hides expired card
    await wrapper.find('[data-test="active-only-toggle"]').setValue(true)
    expect(wrapper.findAll('[data-test="subscription-card"]')).toHaveLength(2)
  })
})
