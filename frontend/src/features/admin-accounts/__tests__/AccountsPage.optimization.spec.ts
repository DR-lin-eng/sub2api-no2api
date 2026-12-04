import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import AccountsPage from '@/features/admin-accounts/presentation/pages/AccountsPage.vue'
import ConfirmDialog from '@/common/widgets/feedback/ConfirmDialog.vue'
import AccountActionMenu from '@/features/admin-accounts/presentation/widgets/AccountActionMenu.vue'

const {
  listAccounts,
  listWithEtag,
  getStatusSummary,
  getBatchTodayStats,
  getAllProxies,
  getAllGroups,
  batchDelete,
  batchClearError,
  batchRefresh,
  refreshCredentials,
  resetAccountQuota,
  deleteAccount,
  showError,
  showSuccess,
  showWarning
} = vi.hoisted(() => ({
  listAccounts: vi.fn(),
  listWithEtag: vi.fn(),
  getStatusSummary: vi.fn(),
  getBatchTodayStats: vi.fn(),
  getAllProxies: vi.fn(),
  getAllGroups: vi.fn(),
  batchDelete: vi.fn(),
  batchClearError: vi.fn(),
  batchRefresh: vi.fn(),
  refreshCredentials: vi.fn(),
  resetAccountQuota: vi.fn(),
  deleteAccount: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
  showWarning: vi.fn()
}))

vi.mock('@/features/admin-accounts/data/datasources/adminAccountQueries', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/features/admin-accounts/data/datasources/adminAccountQueries')>()),
  list: listAccounts,
  listWithEtag,
  getStatusSummary,
  getBatchTodayStats,
  getUpstreamBillingRatesWithEtag: vi.fn().mockResolvedValue({ notModified: true, etag: null, data: null }),
  getUpstreamBillingProbeSettings: vi.fn().mockResolvedValue({ enabled: false, interval_minutes: 30 }),
  getById: vi.fn()
}))

vi.mock('@/features/admin-accounts/data/datasources/adminAccountActions', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/features/admin-accounts/data/datasources/adminAccountActions')>()),
  batchDelete,
  batchClearError,
  batchRefresh,
  refreshCredentials,
  resetAccountQuota,
  deleteAccount
}))

vi.mock('@/features/admin-proxies/data/datasources/adminProxiesDatasource', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/features/admin-proxies/data/datasources/adminProxiesDatasource')>()),
  getAllWithCount: getAllProxies
}))
vi.mock('@/features/admin-groups/data/datasources/adminGroupQueries', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/features/admin-groups/data/datasources/adminGroupQueries')>()),
  getAll: getAllGroups
}))
vi.mock('@/core/stores/appStore', () => ({
  useAppStore: () => ({ showError, showSuccess, showWarning, showToast: vi.fn(), hideToast: vi.fn() })
}))
vi.mock('@/features/auth/presentation/stores/authStore', () => ({
  useAuthStore: () => ({ token: 'test-token', isSimpleMode: false })
}))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

const DataTableStub = {
  props: ['columns', 'data', 'activeRowKey'],
  emits: ['rowClick'],
  template: `
    <div data-test="data-table">
      <div
        v-for="row in data"
        :key="row.id"
        :data-test="'row-' + row.id"
        :data-active="String(activeRowKey === row.id)"
        @click="$emit('rowClick', row)"
      >
        <slot name="cell-select" :row="row" />
        <slot name="cell-actions" :row="row" />
      </div>
    </div>
  `
}

const sampleAccount = {
  id: 11,
  name: 'alpha-acc',
  platform: 'openai',
  type: 'oauth',
  status: 'active',
  schedulable: true,
  priority: 1,
  concurrency: 5,
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-03T00:00:00Z'
}

const mountPage = () =>
  mount(AccountsPage, {
    attachTo: document.body,
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        TablePageLayout: {
          template: '<div><slot name="actions" /><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>'
        },
        DataTable: DataTableStub,
        Pagination: true,
        ConfirmDialog: true,
        AccountTableActions: { template: '<div><slot name="after" /></div>' },
        AccountTableFilters: true,
        AccountActionMenu: true,
        AccountInspectorDrawer: {
          props: ['show', 'account'],
          emits: ['close'],
          template: '<div v-if="show" data-test="inspector-stub">{{ account?.name }}</div>'
        },
        Icon: true,
        PlatformTypeBadge: true,
        AccountStatusIndicator: true,
        AccountUsageCell: true,
        AccountCapacityCell: true,
        AccountTodayStatsCell: true,
        AccountHourlyUsageCell: true,
        AccountGroupsCell: true,
        AccountPriorityCell: true,
        UpstreamBillingRateCell: true,
        HelpTooltip: true,
        TotpStepUpDialog: true
      }
    }
  })

describe('AccountsPage P0-P3 optimizations', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
    listAccounts.mockResolvedValue({ items: [sampleAccount], total: 1, page: 1, page_size: 20, pages: 1 })
    listWithEtag.mockResolvedValue({ notModified: true, etag: null, data: null })
    getStatusSummary.mockResolvedValue({
      total: 10,
      active: 7,
      rate_limited: 1,
      temp_unschedulable: 0,
      error: 1,
      unschedulable: 1,
      inactive: 0
    })
    getBatchTodayStats.mockResolvedValue({ stats: {} })
    getAllProxies.mockResolvedValue([])
    getAllGroups.mockResolvedValue([])
    batchDelete.mockResolvedValue({ success: 1, failed: 0, success_ids: [11] })
    batchClearError.mockResolvedValue({ success: 1, failed: 0 })
    batchRefresh.mockResolvedValue({ success: 1, failed: 0 })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
  })

  it('replaces native window.confirm with ConfirmDialog for bulk delete, reset status, and refresh token', async () => {
    const nativeConfirm = vi.fn(() => true)
    vi.stubGlobal('confirm', nativeConfirm)

    const wrapper = mountPage()
    await flushPromises()

    // Select row 11 to reveal floating bulk dock
    await wrapper.get('[data-test="row-11"] input[type="checkbox"]').trigger('change')
    await flushPromises()

    // Bulk delete uses ConfirmDialog
    await wrapper.get('[data-test="bulk-action-delete"]').trigger('click')
    await flushPromises()
    expect(nativeConfirm).not.toHaveBeenCalled()
    let confirmDlg = wrapper.findAllComponents(ConfirmDialog).find(c => c.props('show'))
    expect(confirmDlg?.props('danger')).toBe(true)
    confirmDlg?.vm.$emit('confirm')
    await flushPromises()
    expect(batchDelete).toHaveBeenCalledWith([11])

    // Re-select and trigger bulk reset status
    await wrapper.get('[data-test="row-11"] input[type="checkbox"]').trigger('change')
    await flushPromises()
    await wrapper.get('[data-test="bulk-group-schedule"]').trigger('click')
    await wrapper.get('[data-test="bulk-action-reset-status"]').trigger('click')
    await flushPromises()
    expect(nativeConfirm).not.toHaveBeenCalled()
    confirmDlg = wrapper.findAllComponents(ConfirmDialog).find(c => c.props('show'))
    expect(confirmDlg).toBeTruthy()
    confirmDlg?.vm.$emit('confirm')
    await flushPromises()
    expect(batchClearError).toHaveBeenCalledWith([11])

    // Re-select and trigger bulk refresh token
    await wrapper.get('[data-test="row-11"] input[type="checkbox"]').trigger('change')
    await flushPromises()
    await wrapper.get('[data-test="bulk-group-sync"]').trigger('click')
    await wrapper.get('[data-test="bulk-action-refresh-token"]').trigger('click')
    await flushPromises()
    expect(nativeConfirm).not.toHaveBeenCalled()
    confirmDlg = wrapper.findAllComponents(ConfirmDialog).find(c => c.props('show'))
    expect(confirmDlg).toBeTruthy()
    confirmDlg?.vm.$emit('confirm')
    await flushPromises()
    expect(batchRefresh).toHaveBeenCalledWith([11])

    wrapper.unmount()
  })

  it('surfaces error feedback for refresh, reset quota, and delete failures instead of failing silently', async () => {
    const consoleErr = vi.spyOn(console, 'error').mockImplementation(() => {})
    refreshCredentials.mockRejectedValueOnce(new Error('refresh boom'))
    resetAccountQuota.mockRejectedValueOnce(new Error('quota boom'))
    deleteAccount.mockRejectedValueOnce(new Error('delete boom'))

    const wrapper = mountPage()
    await flushPromises()

    const menu = wrapper.findComponent(AccountActionMenu)
    menu.vm.$emit('refresh-token', sampleAccount)
    await flushPromises()
    expect(showError).toHaveBeenCalledWith('refresh boom')

    menu.vm.$emit('reset-quota', sampleAccount)
    await flushPromises()
    expect(showError).toHaveBeenCalledWith('quota boom')

    // Click row delete button then confirm
    const actionButtons = wrapper.findAll('[data-test="row-11"] button')
    await actionButtons[1].trigger('click')
    await flushPromises()
    const deleteConfirm = wrapper.findAllComponents(ConfirmDialog).find(c => c.props('show'))
    deleteConfirm?.vm.$emit('confirm')
    await flushPromises()
    expect(showError).toHaveBeenCalledWith('delete boom')

    consoleErr.mockRestore()
    wrapper.unmount()
  })

  it('filters by KPI status card and opens inspector drawer on row click', async () => {
    const wrapper = mountPage()
    await flushPromises()

    // Click KPI error card -> reloads list with status='error'
    expect(listAccounts.mock.calls[0]?.[2]?.lite).toBeUndefined()
    await wrapper.get('[data-test="status-kpi-error"]').trigger('click')
    await flushPromises()
    expect(listAccounts.mock.calls.at(-1)?.[2]).toMatchObject({ status: 'error' })

    // Click row 11 -> opens inspector drawer and marks row active
    await wrapper.get('[data-test="row-11"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="inspector-stub"]').text()).toContain('alpha-acc')
    expect(wrapper.get('[data-test="row-11"]').attributes('data-active')).toBe('true')

    wrapper.unmount()
  })
})
