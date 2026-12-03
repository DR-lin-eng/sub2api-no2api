import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

import AccountsView from '@/features/admin-accounts/presentation/pages/AccountsPage.vue'

const {
  listAccounts,
  listWithEtag,
  getBatchTodayStats,
  getAllProxies,
  getAllGroups
} = vi.hoisted(() => ({
  listAccounts: vi.fn(),
  listWithEtag: vi.fn(),
  getBatchTodayStats: vi.fn(),
  getAllProxies: vi.fn(),
  getAllGroups: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      list: listAccounts,
      listWithEtag,
      getBatchTodayStats,
      getUpstreamBillingProbeSettings: vi.fn().mockResolvedValue({ enabled: true, interval_minutes: 30 }),
      delete: vi.fn(),
      batchClearError: vi.fn(),
      batchRefresh: vi.fn(),
      toggleSchedulable: vi.fn()
    },
    proxies: {
      getAll: getAllProxies
    },
    groups: {
      getAll: getAllGroups
    }
  }
}))

vi.mock('@/features/admin-accounts/data/datasources/adminAccountQueries', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/features/admin-accounts/data/datasources/adminAccountQueries')>()
  return {
    ...actual,
    list: listAccounts,
    listWithEtag,
    getStatusSummary: vi.fn().mockResolvedValue({ total: 0, active: 0, rate_limited: 0, temp_unschedulable: 0, error: 0, unschedulable: 0, inactive: 0 }),
    getBatchTodayStats,
    getUpstreamBillingRatesWithEtag: vi.fn().mockResolvedValue({ notModified: true, etag: null, data: null }),
    getUpstreamBillingProbeSettings: vi.fn().mockResolvedValue({ enabled: true, interval_minutes: 30 }),
    getById: vi.fn()
  }
})

vi.mock('@/features/admin-accounts/data/datasources/adminAccountActions', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/features/admin-accounts/data/datasources/adminAccountActions')>()),
  probeUpstreamBilling: vi.fn(),
  probeUpstreamBillingBatch: vi.fn().mockResolvedValue([]),
  queryUpstreamQuota: vi.fn()
}))

vi.mock('@/features/admin-proxies/data/datasources/adminProxiesDatasource', () => ({ getAll: getAllProxies, getAllWithCount: getAllProxies }))
vi.mock('@/features/admin-groups/data/datasources/adminGroupQueries', () => ({ getAll: getAllGroups }))

vi.mock('@/core/stores/appStore', () => ({
  useAppStore: () => ({
    showError: vi.fn(),
    showSuccess: vi.fn(),
    showInfo: vi.fn()
  })
}))

vi.mock('@/features/auth/presentation/stores/authStore', () => ({
  useAuthStore: () => ({
    token: 'test-token'
  })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

// Render the scheduler-score cell slot for every row so the fallback logic is observable.
const DataTableStub = {
  props: ['columns', 'data'],
  template: `
    <div data-test="data-table">
      <div v-for="row in data" :key="row.id" :data-test="'scheduler-score-' + row.id">
        <slot name="cell-scheduler_score" :row="row" />
      </div>
      <div v-for="row in data" :key="'hourly-' + row.id" :data-test="'hourly-usage-' + row.id">
        <slot name="cell-hourly_usage" :row="row" />
      </div>
      <div v-for="row in data" :key="'status-' + row.id" :data-test="'status-' + row.id">
        <slot name="cell-status" :row="row" />
      </div>
    </div>
  `
}

function mountView() {
  return mount(AccountsView, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        TablePageLayout: {
          template: '<div><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>'
        },
        DataTable: DataTableStub,
        HelpTooltip: true,
        Pagination: true,
        ConfirmDialog: true,
        AccountTableActions: { template: '<div><slot name="beforeCreate" /><slot name="after" /></div>' },
        AccountTableFilters: { template: '<div></div>' },
        AccountBulkActionsBar: true,
        AccountActionMenu: true,
        ImportDataModal: true,
        ReAuthAccountModal: true,
        AccountTestModal: true,
        AccountStatsModal: true,
        ScheduledTestsPanel: true,
        SyncFromCrsModal: true,
        TempUnschedStatusModal: true,
        ErrorPassthroughRulesModal: true,
        TLSFingerprintProfilesModal: true,
        CreateAccountDialog: true,
        EditAccountDialog: true,
        BulkEditAccountDialog: true,
        PlatformTypeBadge: true,
        AccountCapacityCell: true,
        AccountStatusIndicator: true,
        AccountTodayStatsCell: true,
        AccountGroupsCell: true,
        AccountUsageCell: true,
        Icon: true
      }
    }
  })
}

const baseAccount = {
  platform: 'openai',
  type: 'apikey',
  status: 'active',
  schedulable: true,
  concurrency: 1,
  priority: 0,
  error_message: null,
  last_used_at: null,
  expires_at: null,
  auto_pause_on_expired: false,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z'
}

describe('admin AccountsView scheduler score column', () => {
  beforeEach(() => {
    localStorage.clear()

    listAccounts.mockReset()
    listWithEtag.mockReset()
    getBatchTodayStats.mockReset()
    getAllProxies.mockReset()
    getAllGroups.mockReset()

    listAccounts.mockResolvedValue({
      items: [
        {
          ...baseAccount,
          id: 1,
          name: 'ungrouped-openai',
          // 未分组账号：后端只返回基础分（scheduler_score），无分组维度分数
          scheduler_score: {
            base_score: 1.234567,
            sticky_score: 0,
            sticky_weighted_enabled: false
          }
        },
        {
          ...baseAccount,
          id: 2,
          name: 'grouped-openai',
          scheduler_score: {
            base_score: 2,
            sticky_score: 3,
            sticky_weighted_enabled: true
          },
          scheduler_scores: [
            {
              group_id: 5,
              group_name: 'group-five',
              base_score: 2,
              sticky_score: 3,
              sticky_weighted_enabled: true
            }
          ]
        },
        {
          ...baseAccount,
          id: 3,
          name: 'no-score',
          platform: 'anthropic'
        }
      ],
      total: 3,
      page: 1,
      page_size: 20,
      pages: 1
    })
    listWithEtag.mockResolvedValue({
      notModified: true,
      etag: null,
      data: null
    })
    getBatchTodayStats.mockResolvedValue({ stats: {} })
    getAllProxies.mockResolvedValue([])
    getAllGroups.mockResolvedValue([])
  })

  it('falls back to the base score for ungrouped accounts instead of showing a dash', async () => {
    const wrapper = mountView()
    await flushPromises()

    expect(listAccounts.mock.calls[0]?.[2]).toEqual(expect.objectContaining({
      include_scheduler_score: '0',
      include_hourly_usage: '0'
    }))

    const ungroupedCell = wrapper.find('[data-test="scheduler-score-1"]')
    expect(ungroupedCell.exists()).toBe(true)
    expect(ungroupedCell.text()).toContain('1.234567')
    expect(ungroupedCell.text()).toContain('admin.accounts.schedulerScore.ungrouped')
    expect(ungroupedCell.text()).not.toBe('-')
  })

  it('keeps the schedulable switch column shrink-wrapped and centered', async () => {
    const wrapper = mountView()
    await flushPromises()

    const columns = wrapper.findComponent(DataTableStub).props('columns') as Array<{ key: string; class?: string }>
    expect(columns.find(column => column.key === 'schedulable')?.class).toBe(
      'w-px whitespace-nowrap text-center'
    )
  })

  it('loads hourly usage only after the hidden column is enabled', async () => {
    const wrapper = mountView()
    await flushPromises()

    const initialColumns = wrapper.findComponent(DataTableStub).props('columns') as Array<{ key: string }>
    expect(initialColumns.some(column => column.key === 'hourly_usage')).toBe(false)
    expect(listAccounts).toHaveBeenCalledTimes(1)

    listAccounts.mockResolvedValue({
      items: [
        {
          ...baseAccount,
          id: 1,
          name: 'hourly-openai',
          hourly_usage: {
            total_requests: 10,
            successful_requests: 8,
            success_rate: 0.8,
            avg_first_token_ms: 1250,
            error_4xx: 1,
            error_5xx: 1
          }
        }
      ],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1
    })

    await wrapper.get('[data-test="view-settings-trigger"]').trigger('click')
    const hourlyToggle = wrapper.get('[data-test="toggle-column-hourly_usage"]')
    await hourlyToggle.trigger('click')
    await flushPromises()

    expect(listAccounts).toHaveBeenCalledTimes(2)
    expect(listAccounts.mock.calls[1]?.[2]).toEqual(expect.objectContaining({
      include_hourly_usage: '1'
    }))
    const visibleColumns = wrapper.findComponent(DataTableStub).props('columns') as Array<{ key: string }>
    expect(visibleColumns.some(column => column.key === 'hourly_usage')).toBe(true)
    const cell = wrapper.find('[data-test="hourly-usage-1"]')
    expect(cell.text()).toContain('1.25s')
    expect(cell.text()).toContain('80.0%')
    expect(cell.text()).toContain('1')
  })

  it('migrates existing saved layouts with hourly usage hidden', async () => {
    localStorage.setItem('account-hidden-columns', JSON.stringify([]))
    localStorage.setItem('account-hidden-columns-version', 'scheduler-score-hidden-by-default')

    const wrapper = mountView()
    await flushPromises()

    expect(listAccounts.mock.calls[0]?.[2]).toEqual(expect.objectContaining({
      include_hourly_usage: '0'
    }))
    const columns = wrapper.findComponent(DataTableStub).props('columns') as Array<{ key: string }>
    expect(columns.some(column => column.key === 'hourly_usage')).toBe(false)
    expect(JSON.parse(localStorage.getItem('account-hidden-columns') ?? '[]')).toContain('hourly_usage')
  })

  it('renders per-group scores for grouped accounts', async () => {
    const wrapper = mountView()
    await flushPromises()

    const groupedCell = wrapper.find('[data-test="scheduler-score-2"]')
    expect(groupedCell.exists()).toBe(true)
    expect(groupedCell.text()).toContain('group-five')
    expect(groupedCell.text()).toContain('2')
  })

  it('keeps scheduler score hidden for old saved column settings until the admin opts in again', async () => {
    localStorage.setItem('account-hidden-columns', JSON.stringify(['today_stats']))

    mountView()
    await flushPromises()

    expect(listAccounts.mock.calls[0]?.[2]).toEqual(expect.objectContaining({
      include_scheduler_score: '0'
    }))
    expect(JSON.parse(localStorage.getItem('account-hidden-columns') || '[]')).toContain('scheduler_score')
  })

  it('requests scheduler scores when the migrated column settings explicitly show the column', async () => {
    localStorage.setItem('account-hidden-columns', JSON.stringify(['today_stats']))
    localStorage.setItem('account-hidden-columns-version', 'scheduler-score-hidden-by-default')

    mountView()
    await flushPromises()

    expect(listAccounts.mock.calls[0]?.[2]).toEqual(expect.objectContaining({
      include_scheduler_score: '1'
    }))
  })

  it('still shows a dash when no scheduler score is available', async () => {
    const wrapper = mountView()
    await flushPromises()

    const emptyCell = wrapper.find('[data-test="scheduler-score-3"]')
    expect(emptyCell.exists()).toBe(true)
    expect(emptyCell.text()).toBe('-')
  })

  it('marks accounts whose stream scheduling is degraded', async () => {
    listAccounts.mockResolvedValue({
      items: [{
        ...baseAccount,
        id: 43,
        name: 'degraded-stream',
        stream_degraded: true,
        stream_degradation_level: 2,
        stream_next_probe_at: '2026-07-23T10:00:00Z'
      }],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1
    })

    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.find('[data-test="status-43"]').text()).toContain('admin.accounts.streamDegraded')
    expect(wrapper.find('[data-test="status-43"]').text()).toContain('admin.accounts.streamNextProbe')
  })
})
