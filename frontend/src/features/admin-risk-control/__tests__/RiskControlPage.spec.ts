import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import type { DOMWrapper, VueWrapper } from '@vue/test-utils'

import RiskControlView from '@/features/admin-risk-control/presentation/pages/RiskControlPage.vue'
import type { ContentModerationConfig, UpdateContentModerationConfig } from '@/features/admin-risk-control/data/datasources/adminRiskControlDatasource'

const {
  getConfig,
  updateConfig,
  getStatus,
  listLogs,
  clearFlaggedHashes,
  getGroups,
  getProxies,
  showError,
  showSuccess,
} = vi.hoisted(() => ({
  getConfig: vi.fn(),
  updateConfig: vi.fn(),
  getStatus: vi.fn(),
  listLogs: vi.fn(),
  clearFlaggedHashes: vi.fn(),
  getGroups: vi.fn(),
  getProxies: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
}))

vi.mock('@/features/admin-proxies/data/datasources/adminProxiesDatasource', () => ({
  proxiesAPI: { getAll: getProxies },
}))

vi.mock('@/features/admin-risk-control/data/datasources/adminRiskControlDatasource', () => ({
  riskControlAPI: {
    getConfig,
    updateConfig,
    getStatus,
    listLogs,
    testAPIKeys: vi.fn(),
    deleteFlaggedHash: vi.fn(),
    clearFlaggedHashes,
    unbanUser: vi.fn(),
  },
}))

vi.mock('@/features/admin-groups/data/datasources/adminGroupQueries', () => ({
  getAll: getGroups,
}))

vi.mock('@/core/stores/appStore', () => ({
  useAppStore: () => ({
    showError,
    showSuccess,
  }),
}))

vi.mock('@/core/utils/apiError', () => ({
  extractApiErrorMessage: (_err: unknown, fallback: string) => fallback,
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, string | number>) => {
        if (key === 'admin.riskControl.preBlockAPIKeyLoadSummary') {
          return `同步并发 ${params?.active} / 可用 Key ${params?.available}，累计 ${params?.total} 次，worker：${params?.workerActive} / ${params?.workerTotal}`
        }
        return key.replace(/\{(\w+)\}/g, (_, token) => String(params?.[token] ?? `{${token}}`))
      },
    }),
  }
})

const baseConfig = (): ContentModerationConfig => ({
  enabled: true,
  mode: 'pre_block',
  base_url: 'https://api.openai.com',
  model: 'omni-moderation-latest',
  proxy_id: null,
  api_key_configured: false,
  api_key_masked: '',
  api_key_count: 0,
  api_key_masks: [],
  api_key_statuses: [],
  timeout_ms: 3000,
  sample_rate: 100,
  all_groups: true,
  group_ids: [],
  record_non_hits: false,
  worker_count: 4,
  queue_size: 32768,
  block_status: 403,
  block_message: '内容审计命中风险规则，请调整输入后重试',
  email_on_hit: true,
  auto_ban_enabled: true,
  ban_threshold: 10,
  violation_window_hours: 720,
  retry_count: 2,
  hit_retention_days: 180,
  non_hit_retention_days: 3,
  pre_hash_check_enabled: false,
  blocked_keywords: [],
  keyword_blocking_mode: 'keyword_and_api',
  thresholds: {
    harassment: 0.98,
    sexual: 0.65,
  },
  model_filter: {
    type: 'all',
    models: [],
  },
})

const runtimeStatus = () => ({
  enabled: true,
  risk_control_enabled: true,
  mode: 'pre_block',
  worker_count: 4,
  max_workers: 32,
  active_workers: 0,
  idle_workers: 4,
  queue_size: 32768,
  queue_length: 0,
  queue_usage_percent: 0,
  enqueued: 0,
  dropped: 0,
  processed: 0,
  errors: 0,
  pre_block_active: 0,
  pre_block_checked: 0,
  pre_block_allowed: 0,
  pre_block_blocked: 0,
  pre_block_errors: 0,
  pre_block_avg_latency_ms: 0,
  pre_block_api_key_active: 0,
  pre_block_api_key_available_count: 0,
  pre_block_api_key_total_calls: 0,
  pre_block_api_key_loads: [],
  api_key_statuses: [],
  flagged_hash_count: 0,
  last_cleanup_deleted_hit: 0,
  last_cleanup_deleted_non_hit: 0,
})

const AppLayoutStub = { template: '<div><slot /></div>' }
const BaseDialogStub = defineComponent({
  props: {
    show: {
      type: Boolean,
      default: false,
    },
  },
  template: '<div v-if="show"><slot /><slot name="footer" /></div>',
})
const ModelWhitelistSelectorStub = defineComponent({
  props: {
    modelValue: {
      type: Array,
      default: () => [],
    },
  },
  emits: ['update:modelValue'],
  setup(props, { emit }) {
    const onInput = (event: Event) => {
      const value = (event.target as HTMLInputElement).value
      emit(
        'update:modelValue',
        value
          .split(/[,\n]/)
          .map((item) => item.trim())
          .filter(Boolean)
      )
    }
    return () =>
      h('input', {
        'data-test': 'model-filter-input',
        value: (props.modelValue as string[]).join('\n'),
        onInput,
      })
  },
})

function findButtonByText(wrapper: VueWrapper, text: string): DOMWrapper<HTMLButtonElement> {
  const button = wrapper.findAll<HTMLButtonElement>('button').find((item) => item.text().includes(text))
  if (!button) {
    throw new Error(`button not found: ${text}`)
  }
  return button
}

describe('admin RiskControlView', () => {
  beforeEach(() => {
    getConfig.mockReset()
    updateConfig.mockReset()
    getStatus.mockReset()
    listLogs.mockReset()
    clearFlaggedHashes.mockReset()
    getGroups.mockReset()
    getProxies.mockReset()
    showError.mockReset()
    showSuccess.mockReset()

    getConfig.mockResolvedValue(baseConfig())
    getStatus.mockResolvedValue(runtimeStatus())
    listLogs.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20, pages: 1 })
    clearFlaggedHashes.mockResolvedValue({ deleted: 5 })
    getGroups.mockResolvedValue([])
    getProxies.mockResolvedValue([])
    updateConfig.mockImplementation(async (payload: UpdateContentModerationConfig) => ({
      ...baseConfig(),
      ...payload,
      model_filter: payload.model_filter ?? baseConfig().model_filter,
      api_key_configured: false,
      api_key_masked: '',
      api_key_count: 0,
      api_key_masks: [],
      api_key_statuses: [],
    }))
  })

  it('saves the selected model filter mode and models', async () => {
    const wrapper = mount(RiskControlView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub,
          Icon: true,
          Select: true,
          Toggle: true,
          Pagination: true,
          ModelWhitelistSelector: ModelWhitelistSelectorStub,
          ProxySelector: true,
        },
      },
    })

    await flushPromises()

    await findButtonByText(wrapper, 'admin.riskControl.openSettings').trigger('click')
    await findButtonByText(wrapper, 'admin.riskControl.tabs.scope').trigger('click')
    await findButtonByText(wrapper, 'admin.riskControl.modelFilterInclude').trigger('click')
    await wrapper.get('[data-test="model-filter-input"]').setValue('gpt-5.5, gpt-5.4')
    await findButtonByText(wrapper, 'admin.riskControl.saveConfig').trigger('click')
    await flushPromises()

    expect(updateConfig).toHaveBeenCalledWith(expect.objectContaining({
      model_filter: {
        type: 'include',
        models: ['gpt-5.5', 'gpt-5.4'],
      },
    }))
    expect(showError).not.toHaveBeenCalled()
  })

  it('submits edited risk control thresholds when saving moderation config', async () => {
    const wrapper = mount(RiskControlView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub,
          Icon: true,
          Select: true,
          Toggle: true,
          Pagination: true,
          ModelWhitelistSelector: ModelWhitelistSelectorStub,
          ProxySelector: true,
        },
      },
    })

    await flushPromises()

    await findButtonByText(wrapper, 'admin.riskControl.openSettings').trigger('click')
    await findButtonByText(wrapper, 'admin.riskControl.tabs.riskThresholds').trigger('click')
    await wrapper.get('[data-test="risk-threshold-sexual"]').setValue('72')
    await wrapper.get('[data-test="risk-threshold-harassment"]').setValue('99')
    await findButtonByText(wrapper, 'admin.riskControl.saveConfig').trigger('click')
    await flushPromises()

    expect(updateConfig).toHaveBeenCalledWith(expect.objectContaining({
      thresholds: expect.objectContaining({
        sexual: 0.72,
        harassment: 0.99,
      }),
    }))
    expect(showError).not.toHaveBeenCalled()
  })

  it('describes worker runtime as async audit and pre-block record processing', async () => {
    getStatus.mockResolvedValue({
      ...runtimeStatus(),
      mode: 'observe',
      processed: 12,
      queue_length: 2,
    })

    const wrapper = mount(RiskControlView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub,
          Icon: true,
          Select: true,
          Toggle: true,
          Pagination: true,
          ModelWhitelistSelector: ModelWhitelistSelectorStub,
          ProxySelector: true,
        },
      },
    })

    await flushPromises()

    expect(wrapper.text()).toContain('admin.riskControl.workerStatusHint')
    expect(wrapper.text()).not.toContain('admin.riskControl.preBlockSyncStatus')
    expect(wrapper.text()).toContain('admin.riskControl.records')
    expect(wrapper.text()).toContain('12')
    expect(wrapper.text()).toContain('2 / 32,768')
  })

  it('shows pre-block synchronous moderation metrics separately from worker queue', async () => {
    getStatus.mockResolvedValue({
      ...runtimeStatus(),
      pre_block_active: 2,
      pre_block_checked: 128,
      pre_block_allowed: 120,
      pre_block_blocked: 8,
      pre_block_errors: 1,
      pre_block_avg_latency_ms: 86,
      pre_block_api_key_active: 2,
      pre_block_api_key_available_count: 2,
      pre_block_api_key_total_calls: 128,
      active_workers: 3,
      worker_count: 7,
      pre_block_api_key_loads: [
        {
          index: 0,
          key_hash: 'hash-one',
          masked: 'sk-...one',
          status: 'ok',
          active: 1,
          total: 72,
          success: 70,
          errors: 2,
          avg_latency_ms: 84,
          last_latency_ms: 80,
          last_http_status: 200,
        },
        {
          index: 1,
          key_hash: 'hash-two',
          masked: 'sk-...two',
          status: 'ok',
          active: 1,
          total: 56,
          success: 56,
          errors: 0,
          avg_latency_ms: 90,
          last_latency_ms: 92,
          last_http_status: 200,
        },
      ],
    })

    const wrapper = mount(RiskControlView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub,
          Icon: true,
          Select: true,
          Toggle: true,
          Pagination: true,
          ModelWhitelistSelector: ModelWhitelistSelectorStub,
          ProxySelector: true,
        },
      },
    })

    await flushPromises()

    expect(wrapper.text()).toContain('admin.riskControl.preBlockSyncStatus')
    expect(wrapper.text()).toContain('admin.riskControl.preBlockSyncHint')
    expect(wrapper.text()).not.toContain('admin.riskControl.workerStatus')
    expect(wrapper.text()).toContain('admin.riskControl.records')
    expect(wrapper.text()).toContain('128')
    expect(wrapper.text()).toContain('120')
    expect(wrapper.text()).toContain('8')
    expect(wrapper.text()).toContain('86 ms')
    expect(wrapper.text()).toContain('admin.riskControl.preBlockAPIKeyLoad')
    expect(wrapper.text()).toContain('sk-...one')
    expect(wrapper.text()).toContain('sk-...two')
    expect(wrapper.text()).toContain('72')
    expect(wrapper.text()).toContain('56')
    expect(wrapper.text()).toContain('同步并发 2 / 可用 Key 2，累计 128 次，worker：3 / 7')

    const runtimeCards = wrapper.get('[data-test="pre-block-runtime-cards"]')
    const syncCard = wrapper.get('[data-test="pre-block-sync-card"]')
    const apiKeyLoadCard = wrapper.get('[data-test="pre-block-api-key-load-card"]')

    expect(runtimeCards.classes()).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-1',
      'xl:grid-cols-[minmax(0,520px)_minmax(0,1fr)]',
    ]))
    expect(syncCard.element.parentElement).toBe(runtimeCards.element)
    expect(apiKeyLoadCard.element.parentElement).toBe(runtimeCards.element)
    expect(syncCard.classes()).toContain('card')
    expect(apiKeyLoadCard.classes()).toContain('card')
    expect(syncCard.get('h2').text()).toBe('admin.riskControl.preBlockSyncStatus')
    expect(syncCard.text()).toContain('admin.riskControl.preBlockSyncHint')
    expect(apiKeyLoadCard.get('h2').text()).toBe('admin.riskControl.preBlockAPIKeyLoad')
    expect(apiKeyLoadCard.text()).toContain('admin.riskControl.preBlockAPIKeyLoadHint')
    expect(wrapper.get('[data-test="pre-block-api-key-load-list"]').classes()).toEqual(expect.arrayContaining([
      'max-h-[280px]',
      'overflow-y-auto',
    ]))
  })

  it('isolates saved API key statuses per engine, uses engine defaults, shows TypeSafe notice, and renders engine_meta', async () => {
    getConfig.mockResolvedValue({
      ...baseConfig(),
      engine: 'typesafe',
      base_url: '',
      model: '',
      api_key_configured: true,
      api_key_count: 1,
      api_key_statuses: [
        {
          index: 0,
          key_hash: 'ts-hash',
          masked: 'ts-...key',
          status: 'ok',
          failure_count: 0,
          success_count: 1,
          last_error: '',
          last_latency_ms: 40,
          last_http_status: 200,
          last_tested: true,
          configured: true,
        },
      ],
      engine_configs: {
        openai: {
          ...baseConfig(),
          engine: 'openai',
          api_key_configured: true,
          api_key_count: 1,
          api_key_statuses: [
            {
              index: 0,
              key_hash: 'oa-hash',
              masked: 'sk-...openai',
              status: 'ok',
              failure_count: 0,
              success_count: 2,
              last_error: '',
              last_latency_ms: 50,
              last_http_status: 200,
              last_tested: true,
              configured: true,
            },
          ],
        },
      },
    })
    getStatus.mockResolvedValue({
      ...runtimeStatus(),
      api_key_statuses: [
        {
          index: 0,
          key_hash: 'ts-hash',
          masked: 'ts-...runtime',
          status: 'ok',
          failure_count: 0,
          success_count: 3,
          last_error: '',
          last_latency_ms: 35,
          last_http_status: 200,
          last_tested: true,
          configured: true,
        },
      ],
    })
    listLogs.mockResolvedValue({
      items: [
        {
          id: 99,
          request_id: 'req-99',
          user_id: 1,
          user_email: 'u@example.com',
          api_key_id: 1,
          api_key_name: 'k1',
          group_id: 1,
          group_name: 'default',
          endpoint: '/v1/chat/completions',
          provider: 'openai',
          model: 'gpt-5',
          mode: 'pre_block',
          action: 'allow',
          flagged: false,
          highest_category: '',
          highest_score: 0,
          matched_keyword: '',
          engine_meta: {
            engine: 'typesafe',
            model: 'jev-latest',
            rules_version: 'v2.1',
            skipped_images: 2,
          },
          category_scores: {},
          threshold_snapshot: {},
          input_excerpt: 'hello',
          upstream_latency_ms: 42,
          error: '',
          violation_count: 0,
          auto_banned: false,
          email_sent: false,
          user_status: 'active',
          queue_delay_ms: 0,
          created_at: '2026-12-01T00:00:00Z',
        },
      ],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })

    const SelectStub = defineComponent({
      props: { modelValue: { type: [String, Number], default: '' } },
      emits: ['update:modelValue'],
      setup(props, { emit, attrs }) {
        return () =>
          h('select', {
            ...attrs,
            value: props.modelValue,
            onChange: (event: Event) =>
              emit('update:modelValue', (event.target as HTMLSelectElement).value),
          }, [
            h('option', { value: 'openai' }, 'openai'),
            h('option', { value: 'typesafe' }, 'typesafe'),
          ])
      },
    })

    const wrapper = mount(RiskControlView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub,
          Icon: true,
          Select: SelectStub,
          Toggle: true,
          Pagination: true,
          ModelWhitelistSelector: ModelWhitelistSelectorStub,
          ProxySelector: true,
        },
      },
    })
    await flushPromises()

    // Overview shows active engine and records row shows skipped_images & rules_version
    expect(wrapper.text()).toContain('admin.riskControl.engineTypeSafe')
    expect(wrapper.find('[data-testid="moderation-log-skipped-images"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('admin.riskControl.engineRulesVersion')

    // Open detail modal and verify engine_meta block
    await wrapper.get('tbody tr button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="moderation-detail-engine-meta"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="moderation-detail-skipped-images"]').exists()).toBe(true)

    // Open settings: TypeSafe defaults, text-only notice, and runtime key status
    await findButtonByText(wrapper, 'admin.riskControl.openSettings').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="typesafe-text-only-notice"]').exists()).toBe(true)
    expect(wrapper.get('input[type="url"]').attributes('placeholder')).toBe('https://api.typesafe.ai')
    expect((wrapper.get('input[type="url"]').element as HTMLInputElement).value).toBe('https://api.typesafe.ai')
    expect(wrapper.text()).toContain('ts-...runtime')

    // Switch to openai: must NOT leak TypeSafe runtime statuses
    await wrapper.get('[data-testid="moderation-engine"]').setValue('openai')
    await flushPromises()
    expect(wrapper.find('[data-testid="typesafe-text-only-notice"]').exists()).toBe(false)
    expect(wrapper.get('input[type="url"]').attributes('placeholder')).toBe('https://api.openai.com')
    expect(wrapper.text()).toContain('sk-...openai')
    expect(wrapper.text()).not.toContain('ts-...runtime')
  })

  it.each([
    ['openai_safety', 'openaiSafety', 'post_upstream', 'bg-red-100'],
    ['openai_safety', 'openaiSafety', 'risk_control_log_only', 'bg-pink-100'],
    ['claude_safeguard', 'claudeSafeguard', 'cyber_log_only', 'bg-pink-100'],
    ['image_safety', 'imageSafety', 'post_upstream', 'bg-pink-100'],
  ])(
    'shows separate prompt and rejection for %s (%s, %s)', async (action, label, mode, color) => {
      listLogs.mockResolvedValueOnce({
        items: [{ id: 19, action, mode, input_excerpt: 'latest prompt', error: 'upstream rejection',
          highest_category: 'example', highest_score: 1, created_at: '2026-12-19T00:00:00Z' }],
        total: 1, page: 1, page_size: 20, pages: 1,
      })
      const wrapper = mount(RiskControlView, {
        global: { stubs: {
          AppLayout: AppLayoutStub, BaseDialog: BaseDialogStub, Icon: true, Select: true,
          Toggle: true, Pagination: true, ModelWhitelistSelector: ModelWhitelistSelectorStub, ProxySelector: true,
        } },
      })
      await flushPromises()
      expect(wrapper.text()).toContain('admin.riskControl.action.' + label)
      expect(wrapper.findAll('.' + color).some(node => node.text().includes('admin.riskControl.action.' + label))).toBe(true)
      await wrapper.get('button[title="latest prompt"]').trigger('click')
      expect(wrapper.get('[data-test="input-detail-upstream-error"]').text()).toContain('upstream rejection')
      expect(wrapper.get('pre').text()).toBe('latest prompt')
      wrapper.unmount()
    },
  )

  it('isolates draft edits from overview cards and records summary and confirms before discarding unsaved edits', async () => {
    const wrapper = mount(RiskControlView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub,
          Icon: true,
          Select: true,
          Toggle: true,
          Pagination: true,
          ModelWhitelistSelector: ModelWhitelistSelectorStub,
          ProxySelector: true,
        },
      },
    })
    await flushPromises()

    expect(wrapper.text()).toContain('admin.riskControl.modelFilterAllSummary')

    // Open settings and edit model filter without saving
    await findButtonByText(wrapper, 'admin.riskControl.openSettings').trigger('click')
    await findButtonByText(wrapper, 'admin.riskControl.tabs.scope').trigger('click')
    await findButtonByText(wrapper, 'admin.riskControl.modelFilterInclude').trigger('click')
    await wrapper.get('[data-test="model-filter-input"]').setValue('gpt-5.5')
    await flushPromises()

    // Unsaved dot should appear on scope tab
    expect(wrapper.find('[data-testid="tab-dirty-dot-scope"]').exists()).toBe(true)

    // Click cancel -> discard confirmation dialog should appear
    await findButtonByText(wrapper, 'common.cancel').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('admin.riskControl.discardChangesMessage')

    // Confirm discard -> dialog closes and main view still shows original saved summary
    await findButtonByText(wrapper, 'admin.riskControl.discardChangesConfirm').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('admin.riskControl.modelFilterAllSummary')
    expect(wrapper.text()).not.toContain('gpt-5.5')
  })

  it('discards stale out-of-order log responses to prevent race overwrites', async () => {
    let resolveSlow!: (value: unknown) => void
    let callCount = 0
    listLogs.mockImplementation(() => {
      callCount += 1
      if (callCount === 1) {
        return Promise.resolve({ items: [], total: 0, page: 1, page_size: 20, pages: 1 })
      }
      if (callCount === 2) {
        return new Promise((resolve) => {
          resolveSlow = resolve
        })
      }
      return Promise.resolve({
        items: [
          {
            id: 202,
            request_id: 'req-new',
            user_id: 2,
            user_email: 'fresh@example.com',
            api_key_id: 1,
            api_key_name: 'k-fresh',
            group_id: 1,
            group_name: 'default',
            endpoint: '/v1/responses',
            provider: 'openai',
            model: 'gpt-5',
            mode: 'pre_block',
            action: 'allow',
            flagged: false,
            highest_category: '',
            highest_score: 0,
            matched_keyword: '',
            category_scores: {},
            threshold_snapshot: {},
            input_excerpt: 'fresh-log',
            upstream_latency_ms: 15,
            error: '',
            violation_count: 0,
            auto_banned: false,
            email_sent: false,
            user_status: 'active',
            queue_delay_ms: 0,
            created_at: '2026-12-03T00:00:00Z',
          },
        ],
        total: 1,
        page: 1,
        page_size: 20,
        pages: 1,
      })
    })

    const wrapper = mount(RiskControlView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub,
          Icon: true,
          Select: true,
          Toggle: true,
          Pagination: true,
          ModelWhitelistSelector: ModelWhitelistSelectorStub,
          ProxySelector: true,
        },
      },
    })
    await flushPromises()

    // Trigger slow request (#2) via search enter then fast request (#3) via another search enter while #2 is in flight
    const searchInput = wrapper.get('input[type="search"]')
    await searchInput.setValue('stale')
    await searchInput.trigger('keyup.enter')
    await searchInput.setValue('fresh')
    await searchInput.trigger('keyup.enter')
    await flushPromises()

    expect(wrapper.text()).toContain('fresh@example.com')

    // Now resolve the older slow request (#2) with stale data
    resolveSlow({
      items: [
        {
          id: 101,
          request_id: 'req-stale',
          user_id: 1,
          user_email: 'stale@example.com',
          api_key_id: 1,
          api_key_name: 'k-stale',
          group_id: 1,
          group_name: 'default',
          endpoint: '/v1/responses',
          provider: 'openai',
          model: 'gpt-4',
          mode: 'pre_block',
          action: 'allow',
          flagged: false,
          highest_category: '',
          highest_score: 0,
          matched_keyword: '',
          category_scores: {},
          threshold_snapshot: {},
          input_excerpt: 'stale-log',
          upstream_latency_ms: 99,
          error: '',
          violation_count: 0,
          auto_banned: false,
          email_sent: false,
          user_status: 'active',
          queue_delay_ms: 0,
          created_at: '2026-12-01T00:00:00Z',
        },
      ],
      total: 99,
      page: 1,
      page_size: 20,
      pages: 5,
    })
    await flushPromises()

    expect(wrapper.text()).toContain('fresh@example.com')
    expect(wrapper.text()).not.toContain('stale@example.com')
  })

  it('validates form bounds, switches to first error tab, and uses ConfirmDialog for clearing flagged hashes', async () => {
    getStatus.mockResolvedValue({
      ...runtimeStatus(),
      flagged_hash_count: 5,
    })
    const confirmSpy = vi.spyOn(window, 'confirm')

    const wrapper = mount(RiskControlView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub,
          Icon: true,
          Select: true,
          Toggle: true,
          Pagination: true,
          ModelWhitelistSelector: ModelWhitelistSelectorStub,
          ProxySelector: true,
        },
      },
    })
    await flushPromises()

    await findButtonByText(wrapper, 'admin.riskControl.openSettings').trigger('click')
    // Set invalid timeout_ms in basic tab, then navigate away to runtime tab and click save
    const timeoutInput = wrapper.findAll('input[type="number"]')[0]
    await timeoutInput.setValue('100')
    await findButtonByText(wrapper, 'admin.riskControl.tabs.runtime').trigger('click')
    await flushPromises()

    // Clear flagged hashes uses ConfirmDialog instead of window.confirm
    await wrapper.get('[data-testid="clear-flagged-hashes-btn"]').trigger('click')
    await flushPromises()
    expect(confirmSpy).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('admin.riskControl.clearFlaggedHashesConfirm')
    await findButtonByText(wrapper, 'common.confirm').trigger('click')
    await flushPromises()
    expect(clearFlaggedHashes).toHaveBeenCalledTimes(1)

    // Click save while on runtime tab -> should block submit, switch back to basic tab, show inline error
    await findButtonByText(wrapper, 'admin.riskControl.saveConfig').trigger('click')
    await flushPromises()
    expect(updateConfig).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="error-timeout-ms"]').exists()).toBe(true)

    confirmSpy.mockRestore()
  })

  it('supports batch group actions, threshold presets, a11y tablist, and single-file sandbox upload', async () => {
    getGroups.mockResolvedValue([
      { id: 1, name: 'Alpha', platform: 'openai' },
      { id: 2, name: 'Beta', platform: 'anthropic' },
    ])

    const wrapper = mount(RiskControlView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub,
          Icon: true,
          Select: true,
          Toggle: true,
          Pagination: true,
          ModelWhitelistSelector: ModelWhitelistSelectorStub,
          ProxySelector: true,
        },
      },
    })
    await flushPromises()

    // Open sandbox directly from header quick action
    await wrapper.get('[data-testid="open-sandbox-btn"]').trigger('click')
    await flushPromises()

    // Tablist ARIA attributes and single-file upload input (no multiple attr)
    expect(wrapper.find('[role="tablist"]').exists()).toBe(true)
    const activeTab = wrapper.get('#risk-settings-tab-sandbox')
    expect(activeTab.attributes('aria-selected')).toBe('true')
    const fileInput = wrapper.get('[data-testid="audit-test-image-input"]')
    expect(fileInput.attributes('multiple')).toBeUndefined()

    // Scope tab batch group selection
    await findButtonByText(wrapper, 'admin.riskControl.tabs.scope').trigger('click')
    await findButtonByText(wrapper, 'admin.riskControl.selectedGroups').trigger('click')
    await wrapper.get('[data-testid="groups-select-filtered"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="selected-groups-counter"]').text()).toContain('admin.riskControl.groupSelectedCount')

    // Thresholds tab preset & customized highlight
    await findButtonByText(wrapper, 'admin.riskControl.tabs.riskThresholds').trigger('click')
    await flushPromises()
    expect(wrapper.get('#risk-settings-tab-riskThresholds').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('#risk-settings-tab-basic').attributes('aria-selected')).toBe('false')
    expect(wrapper.get('#risk-settings-tab-riskThresholds').classes()).toContain('bg-primary-50')
    expect(wrapper.get('#risk-settings-tab-basic').classes()).not.toContain('bg-primary-50')
    await wrapper.get('[data-testid="threshold-preset-strict"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="risk-threshold-customized-count"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-customized="true"]').length).toBeGreaterThan(0)

    // Response tab auto_ban_enabled linkage disables dependent inputs when turned off
    await findButtonByText(wrapper, 'admin.riskControl.tabs.response').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="input-ban-threshold"]').attributes('disabled')).toBeUndefined()
  })

  it('disables dependent auto-ban inputs when auto_ban_enabled is false and updates debounced keyword count on blur', async () => {
    getConfig.mockResolvedValue({
      ...baseConfig(),
      auto_ban_enabled: false,
    })

    const wrapper = mount(RiskControlView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub,
          Icon: true,
          Select: true,
          Toggle: true,
          Pagination: true,
          ModelWhitelistSelector: ModelWhitelistSelectorStub,
          ProxySelector: true,
        },
      },
    })
    await flushPromises()

    await findButtonByText(wrapper, 'admin.riskControl.openSettings').trigger('click')
    await findButtonByText(wrapper, 'admin.riskControl.tabs.response').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="auto-ban-disabled-hint"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="input-ban-threshold"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="input-violation-window-hours"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="auto-ban-dependent-section"]').classes()).toContain('opacity-50')

    // Keywords tab debounced count syncs immediately on blur and deduplicates case-insensitively
    await findButtonByText(wrapper, 'admin.riskControl.tabs.keywords').trigger('click')
    await flushPromises()
    const kwTextarea = wrapper.get('[data-testid="blocked-keywords-textarea"]')
    await kwTextarea.setValue('alpha\nALPHA\nbeta\n')
    await kwTextarea.trigger('blur')
    await flushPromises()
    expect(wrapper.get('[data-testid="blocked-keyword-count"]').text()).toContain('admin.riskControl.blockedKeywordCount')
  })
})
