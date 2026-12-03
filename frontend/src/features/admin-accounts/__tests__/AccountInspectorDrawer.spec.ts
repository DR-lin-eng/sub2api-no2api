import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'
import AccountInspectorDrawer from '@/features/admin-accounts/presentation/widgets/AccountInspectorDrawer.vue'
import type { Account } from '@/types'

vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string) => key })
}))

const sampleAccount: Account = {
  id: 77,
  name: 'openai-prod-01',
  notes: 'Primary production account',
  platform: 'openai',
  type: 'oauth',
  proxy_id: 2,
  proxy: { id: 2, name: 'US-West-01', country_code: 'US', status: 'active' } as any,
  concurrency: 10,
  priority: 5,
  rate_multiplier: 1.5,
  status: 'error',
  error_message: 'HTTP 429 rate limit exceeded',
  schedulable: true,
  last_used_at: '2026-12-03T10:00:00Z',
  expires_at: null,
  auto_pause_on_expired: false,
  created_at: '2026-11-01T00:00:00Z',
  updated_at: '2026-12-03T10:00:00Z',
  groups: [{ id: 1, name: 'Default' } as any],
  scheduler_scores: [{ group_id: 1, group_name: 'Default', base_score: 0.95, sticky_score: 1.2, sticky_weighted_enabled: true }]
} as any

const presentationStub: any = {
  accountHomepageUrl: () => '',
  accountDisplayEmail: () => 'ops@example.com',
  getOpenAIAuthMode: () => undefined,
  getAccountPlanType: () => 'plus',
  getAntigravityTierLabel: () => null,
  getAntigravityTierClass: () => '',
  getOpenAICompactMeta: () => null,
  getOpenAICompactTitle: () => '',
  proxyExpiryBadge: () => '',
  proxyExpiryText: () => '',
  getSchedulerScoreRows: (acc: Account) => acc.scheduler_scores ?? [],
  formatSchedulerScoreGroup: (s: any) => s.group_name,
  formatSchedulerScore: (v: unknown) => String(v),
  formatStickySchedulerScore: (s: any) => String(s.sticky_score),
  formatExpiresAt: () => '-',
  isExpired: () => false
}

const upstreamStub: any = {
  todayStatsByAccountId: ref({}),
  todayStatsLoading: ref(false),
  todayStatsError: ref(null),
  usageManualRefreshToken: ref(0),
  bulkOpenAIQuotaResults: new Map(),
  liveOpenAIQuotaResults: new Map(),
  liveOpenAIQuotaTransports: new Map(),
  upstreamQuotaResults: new Map(),
  upstreamBillingNow: ref(Date.now()),
  upstreamBillingProbeGloballyEnabled: ref(false),
  probingUpstreamBilling: new Set(),
  upstreamQuotaErrors: new Map(),
  queryingUpstreamQuota: new Map(),
  upstreamBillingFeedback: new Map(),
  upstreamQuotaFeedback: new Map(),
  handleProbeUpstreamBilling: vi.fn(),
  handleQueryUpstreamQuota: vi.fn()
}

const rowActionsStub: any = {
  handleShowTempUnsched: vi.fn(),
  togglingSchedulable: ref(null),
  handleToggleSchedulable: vi.fn(),
  handleAccountUpdated: vi.fn(),
  onRevertFallback: vi.fn(),
  handleEdit: vi.fn(),
  handleDelete: vi.fn(),
  openMenu: vi.fn()
}

describe('AccountInspectorDrawer', () => {
  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('renders account diagnostics, emits quick actions, and closes on Escape', async () => {
    const wrapper = mount(AccountInspectorDrawer, {
      attachTo: document.body,
      props: {
        show: true,
        account: sampleAccount,
        presentation: presentationStub,
        upstream: upstreamStub,
        rowActions: rowActionsStub,
        isBlockedByModal: false
      },
      global: {
        stubs: {
          Icon: true,
          PlatformTypeBadge: true,
          AccountStatusIndicator: true,
          AccountUsageCell: true,
          AccountCapacityCell: true,
          AccountTodayStatsCell: true,
          AccountHourlyUsageCell: true,
          AccountPriorityCell: true,
          AccountGroupsCell: true,
          UpstreamBillingRateCell: true
        }
      }
    })

    const drawerEl = document.body.querySelector('[data-test="account-inspector-drawer"]')
    expect(drawerEl).not.toBeNull()
    expect(drawerEl?.textContent).toContain('openai-prod-01')
    expect(drawerEl?.textContent).toContain('HTTP 429 rate limit exceeded')
    expect(drawerEl?.textContent).toContain('US-West-01')
    expect(drawerEl?.textContent).toContain('Primary production account')

    ;(document.body.querySelector('[data-test="inspector-action-edit"]') as HTMLButtonElement).click()
    expect(wrapper.emitted('edit')?.[0]).toEqual([sampleAccount])

    ;(document.body.querySelector('[data-test="inspector-action-recover"]') as HTMLButtonElement).click()
    expect(wrapper.emitted('recover-state')?.[0]).toEqual([sampleAccount])

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(wrapper.emitted('close')).toHaveLength(1)

    wrapper.unmount()
  })

  it('ignores Escape while a secondary modal is open on top of the drawer', async () => {
    const wrapper = mount(AccountInspectorDrawer, {
      attachTo: document.body,
      props: {
        show: true,
        account: sampleAccount,
        presentation: presentationStub,
        upstream: upstreamStub,
        rowActions: rowActionsStub,
        isBlockedByModal: true
      },
      global: {
        stubs: {
          Icon: true,
          PlatformTypeBadge: true,
          AccountStatusIndicator: true,
          AccountUsageCell: true,
          AccountCapacityCell: true,
          AccountTodayStatsCell: true,
          AccountHourlyUsageCell: true,
          AccountPriorityCell: true,
          AccountGroupsCell: true,
          UpstreamBillingRateCell: true
        }
      }
    })

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(wrapper.emitted('close')).toBeUndefined()
    wrapper.unmount()
  })
})
