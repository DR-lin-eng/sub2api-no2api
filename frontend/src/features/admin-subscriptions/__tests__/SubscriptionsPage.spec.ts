import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import AdminSubscriptionsPage from '../presentation/pages/SubscriptionsPage.vue'

const { listSubscriptions, revokeSubscription, restoreSubscription, getAllGroups, routerReplace } =
  vi.hoisted(() => ({
    listSubscriptions: vi.fn(),
    revokeSubscription: vi.fn(),
    restoreSubscription: vi.fn(),
    getAllGroups: vi.fn(),
    routerReplace: vi.fn(() => Promise.resolve())
  }))

let mockRouteQuery: Record<string, string> = {}

vi.mock('@/features/admin-subscriptions/data/datasources/adminSubscriptionsDatasource', () => ({
  default: {
    list: listSubscriptions,
    revoke: revokeSubscription,
    restore: restoreSubscription
  }
}))

vi.mock('@/features/admin-groups/data/datasources/adminGroupQueries', () => ({
  getAll: getAllGroups
}))

vi.mock('vue-router', async () => {
  const actual = await vi.importActual<typeof import('vue-router')>('vue-router')
  return {
    ...actual,
    useRoute: () => ({ query: mockRouteQuery }),
    useRouter: () => ({ replace: routerReplace })
  }
})

vi.mock('@/core/stores/appStore', () => ({
  useAppStore: () => ({
    showError: vi.fn(),
    showSuccess: vi.fn()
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

describe('Admin SubscriptionsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    mockRouteQuery = {}
    getAllGroups.mockResolvedValue([])
    listSubscriptions.mockResolvedValue({
      items: [
        {
          id: 11,
          user_id: 101,
          group_id: 2,
          status: 'active',
          starts_at: '2026-11-01T00:00:00Z',
          expires_at: new Date(Date.now() + 3 * 24 * 60 * 60 * 1000).toISOString(),
          daily_usage_usd: 1,
          weekly_usage_usd: 2,
          monthly_usage_usd: 3,
          daily_window_start: null,
          weekly_window_start: null,
          monthly_window_start: null,
          created_at: '2026-11-01T00:00:00Z',
          updated_at: '2026-11-01T00:00:00Z',
          user: { email: 'alice@example.com' }
        }
      ],
      total: 25,
      pages: 2
    })
  })

  const mountPage = () =>
    mount(AdminSubscriptionsPage, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          TablePageLayout: {
            template: '<div><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>'
          },
          DataTable: {
            name: 'DataTable',
            props: ['data', 'selectedKeys'],
            emits: ['update:selected-keys', 'sort'],
            template: `
              <div>
                <div v-for="row in data" :key="row.id">
                  <slot name="cell-actions" :row="row" />
                </div>
              </div>
            `
          },
          Pagination: {
            name: 'Pagination',
            props: ['page', 'total', 'pageSize'],
            emits: ['update:page', 'update:pageSize'],
            template: '<button data-test="change-page-size" @click="$emit(\'update:pageSize\', 50)">50</button>'
          },
          ConfirmDialog: {
            name: 'ConfirmDialog',
            props: ['show', 'loading'],
            emits: ['confirm', 'cancel'],
            template: '<button v-if="show" data-test="confirm-btn" @click="$emit(\'confirm\')">ok</button>'
          },
          RouterLink: true,
          AssignSubscriptionModal: true,
          AdjustSubscriptionModal: true,
          ResetQuotaModal: true,
          SubscriptionGuideModal: true,
          BulkSubscriptionActionDialog: true,
          UserSearchSelect: true,
          Select: true,
          GroupBadge: true,
          SubscriptionQuotaBars: true,
          EmptyState: true,
          Icon: true
        }
      }
    })

  it('persists page size to localStorage when changed and aborts in-flight request on unmount', async () => {
    let capturedSignal: AbortSignal | undefined
    listSubscriptions.mockImplementation((_p: number, _ps: number, _f: unknown, opts?: { signal?: AbortSignal }) => {
      capturedSignal = opts?.signal
      return new Promise(() => {})
    })

    const wrapper = mountPage()
    expect(capturedSignal?.aborted).toBe(false)
    wrapper.unmount()
    expect(capturedSignal?.aborted).toBe(true)

    listSubscriptions.mockResolvedValue({ items: [], total: 25, pages: 2 })
    window.__APP_CONFIG__ = {
      table_default_page_size: 20,
      table_page_size_options: [10, 20, 50, 100]
    } as any
    const wrapper2 = mountPage()
    await flushPromises()
    await wrapper2.find('[data-test="change-page-size"]').trigger('click')
    await flushPromises()
    expect(localStorage.getItem('table-page-size')).toBeNull()
    expect(localStorage.getItem('admin-subscriptions-page-size')).toBe('50')
    wrapper2.unmount()

    // Simulate full page reload with server-injected default page size 20
    listSubscriptions.mockClear()
    const wrapper3 = mountPage()
    await flushPromises()
    expect(listSubscriptions).toHaveBeenCalledWith(1, 50, expect.any(Object), expect.any(Object))
    wrapper3.unmount()
    delete window.__APP_CONFIG__
  })

  it('restores filter state from route.query and supports expiring-soon toggle & reset filters', async () => {
    mockRouteQuery = { status: 'expired', platform: 'composite', page: '2' }
    const wrapper = mountPage()
    await flushPromises()

    expect(listSubscriptions).toHaveBeenCalledWith(
      2,
      expect.any(Number),
      expect.objectContaining({ status: 'expired', platform: 'composite' }),
      expect.any(Object)
    )

    expect(wrapper.find('[data-test="reset-filters-btn"]').exists()).toBe(true)
    await wrapper.find('[data-test="reset-filters-btn"]').trigger('click')
    await flushPromises()

    expect(routerReplace).toHaveBeenCalledWith({ query: {} })

    listSubscriptions.mockResolvedValueOnce({ items: [], total: 23, pages: 2 })
    await wrapper.find('[data-test="expiring-soon-filter-btn"]').trigger('click')
    await flushPromises()
    expect(routerReplace).toHaveBeenLastCalledWith({ query: { expiring_soon: '1' } })
    expect(listSubscriptions).toHaveBeenLastCalledWith(
      1,
      expect.any(Number),
      expect.objectContaining({ status: 'expiring_soon', sort_by: 'expires_at', sort_order: 'asc' }),
      expect.any(Object)
    )
    const pager = wrapper.findComponent({ name: 'Pagination' })
    expect(pager.props('total')).toEqual(23)
    pager.vm.$emit('update:page', 2)
    await flushPromises()
    expect(listSubscriptions).toHaveBeenLastCalledWith(
      2,
      expect.any(Number),
      expect.objectContaining({ status: 'expiring_soon' }),
      expect.any(Object)
    )
    wrapper.unmount()
  })

  it('guards revoke against duplicate clicks and removes revoked id from selection', async () => {
    let resolveRevoke!: () => void
    revokeSubscription.mockImplementation(
      () =>
        new Promise<void>((resolve) => {
          resolveRevoke = resolve
        })
    )

    const wrapper = mountPage()
    await flushPromises()

    // Select row #11
    wrapper.findComponent({ name: 'DataTable' }).vm.$emit('update:selected-keys', [11])
    await flushPromises()
    expect(wrapper.find('[data-test="bulk-selection-bar"]').exists()).toBe(true)

    // Open revoke confirm dialog
    const revokeBtn = wrapper.findAll('button').find((b) => b.text().includes('admin.subscriptions.revoke'))
    expect(revokeBtn).toBeDefined()
    await revokeBtn!.trigger('click')
    await flushPromises()

    // Double click confirm while request is in flight
    const confirmBtn = wrapper.find('[data-test="confirm-btn"]')
    await confirmBtn.trigger('click')
    await confirmBtn.trigger('click')
    expect(revokeSubscription).toHaveBeenCalledTimes(1)

    resolveRevoke()
    await flushPromises()
    expect(wrapper.find('[data-test="bulk-selection-bar"]').exists()).toBe(false)
  })
})
