import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import { createPinia, setActivePinia } from 'pinia'
import ModelPlazaContent from '../presentation/widgets/ModelPlazaContent.vue'
import {
  hydrateModelPlazaResponse,
  type ModelPlazaGroup,
  type ModelPlazaResponse,
  type PlazaHealthSnapshot,
  type PlazaModel
} from '../data/datasources/modelPlazaDatasource'
import {
  buildModelCatalog,
  matchesPlazaMode,
  isPeakRateActiveNow
} from '../presentation/utils/plazaPricing'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) =>
        params ? `${key}:${JSON.stringify(params)}` : key
    })
  }
})

vi.mock('@/common/composables/useClipboard', () => ({
  useClipboard: () => ({ copyToClipboard: vi.fn().mockResolvedValue(true) })
}))

function makeModel(name: string, platform: string, input = 3e-6, output = 1.5e-5, extra: Partial<PlazaModel> = {}): PlazaModel {
  return {
    name,
    platform,
    pricing: {
      billing_mode: 'token',
      input_price: input,
      output_price: output,
      cache_write_price: 3.75e-6,
      cache_write_1h_price: 6e-6,
      cache_read_price: 3e-7,
      image_input_price: null,
      image_output_price: null,
      per_request_price: null,
      intervals: []
    },
    official_pricing: {
      input_price: input,
      output_price: output,
      cache_write_price: 3.75e-6,
      cache_write_1h_price: 6e-6,
      cache_read_price: 3e-7
    },
    ...extra
  }
}

function makeGroup(id: number, name: string, platform: string, rate: number, models: PlazaModel[], extra: Partial<ModelPlazaGroup> = {}): ModelPlazaGroup {
  return {
    id,
    name,
    description: `${name} desc`,
    platform,
    subscription_type: 'standard',
    rate_multiplier: rate,
    peak_rate_enabled: false,
    peak_start: '',
    peak_end: '',
    peak_rate_multiplier: 1,
    is_exclusive: false,
    image_rate_independent: false,
    image_rate_multiplier: 1,
    video_rate_independent: false,
    video_rate_multiplier: 1,
    models,
    ...extra
  }
}

describe('plazaPricing & compact hydration', () => {
  it('keeps video capabilities per offer without changing token or request prices', () => {
    const token = makeModel('clip', 'multimodal', 0, 70e-6, { supports_video: true, currency: 'CNY' })
    const request = makeModel('film', 'multimodal', 0, 0, {
      supports_video: true,
      pricing: { ...token.pricing!, billing_mode: 'per_request', per_request_price: 4 }
    })
    const seconds = makeModel('legacy', 'multimodal', 0, 0, {
      pricing: { ...token.pricing!, billing_mode: 'video', per_request_price: 0.4 }
    })
    const other = makeModel('clip', 'openai')
    const group = makeGroup(7, 'Studio', 'multimodal', 2, [token, request, seconds], {
      video_rate_independent: true, video_rate_multiplier: 0.5, user_rate_multiplier: 0.1,
      peak_rate_enabled: true, peak_rate_multiplier: 3, peak_start: '00:00', peak_end: '23:59'
    })
    const entries = buildModelCatalog([makeGroup(8, 'Other', 'openai', 1, [other]), group], null, {
      realtimePeak: true, serverUtcOffset: '+00:00', now: new Date('2026-12-28T12:00:00Z')
    })
    const mixed = entries.find(e => e.key === 'clip')!
    expect(mixed.vendor).toBe('media')
    expect(mixed.supportsVideo).toBe(true)
    const offer = mixed.offers.find(o => o.group.id === 7)!
    expect(offer.displayPrice).toBe('¥0.00 / ¥35.00')
    expect(offer.hasPeakOffPeak).toBe(false)
    expect(offer.billingMode).toBe('token')
    expect(entries.find(e => e.key === 'film')!.bestOffer.displayPrice).toBe('$2.00 /req')
    expect(entries.find(e => e.key === 'legacy')!.bestOffer.displayPrice).toBe('$0.20 /s')
    expect([token, request, seconds, other].filter(m => matchesPlazaMode(m, 'video'))).toEqual([token, request, seconds])
    expect(matchesPlazaMode(token, 'token')).toBe(true)
    expect(matchesPlazaMode(request, 'per_request')).toBe(true)
    const unpriced = { ...token, pricing: null }
    expect(matchesPlazaMode(unpriced, 'video')).toBe(true)
    expect(matchesPlazaMode(unpriced, 'token')).toBe(false)
    expect(buildModelCatalog([{ ...group, models: [unpriced] }])[0].bestOffer.isLowest).toBe(false)
  })

  it('hydrates compact official_catalog into models O(1)', () => {
    const raw: ModelPlazaResponse = {
      description: 'hello',
      official_catalog: {
        'claude-sonnet-4-6': {
          input_price: 3e-6,
          output_price: 1.5e-5,
          cache_write_price: 3.75e-6,
          cache_read_price: 3e-7
        }
      },
      groups: [
        makeGroup(1, 'g1', 'anthropic', 0.5, [
          {
            name: 'Claude-Sonnet-4-6',
            platform: 'anthropic',
            pricing: makeModel('claude-sonnet-4-6', 'anthropic').pricing,
            official_pricing: undefined as unknown as null
          }
        ])
      ]
    }
    const hydrated = hydrateModelPlazaResponse(raw)
    expect(hydrated.groups[0].models[0].official_pricing?.input_price).toBe(3e-6)
  })

  it('compares only like units when a video alias has multiple prices', () => {
    const token = makeModel('clip', 'multimodal', 0, 7e-6, { supports_video: true })
    const seconds = makeModel('clip', 'multimodal', 0, 0, {
      pricing: { ...token.pricing!, billing_mode: 'video', per_request_price: 0.4 }
    })
    const [entry] = buildModelCatalog([
      makeGroup(1, 'Token', 'multimodal', 1, [token]),
      makeGroup(2, 'Per second', 'multimodal', 1, [seconds]),
      makeGroup(3, 'Per second lower', 'multimodal', 0.5, [seconds])
    ])
    expect(entry.offers.filter(o => o.isLowest).map(o => o.group.id)).toEqual([1, 3])
    expect(entry.billingMode).toBe(entry.bestOffer.billingMode)
  })

  it('deduplicates same-name models across 20 groups and ranks cheapest offer first', () => {
    const groups: ModelPlazaGroup[] = []
    for (let i = 1; i <= 20; i++) {
      groups.push(
        makeGroup(i, `Claude-Group-${i}`, 'anthropic', Number((0.3 + i * 0.1).toFixed(2)), [
          makeModel('claude-sonnet-4-6', 'anthropic'),
          makeModel('claude-opus-4-6', 'anthropic', 1.5e-5, 7.5e-5)
        ])
      )
    }

    const catalog = buildModelCatalog(groups)
    expect(catalog).toHaveLength(2)
    const sonnet = catalog.find((c) => c.key === 'claude-sonnet-4-6')!
    expect(sonnet.groupCount).toBe(20)
    expect(sonnet.minRate).toBe(0.4)
    expect(sonnet.bestOffer.group.id).toBe(1)
    expect(sonnet.bestOffer.isLowest).toBe(true)
    expect(sonnet.bestOffer.displayPrice).toBe('$1.20 / $6.00')
  })

  it('handles CNY/USD mixed offers, user custom rates, and independent media rates', () => {
    const groups: ModelPlazaGroup[] = [
      makeGroup(
        1,
        'DeepSeek-CNY',
        'deepseek',
        1,
        [
          makeModel('deepseek-r1', 'deepseek', 2e-6, 8e-6, { currency: 'CNY' }),
          makeModel('gpt-image-2', 'openai', 0, 0, {
            pricing: {
              billing_mode: 'image',
              input_price: null,
              output_price: null,
              cache_write_price: null,
              cache_read_price: null,
              image_input_price: null,
              image_output_price: null,
              per_request_price: 0.04,
              intervals: []
            },
            official_pricing: null
          })
        ],
        { user_rate_multiplier: 0.5, image_rate_independent: true, image_rate_multiplier: 1 }
      ),
      makeGroup(2, 'DeepSeek-USD', 'deepseek', 0.8, [
        makeModel('deepseek-r1', 'deepseek', 1e-6, 4e-6)
      ])
    ]

    const catalog = buildModelCatalog(groups)
    const r1 = catalog.find((c) => c.key === 'deepseek-r1')!
    expect(r1.hasCNY).toBe(true)
    expect(r1.hasUSD).toBe(true)
    const cnyOffer = r1.offers.find((o) => o.currency === 'CNY')!
    expect(cnyOffer.hasCustomRate).toBe(true)
    expect(cnyOffer.effectiveRate).toBe(0.5)
    expect(cnyOffer.displayPrice).toBe('¥1.00 / ¥4.00')
    expect(cnyOffer.isLowest).toBe(true)

    const img = catalog.find((c) => c.key === 'gpt-image-2')!
    expect(img.bestOffer.isIndependentRate).toBe(true)
    expect(img.bestOffer.effectiveRate).toBe(1)
    expect(img.bestOffer.displayPrice).toContain('$0.04')
  })

  it('evaluates peak rate window against server UTC offset', () => {
    const group = makeGroup(1, 'PeakGroup', 'anthropic', 0.5, [makeModel('claude-sonnet-4-6', 'anthropic')], {
      peak_rate_enabled: true,
      peak_start: '14:00',
      peak_end: '18:00',
      peak_rate_multiplier: 2
    })
    // 07:30 UTC == 15:30 UTC+08:00 (inside 14:00-18:00)
    const inside = new Date('2026-12-02T07:30:00Z')
    // 04:00 UTC == 12:00 UTC+08:00 (outside 14:00-18:00)
    const outside = new Date('2026-12-02T04:00:00Z')

    expect(isPeakRateActiveNow(group, '+08:00', inside)).toBe(true)
    expect(isPeakRateActiveNow(group, '+08:00', outside)).toBe(false)

    const liveCatalog = buildModelCatalog([group], null, {
      realtimePeak: true,
      serverUtcOffset: '+08:00',
      now: inside
    })
    expect(liveCatalog[0].bestOffer.effectiveRate).toBe(1)
    expect(liveCatalog[0].bestOffer.displayPrice).toBe('$3.00 / $15.00')

    const baseCatalog = buildModelCatalog([group], null, {
      realtimePeak: false,
      serverUtcOffset: '+08:00',
      now: inside
    })
    expect(baseCatalog[0].bestOffer.effectiveRate).toBe(0.5)
    expect(baseCatalog[0].bestOffer.displayPrice).toBe('$1.50 / $7.50')
  })
})

describe('ModelPlazaContent dual workbench & URL sync', () => {
  async function mountPlaza(initialUrl = '/model-plaza', health: PlazaHealthSnapshot | null = null) {
    setActivePinia(createPinia())
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/model-plaza', component: { template: '<div />' } },
        { path: '/keys', component: { template: '<div />' } },
        { path: '/login', component: { template: '<div />' } }
      ]
    })
    await router.push(initialUrl)
    await router.isReady()

    const response: ModelPlazaResponse = {
      description: 'Welcome **Plaza** <script>alert(1)</script>',
      model_capabilities: {
        'claude-sonnet-4-6': {
          supports_prompt_caching: true,
          long_context_threshold: 200000,
          supports_reasoning: true,
          supports_vision: true
        }
      },
      groups: [
        makeGroup(10, 'Claude-Eco', 'anthropic', 0.5, [
          makeModel('claude-sonnet-4-6', 'anthropic'),
          makeModel('claude-haiku-4-5', 'anthropic', 8e-7, 4e-6)
        ]),
        makeGroup(20, 'Claude-Pro', 'anthropic', 0.8, [
          makeModel('claude-sonnet-4-6', 'anthropic')
        ]),
        makeGroup(30, 'OpenAI-Codex', 'openai', 0.6, [
          makeModel('gpt-5.2', 'openai', 1.25e-6, 1e-5)
        ])
      ]
    }

    const wrapper = mount(ModelPlazaContent, {
      props: { response, health, loading: false, error: false },
      global: { plugins: [router] }
    })
    await flushPromises()
    return { wrapper, router }
  }

  it('shows exclusive video aliases in the media tab and both workbench filters', async () => {
    const { wrapper } = await mountPlaza('/model-plaza?exclusive=1&mode=video&vendor=media&rate=lte05')
    const movie = makeModel('movie', 'multimodal', 0, 70e-6, { supports_video: true, currency: 'CNY' })
    const poster = makeModel('poster', 'multimodal')
    const group = makeGroup(7, 'VIP studio', 'multimodal', 1.2, [movie, poster], {
      is_exclusive: true, video_rate_independent: true, video_rate_multiplier: 0.5
    })
    await wrapper.setProps({ response: { description: '', groups: [group] } })
    const row = wrapper.get('[data-testid="plaza-catalog-row"]')
    expect(row.text()).toContain('movie')
    expect(row.text()).toContain('modelPlaza.modes.video')
    expect(row.text()).toContain('¥35.00')
    expect(wrapper.text()).not.toContain('poster')
    await wrapper.get('[data-testid="plaza-catalog-expand-movie"]').trigger('click')
    await wrapper.get('[data-testid="plaza-offer-create-key"]').trigger('click')
    expect(document.body.querySelector('pre code')?.textContent).toContain('/v1/videos/generations')
    expect(document.body.querySelector('pre code')?.textContent).toContain('"model": "movie"')
    wrapper.unmount()

    const { wrapper: workbench } = await mountPlaza('/model-plaza?view=groups&group=7')
    await workbench.setProps({ response: { description: '', groups: [group] } })
    await flushPromises()
    const pane = workbench.get('[data-testid="plaza-group-detail-pane"]')
    expect(pane.text()).toContain('poster')
    await pane.findAll('button').find(btn => btn.text() === 'modelPlaza.modes.video')!.trigger('click')
    expect(pane.text()).not.toContain('poster')
    expect(pane.text()).toContain('movie')
    expect(pane.text()).toContain('¥35.00')
    expect(pane.text()).toContain('0.5x')
    expect(pane.text()).not.toContain('modelPlaza.table.perVideo')
    workbench.unmount()
  })

  it('defaults to deduplicated model catalog, expands offers, and sanitizes markdown description', async () => {
    const { wrapper } = await mountPlaza()

    // Sanitized description keeps bold text and strips script tags
    expect(wrapper.find('.plaza-description').html()).toContain('<strong>Plaza</strong>')
    expect(wrapper.find('.plaza-description').html()).not.toContain('<script>')

    // 3 groups containing 4 total rows collapse to 3 unique models in Model Catalog
    expect(wrapper.find('[data-testid="plaza-model-catalog-view"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid="plaza-catalog-row"]')).toHaveLength(3)

    // Expand claude-sonnet-4-6 -> shows 2 competing groups sorted by paid price asc
    await wrapper.get('[data-testid="plaza-catalog-expand-claude-sonnet-4-6"]').trigger('click')
    const offers = wrapper.findAll('[data-testid="plaza-catalog-offer-row"]')
    expect(offers).toHaveLength(2)
    expect(offers[0].text()).toContain('Claude-Eco')
    expect(offers[0].text()).toContain('0.5x')
    expect(offers[1].text()).toContain('Claude-Pro')
  })

  it('switches to Master-Detail group workbench, mounts only 1 group, and syncs URL query', async () => {
    const { wrapper, router } = await mountPlaza('/model-plaza?embedded=1')

    await wrapper.get('[data-testid="plaza-view-groups"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="plaza-master-detail-view"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid="plaza-group-detail-pane"]')).toHaveLength(1)
    expect(router.currentRoute.value.query.view).toBe('groups')
    expect(router.currentRoute.value.query.embedded).toBe('1')

    // Click OpenAI-Codex (id 30) in sidebar -> detail pane switches and URL updates
    await wrapper.get('[data-testid="plaza-sidebar-group-30"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="plaza-group-detail-pane"]').text()).toContain('OpenAI-Codex')
    expect(wrapper.get('[data-testid="plaza-group-detail-pane"]').text()).toContain('gpt-5.2')
    expect(router.currentRoute.value.query.group).toBe('30')
  })

  it('restores state from deep-link URL query parameters', async () => {
    const { wrapper } = await mountPlaza('/model-plaza?view=groups&group=30&q=gpt-5')
    expect(wrapper.find('[data-testid="plaza-master-detail-view"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="plaza-group-detail-pane"]').text()).toContain('OpenAI-Codex')
    expect((wrapper.get('[data-testid="plaza-search-input"]').element as HTMLInputElement).value).toBe('gpt-5')
  })

  it('gracefully hides health controls and still renders pricing when health snapshot is null', async () => {
    const { wrapper } = await mountPlaza('/model-plaza', null)
    expect(wrapper.find('[data-testid="plaza-healthy-only-toggle"]').exists()).toBe(false)
    expect(wrapper.findAll('[data-testid="plaza-health-badge"]')).toHaveLength(0)
    expect(wrapper.findAll('[data-testid="plaza-catalog-row"]')).toHaveLength(3)
  })

  it('renders passive health badges, filters healthy-only, sorts by TTFT, and switches healthy alternatives in drawer', async () => {
    const healthSnapshot: PlazaHealthSnapshot = {
      updated_at: '2026-12-04T12:00:00Z',
      groups: {
        '10': {
          status: 'unhealthy',
          success_rate: 60.0,
          p50_ttft_ms: 4200,
          sample_count: 10,
          window_used: '15m',
          degraded_models: 0,
          unhealthy_models: 1,
          buckets_6h: 'gggggggggrrr',
          models: {
            'claude-sonnet-4-6': {
              status: 'unhealthy',
              success_rate: 60.0,
              p50_ttft_ms: 4200,
              p95_ttft_ms: 9100,
              avg_tps: 32,
              avg_duration_ms: null,
              sample_count: 10,
              window_used: '15m',
              buckets_6h: 'gggggggggrrr'
            },
            'claude-haiku-4-5': {
              status: 'degraded',
              success_rate: 88.0,
              p50_ttft_ms: 2100,
              p95_ttft_ms: 4800,
              avg_tps: 55,
              avg_duration_ms: null,
              sample_count: 25,
              window_used: '15m',
              buckets_6h: 'gggggggggwww'
            }
          }
        },
        '20': {
          status: 'healthy',
          success_rate: 99.6,
          p50_ttft_ms: 950,
          sample_count: 120,
          window_used: '15m',
          degraded_models: 0,
          unhealthy_models: 0,
          buckets_6h: 'gggggggggggg',
          models: {
            'claude-sonnet-4-6': {
              status: 'healthy',
              success_rate: 99.6,
              p50_ttft_ms: 950,
              p95_ttft_ms: 1900,
              avg_tps: 88,
              avg_duration_ms: null,
              sample_count: 120,
              window_used: '15m',
              buckets_6h: 'gggggggggggg'
            }
          }
        },
        '30': {
          status: 'healthy',
          success_rate: 99.2,
          p50_ttft_ms: 680,
          sample_count: 80,
          window_used: '15m',
          degraded_models: 0,
          unhealthy_models: 0,
          buckets_6h: 'gggggggggggg',
          models: {
            'gpt-5.2': {
              status: 'healthy',
              success_rate: 99.2,
              p50_ttft_ms: 680,
              p95_ttft_ms: 1400,
              avg_tps: 112,
              avg_duration_ms: null,
              sample_count: 80,
              window_used: '15m',
              buckets_6h: 'gggggggggggg'
            }
          }
        }
      }
    }

    const { wrapper, router } = await mountPlaza('/model-plaza', healthSnapshot)
    expect(wrapper.find('[data-testid="plaza-healthy-only-toggle"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid="plaza-health-badge"]').length).toBeGreaterThan(0)

    // Sort by TTFT asc -> gpt-5.2 (680ms) must come first, then claude-sonnet-4-6 (950ms), then claude-haiku-4-5 (2100ms)
    await wrapper.get('[data-testid="plaza-catalog-sort"]').setValue('ttft_asc')
    await flushPromises()
    const sortedRows = wrapper.findAll('[data-testid="plaza-catalog-row"]')
    expect(sortedRows[0].text()).toContain('gpt-5.2')
    expect(sortedRows[1].text()).toContain('claude-sonnet-4-6')

    // Expand claude-sonnet-4-6 -> open quick connect on unhealthy Claude-Eco -> shows healthy alternative Claude-Pro
    await wrapper.get('[data-testid="plaza-catalog-expand-claude-sonnet-4-6"]').trigger('click')
    await flushPromises()
    const createKeyBtns = wrapper.findAll('[data-testid="plaza-offer-create-key"]')
    await createKeyBtns[0].trigger('click')
    await flushPromises()

    const alertEl = document.body.querySelector('[data-testid="plaza-quick-connect-health-alert"]')
    expect(alertEl).not.toBeNull()
    expect(alertEl?.textContent).toContain('Claude-Pro')

    // Click switch alternative -> switches drawer to Claude-Pro and clears alert
    const switchBtn = document.body.querySelector('[data-testid="plaza-quick-connect-switch-alt"]') as HTMLButtonElement | null
    expect(switchBtn).not.toBeNull()
    switchBtn?.click()
    await flushPromises()
    expect(document.body.querySelector('[data-testid="plaza-quick-connect-health-alert"]')).toBeNull()

    // Toggle healthy-only -> claude-haiku-4-5 (degraded) disappears, only 2 healthy models remain
    await wrapper.get('[data-testid="plaza-healthy-only-toggle"]').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[data-testid="plaza-catalog-row"]')).toHaveLength(2)
    expect(router.currentRoute.value.query.healthy).toBe('1')
  })
})
