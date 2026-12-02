import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

import AdminAffiliateUserOverviewDialog from '../presentation/widgets/AdminAffiliateUserOverviewDialog.vue'
import type { AffiliateUserOverview } from '../data/datasources/adminAffiliatesDatasource'

const { getUserOverview, showError, showSuccess } = vi.hoisted(() => ({
  getUserOverview: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('@/features/affiliate/data/datasources/adminAffiliatesDatasource', () => ({
  affiliatesAPI: { getUserOverview },
}))

vi.mock('@/core/stores/appStore', () => ({
  useAppStore: () => ({ showError, showSuccess }),
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}))

function createOverview(overrides: Partial<AffiliateUserOverview> = {}): AffiliateUserOverview {
  return {
    user_id: 10,
    email: 'user10@example.com',
    username: 'user10',
    aff_code: 'CODE10',
    rebate_rate_percent: 15,
    invited_count: 8,
    rebated_invitee_count: 5,
    available_quota: 42.5,
    debt: 0,
    history_quota: 120,
    ...overrides,
  }
}

function mountDialog(props: { show: boolean; userId: number | null }) {
  return mount(AdminAffiliateUserOverviewDialog, {
    props,
    global: {
      stubs: {
        BaseDialog: {
          props: ['show', 'title'],
          emits: ['close'],
          template: '<div v-if="show" data-testid="overview-dialog"><slot /><div data-testid="overview-footer"><slot name="footer" /></div></div>',
        },
        LoadingSpinner: { template: '<div data-testid="spinner" />' },
        AdminAffiliateWithdrawForm: {
          props: ['userId', 'availableQuota'],
          emits: ['withdrawn'],
          template: '<button type="button" data-testid="stub-withdraw" @click="$emit(\'withdrawn\', userId)">withdraw</button>',
        },
      },
    },
  })
}

describe('AdminAffiliateUserOverviewDialog', () => {
  beforeEach(() => {
    getUserOverview.mockReset()
    showError.mockReset()
    showSuccess.mockReset()
  })

  it('renders user metrics, debt when positive, withdraw form, and footer close button', async () => {
    getUserOverview.mockResolvedValue(createOverview({ debt: 7.25 }))
    const wrapper = mountDialog({ show: true, userId: 10 })
    await flushPromises()

    expect(getUserOverview).toHaveBeenCalledWith(10)
    expect(wrapper.text()).toContain('#10')
    expect(wrapper.text()).toContain('user10@example.com')
    expect(wrapper.text()).toContain('CODE10')
    expect(wrapper.text()).toContain('$42.50')
    expect(wrapper.get('[data-testid="affiliate-overview-debt"]').text()).toContain('$7.25')
    expect(wrapper.find('[data-testid="stub-withdraw"]').exists()).toBe(true)

    await wrapper.get('[data-testid="overview-footer"] button').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('ignores stale responses when userId changes rapidly', async () => {
    let resolveFirst!: (val: AffiliateUserOverview) => void
    let resolveSecond!: (val: AffiliateUserOverview) => void
    getUserOverview
      .mockImplementationOnce(() => new Promise<AffiliateUserOverview>((r) => { resolveFirst = r }))
      .mockImplementationOnce(() => new Promise<AffiliateUserOverview>((r) => { resolveSecond = r }))

    const wrapper = mountDialog({ show: true, userId: 1 })
    await wrapper.setProps({ userId: 2 })

    resolveSecond(createOverview({ user_id: 2, email: 'second@example.com' }))
    await flushPromises()
    expect(wrapper.text()).toContain('second@example.com')

    resolveFirst(createOverview({ user_id: 1, email: 'first@example.com' }))
    await flushPromises()
    expect(wrapper.text()).toContain('second@example.com')
    expect(wrapper.text()).not.toContain('first@example.com')
  })
})
