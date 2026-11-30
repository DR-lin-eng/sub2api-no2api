import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import AdminAffiliateSettingsPage from '../presentation/pages/AdminAffiliateSettingsPage.vue'

const { getSettings, updateSettings, listUsers, showError, showSuccess } = vi.hoisted(() => ({
  getSettings: vi.fn(),
  updateSettings: vi.fn(),
  listUsers: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('@/features/affiliate/data/datasources/adminAffiliatesDatasource', () => ({
  affiliatesAPI: {
    getSettings,
    updateSettings,
    listUsers,
    lookupUsers: vi.fn().mockResolvedValue([]),
    updateUserSettings: vi.fn().mockResolvedValue({ user_id: 1 }),
    clearUserSettings: vi.fn().mockResolvedValue({ user_id: 1 }),
    batchSetRate: vi.fn().mockResolvedValue({ affected: 1 }),
  },
}))

vi.mock('@/core/stores/appStore', () => ({
  useAppStore: () => ({
    showError,
    showSuccess,
  }),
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

describe('AdminAffiliateSettingsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    getSettings.mockResolvedValue({
      affiliate_enabled: true,
      affiliate_admin_recharge_enabled: false,
      affiliate_rebate_rate: 15,
      affiliate_rebate_freeze_hours: 24,
      affiliate_rebate_duration_days: 90,
      affiliate_rebate_per_invitee_cap: 50,
    })
    updateSettings.mockImplementation(async (payload) => ({
      affiliate_enabled: true,
      affiliate_admin_recharge_enabled: Boolean(payload.affiliate_admin_recharge_enabled),
      affiliate_rebate_rate: payload.affiliate_rebate_rate ?? 15,
      affiliate_rebate_freeze_hours: payload.affiliate_rebate_freeze_hours ?? 24,
      affiliate_rebate_duration_days: payload.affiliate_rebate_duration_days ?? 90,
      affiliate_rebate_per_invitee_cap: payload.affiliate_rebate_per_invitee_cap ?? 50,
    }))
    listUsers.mockResolvedValue({
      items: [
        {
          user_id: 7,
          email: 'partner@example.com',
          username: 'partner',
          aff_code: 'PARTNER88',
          aff_code_custom: true,
          aff_rebate_rate_percent: 35,
          aff_count: 12,
        },
      ],
      total: 1,
    })
  })

  function mountPage() {
    return mount(AdminAffiliateSettingsPage, {
      global: {
        stubs: {
          AppLayout: { template: '<main><slot /></main>' },
          RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' },
          Icon: true,
          LoadingSpinner: true,
          ConfirmDialog: true,
        },
      },
    })
  }

  it('loads affiliate settings and custom users, and submits updated rules', async () => {
    const wrapper = mountPage()
    await flushPromises()

    expect(getSettings).toHaveBeenCalledTimes(1)
    expect(listUsers).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="affiliate-disabled-banner"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('partner@example.com')
    expect(wrapper.text()).toContain('PARTNER88')

    await wrapper.get('[data-testid="affiliate-rebate-rate-input"]').setValue('25')
    await wrapper.get('[data-testid="affiliate-freeze-hours-input"]').setValue('48')
    await wrapper.get('[data-testid="affiliate-duration-days-input"]').setValue('180')
    await wrapper.get('[data-testid="affiliate-per-invitee-cap-input"]').setValue('200')
    await wrapper.get('form').trigger('submit.prevent')
    await flushPromises()

    expect(updateSettings).toHaveBeenCalledWith({
      affiliate_admin_recharge_enabled: false,
      affiliate_rebate_rate: 25,
      affiliate_rebate_freeze_hours: 48,
      affiliate_rebate_duration_days: 180,
      affiliate_rebate_per_invitee_cap: 200,
    })
    expect(showSuccess).toHaveBeenCalled()
    wrapper.unmount()
  })

  it('shows disabled banner when affiliate_enabled is false', async () => {
    getSettings.mockResolvedValueOnce({
      affiliate_enabled: false,
      affiliate_admin_recharge_enabled: false,
      affiliate_rebate_rate: 20,
      affiliate_rebate_freeze_hours: 0,
      affiliate_rebate_duration_days: 0,
      affiliate_rebate_per_invitee_cap: 0,
    })

    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.find('[data-testid="affiliate-disabled-banner"]').exists()).toBe(true)
    wrapper.unmount()
  })
})
