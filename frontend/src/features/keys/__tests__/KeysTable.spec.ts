import { computed, ref } from 'vue'
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import type { ApiKey, PublicSettings } from '@/types'
import type { KeysTableContext } from '../presentation/keysPageContext'
import KeysTable from '../presentation/widgets/KeysTable.vue'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, string | number>) => {
        if (!params) return key
        return `${key}:${JSON.stringify(params)}`
      },
    }),
  }
})

const createApiKey = (overrides: Partial<ApiKey> = {}): ApiKey => ({
  id: 1,
  user_id: 1,
  key: 'sk-test-mobile-key-123456',
  name: 'Mobile Prod Key',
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
  created_at: '2026-08-01T00:00:00Z',
  updated_at: '2026-08-01T00:00:00Z',
  concurrency_limit: 0,
  current_concurrency: 0,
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
  ...overrides,
})

function createContext(overrides: Partial<KeysTableContext> = {}): KeysTableContext {
  return {
    columns: computed(() => [
      { key: 'name', label: 'Name', sortable: true },
      { key: 'actions', label: 'Actions', sortable: false },
    ]),
    apiKeys: ref([createApiKey()]),
    loading: ref(false),
    copiedKeyId: ref<number | null>(null),
    copyToClipboard: vi.fn(),
    groupOptions: computed(() => []),
    manageKeyGroups: vi.fn(),
    isUsageStatsLoading: () => false,
    hasUsageStatsError: () => false,
    pendingUsageAvailable: ref(true),
    usageCost: (_id, field) => (field === 'today_actual_cost' ? 1.25 : 5.5),
    pendingUsage: () => 0,
    quotaUsedWithPending: (key) => Number(key.quota_used ?? 0),
    confirmResetRateLimitFromTable: vi.fn(),
    formatResetTime: (resetAt) => (resetAt ? '2h 10m' : ''),
    publicSettings: ref<PublicSettings | null>(null),
    openUseKeyModal: vi.fn(),
    importToCcswitch: vi.fn(),
    toggleKeyStatus: vi.fn(),
    editKey: vi.fn(),
    confirmDelete: vi.fn(),
    showCreateModal: ref(false),
    handleSort: vi.fn(),
    selectedKeyIds: ref<number[]>([]),
    updateSelectedKeyIds: vi.fn(),
    ...overrides,
  }
}

function mountKeysTable(context: KeysTableContext) {
  return mount(KeysTable, {
    props: { context },
    global: {
      stubs: {
        DataTable: {
          template: '<div data-testid="desktop-keys-table-stub" />',
        },
        EmptyState: {
          props: ['title', 'actionText'],
          emits: ['action'],
          template: '<div data-testid="empty-state-stub"><span>{{ title }}</span><button @click="$emit(\'action\')">{{ actionText }}</button></div>',
        },
        Icon: {
          props: ['name'],
          template: '<i :data-icon="name" />',
        },
        KeyGroupBindingsSummary: {
          props: {
            apiKey: Object,
            compact: Boolean,
          },
          emits: ['manage'],
          template: '<button type="button" data-testid="group-summary-stub" :data-compact="String(compact)" @click="$emit(\'manage\')">groups</button>',
        },
      },
    },
  })
}

describe('KeysTable mobile list', () => {
  it('renders mobile-keys-list with md:hidden and overflow-x-hidden', () => {
    const context = createContext()
    const wrapper = mountKeysTable(context)

    const mobile = wrapper.get('[data-testid="mobile-keys-list"]')
    expect(mobile.classes()).toContain('md:hidden')
    expect(mobile.classes()).toContain('overflow-x-hidden')
    expect(wrapper.get('[data-testid="group-summary-stub"]').attributes('data-compact')).toBe('true')
    expect(mobile.text()).toContain('Mobile Prod Key')
    expect(mobile.text()).toContain('$1.2500')
    expect(mobile.text()).toContain('$5.5000')
  })

  it('copies API key, reflects copied state, and opens UseKey modal', async () => {
    const copyToClipboard = vi.fn()
    const openUseKeyModal = vi.fn()
    const copiedKeyId = ref<number | null>(null)
    const context = createContext({
      copiedKeyId,
      copyToClipboard,
      openUseKeyModal,
    })
    const wrapper = mountKeysTable(context)

    const copyBtn = wrapper.get('[data-testid="mobile-key-copy"]')
    await copyBtn.trigger('click')
    expect(copyToClipboard).toHaveBeenCalledWith('sk-test-mobile-key-123456', 1)

    copiedKeyId.value = 1
    await wrapper.vm.$nextTick()
    expect(copyBtn.classes()).toContain('border-emerald-400')
    expect(copyBtn.text()).toContain('keys.copied')

    await wrapper.get('[data-testid="mobile-key-use"]').trigger('click')
    expect(openUseKeyModal).toHaveBeenCalledWith(expect.objectContaining({ id: 1 }))
  })

  it('opens the overflow menu and invokes CCS import, edit, toggle, and delete actions', async () => {
    const importToCcswitch = vi.fn()
    const editKey = vi.fn()
    const toggleKeyStatus = vi.fn()
    const confirmDelete = vi.fn()
    const context = createContext({
      importToCcswitch,
      editKey,
      toggleKeyStatus,
      confirmDelete,
    })
    const wrapper = mountKeysTable(context)

    await wrapper.get('[data-testid="mobile-key-more"]').trigger('click')
    expect(wrapper.find('[data-testid="mobile-key-menu"]').exists()).toBe(true)

    await wrapper.get('[data-testid="mobile-key-action-ccs"]').trigger('click')
    expect(importToCcswitch).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="mobile-key-menu"]').exists()).toBe(false)

    await wrapper.get('[data-testid="mobile-key-more"]').trigger('click')
    await wrapper.get('[data-testid="mobile-key-action-edit"]').trigger('click')
    expect(editKey).toHaveBeenCalledTimes(1)

    await wrapper.get('[data-testid="mobile-key-more"]').trigger('click')
    await wrapper.get('[data-testid="mobile-key-action-toggle"]').trigger('click')
    expect(toggleKeyStatus).toHaveBeenCalledTimes(1)

    await wrapper.get('[data-testid="mobile-key-more"]').trigger('click')
    await wrapper.get('[data-testid="mobile-key-action-delete"]').trigger('click')
    expect(confirmDelete).toHaveBeenCalledTimes(1)
  })

  it('supports bulk row selection and select-all on mobile', async () => {
    const updateSelectedKeyIds = vi.fn()
    const context = createContext({
      apiKeys: ref([
        createApiKey({ id: 1, name: 'Key One' }),
        createApiKey({ id: 2, name: 'Key Two' }),
      ]),
      selectedKeyIds: ref([99]),
      updateSelectedKeyIds,
    })
    const wrapper = mountKeysTable(context)

    const checkboxes = wrapper.findAll('[data-testid="mobile-key-checkbox"]')
    await checkboxes[0].setValue(true)
    expect(updateSelectedKeyIds).toHaveBeenCalledWith([99, 1])

    await wrapper.get('[data-testid="mobile-keys-select-all"]').setValue(true)
    expect(updateSelectedKeyIds).toHaveBeenLastCalledWith([99, 1, 2])
  })

  it('renders quota and rate limit bars only when configured and handles rate-limit reset', async () => {
    const confirmResetRateLimitFromTable = vi.fn()
    const context = createContext({
      apiKeys: ref([
        createApiKey({
          id: 1,
          name: 'Limited Key',
          quota: 100,
          quota_used: 85,
          rate_limit_5h: 20,
          usage_5h: 10,
          reset_5h_at: '2026-08-01T05:00:00Z',
          rate_limit_1d: 50,
          usage_1d: 55,
        }),
        createApiKey({
          id: 2,
          name: 'Unlimited Key',
          quota: 0,
          rate_limit_5h: 0,
          rate_limit_1d: 0,
          rate_limit_7d: 0,
        }),
      ]),
      confirmResetRateLimitFromTable,
    })
    const wrapper = mountKeysTable(context)

    const cards = wrapper.findAll('[data-testid="mobile-key-card"]')
    expect(cards[0].find('[data-testid="mobile-key-quota"]').exists()).toBe(true)
    expect(cards[0].find('[data-testid="mobile-key-rate-limits"]').exists()).toBe(true)
    expect(cards[0].text()).toContain('$85.00 / $100.00')
    expect(cards[0].text()).toContain('$10.00/$20.00')
    expect(cards[0].text()).toContain('$55.00/$50.00')

    await cards[0].get('[data-testid="mobile-key-reset-rate-limit"]').trigger('click')
    expect(confirmResetRateLimitFromTable).toHaveBeenCalledWith(expect.objectContaining({ id: 1 }))

    expect(cards[1].find('[data-testid="mobile-key-quota"]').exists()).toBe(false)
    expect(cards[1].find('[data-testid="mobile-key-rate-limits"]').exists()).toBe(false)
  })

  it('renders managed web keys as readonly and supports loading/empty states', async () => {
    const loading = ref(true)
    const apiKeys = ref<ApiKey[]>([])
    const showCreateModal = ref(false)
    const context = createContext({ apiKeys, loading, showCreateModal })
    const wrapper = mountKeysTable(context)

    expect(wrapper.find('[data-testid="mobile-keys-loading"]').exists()).toBe(true)

    loading.value = false
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-testid="mobile-keys-empty"]').exists()).toBe(true)
    await wrapper.get('[data-testid="empty-state-stub"] button').trigger('click')
    expect(showCreateModal.value).toBe(true)

    apiKeys.value = [createApiKey({ id: 10, name: 'Media Studio', key: '', is_managed: true })]
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-testid="mobile-managed-web-key-badge"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="mobile-key-more"]').exists()).toBe(false)
  })
})
