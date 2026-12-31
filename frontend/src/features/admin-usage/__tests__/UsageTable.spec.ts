const ipGeoMocks = vi.hoisted(() => ({
  getEntry: vi.fn(() => ({ status: 'idle' as const })),
  fetchOne: vi.fn(),
  fetchBatch: vi.fn(),
}))

const clipboardMocks = vi.hoisted(() => ({
  copyToClipboard: vi.fn().mockResolvedValue(true),
}))

vi.mock('@/core/utils/ipGeoLookup', () => ipGeoMocks)
vi.mock('@/common/composables/useClipboard', () => ({
  useClipboard: () => ({ copied: { value: false }, copyToClipboard: clipboardMocks.copyToClipboard }),
}))

import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'

import UsageTable from '@/features/admin-usage/presentation/widgets/UsageTable.vue'

const messages: Record<string, string> = {
  'admin.usage.userDeletedBadge': 'Deleted',
  'usage.costDetails': 'Cost Breakdown',
  'admin.usage.inputCost': 'Input Cost',
  'admin.usage.outputCost': 'Output Cost',
  'admin.usage.cacheCreationCost': 'Cache Creation Cost',
  'admin.usage.cacheReadCost': 'Cache Read Cost',
  'usage.inputTokenPrice': 'Input price',
  'usage.outputTokenPrice': 'Output price',
  'usage.perMillionTokens': '/ 1M tokens',
  'usage.serviceTier': 'Service tier',
  'usage.serviceTierPriority': 'Fast',
  'usage.serviceTierFlex': 'Flex',
  'usage.serviceTierStandard': 'Standard',
  'usage.rate': 'Rate',
  'usage.accountMultiplier': 'Account rate',
  'usage.original': 'Original',
  'usage.userBilled': 'User billed',
  'usage.accountBilled': 'Account billed',
  'usage.imageUnit': ' images',
  'usage.imageCount': 'Image count',
  'usage.imageBillingSize': 'Billing size',
  'usage.imageInputSize': 'Input size',
  'usage.imageOutputSize': 'Output size',
  'usage.imageSizeSource': 'Size source',
  'usage.imageSizeBreakdown': 'Size breakdown',
  'usage.imageSizeSourceOutput': 'Upstream output',
  'usage.imageSizeSourceInput': 'Request input',
  'usage.imageSizeSourceDefault': 'Default billing tier',
  'usage.imageSizeSourceLegacy': 'Legacy record',
  'usage.imageSizeSourceMissing': 'Not recorded',
  'usage.imageSizeNotRecorded': 'not recorded',
  'usage.imageSizeLegacyUnstandardized': 'legacy unstandardized',
  'usage.imageSizeUnknown': 'unknown',
  'usage.imageUnitPrice': 'Per-image price',
  'usage.imageTotalPrice': 'Image total price',
  'usage.latencyFirstToken': 'First',
  'usage.latencyDuration': 'Total',
  'usage.latencyOutputSpeed': 'Speed',
  'usage.tokensPerSecondUnit': 'tokens/s',
  'usage.billingModeToken': 'Token',
  'usage.billingModePerRequest': 'Per request',
  'usage.billingModeImage': 'Image',
  'usage.billingModeVideo': 'Video',
  'usage.requestedModel': 'Requested',
  'usage.sentUpstreamModel': 'Sent upstream',
  'usage.upstreamResponseModel': 'Upstream response',
  'usage.responseModel': 'Response',
  'usage.modelVariant': 'Possible version variant',
  'usage.modelMismatch': 'Different model',
  'usage.detail.copyRequestId': 'Copy request ID',
  'usage.detail.requestIdCopied': 'Request ID copied',
  'usage.detail.copyUpstreamRequestId': 'Copy upstream request ID',
  'usage.detail.upstreamRequestIdCopied': 'Upstream request ID copied',
}

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => messages[key] ?? key,
    }),
  }
})

const DataTableStub = {
  props: ['columns', 'data'],
  template: `
    <div>
      <div v-for="row in data" :key="row.request_id">
        <slot name="cell-account" :row="row" />
        <slot name="cell-model" :row="row" :value="row.model" />
        <slot name="cell-endpoint" :row="row" />
        <slot name="cell-billing_mode" :row="row" />
        <slot name="cell-tokens" :row="row" />
        <slot name="cell-cost" :row="row" />
        <slot name="cell-latency" :row="row" />
        <slot name="cell-stream" :row="row" />
        <slot name="cell-request_id" :row="row" />
        <slot name="cell-upstream_request_id" :row="row" />
        <slot name="cell-actions" :row="row" />
      </div>
    </div>
  `,
}

const baseImageRow = {
  request_id: 'req-admin-image',
  model: 'gpt-image-2',
  actual_cost: 0.4,
  total_cost: 0.4,
  account_rate_multiplier: 1,
  rate_multiplier: 1,
  service_tier: null,
  input_cost: 0,
  output_cost: 0,
  cache_creation_cost: 0,
  cache_read_cost: 0,
  input_tokens: 0,
  output_tokens: 0,
  cache_creation_tokens: 0,
  cache_read_tokens: 0,
  cache_creation_5m_tokens: 0,
  cache_creation_1h_tokens: 0,
  cache_ttl_overridden: false,
  billing_mode: 'image',
  image_count: 2,
  image_size: '2K',
  image_input_size: null,
  image_output_size: null,
  image_size_source: null,
  image_size_breakdown: null,
}

describe('UsageTable audience boundary', () => {
  const privilegedRow = {
    ...baseImageRow,
    request_id: 'req-audience-boundary',
    model: 'visible-request-model',
    upstream_model: 'private-upstream-model',
    model_mapping_chain: 'visible-request-model→private-mapped-model',
    upstream_response_model: 'private-response-model',
    upstream_model_mismatch: true,
    inbound_endpoint: '/v1/visible-inbound',
    upstream_endpoint: '/private/upstream-endpoint',
    account: { id: 9981, name: 'private-account-name' },
    account_rate_multiplier: 1.75,
    account_stats_cost: 0.7,
    local_first_token_ms: 1250,
    openai_timing: { engine_service_ttft_total_ms: 690.87897 },
  }
  const columns = [
    { key: 'account', label: 'Account' },
    { key: 'model', label: 'Model' },
    { key: 'endpoint', label: 'Endpoint' },
    { key: 'cost', label: 'Cost' },
    { key: 'upstream_request_id', label: 'Upstream Request ID' },
  ]

  const mountAudienceTable = (audience: 'user' | 'admin') => mount(UsageTable, {
    props: {
      audience,
      data: [privilegedRow],
      columns,
    },
    global: {
      stubs: {
        DataTable: DataTableStub,
        EmptyState: true,
        Icon: true,
        Teleport: true,
        UsageDetailModal: true,
      },
    },
  })

  it('ignores admin-only row fields and columns for user audiences', async () => {
    const wrapper = mountAudienceTable('user')

    expect(wrapper.getComponent(DataTableStub).props('columns')).not.toEqual(
      expect.arrayContaining([expect.objectContaining({ key: 'account' })]),
    )
    expect(wrapper.getComponent(DataTableStub).props('columns')).not.toEqual(
      expect.arrayContaining([expect.objectContaining({ key: 'upstream_request_id' })]),
    )
    expect(wrapper.text()).toContain('visible-request-model')
    expect(wrapper.text()).toContain('/v1/visible-inbound')
    expect(wrapper.text()).not.toContain('private-upstream-model')
    expect(wrapper.text()).not.toContain('private-mapped-model')
    expect(wrapper.text()).not.toContain('private-response-model')
    expect(wrapper.text()).not.toContain('/private/upstream-endpoint')
    expect(wrapper.text()).not.toContain('private-account-name')
    expect(wrapper.find('[data-testid="openai-first-token"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="local-first-token"]').exists()).toBe(false)

    const tooltipTriggers = wrapper.findAll('.group.relative')
    await tooltipTriggers[tooltipTriggers.length - 1].trigger('mouseenter')
    await nextTick()
    expect(wrapper.text()).not.toContain('Account rate')
    expect(wrapper.text()).not.toContain('Account billed')
  })

  it('renders opted-in response_model for user audience only when it differs from model', () => {
    const wrapper = mount(UsageTable, {
      props: {
        audience: 'user',
        data: [
          { ...baseImageRow, request_id: 'r-diff', model: 'claude-sonnet-4-5', response_model: 'claude-sonnet-4-5-20250929' },
          { ...baseImageRow, request_id: 'r-same', model: 'gpt-5.4', response_model: 'gpt-5.4' },
        ],
        columns: [{ key: 'model', label: 'Model' }],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
          UsageDetailModal: true,
        },
      },
    })

    expect(wrapper.text()).toContain('Response:')
    expect(wrapper.text()).toContain('claude-sonnet-4-5-20250929')
  })

  it('keeps admin diagnostics visible for admin audiences', () => {
    const wrapper = mountAudienceTable('admin')

    expect(wrapper.getComponent(DataTableStub).props('columns')).toEqual(
      expect.arrayContaining([expect.objectContaining({ key: 'account' })]),
    )
    expect(wrapper.text()).toContain('private-mapped-model')
    expect(wrapper.text()).toContain('private-response-model')
    expect(wrapper.text()).toContain('/private/upstream-endpoint')
    expect(wrapper.text()).toContain('private-account-name')
    expect(wrapper.get('[data-testid="openai-first-token"]').text()).toContain('690.87897ms')
    expect(wrapper.get('[data-testid="local-first-token"]').text()).toContain('1.25s')
  })
})

describe('admin UsageTable request ID column', () => {
  beforeEach(() => {
    clipboardMocks.copyToClipboard.mockReset().mockResolvedValue(true)
  })

  it('renders and copies the full request ID', async () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [{ ...baseImageRow, request_id: 'req-admin-visible-id' }],
        loading: false,
        columns: [{ key: 'request_id', label: 'Request ID' }],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
          UsageDetailModal: true,
        },
      },
    })

    expect(wrapper.text()).toContain('req-admin-visible-id')
    await wrapper.get('[data-testid="copy-request-id"]').trigger('click')
    expect(clipboardMocks.copyToClipboard).toHaveBeenCalledWith(
      'req-admin-visible-id',
      'Request ID copied',
    )
    expect(wrapper.get('[data-testid="copy-request-id"]').attributes('title')).toBe('Request ID copied')
  })

  it('renders and copies upstream_request_id for admin audience and shows 30m/12h cache tiers', async () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [{
          ...baseImageRow,
          billing_mode: 'token',
          image_count: 0,
          request_id: 'req-admin-2',
          upstream_request_id: 'up-req-9876',
          native_compaction_v2: true,
          cache_creation_tokens: 1500,
          cache_creation_30m_tokens: 600,
          cache_creation_12h_tokens: 900,
        }],
        loading: false,
        columns: [
          { key: 'stream', label: 'Type' },
          { key: 'tokens', label: 'Tokens' },
          { key: 'upstream_request_id', label: 'Upstream Request ID' },
        ],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
          UsageDetailModal: true,
        },
      },
    })

    expect(wrapper.text()).toContain('up-req-9876')
    await wrapper.get('[data-testid="copy-upstream-request-id"]').trigger('click')
    expect(clipboardMocks.copyToClipboard).toHaveBeenCalledWith(
      'up-req-9876',
      'Upstream request ID copied',
    )
    expect(wrapper.get('[data-testid="cache-30m-badge"]').text()).toBe('30m')
    expect(wrapper.get('[data-testid="cache-12h-badge"]').text()).toBe('12h')
    expect(wrapper.get('[data-testid="native-compaction-badge"]').classes()).not.toContain('ml-1')

    const tokenTrigger = wrapper.findAll('.group.relative')[0]
    await tokenTrigger.trigger('mouseenter')
    await nextTick()
    expect(wrapper.text()).toContain('usage.cacheCreation30mTokens')
    expect(wrapper.text()).toContain('600')
    expect(wrapper.text()).toContain('usage.cacheCreation12hTokens')
    expect(wrapper.text()).toContain('900')
  })
})

describe('admin UsageTable tooltip', () => {
  beforeEach(() => {
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({
      x: 0,
      y: 0,
      top: 20,
      left: 20,
      right: 120,
      bottom: 40,
      width: 100,
      height: 20,
      toJSON: () => ({}),
    } as DOMRect)
  })

  it('marks only usage rows that actually applied long-context billing', () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [
          {
            ...baseImageRow,
            request_id: 'req-long-context-enabled',
            long_context_billing_applied: true,
          },
          {
            ...baseImageRow,
            request_id: 'req-long-context-disabled',
            long_context_billing_applied: false,
          },
        ],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    expect(wrapper.findAll('[data-testid="long-context-billing-marker"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="long-context-billing-marker"]').text()).toBe('usage.longContext')
  })

  it('opens the selected usage record from the details action', async () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [{ ...baseImageRow, id: 42 }],
        loading: false,
        columns: [{ key: 'actions', label: 'Details' }],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
          UsageDetailModal: {
            props: ['show', 'usage'],
            template: '<div v-if="show" data-testid="usage-detail-stub">{{ usage.id }}</div>',
          },
        },
      },
    })

    await wrapper.get('[data-testid="usage-detail-trigger"]').trigger('click')

    expect(wrapper.get('[data-testid="usage-detail-stub"]').text()).toBe('42')
  })

  it('shows output token speed for valid text requests and skips unusable rows', () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [
          {
            ...baseImageRow,
            request_id: 'req-speed-valid',
            billing_mode: 'token',
            image_count: 0,
            output_tokens: 100,
            duration_ms: 2000,
            first_token_ms: 500,
          },
          {
            ...baseImageRow,
            request_id: 'req-speed-no-output',
            billing_mode: 'token',
            image_count: 0,
            output_tokens: 0,
            duration_ms: 2000,
          },
          {
            ...baseImageRow,
            request_id: 'req-speed-no-duration',
            billing_mode: 'token',
            image_count: 0,
            output_tokens: 100,
            duration_ms: 0,
          },
          {
            ...baseImageRow,
            request_id: 'req-speed-image',
            output_tokens: 100,
            duration_ms: 2000,
          },
        ],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    expect(wrapper.findAll('[data-testid="output-token-speed"]').map((node) => node.text())).toEqual([
      '50 tokens/s',
      '-',
      '-',
      '-',
    ])
  })

  it('shows service tier and billing breakdown in cost tooltip', async () => {
    const row = {
      request_id: 'req-admin-1',
      actual_cost: 0.092883,
      total_cost: 0.092883,
      account_rate_multiplier: 1,
      rate_multiplier: 1,
      service_tier: 'priority',
      input_cost: 0.020285,
      output_cost: 0.00303,
      cache_creation_cost: 0,
      cache_read_cost: 0.069568,
      input_tokens: 4057,
      output_tokens: 101,
    }

    const wrapper = mount(UsageTable, {
      props: {
        data: [row],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    const tooltipTriggers = wrapper.findAll('.group.relative')
    await tooltipTriggers[tooltipTriggers.length - 1].trigger('mouseenter')
    await nextTick()

    const text = wrapper.text()
    expect(text).toContain('Service tier')
    expect(text).toContain('Fast')
    expect(text).toContain('Rate')
    expect(text).toContain('1.00x')
    expect(text).toContain('Account rate')
    expect(text).toContain('User billed')
    expect(text).toContain('Account billed')
    expect(text).toContain('$0.092883')
    expect(text).toContain('$5.0000 / 1M tokens')
    expect(text).toContain('$30.0000 / 1M tokens')
    expect(text).toContain('$0.069568')
  })

  it('shows requested and upstream models separately for admin rows', () => {
    const row = {
      request_id: 'req-admin-model-1',
      model: 'claude-sonnet-4',
      upstream_model: 'claude-sonnet-4-20250514',
      actual_cost: 0,
      total_cost: 0,
      account_rate_multiplier: 1,
      rate_multiplier: 1,
      input_cost: 0,
      output_cost: 0,
      cache_creation_cost: 0,
      cache_read_cost: 0,
      input_tokens: 0,
      output_tokens: 0,
    }

    const wrapper = mount(UsageTable, {
      props: {
        data: [row],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    const text = wrapper.text()
    expect(text).toContain('claude-sonnet-4')
    expect(text).toContain('claude-sonnet-4-20250514')
  })

  it.each([
    {
      name: 'Gemini thinking tier reported as base',
      sent: 'gemini-4-neon-xhigh',
      responseModel: 'models/gemini-4-neon',
      expectedBadge: 'Possible version variant',
    },
    {
      name: 'Helium thinking tier reported as versioned base',
      sent: 'gemini-helium-high',
      responseModel: 'models/gemini-4-helium',
      expectedBadge: 'Possible version variant',
    },
    {
      name: 'Gemini tier changed',
      sent: 'gemini-4-neon-xhigh',
      responseModel: 'gemini-4-neon-low',
      expectedBadge: 'Different model',
    },
    {
      name: 'possible version variant',
      responseModel: 'gpt-5.5-2026-08-01',
      expectedBadge: 'Possible version variant',
    },
    {
      name: 'different upstream model',
      responseModel: 'gpt-5.4',
      expectedBadge: 'Different model',
    },
  ])('shows a compact upstream response audit marker for $name', ({ sent = 'gpt-5.5', responseModel, expectedBadge }) => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [{
          request_id: `req-${responseModel}`,
          model: 'gpt-5.6-sol',
          upstream_model: sent,
          model_mapping_chain: `gpt-5.6-sol→${sent}`,
          upstream_response_model: responseModel,
          upstream_model_mismatch: true,
        }],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    const text = wrapper.text()
    expect(text).toContain('gpt-5.6-sol')
    expect(text).toContain(sent)
    expect(text).toContain(responseModel)
    expect(text).toContain(expectedBadge)
  })

  it.each([
    {
      name: 'defaulted row',
      row: {
        ...baseImageRow,
        request_id: 'req-admin-default-image',
        image_size: '2K',
        image_input_size: 'auto',
        image_output_size: null,
        image_size_source: 'default',
      },
      expected: ['2K', 'Default billing tier', 'auto', 'unknown'],
    },
    {
      name: 'output-sourced row',
      row: {
        ...baseImageRow,
        request_id: 'req-admin-output-image',
        image_size: '4K',
        image_input_size: '1024x1024',
        image_output_size: '3840x2160',
        image_size_source: 'output',
        image_size_breakdown: { '4K': 1 },
      },
      expected: ['4K', 'Upstream output', '1024x1024', '3840x2160', '4K x 1'],
    },
    {
      name: 'input-sourced row',
      row: {
        ...baseImageRow,
        request_id: 'req-admin-input-image',
        image_size: '1K',
        image_input_size: '1024x1024',
        image_output_size: null,
        image_size_source: 'input',
      },
      expected: ['1K', 'Request input', '1024x1024', 'unknown'],
    },
    {
      name: 'legacy unstandardized row',
      row: {
        ...baseImageRow,
        request_id: 'req-admin-legacy-unstandardized-image',
        image_size: '512x512',
        image_input_size: null,
        image_output_size: null,
        image_size_source: null,
      },
      expected: ['legacy unstandardized: 512x512', 'Legacy record', 'unknown'],
    },
  ])('shows image usage metadata for $name', async ({ row, expected }) => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [row],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    await wrapper.find('.group.relative').trigger('mouseenter')
    await nextTick()

    const text = wrapper.text()
    expect(text).toContain('Image count')
    expect(text).toContain('Billing size')
    expect(text).toContain('Size source')
    expect(text).toContain('Input size')
    expect(text).toContain('Output size')
    expect(text).toContain('Per-image price')
    expect(text).toContain('Image total price')
    for (const value of expected) {
      expect(text).toContain(value)
    }
  })

  it('displays historical image rows with missing billing_mode as image usage without a 2K fallback', async () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [
          {
            ...baseImageRow,
            request_id: 'req-admin-legacy-missing-image',
            billing_mode: null,
            image_size: null,
            image_input_size: null,
            image_output_size: null,
            image_size_source: null,
            image_size_breakdown: null,
          },
        ],
        loading: false,
        columns: [],
      },
      global: {
        stubs: {
          DataTable: DataTableStub,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    await wrapper.find('.group.relative').trigger('mouseenter')
    await nextTick()

    const text = wrapper.text()
    expect(text).toContain('Image')
    expect(text).toContain('Image count')
    expect(text).toContain('Per-image price')
    expect(text).toContain('not recorded')
    expect(text).not.toContain('(2K)')
  })
})

describe('admin UsageTable IP geolocation batch toolbar', () => {
  const DataTableStubWithIp = {
    props: ['data'],
    template: `
      <div>
        <div v-for="row in data" :key="row.request_id">
          <slot name="cell-ip_address" :row="row" />
        </div>
      </div>
    `,
  }

  beforeEach(() => {
    ipGeoMocks.getEntry.mockReset()
    ipGeoMocks.fetchOne.mockReset()
    ipGeoMocks.fetchBatch.mockReset()
    ipGeoMocks.getEntry.mockReturnValue({ status: 'idle' })
  })

  it('does not render the batch toolbar when the ip_address column is not visible', () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [{ request_id: 'r1', ip_address: '8.8.8.8' }],
        loading: false,
        columns: [],
      },
      global: { stubs: { DataTable: DataTableStubWithIp, EmptyState: true, Teleport: true } },
    })
    expect(wrapper.text()).not.toContain('usage.ipGeo.batchFetch')
  })

  it('renders the batch toolbar with a pending count when the ip_address column is visible', () => {
    const wrapper = mount(UsageTable, {
      props: {
        data: [
          { request_id: 'r1', ip_address: '8.8.8.8' },
          { request_id: 'r2', ip_address: '8.8.8.8' },
          { request_id: 'r3', ip_address: '1.1.1.1' },
        ],
        loading: false,
        columns: [{ key: 'ip_address', label: 'IP' }],
      },
      global: { stubs: { DataTable: DataTableStubWithIp, EmptyState: true, Teleport: true } },
    })
    expect(wrapper.text()).toContain('usage.ipGeo.pending')
    const button = wrapper.find('button')
    expect(button.exists()).toBe(true)
    expect((button.element as HTMLButtonElement).disabled).toBe(false)
  })

  it('fetches deduplicated IPs from the current page when the batch button is clicked', async () => {
    ipGeoMocks.fetchBatch.mockResolvedValue(true)
    const wrapper = mount(UsageTable, {
      props: {
        data: [
          { request_id: 'r1', ip_address: '8.8.8.8' },
          { request_id: 'r2', ip_address: '8.8.8.8' },
          { request_id: 'r3', ip_address: '1.1.1.1' },
        ],
        loading: false,
        columns: [{ key: 'ip_address', label: 'IP' }],
      },
      global: { stubs: { DataTable: DataTableStubWithIp, EmptyState: true, Teleport: true } },
    })
    await wrapper.find('button').trigger('click')
    expect(ipGeoMocks.fetchBatch).toHaveBeenCalledWith(['8.8.8.8', '1.1.1.1'])
    expect(wrapper.emitted('ipGeoBatchFailed')).toBeUndefined()
  })

  it('emits ipGeoBatchFailed when the batch request reports a network-level failure', async () => {
    ipGeoMocks.fetchBatch.mockResolvedValue(false)
    const wrapper = mount(UsageTable, {
      props: {
        data: [{ request_id: 'r1', ip_address: '8.8.8.8' }],
        loading: false,
        columns: [{ key: 'ip_address', label: 'IP' }],
      },
      global: { stubs: { DataTable: DataTableStubWithIp, EmptyState: true, Teleport: true } },
    })
    await wrapper.find('button').trigger('click')
    expect(wrapper.emitted('ipGeoBatchFailed')).toHaveLength(1)
  })

  it('renders IpGeoCell content for ip_address cells', () => {
    ipGeoMocks.getEntry.mockReturnValue({ status: 'success', label: 'CN · Guangdong · Shenzhen', detail: {} })
    const wrapper = mount(UsageTable, {
      props: {
        data: [{ request_id: 'r1', ip_address: '121.35.47.43' }],
        loading: false,
        columns: [{ key: 'ip_address', label: 'IP' }],
      },
      global: { stubs: { DataTable: DataTableStubWithIp, EmptyState: true, Teleport: true } },
    })
    expect(wrapper.text()).toContain('121.35.47.43')
    expect(wrapper.text()).toContain('CN · Guangdong · Shenzhen')
  })
})

// A DataTable stub that also renders cell-user, so the deleted badge can be asserted.
const DataTableStubWithUser = {
  props: ['data'],
  template: `
    <div>
      <div v-for="row in data" :key="row.request_id">
        <slot name="cell-user" :row="row" />
        <slot name="cell-model" :row="row" :value="row.model" />
        <slot name="cell-billing_mode" :row="row" />
        <slot name="cell-tokens" :row="row" />
        <slot name="cell-cost" :row="row" />
      </div>
    </div>
  `,
}

describe('admin UsageTable deleted-user badge', () => {
  it('renders deleted badge for a soft-deleted user row', () => {
    const row = {
      request_id: 'req-deleted-user-1',
      model: 'claude-3',
      user_id: 2,
      user: { id: 2, email: 'd@test.com', deleted_at: '2026-05-28T00:00:00Z' },
      actual_cost: 0,
      total_cost: 0,
      input_cost: 0,
      output_cost: 0,
      rate_multiplier: 1,
      input_tokens: 1,
      output_tokens: 1,
    }

    const wrapper = mount(UsageTable, {
      props: {
        data: [row],
        loading: false,
        columns: [{ key: 'user', label: 'User' }],
      },
      global: {
        stubs: {
          DataTable: DataTableStubWithUser,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    expect(wrapper.text()).toContain('Deleted')
    expect(wrapper.text()).toContain('d@test.com')
  })

  it('does NOT render deleted badge for an active user row', () => {
    const row = {
      request_id: 'req-active-user-1',
      model: 'claude-3',
      user_id: 3,
      user: { id: 3, email: 'active@test.com', deleted_at: null },
      actual_cost: 0,
      total_cost: 0,
      input_cost: 0,
      output_cost: 0,
      rate_multiplier: 1,
      input_tokens: 1,
      output_tokens: 1,
    }

    const wrapper = mount(UsageTable, {
      props: {
        data: [row],
        loading: false,
        columns: [{ key: 'user', label: 'User' }],
      },
      global: {
        stubs: {
          DataTable: DataTableStubWithUser,
          EmptyState: true,
          Icon: true,
          Teleport: true,
        },
      },
    })

    expect(wrapper.text()).not.toContain('Deleted')
    expect(wrapper.text()).toContain('active@test.com')
  })
})
