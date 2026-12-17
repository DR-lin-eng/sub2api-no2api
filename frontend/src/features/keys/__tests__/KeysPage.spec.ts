import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'

import type { ApiKey } from '@/types'
import KeysView from '../presentation/pages/KeysPage.vue'

const {
  listKeys,
  createKey,
  getPublicSettings,
  getDashboardApiKeysUsage,
  getDashboardApiKeysPendingUsage,
  getAvailableGroups,
  getUserGroupRates,
  updateKey,
  showError,
  showSuccess,
  copyToClipboard,
  isCurrentStep,
  nextStep,
} = vi.hoisted(() => ({
  listKeys: vi.fn(),
  createKey: vi.fn(),
  getPublicSettings: vi.fn(),
  getDashboardApiKeysUsage: vi.fn(),
  getDashboardApiKeysPendingUsage: vi.fn(),
  getAvailableGroups: vi.fn(),
  getUserGroupRates: vi.fn(),
  updateKey: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
  copyToClipboard: vi.fn(),
  isCurrentStep: vi.fn(),
  nextStep: vi.fn(),
}))

vi.mock('@/features/keys/presentation/widgets/UseKeyDialog.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    __esModule: true,
    default: defineComponent({
      props: { show: Boolean, apiKey: String },
      setup: props => () => props.show
        ? h('div', { 'data-test': 'connection-dialog-stub' }, props.apiKey)
        : null,
    }),
  }
})

const messages: Record<string, string> = {
  'common.actions': 'Actions',
  'common.edit': 'Edit',
  'common.name': 'Name',
  'common.loading': 'Loading...',
  'common.refresh': 'Refresh',
  'common.status': 'Status',
  'keys.apiKey': 'API Key',
  'keys.allGroups': 'All Groups',
  'keys.allStatus': 'All Status',
  'keys.columnSettings': 'Column Settings',
  'keys.createKey': 'Create API Key',
  'keys.created': 'Created',
  'keys.expiresAt': 'Expires',
  'keys.group': 'Group',
  'keys.groupRouting': 'Routing Groups',
  'keys.groupBindings.primary': 'Primary',
  'keys.groupBindings.fallback': 'Fallback',
  'keys.groupBindings.fallbackPosition': 'Fallback {position}',
  'keys.groupBindings.singleGroup': 'No fallback groups configured',
  'keys.groupBindings.notConfigured': 'No routing groups',
  'keys.groupBindings.configure': 'Configure',
  'keys.groupBindings.manage': 'Manage',
  'keys.groupBindings.manageFor': 'Manage routing groups for {name}',
  'keys.groupBindings.manageEmpty': 'No routing groups configured',
  'keys.groupBindings.moreGroups': '+{count}',
  'keys.groupBindings.rateCeilingShort': '≤{rate}x',
  'keys.groupBindings.dialogTitle': 'Manage Routing Groups',
  'keys.groupBindings.dialogDescription': 'Configure routing for {name}',
  'keys.groupBindings.groupCount': '{count} groups',
  'keys.groupBindings.currentPrimary': 'Current primary: {group}',
  'keys.groupBindings.save': 'Save groups',
  'keys.groupBindings.updatedSuccess': 'Routing groups updated',
  'keys.groupBindings.updateFailed': 'Failed to update routing groups',
  'keys.groupBindings.orderHint': 'Groups are tried in order.',
  'keys.id': 'ID',
  'keys.currentConcurrency': 'Current Concurrency',
  'keys.lastUsedAt': 'Last Used',
  'keys.lastUsedIP': 'Last Used IP',
  'keys.rateLimitColumn': 'Rate Limit',
  'keys.searchPlaceholder': 'Search name or key...',
  'keys.status.active': 'Active',
  'keys.status.expired': 'Expired',
  'keys.status.inactive': 'Inactive',
  'keys.status.quota_exhausted': 'Quota exhausted',
  'keys.usage': 'Usage',
  'keys.today': 'Today',
  'keys.total': 'Last 30d',
  'keys.pendingSettlement': 'Of which pending',
  'keys.pendingUsageUnavailable': 'Pending usage syncing',
  'keys.usageLoadFailed': 'Usage unavailable',
}

vi.mock('@/features/keys/data/datasources/keysDatasource', () => ({
  keysAPI: {
    list: listKeys,
    create: createKey,
    update: updateKey,
    delete: vi.fn(),
    toggleStatus: vi.fn(),
    getClientIp: vi.fn().mockResolvedValue('203.0.113.42'),
  },
}))

vi.mock('@/features/auth/data/datasources/authQueries', () => ({
  getPublicSettings,
}))

vi.mock('@/features/usage/data/datasources/usageDatasource', () => ({
  usageAPI: {
    getDashboardApiKeysUsage,
    getDashboardApiKeysPendingUsage,
  },
}))

vi.mock('@/features/groups-user/data/datasources/groupsUserDatasource', () => ({
  userGroupsAPI: {
    getAvailable: getAvailableGroups,
    getUserGroupRates,
  },
}))

vi.mock('@/core/stores/appStore', () => ({
  useAppStore: () => ({
    showError,
    showSuccess,
  }),
}))

vi.mock('@/core/stores/onboardingStore', () => ({
  useOnboardingStore: () => ({
    isCurrentStep,
    nextStep,
  }),
}))

vi.mock('@/common/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard,
  }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params: Record<string, string | number> = {}) => {
        let message = messages[key] ?? key
        for (const [name, value] of Object.entries(params)) {
          message = message.replace(`{${name}}`, String(value))
        }
        return message
      },
    }),
  }
})

const createApiKey = (): ApiKey => ({
  id: 1,
  user_id: 1,
  key: 'sk-test-key',
  name: 'test-key',
  group_id: null,
  group_bindings: [],
  status: 'active',
  ip_whitelist: [],
  ip_blacklist: [],
  last_used_at: null,
  last_used_ip: null,
  quota: 0,
  quota_used: 0,
  expires_at: null,
  created_at: '2026-06-27T00:00:00Z',
  updated_at: '2026-06-27T00:00:00Z',
  concurrency_limit: 0,
  current_concurrency: 3,
  rate_limit_5h: 0,
  rate_limit_1d: 0,
  rate_limit_7d: 0,
  usage_5h: 0,
  usage_1d: 0,
  usage_7d: 0,
  window_5h_start: null,
  window_1d_start: null,
  window_7d_start: null,
  reset_5h_at: null,
  reset_1d_at: null,
  reset_7d_at: null,
})

const AppLayoutStub = {
  template: '<div><slot /></div>',
}

const TablePageLayoutStub = {
  template: `
    <div>
      <slot name="filters" />
      <slot name="actions" />
      <slot name="table" />
      <slot name="pagination" />
    </div>
  `,
}

const DataTableStub = {
  name: 'DataTable',
  props: ['columns', 'data', 'loading'],
  emits: ['sort'],
  template: `
    <div>
      <div data-test="columns">{{ columns.map((col) => col.key).join(',') }}</div>
      <div data-test="columns-meta">{{ JSON.stringify(columns.map((col) => ({ key: col.key, sortable: !!col.sortable }))) }}</div>
      <button data-test="sort-current-concurrency" @click="$emit('sort', 'current_concurrency', 'asc')">
        Sort Current Concurrency
      </button>
      <div v-for="row in data" :key="row.id">
        <div
          v-if="columns.some((col) => col.key === 'id')"
          data-test="key-id"
        >
          <slot name="cell-id" :value="row.id" :row="row" />
        </div>
        <slot name="cell-name" :value="row.name" :row="row" />
        <div data-test="api-key-cell">
          <slot name="cell-key" :value="row.key" :row="row" />
        </div>
        <div data-test="group-routing">
          <slot name="cell-group" :value="row.group" :row="row" />
        </div>
        <div data-test="current-concurrency">
          <slot name="cell-current_concurrency" :value="row.current_concurrency" :row="row" />
        </div>
        <div data-test="usage" :data-key-id="row.id">
          <slot name="cell-usage" :row="row" />
        </div>
        <div
          v-if="columns.some((col) => col.key === 'last_used_ip')"
          data-test="last-used-ip"
        >
          <slot name="cell-last_used_ip" :value="row.last_used_ip" :row="row" />
        </div>
        <div data-test="actions">
          <slot name="cell-actions" :row="row" />
        </div>
      </div>
      <slot name="empty" />
    </div>
  `,
}

const SelectStub = {
  name: 'Select',
  props: ['modelValue', 'options'],
  emits: ['update:modelValue'],
  template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"></select>',
}

const SearchInputStub = {
  name: 'SearchInput',
  props: ['modelValue'],
  emits: ['update:modelValue', 'search'],
  template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
}

const PaginationStub = {
  name: 'Pagination',
  props: ['page', 'total', 'pageSize'],
  emits: ['update:page', 'update:pageSize'],
  template: `
    <div>
      <button data-test="page-size-50" @click="$emit('update:pageSize', 50)">50</button>
    </div>
  `,
}

const IconStub = {
  props: ['name'],
  template: '<span data-test="icon">{{ name }}</span>',
}

const BaseDialogStub = {
  props: ['show'],
  template: '<div v-if="show"><slot /><slot name="footer" /></div>',
}

const mountView = async () => {
  const wrapper = mount(KeysView, {
    global: {
      stubs: {
        AppLayout: AppLayoutStub,
        TablePageLayout: TablePageLayoutStub,
        DataTable: DataTableStub,
        Pagination: PaginationStub,
        BaseDialog: BaseDialogStub,
        ConfirmDialog: true,
        EmptyState: true,
        Select: SelectStub,
        SearchInput: SearchInputStub,
        Icon: IconStub,
        EndpointPopover: true,
        GroupBadge: {
          props: ['name', 'rateMultiplier'],
          template: '<span>{{ name }} {{ rateMultiplier }}x</span>',
        },
        GroupOptionItem: true,
        Teleport: true,
      },
    },
  })
  await flushPromises()
  await nextTick()
  return wrapper
}

const visibleColumnKeys = (wrapper: VueWrapper) =>
  wrapper.get('[data-test="columns"]').text().split(',').filter(Boolean)

const visibleColumnMeta = (wrapper: VueWrapper): Array<{ key: string; sortable: boolean }> =>
  JSON.parse(wrapper.get('[data-test="columns-meta"]').text())

const getButtonByText = (wrapper: VueWrapper, text: string) => {
  const button = wrapper.findAll('button').find((item) => item.text().includes(text))
  if (!button) {
    throw new Error(`Button not found: ${text}`)
  }
  return button
}

describe('user KeysView column settings', () => {
  beforeEach(() => {
    localStorage.clear()

    listKeys.mockReset()
    createKey.mockReset()
    getPublicSettings.mockReset()
    getDashboardApiKeysUsage.mockReset()
    getDashboardApiKeysPendingUsage.mockReset()
    getAvailableGroups.mockReset()
    getUserGroupRates.mockReset()
    updateKey.mockReset()
    showError.mockReset()
    showSuccess.mockReset()
    copyToClipboard.mockReset()
    isCurrentStep.mockReset()
    nextStep.mockReset()

    listKeys.mockResolvedValue({
      items: [createApiKey()],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    getPublicSettings.mockResolvedValue({})
    getDashboardApiKeysUsage.mockResolvedValue({ stats: {} })
    getDashboardApiKeysPendingUsage.mockResolvedValue({
      pending_actual_costs: {},
      pending_usage_available: true,
    })
    getAvailableGroups.mockResolvedValue([])
    getUserGroupRates.mockResolvedValue({})
    updateKey.mockResolvedValue(createApiKey())
    isCurrentStep.mockReturnValue(false)
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it.each([
    ['claudeCode', 'claude'], ['geminiCli', 'gemini'], ['codexHttp', 'codex']
  ])('offers %s on composite keys with the selected transport', async (label, app) => {
    const row = { ...createApiKey(), group_id: 3, group: { id: 3, name: 'Mixed', platform: 'composite' } }
    listKeys.mockResolvedValueOnce({ items: [row], total: 1, page: 1, page_size: 20, pages: 1 })
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    const wrapper = await mountView()
    try {
      await getButtonByText(wrapper, 'keys.importToCcSwitch').trigger('click')
      expect(open).not.toHaveBeenCalled()
      expect(wrapper.text()).not.toContain('keys.ccsClientSelect.codexWebSocket')
      await getButtonByText(wrapper, `keys.ccsClientSelect.${label}`).trigger('click')
      expect(open).toHaveBeenCalledTimes(1)
      const query = new URL(String(open.mock.calls[0][0])).searchParams
      expect(query.get('app')).toBe(app)
      expect(query.get('apiKey')).toBe(row.key)
      if (app === 'codex') {
        expect(JSON.parse(atob(query.get('config')!)).config).toContain('supports_websockets = false')
      } else {
        expect(query.has('config')).toBe(false)
      }
    } finally {
      wrapper.unmount()
      open.mockRestore()
    }
  })

  it('uses the default API key columns with low-frequency columns hidden', async () => {
    const wrapper = await mountView()

    expect(visibleColumnKeys(wrapper)).toEqual([
      'name',
      'key',
      'group',
      'current_concurrency',
      'usage',
      'expires_at',
      'status',
      'created_at',
      'actions',
    ])
    expect(visibleColumnKeys(wrapper)).not.toContain('rate_limit')
    expect(visibleColumnKeys(wrapper)).not.toContain('last_used_at')
    expect(visibleColumnKeys(wrapper)).not.toContain('last_used_ip')
    expect(visibleColumnKeys(wrapper)).not.toContain('id')
  })

  it('shows ordered routing groups and saves the complete binding chain from the focused manager', async () => {
    listKeys.mockResolvedValueOnce({
      items: [{
        ...createApiKey(),
        group_id: 42,
        group_bindings: [
          { group_id: 42, max_rate_multiplier: null },
          { group_id: 43, max_rate_multiplier: 1.5 },
        ],
      }],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    getAvailableGroups.mockResolvedValueOnce([
      {
        id: 42,
        name: 'Primary OpenAI',
        description: 'Primary route',
        platform: 'openai',
        rate_multiplier: 1,
        subscription_type: 'standard',
        peak_rate_enabled: false,
        peak_start: '',
        peak_end: '',
        peak_rate_multiplier: 1,
      },
      {
        id: 43,
        name: 'Fallback OpenAI',
        description: 'Fallback route',
        platform: 'openai',
        rate_multiplier: 1.2,
        subscription_type: 'standard',
        peak_rate_enabled: false,
        peak_start: '',
        peak_end: '',
        peak_rate_multiplier: 1,
      },
    ])

    const wrapper = await mountView()
    const summary = wrapper.get('[data-test="key-groups-summary-1"]')
    expect(summary.text()).toContain('Primary OpenAI')
    expect(summary.text()).toContain('Fallback OpenAI')
    expect(summary.text()).toContain('≤1.5x')

    await summary.trigger('click')
    await nextTick()
    expect(wrapper.get('[data-test="key-group-bindings-dialog"]').text()).toContain('2 groups')

    await wrapper.get('[data-test="key-group-bindings-save"]').trigger('click')
    await flushPromises()

    expect(updateKey).toHaveBeenCalledWith(1, {
      group_id: 42,
      group_bindings: [
        { group_id: 42, max_rate_multiplier: null },
        { group_id: 43, max_rate_multiplier: 1.5 },
      ],
    })
    expect(showSuccess).toHaveBeenCalledWith('Routing groups updated')
  })

  it('shows a hidden column when toggled and persists the preference', async () => {
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await getButtonByText(wrapper, 'Rate Limit').trigger('click')
    await nextTick()

    expect(visibleColumnKeys(wrapper)).toContain('rate_limit')
    expect(localStorage.getItem('api-key-hidden-columns')).toBe(
      JSON.stringify(['id', 'last_used_at', 'last_used_ip'])
    )
    expect(localStorage.getItem('api-key-column-settings-version')).toBe('3')
  })

  it('shows the API key ID column when toggled', async () => {
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await getButtonByText(wrapper, 'ID').trigger('click')
    await nextTick()

    expect(visibleColumnKeys(wrapper)).toContain('id')
    expect(wrapper.get('[data-test="key-id"]').text()).toBe('#1')
    expect(visibleColumnMeta(wrapper).find((column) => column.key === 'id')?.sortable).toBe(true)
  })

  it('shows the last used IP column when toggled', async () => {
    listKeys.mockResolvedValueOnce({
      items: [{ ...createApiKey(), last_used_ip: '203.0.113.10' }],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await getButtonByText(wrapper, 'Last Used IP').trigger('click')
    await nextTick()

    expect(visibleColumnKeys(wrapper)).toContain('last_used_ip')
    expect(wrapper.get('[data-test="last-used-ip"]').text()).toBe('203.0.113.10')
  })

  it('restores column preferences from localStorage on mount', async () => {
    localStorage.setItem('api-key-hidden-columns', JSON.stringify(['group', 'created_at']))
    localStorage.setItem('api-key-column-settings-version', '1')

    const wrapper = await mountView()

    expect(visibleColumnKeys(wrapper)).toEqual([
      'name',
      'key',
      'current_concurrency',
      'usage',
      'rate_limit',
      'expires_at',
      'status',
      'last_used_at',
      'actions',
    ])
    expect(localStorage.getItem('api-key-hidden-columns')).toBe(
      JSON.stringify(['group', 'created_at', 'last_used_ip', 'id'])
    )
    expect(localStorage.getItem('api-key-column-settings-version')).toBe('3')
  })

  it('does not include always-visible columns in the toggleable menu', async () => {
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await nextTick()

    const columnMenuText = wrapper.text()
    expect(columnMenuText).toContain('API Key')
    expect(columnMenuText).toContain('ID')
    expect(columnMenuText).toContain('Current Concurrency')
    expect(columnMenuText).toContain('Rate Limit')
    expect(columnMenuText).toContain('Last Used IP')
    expect(columnMenuText).not.toContain('Name')
    expect(columnMenuText).not.toContain('Actions')
  })

  it('renders the current concurrency value', async () => {
    const wrapper = await mountView()

    expect(wrapper.get('[data-test="current-concurrency"]').text()).toBe('3')
  })

  it('shows pending settlement separately without double-counting usage logs', async () => {
    getDashboardApiKeysUsage.mockResolvedValueOnce({
      pending_usage_available: true,
      stats: {
        1: {
          api_key_id: 1,
          today_actual_cost: 1.1,
          total_actual_cost: 2.2,
          total_tokens: 10,
          pending_actual_cost: 0.3,
        },
      },
    })

    const wrapper = await mountView()
    const usage = wrapper.get('[data-test="usage"]').text()
    expect(usage).toContain('$1.1000')
    expect(usage).toContain('$2.2000')
    expect(usage).toContain('Of which pending:$0.3000')
  })

  it('shows a usage error instead of fabricated zero values', async () => {
    getDashboardApiKeysUsage.mockRejectedValue(new Error('stats timed out'))

    const wrapper = await mountView()
    const usage = wrapper.get('[data-test="usage"]').text()
    expect(usage).toContain('Usage unavailable')
    expect(usage).not.toContain('$0.0000')
    expect(getDashboardApiKeysUsage.mock.calls.map(([ids]) => ids)).toEqual([[1], [1]])
  })

  it('splits 25 API keys into five usage requests', async () => {
    const items = Array.from({ length: 25 }, (_, index) => ({
      ...createApiKey(),
      id: index + 1,
      name: `key-${index + 1}`,
    }))
    listKeys.mockResolvedValueOnce({
      items,
      total: items.length,
      page: 1,
      page_size: 25,
      pages: 1,
    })

    const wrapper = await mountView()

    expect(getDashboardApiKeysUsage).toHaveBeenCalledTimes(5)
    expect(getDashboardApiKeysUsage.mock.calls.map(([ids]) => ids)).toEqual([
      [1, 2, 3, 4, 5],
      [6, 7, 8, 9, 10],
      [11, 12, 13, 14, 15],
      [16, 17, 18, 19, 20],
      [21, 22, 23, 24, 25],
    ])
    wrapper.unmount()
  })

  it('limits API key usage requests to two concurrent batches', async () => {
    const items = Array.from({ length: 25 }, (_, index) => ({
      ...createApiKey(),
      id: index + 1,
      name: `key-${index + 1}`,
    }))
    listKeys.mockResolvedValueOnce({
      items,
      total: items.length,
      page: 1,
      page_size: 25,
      pages: 1,
    })

    let activeRequests = 0
    let maxActiveRequests = 0
    const resolveRequests: Array<() => void> = []
    getDashboardApiKeysUsage.mockImplementation(() => {
      activeRequests += 1
      maxActiveRequests = Math.max(maxActiveRequests, activeRequests)
      return new Promise((resolve) => {
        resolveRequests.push(() => {
          activeRequests -= 1
          resolve({ stats: {}, pending_usage_available: true })
        })
      })
    })

    const wrapper = await mountView()
    expect(getDashboardApiKeysUsage).toHaveBeenCalledTimes(2)

    while (getDashboardApiKeysUsage.mock.calls.length < 5 || activeRequests > 0) {
      const resolveNext = resolveRequests.shift()
      expect(resolveNext).toBeDefined()
      resolveNext?.()
      await flushPromises()
    }

    expect(getDashboardApiKeysUsage).toHaveBeenCalledTimes(5)
    expect(maxActiveRequests).toBe(2)
    wrapper.unmount()
  })

  it('falls back to single-key usage requests and isolates remaining failures', async () => {
    const items = Array.from({ length: 10 }, (_, index) => ({
      ...createApiKey(),
      id: index + 1,
      name: `key-${index + 1}`,
    }))
    listKeys.mockResolvedValueOnce({
      items,
      total: items.length,
      page: 1,
      page_size: 10,
      pages: 1,
    })
    getDashboardApiKeysUsage.mockImplementation(async (ids: number[]) => {
      if (ids.length > 1 && ids.includes(6)) throw new Error('one usage batch timed out')
      if (ids.length === 1 && ids[0] === 8) throw new Error('one API key timed out')
      return {
        pending_usage_available: true,
        stats: Object.fromEntries(ids.map((id) => [id, {
          api_key_id: id,
          today_actual_cost: id,
          total_actual_cost: id * 2,
          total_tokens: id * 10,
          pending_actual_cost: 0,
        }])),
      }
    })

    const wrapper = await mountView()

    const successfulUsage = wrapper.get('[data-test="usage"][data-key-id="1"]').text()
    expect(successfulUsage).toContain('$1.0000')
    expect(successfulUsage).toContain('$2.0000')
    expect(successfulUsage).not.toContain('Usage unavailable')

    const recoveredUsage = wrapper.get('[data-test="usage"][data-key-id="6"]').text()
    expect(recoveredUsage).toContain('$6.0000')
    expect(recoveredUsage).toContain('$12.0000')
    expect(recoveredUsage).not.toContain('Usage unavailable')

    const failedUsage = wrapper.get('[data-test="usage"][data-key-id="8"]').text()
    expect(failedUsage).toContain('Usage unavailable')
    expect(failedUsage).not.toContain('$0.0000')
    expect(getDashboardApiKeysUsage.mock.calls.map(([ids]) => ids)).toEqual([
      [1, 2, 3, 4, 5],
      [6, 7, 8, 9, 10],
      [6],
      [7],
      [8],
      [9],
      [10],
    ])
    wrapper.unmount()
  })

  it('renders API keys while usage stats continue loading', async () => {
    let resolveUsage!: (value: { stats: Record<string, never> }) => void
    getDashboardApiKeysUsage.mockReturnValueOnce(new Promise((resolve) => {
      resolveUsage = resolve
    }))

    const wrapper = await mountView()
    expect(wrapper.findComponent({ name: 'DataTable' }).props('loading')).toBe(false)
    expect(wrapper.get('button[title="Refresh"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('[data-test="current-concurrency"]').text()).toBe('3')
    const usage = wrapper.get('[data-test="usage"]').text()
    expect(usage).toContain('Loading...')
    expect(usage).not.toContain('$0.0000')

    resolveUsage({ stats: {} })
    await flushPromises()
  })

  it('marks pending usage as syncing when Redis overlay is unavailable', async () => {
    getDashboardApiKeysUsage.mockResolvedValueOnce({
      pending_usage_available: false,
      stats: {},
    })

    const wrapper = await mountView()
    expect(wrapper.get('[data-test="usage"]').text()).toContain('Pending usage syncing')
  })

  it('refreshes active pending usage and transfers it into settled totals', async () => {
    vi.useFakeTimers()
    getDashboardApiKeysUsage
      .mockResolvedValueOnce({
        pending_usage_available: true,
        stats: {
          1: {
            api_key_id: 1,
            today_actual_cost: 1.1,
            total_actual_cost: 2.2,
            total_tokens: 10,
            pending_actual_cost: 0.3,
          },
        },
      })
      .mockResolvedValueOnce({
        pending_usage_available: true,
        stats: {
          1: {
            api_key_id: 1,
            today_actual_cost: 1.4,
            total_actual_cost: 2.5,
            total_tokens: 12,
            pending_actual_cost: 0,
          },
        },
      })
    getDashboardApiKeysPendingUsage.mockResolvedValueOnce({
      pending_actual_costs: { 1: 0 },
      pending_usage_available: true,
    })

    const wrapper = await mountView()
    await vi.advanceTimersByTimeAsync(5000)
    await flushPromises()

    expect(getDashboardApiKeysPendingUsage).toHaveBeenCalledWith([1], expect.any(Object))
    expect(getDashboardApiKeysUsage).toHaveBeenCalledTimes(2)
    const usage = wrapper.get('[data-test="usage"]').text()
    expect(usage).toContain('$1.4000')
    expect(usage).not.toContain('Of which pending')
    wrapper.unmount()
  })

  it('keeps the last successful usage values when a background refresh fails', async () => {
    vi.useFakeTimers()
    getDashboardApiKeysUsage
      .mockResolvedValueOnce({
        pending_usage_available: false,
        stats: {
          1: {
            api_key_id: 1,
            today_actual_cost: 1.1,
            total_actual_cost: 2.2,
            total_tokens: 10,
            pending_actual_cost: 0,
          },
        },
      })
      .mockRejectedValue(new Error('background refresh timed out'))

    const wrapper = await mountView()
    await vi.advanceTimersByTimeAsync(60000)
    await flushPromises()

    const usage = wrapper.get('[data-test="usage"]').text()
    expect(usage).toContain('$1.1000')
    expect(usage).toContain('$2.2000')
    expect(usage).toContain('Pending usage syncing')
    expect(usage).not.toContain('Usage unavailable')
    wrapper.unmount()
  })

  it('stops pending usage polling when the view unmounts', async () => {
    vi.useFakeTimers()
    getDashboardApiKeysUsage.mockResolvedValueOnce({
      pending_usage_available: true,
      stats: {
        1: {
          api_key_id: 1,
          today_actual_cost: 1.1,
          total_actual_cost: 2.2,
          total_tokens: 10,
          pending_actual_cost: 0.3,
        },
      },
    })

    const wrapper = await mountView()
    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(5000)

    expect(getDashboardApiKeysPendingUsage).not.toHaveBeenCalled()
  })

  it('marks current concurrency as sortable', async () => {
    const wrapper = await mountView()

    const currentConcurrencyColumn = visibleColumnMeta(wrapper).find(
      (column) => column.key === 'current_concurrency'
    )
    expect(currentConcurrencyColumn?.sortable).toBe(true)
  })

  it('submits the per-key concurrency limit from edit mode', async () => {
    listKeys.mockResolvedValueOnce({
      items: [{ ...createApiKey(), group_id: 42 }],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    const wrapper = await mountView()

    await getButtonByText(wrapper, 'Edit').trigger('click')
    await nextTick()
    const input = wrapper.get('[data-test="key-concurrency-limit"]')
    expect((input.element as HTMLInputElement).value).toBe('0')
    await input.setValue('5')
    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()

    expect(updateKey).toHaveBeenCalledWith(
      1,
      expect.objectContaining({
        concurrency_limit: 5,
        group_id: 42,
        group_bindings: [{ group_id: 42, max_rate_multiplier: null }],
      })
    )
  })

  it('keeps filters and selected page size when sorting by current concurrency', async () => {
    getAvailableGroups.mockResolvedValue([{ id: 42, name: 'OpenAI' }])
    const wrapper = await mountView()

    await wrapper.get('[data-test="page-size-50"]').trigger('click')
    await flushPromises()

    await wrapper.findComponent({ name: 'SearchInput' }).vm.$emit('update:modelValue', 'target')
    await wrapper.findComponent({ name: 'SearchInput' }).vm.$emit('search')
    await flushPromises()

    const selects = wrapper.findAllComponents({ name: 'Select' })
    await selects[0].vm.$emit('update:modelValue', 42)
    await flushPromises()
    await selects[1].vm.$emit('update:modelValue', 'active')
    await flushPromises()

    listKeys.mockClear()

    await wrapper.get('[data-test="sort-current-concurrency"]').trigger('click')
    await flushPromises()

    expect(listKeys).toHaveBeenLastCalledWith(
      1,
      50,
      {
        search: 'target',
        status: 'active',
        group_id: 42,
        sort_by: 'current_concurrency',
        sort_order: 'asc',
      },
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    )
  })
  it.each(['asc', 'desc'] as const)('sorts by the primary group with %s order on the server', async (order) => {
    const wrapper = await mountView()
    expect(visibleColumnMeta(wrapper).find(column => column.key === 'group')?.sortable).toBe(true)
    listKeys.mockClear()
    wrapper.findComponent({ name: 'DataTable' }).vm.$emit('sort', 'group', order)
    await flushPromises()
    expect(listKeys).toHaveBeenLastCalledWith(1, 20, expect.objectContaining({ sort_by: 'group', sort_order: order }), expect.any(Object))
    wrapper.unmount()
  })

  it('aggregates multiple managed Media Studio keys into one Web quota row and sums usage across aggregated_key_ids', async () => {
    listKeys.mockResolvedValueOnce({
      items: [
        {
          ...createApiKey(),
          id: 20,
          name: 'Media Studio',
          key: '',
          is_managed: true,
          group_id: 2,
          group: { id: 2, name: 'Studio Pro' },
          aggregated_key_ids: [20, 21],
          aggregated_groups: [
            { id: 3, name: 'Studio Eco' },
            { id: 2, name: 'Studio Pro' },
          ],
        },
        {
          ...createApiKey(),
          id: 1,
          name: 'Production SDK Key',
          key: 'sk-regular-prod-key-1234',
        },
      ],
      total: 2,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    getDashboardApiKeysUsage.mockResolvedValueOnce({
      pending_usage_available: true,
      stats: {
        20: { api_key_id: 20, today_actual_cost: 0.0839, total_actual_cost: 0.0839, total_tokens: 100, pending_actual_cost: 0 },
        21: { api_key_id: 21, today_actual_cost: 0.0207, total_actual_cost: 0.0207, total_tokens: 50, pending_actual_cost: 0.01 },
        1: { api_key_id: 1, today_actual_cost: 0.5, total_actual_cost: 1.5, total_tokens: 500, pending_actual_cost: 0 },
      },
    })

    const wrapper = await mountView()
    expect(getDashboardApiKeysUsage).toHaveBeenCalledWith([20, 21, 1], expect.any(Object))
    const badges = wrapper.findAll('[data-test="managed-web-key-badge"]')
    expect(badges).toHaveLength(1)
    const managedGroups = wrapper.get('[data-test="managed-web-groups"]').text()
    expect(managedGroups).toContain('Studio Eco')
    expect(managedGroups).toContain('Studio Pro')
    const usageBlocks = wrapper.findAll('[data-test="usage"]')
    expect(usageBlocks).toHaveLength(2)
    expect(usageBlocks[0].text()).toContain('$0.1046')
    expect(usageBlocks[0].text()).toContain('$0.0100')
    wrapper.unmount()
  })

  it('defensively collapses multiple unaggregated managed Media Studio rows into one row', async () => {
    listKeys.mockResolvedValueOnce({
      items: [
        { ...createApiKey(), id: 30, name: 'Media Studio', key: '', is_managed: true, group_id: 2, group: { id: 2, name: 'Studio Pro' } },
        { ...createApiKey(), id: 31, name: 'Media Studio', key: '', is_managed: true, group_id: 3, group: { id: 3, name: 'Studio Eco' } },
        { ...createApiKey(), id: 1, name: 'Regular Key', key: 'sk-regular-key-9999' },
      ],
      total: 3,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    getDashboardApiKeysUsage.mockResolvedValueOnce({
      pending_usage_available: true,
      stats: {
        30: { api_key_id: 30, today_actual_cost: 0.05, total_actual_cost: 0.15, total_tokens: 10, pending_actual_cost: 0 },
        31: { api_key_id: 31, today_actual_cost: 0.02, total_actual_cost: 0.08, total_tokens: 10, pending_actual_cost: 0 },
        1: { api_key_id: 1, today_actual_cost: 1.0, total_actual_cost: 2.0, total_tokens: 100, pending_actual_cost: 0 },
      },
    })

    const wrapper = await mountView()
    expect(wrapper.findAll('[data-test="managed-web-key-badge"]')).toHaveLength(1)
    expect(wrapper.findAll('[data-test="usage"]')).toHaveLength(2)
    expect(wrapper.findAll('[data-test="usage"]')[0].text()).toContain('$0.0700')
    expect(wrapper.findAll('[data-test="usage"]')[0].text()).toContain('$0.2300')
    wrapper.unmount()
  })

  it('passes concurrency_limit on create and opens UseKeyModal when openUseKeyAfterCreate is enabled', async () => {
    getAvailableGroups.mockResolvedValue([{ id: 42, name: 'Anthropic Main', platform: 'anthropic', rate_multiplier: 1 }])
    createKey.mockResolvedValueOnce({
      ...createApiKey(),
      id: 99,
      name: 'New Dev Key',
      key: 'sk-created-dev-key-1234',
      group_id: 42,
      concurrency_limit: 6,
    })

    const wrapper = await mountView()
    await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
    await nextTick()

    await wrapper.get('[data-tour="key-form-name"]').setValue('New Dev Key')
    // Bind group via KeyGroupBindingsEditor model update
    wrapper.findComponent({ name: 'KeyGroupBindingsEditor' }).vm.$emit('update:modelValue', [
      { group_id: 42, max_rate_multiplier: null },
    ])
    await wrapper.get('[data-test="key-concurrency-limit"]').setValue('6')
    await nextTick()

    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()

    expect(createKey).toHaveBeenCalledWith(
      'New Dev Key',
      42,
      undefined,
      [],
      [],
      0,
      undefined,
      { rate_limit_5h: 0, rate_limit_1d: 0, rate_limit_7d: 0 },
      [{ group_id: 42, max_rate_multiplier: null }],
      6
    )
    await vi.dynamicImportSettled()
    expect(wrapper.get('[data-test="connection-dialog-stub"]').text()).toBe('sk-created-dev-key-1234')
    expect(updateKey).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it.each([true, false])('handles an older create endpoint before showing connection details (update success: %s)', async (updateSucceeds) => {
    const savedKey = { ...createApiKey(), id: 99, name: 'Rolling Upgrade', group_id: 42, concurrency_limit: 0 }
    getAvailableGroups.mockResolvedValue([{ id: 42, name: 'Anthropic Main', platform: 'anthropic', rate_multiplier: 1 }])
    createKey.mockResolvedValueOnce(savedKey)
    if (updateSucceeds) {
      updateKey.mockResolvedValueOnce({ ...savedKey, concurrency_limit: 6 })
    } else {
      updateKey.mockRejectedValueOnce(new Error('Update failed'))
    }

    const wrapper = await mountView()
    await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
    await wrapper.get('[data-tour="key-form-name"]').setValue(savedKey.name)
    wrapper.findComponent({ name: 'KeyGroupBindingsEditor' }).vm.$emit('update:modelValue', [
      { group_id: 42, max_rate_multiplier: null },
    ])
    await wrapper.get('[data-test="key-concurrency-limit"]').setValue('6')
    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()

    expect(createKey).toHaveBeenCalledTimes(1)
    expect(updateKey).toHaveBeenCalledWith(99, { concurrency_limit: 6 })
    await vi.dynamicImportSettled()
    expect(wrapper.find('[data-test="connection-dialog-stub"]').exists()).toBe(updateSucceeds)
    if (!updateSucceeds) {
      expect(wrapper.get('#key-form').exists()).toBe(true)
      expect((wrapper.get('[data-test="key-concurrency-limit"]').element as HTMLInputElement).value).toBe('6')
      expect(showError).toHaveBeenCalled()
    }
    wrapper.unmount()
  })

  it('prompts confirmation before closing when editor form has unsaved changes', async () => {
    const wrapper = await mountView()
    await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
    await nextTick()

    await wrapper.get('[data-tour="key-form-name"]').setValue('Dirty Draft')
    await nextTick()

    await wrapper.get('[data-test="key-editor-cancel"]').trigger('click')
    await nextTick()

    // Editor stays open while discard confirmation dialog is shown
    expect(wrapper.find('#key-form').exists()).toBe(true)
    const confirmDialogs = wrapper.findAllComponents({ name: 'ConfirmDialog' })
    expect(confirmDialogs.some((d) => d.props('show') === true)).toBe(true)
    wrapper.unmount()
  })

})
