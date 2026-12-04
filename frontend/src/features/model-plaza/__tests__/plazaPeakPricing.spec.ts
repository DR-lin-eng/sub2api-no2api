import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import ModelPlazaContent from '../presentation/widgets/ModelPlazaContent.vue'
import PlazaModelPricingTable from '../presentation/widgets/PlazaModelPricingTable.vue'
import {
  buildModelCatalog,
  getTimePricingMultiplierAt,
  groupHasAnyPeakActiveNow,
  groupHasAnyPeakPricing,
  resolvePeakOffPeakSchedule
} from '../presentation/utils/plazaPricing'
import type {
  ModelPlazaGroup,
  ModelPlazaResponse,
  PlazaModel
} from '../data/datasources/modelPlazaDatasource'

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

function makeTokenModel(name: string, platform: string, input: number, output: number, extra: Partial<PlazaModel> = {}): PlazaModel {
  return {
    name,
    platform,
    pricing: {
      billing_mode: 'token',
      input_price: input,
      output_price: output,
      cache_write_price: null,
      cache_read_price: input * 0.1,
      image_input_price: null,
      image_output_price: null,
      per_request_price: null,
      intervals: []
    },
    official_pricing: {
      input_price: input,
      output_price: output,
      cache_write_price: null,
      cache_read_price: input * 0.1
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

describe('plazaPeakPricing & UI peak/off-peak display', () => {
  it('evaluates time_pricing periods with IANA timezone, weekdays_only, and midnight end', () => {
    const deepseekTP = {
      timezone: 'Asia/Shanghai',
      weekdays_only: true,
      periods: [
        { start_time: '09:00', end_time: '12:00', multiplier: 2 },
        { start_time: '14:00', end_time: '18:00', multiplier: 2 }
      ]
    }
    // Wednesday 2026-12-02 02:30 UTC == 10:30 Asia/Shanghai (weekday peak)
    expect(getTimePricingMultiplierAt(deepseekTP, new Date('2026-12-02T02:30:00Z'))).toBe(2)
    // Wednesday 2026-12-02 05:00 UTC == 13:00 Asia/Shanghai (weekday off-peak)
    expect(getTimePricingMultiplierAt(deepseekTP, new Date('2026-12-02T05:00:00Z'))).toBe(1)
    // Saturday 2026-12-05 02:30 UTC == 10:30 Asia/Shanghai (weekend -> off-peak)
    expect(getTimePricingMultiplierAt(deepseekTP, new Date('2026-12-05T02:30:00Z'))).toBe(1)

    // Off-peak discount schedule with end_time = 00:00 (24:00)
    const nightDiscount = {
      timezone: 'Asia/Shanghai',
      weekdays_only: false,
      periods: [{ start_time: '22:00', end_time: '00:00', multiplier: 0.5 }]
    }
    // 15:30 UTC == 23:30 Asia/Shanghai -> 0.5x discount
    expect(getTimePricingMultiplierAt(nightDiscount, new Date('2026-12-02T15:30:00Z'))).toBe(0.5)
  })

  it('computes valley and peak display prices for both group peak_rate and model time_pricing', () => {
    const dsModel = makeTokenModel('deepseek-v4-flash', 'deepseek', 1.5e-7, 6e-7)
    dsModel.pricing!.time_pricing = {
      timezone: 'Asia/Shanghai',
      weekdays_only: true,
      periods: [
        { start_time: '09:00', end_time: '12:00', multiplier: 2 },
        { start_time: '14:00', end_time: '18:00', multiplier: 2 }
      ]
    }
    const dsGroup = makeGroup(1, 'DeepSeek-Official', 'deepseek', 1, [dsModel])
    const subGroup = makeGroup(
      2,
      'Claude-Sub-Peak',
      'anthropic',
      0.5,
      [makeTokenModel('claude-sonnet-4-6', 'anthropic', 3e-6, 1.5e-5)],
      {
        subscription_type: 'subscription',
        peak_rate_enabled: true,
        peak_start: '14:00',
        peak_end: '18:00',
        peak_rate_multiplier: 2
      }
    )

    expect(groupHasAnyPeakPricing(dsGroup)).toBe(true)
    expect(groupHasAnyPeakPricing(subGroup)).toBe(true)

    // Off-peak moment: 2026-12-02 05:00 UTC == 13:00 Asia/Shanghai
    const offPeakNow = new Date('2026-12-02T05:00:00Z')
    const catalog = buildModelCatalog([dsGroup, subGroup], null, {
      realtimePeak: false,
      serverUtcOffset: '+08:00',
      now: offPeakNow,
      weekdaysOnlyLabel: '仅工作日'
    })

    const dsEntry = catalog.find((e) => e.key === 'deepseek-v4-flash')!
    expect(dsEntry.hasPeakOffPeak).toBe(true)
    expect(dsEntry.bestOffer.offPeakRate).toBe(1)
    expect(dsEntry.bestOffer.peakRate).toBe(2)
    expect(dsEntry.bestOffer.offPeakDisplayPrice).toBe('$0.15 / $0.60')
    expect(dsEntry.bestOffer.peakDisplayPrice).toBe('$0.30 / $1.20')
    expect(dsEntry.bestOffer.peakSchedule.summaryText).toContain('09:00-12:00 ×2')
    expect(dsEntry.bestOffer.peakSchedule.summaryText).toContain('仅工作日')

    const claudeEntry = catalog.find((e) => e.key === 'claude-sonnet-4-6')!
    expect(claudeEntry.hasPeakOffPeak).toBe(true)
    expect(claudeEntry.bestOffer.offPeakRate).toBe(0.5)
    expect(claudeEntry.bestOffer.peakRate).toBe(1)
    expect(claudeEntry.bestOffer.offPeakDisplayPrice).toBe('$1.50 / $7.50')
    expect(claudeEntry.bestOffer.peakDisplayPrice).toBe('$3.00 / $15.00')
    expect(claudeEntry.bestOffer.peakSchedule.summaryText).toContain('14:00-18:00 ×2')

    // Peak moment with realtimePeak=true applies time_pricing multiplier directly
    const peakNow = new Date('2026-12-02T02:30:00Z') // 10:30 Asia/Shanghai
    const liveCatalog = buildModelCatalog([dsGroup], null, {
      realtimePeak: true,
      serverUtcOffset: '+08:00',
      now: peakNow
    })
    expect(liveCatalog[0].hasPeakActive).toBe(true)
    expect(liveCatalog[0].bestOffer.effectiveRate).toBe(2)
    expect(liveCatalog[0].bestOffer.displayPrice).toBe('$0.30 / $1.20')
  })

  it('renders valley/peak summary, schedule, and dual prices in Model Catalog and Group Workbench', async () => {
    setActivePinia(createPinia())
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/model-plaza', component: { template: '<div />' } }]
    })
    await router.push('/model-plaza')
    await router.isReady()

    const dsModel = makeTokenModel('deepseek-v4-flash', 'deepseek', 1.5e-7, 6e-7)
    dsModel.pricing!.time_pricing = {
      timezone: 'Asia/Shanghai',
      weekdays_only: true,
      periods: [
        { start_time: '09:00', end_time: '12:00', multiplier: 2 },
        { start_time: '14:00', end_time: '18:00', multiplier: 2 }
      ]
    }
    const response: ModelPlazaResponse = {
      description: '',
      groups: [makeGroup(11, 'DeepSeek-Pool', 'deepseek', 1, [dsModel])]
    }

    const wrapper = mount(ModelPlazaContent, {
      props: { response, loading: false, error: false },
      global: { plugins: [router] }
    })

    // Command bar peak toggle appears even when only model time_pricing is configured
    expect(wrapper.find('[data-testid="plaza-peak-toggle"]').exists()).toBe(true)
    // Summary row shows valley & peak prices right away
    const summaryPrice = wrapper.get('[data-testid="plaza-catalog-valley-peak-summary"]')
    expect(summaryPrice.text()).toContain('$0.15 / $0.60')
    expect(summaryPrice.text()).toContain('$0.30 / $1.20')

    // Expand offers -> shows schedule, valley/peak rate, and valley/peak prices
    await wrapper.get('[data-testid="plaza-catalog-expand-deepseek-v4-flash"]').trigger('click')
    expect(wrapper.get('[data-testid="plaza-offer-peak-schedule"]').text()).toContain('09:00-12:00 ×2')
    expect(wrapper.get('[data-testid="plaza-offer-valley-peak-rate"]').text()).toContain('"valley":1,"peak":2')
    const offerPriceText = wrapper.get('[data-testid="plaza-offer-valley-peak-price"]').text()
    expect(offerPriceText).toContain('$0.15 / $0.60')
    expect(offerPriceText).toContain('$0.30 / $1.20')

    // Group workbench pricing table shows dual valley/peak prices for group peak_rate too
    const tableWrapper = mount(PlazaModelPricingTable, {
      props: {
        models: [makeTokenModel('claude-sonnet-4-6', 'anthropic', 3e-6, 1.5e-5)],
        platform: 'anthropic',
        rateMultiplier: 0.5,
        peakRateEnabled: true,
        peakStart: '14:00',
        peakEnd: '18:00',
        peakRateMultiplier: 2,
        serverUtcOffset: '+08:00'
      }
    })
    const peakOffPeakCell = tableWrapper.get('[data-testid="plaza-peak-offpeak-price"]')
    expect(peakOffPeakCell.text()).toContain('$1.50')
    expect(peakOffPeakCell.text()).toContain('$3.00')
    expect(tableWrapper.text()).toContain('$7.50')
    expect(tableWrapper.text()).toContain('$15.00')

    // Schedule helper sanity check for off-peak discount
    const discountModel = makeTokenModel('nightly-model', 'openai', 2e-6, 8e-6)
    discountModel.pricing!.time_pricing = {
      timezone: 'Asia/Shanghai',
      periods: [{ start_time: '00:00', end_time: '08:00', multiplier: 0.5 }]
    }
    const schedule = resolvePeakOffPeakSchedule(
      { peak_rate_enabled: false, peak_start: '', peak_end: '', peak_rate_multiplier: 1 },
      discountModel,
      { now: new Date('2026-12-02T18:00:00Z') } // 02:00 Asia/Shanghai
    )
    expect(schedule.hasPeakOffPeak).toBe(true)
    expect(schedule.offPeakFactor).toBe(0.5)
    expect(schedule.peakFactor).toBe(1)
    expect(schedule.isOffPeakDiscountNow).toBe(true)
    // Night discount (< 1x) must NOT be misclassified as peak active (> 1x)
    const discountGroup = makeGroup(99, 'Night-Discount', 'openai', 1, [discountModel])
    expect(groupHasAnyPeakActiveNow(discountGroup, { now: new Date('2026-12-02T18:00:00Z') })).toBe(false)
  })
})
