import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import UserSearchSelect from '../presentation/widgets/UserSearchSelect.vue'
import AdjustSubscriptionModal from '../presentation/widgets/AdjustSubscriptionModal.vue'
import ResetQuotaModal from '../presentation/widgets/ResetQuotaModal.vue'
import type { UserSubscription } from '@/types'

const { searchUsers, extendSubscription, resetQuota, showError, showSuccess } = vi.hoisted(() => ({
  searchUsers: vi.fn(),
  extendSubscription: vi.fn(),
  resetQuota: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn()
}))

vi.mock('@/features/admin-usage/data/datasources/adminUsageDatasource', () => ({
  searchUsers
}))

vi.mock('@/features/admin-subscriptions/data/datasources/adminSubscriptionsDatasource', () => ({
  default: {
    extend: extendSubscription,
    resetQuota
  }
}))

vi.mock('@/core/stores/appStore', () => ({
  useAppStore: () => ({
    showError,
    showSuccess
  })
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

const BaseDialogStub = {
  props: ['show'],
  template: '<div v-if="show"><slot /><slot name="footer" /></div>'
}

const sampleSubscription: UserSubscription = {
  id: 7,
  user_id: 21,
  group_id: 4,
  status: 'active',
  starts_at: '2026-11-01T00:00:00Z',
  expires_at: new Date(Date.now() + 15 * 24 * 60 * 60 * 1000).toISOString(),
  daily_usage_usd: 3.5,
  weekly_usage_usd: 0,
  monthly_usage_usd: 12,
  daily_window_start: null,
  weekly_window_start: null,
  monthly_window_start: null,
  created_at: '2026-11-01T00:00:00Z',
  updated_at: '2026-11-01T00:00:00Z',
  user: { email: 'ops@example.com' } as any,
  group: {
    id: 4,
    name: 'Pro',
    platform: 'openai',
    daily_limit_usd: 10,
    weekly_limit_usd: null,
    monthly_limit_usd: 100
  } as any
}

describe('Admin Subscription Widgets', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('UserSearchSelect cancels stale requests and supports keyboard navigation', async () => {
    vi.useFakeTimers()
    const signals: AbortSignal[] = []
    let resolveFirst!: (val: any) => void
    let resolveSecond!: (val: any) => void

    searchUsers
      .mockImplementationOnce((_q: string, opts?: { signal?: AbortSignal }) => {
        if (opts?.signal) signals.push(opts.signal)
        return new Promise((r) => {
          resolveFirst = r
        })
      })
      .mockImplementationOnce((_q: string, opts?: { signal?: AbortSignal }) => {
        if (opts?.signal) signals.push(opts.signal)
        return new Promise((r) => {
          resolveSecond = r
        })
      })

    const wrapper = mount(UserSearchSelect, {
      props: { modelValue: null },
      global: { stubs: { Icon: true } }
    })

    const input = wrapper.find('input')
    await input.setValue('al')
    vi.advanceTimersByTime(300)

    await input.setValue('alice')
    vi.advanceTimersByTime(300)

    expect(signals[0]?.aborted).toBe(true)

    resolveSecond([
      { id: 1, email: 'alice@example.com' },
      { id: 2, email: 'alice2@example.com' }
    ])
    resolveFirst([{ id: 99, email: 'stale@example.com' }])
    await flushPromises()

    const options = wrapper.findAll('[role="option"]')
    expect(options).toHaveLength(2)
    expect(options[0].text()).toContain('alice@example.com')

    await input.trigger('keydown', { key: 'ArrowDown' })
    await input.trigger('keydown', { key: 'Enter' })

    expect(wrapper.emitted('select')?.[0]).toEqual([{ id: 2, email: 'alice2@example.com' }])
    vi.useRealTimers()
  })

  it('AdjustSubscriptionModal supports quick presets, blocks 0 days, and shows live expiration preview', async () => {
    extendSubscription.mockResolvedValueOnce({})
    const wrapper = mount(AdjustSubscriptionModal, {
      props: { show: true, subscription: sampleSubscription },
      global: { stubs: { BaseDialog: BaseDialogStub } }
    })

    expect(wrapper.find('[data-test="adjust-expiration-preview"]').exists()).toBe(true)

    await wrapper.find('[data-test="quick-days-90"]').trigger('click')
    expect((wrapper.find('[data-test="adjust-days-input"]').element as HTMLInputElement).value).toBe('90')

    await wrapper.find('[data-test="adjust-days-input"]').setValue('0')
    expect(wrapper.find('[data-test="adjust-submit-btn"]').attributes('disabled')).toBeDefined()

    await wrapper.find('[data-test="quick-days-7"]').trigger('click')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(extendSubscription).toHaveBeenCalledWith(7, { days: 7 })
    expect(wrapper.emitted('adjusted')).toHaveLength(1)
  })

  it('ResetQuotaModal defaults to configured limits only and submits partial window reset', async () => {
    resetQuota.mockResolvedValueOnce({})
    const wrapper = mount(ResetQuotaModal, {
      props: { show: true, subscription: sampleSubscription },
      global: { stubs: { BaseDialog: BaseDialogStub } }
    })

    const daily = wrapper.find('[data-test="reset-window-daily"]').element as HTMLInputElement
    const weekly = wrapper.find('[data-test="reset-window-weekly"]').element as HTMLInputElement
    const monthly = wrapper.find('[data-test="reset-window-monthly"]').element as HTMLInputElement

    // Group has daily (10) & monthly (100), no weekly
    expect(daily.checked).toBe(true)
    expect(weekly.checked).toBe(false)
    expect(monthly.checked).toBe(true)

    await wrapper.find('[data-test="reset-window-monthly"]').setValue(false)
    await wrapper.find('[data-test="reset-quota-submit-btn"]').trigger('click')
    await flushPromises()

    expect(resetQuota).toHaveBeenCalledWith(7, { daily: true, weekly: false, monthly: false })
    expect(wrapper.emitted('reset')).toHaveLength(1)
  })
})
