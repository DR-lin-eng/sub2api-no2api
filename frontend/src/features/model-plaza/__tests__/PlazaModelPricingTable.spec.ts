import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import PlazaModelPricingTable from '../presentation/widgets/PlazaModelPricingTable.vue'
import type { PlazaModel } from '../data/datasources/modelPlazaDatasource'

const { copyToClipboard } = vi.hoisted(() => ({ copyToClipboard: vi.fn() }))
vi.mock('@/common/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard }) }))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

function tokenModel(overrides: Partial<PlazaModel> = {}): PlazaModel {
  return {
    name: 'claude-sonnet',
    platform: 'anthropic',
    pricing: {
      billing_mode: 'token',
      input_price: 3e-6,
      output_price: 1.5e-5,
      cache_write_price: 3.75e-6,
      cache_read_price: 3e-7,
      image_input_price: null,
      image_output_price: null,
      per_request_price: null,
      intervals: []
    },
    official_pricing: {
      input_price: 3e-6,
      output_price: 1.5e-5,
      cache_write_price: 3.75e-6,
      cache_write_1h_price: 6e-6,
      cache_read_price: 3e-7
    },
    ...overrides
  }
}

function mountTable(
  models: PlazaModel[],
  rateMultiplier: number,
  userRateMultiplier?: number | null,
  extraProps?: { imageRateIndependent?: boolean; imageRateMultiplier?: number | null; videoRateIndependent?: boolean; videoRateMultiplier?: number | null }
) {
  return mount(PlazaModelPricingTable, {
    props: { models, rateMultiplier, userRateMultiplier: userRateMultiplier ?? null, ...extraProps }
  })
}

describe('PlazaModelPricingTable', () => {
  it('shows the yuan symbol for official RMB prices and dollars otherwise', () => {
    const cny = tokenModel({
      name: 'deepseek-flash',
      currency: 'CNY',
      pricing: { ...tokenModel().pricing!, input_price: 1e-6, output_price: 4e-6, cache_write_price: null, cache_read_price: 2e-8 },
      official_pricing: { input_price: 1e-6, output_price: 4e-6, cache_write_price: null, cache_read_price: 2e-8, currency: 'CNY' }
    })
    const wrapper = mountTable([cny, tokenModel()], 1)
    const rows = wrapper.findAll('tbody tr')
    expect(rows[1].text()).toContain('¥1.00')
    expect(rows[1].text()).toContain('¥4.00')
    expect(rows[1].text()).not.toContain('$')
    expect(rows[0].text()).toContain('$3.00')
  })

  it('copies the displayed model ID', async () => {
    const wrapper = mountTable([tokenModel({ name: 'example-model' })], 1)
    await wrapper.get('button[aria-label="modelPlaza.table.copyModelId"]').trigger('click')
    expect(copyToClipboard).toHaveBeenCalledWith('example-model')
  })

  it('倍率为 1 时展示渠道单价原值($/1M),价格保底 2 位小数', () => {
    const wrapper = mountTable([tokenModel()], 1)
    const text = wrapper.text()
    expect(text).toContain('$3.00')
    expect(text).toContain('$15.00')
    // 缓存写 / 读(超过 2 位小数原样保留)
    expect(text).toContain('$3.75')
    expect(text).toContain('$0.30')
    // 倍率列
    expect(text).toContain('1x')
  })

  it('倍率 ≠ 1 时价格列为折后实付价,官方价列保持原价', () => {
    const wrapper = mountTable([tokenModel()], 0.5)
    const text = wrapper.text()
    // 实付 = 3 × 0.5 / 15 × 0.5
    expect(text).toContain('$1.50')
    expect(text).toContain('$7.50')
    // 官方价原值仍在(官方列不乘倍率)
    expect(text).toContain('$3.00')
    expect(text).toContain('$15.00')
    expect(text).toContain('0.5x')
  })

  it('用户专属倍率覆盖分组倍率,并划线展示原倍率', () => {
    const wrapper = mountTable([tokenModel()], 1, 0.8)
    const text = wrapper.text()
    // 实付按 0.8:3 × 0.8 = 2.4
    expect(text).toContain('$2.40')
    expect(text).toContain('$12.00')
    // 倍率列:原倍率划线 + 专属倍率
    const struck = wrapper.find('td .line-through')
    expect(struck.exists()).toBe(true)
    expect(struck.text()).toBe('1x')
    expect(text).toContain('0.8x')
  })

  it('模型按官方输出价从高到低排序,无官方价的排最后', () => {
    const expensive = tokenModel({
      name: 'model-expensive',
      official_pricing: {
        input_price: 1e-5,
        output_price: 7.5e-5,
        cache_write_price: null,
        cache_write_1h_price: null,
        cache_read_price: null
      }
    })
    const cheap = tokenModel({
      name: 'model-cheap',
      official_pricing: {
        input_price: 1e-6,
        output_price: 5e-6,
        cache_write_price: null,
        cache_write_1h_price: null,
        cache_read_price: null
      }
    })
    const noOfficial = tokenModel({ name: 'model-no-official', official_pricing: null })

    const wrapper = mountTable([cheap, noOfficial, expensive], 1)
    const names = wrapper.findAll('tbody tr').map((tr) => tr.find('td').text())
    expect(names).toEqual(['model-expensive', 'model-cheap', 'model-no-official'])
  })

  it('官方输出价相同时按模型名降序', () => {
    const wrapper = mountTable([
      tokenModel({ name: 'gpt-5.5' }),
      tokenModel({ name: 'gpt-5.6-sol' })
    ], 1)
    const names = wrapper.findAll('tbody tr').map((tr) => tr.find('td').text())
    expect(names).toEqual(['gpt-5.6-sol', 'gpt-5.5'])
  })

  it('非 token 计费模型排在 token 模型之后', () => {
    const image = tokenModel({
      name: 'gpt-image-2',
      pricing: {
        billing_mode: 'image',
        input_price: null,
        output_price: null,
        cache_write_price: null,
        cache_read_price: null,
        image_input_price: null,
        image_output_price: null,
        per_request_price: 0.002,
        intervals: []
      }
    })
    const wrapper = mountTable([
      tokenModel({ name: 'gpt-5.6-terra' }),
      image,
      tokenModel({ name: 'gpt-5.6-luna' })
    ], 1)
    const names = wrapper.findAll('tbody tr').map((tr) => tr.find('td').text())
    expect(names[2]).toContain('gpt-image-2')
  })

  it('两级表头:实付区与官方区各拆输入/输出/缓存列', () => {
    const wrapper = mountTable([tokenModel()], 1)
    const text = wrapper.text()
    expect(text).toContain('modelPlaza.table.paidPrice')
    expect(text).toContain('modelPlaza.table.officialPrice')
    // token 行:模型 + 实付 3 列 + 官方 3 列 + 倍率
    expect(wrapper.findAll('tbody td')).toHaveLength(8)
  })

  it('官方价包含 1h 缓存写入价;official_pricing 为 null 时官方三列显示 -', () => {
    const withOfficial = mountTable([tokenModel()], 1)
    expect(withOfficial.text()).toContain('$6.00')
    expect(withOfficial.text()).toContain('(1h')

    const withoutOfficial = mountTable([tokenModel({ official_pricing: null })], 1)
    const cells = withoutOfficial.findAll('tbody td')
    // 官方 输入/输出/缓存 三列均为 -
    expect(cells[4].text().trim()).toBe('-')
    expect(cells[5].text().trim()).toBe('-')
    expect(cells[6].text().trim()).toBe('-')
  })

  it('per_request 模型按单次价 × 倍率展示,官方价列显示 -', () => {
    const model = tokenModel({
      name: 'search-tool',
      pricing: {
        billing_mode: 'per_request',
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
    const wrapper = mountTable([model], 0.5)
    const text = wrapper.text()
    // 0.04 × 0.5 = 0.02,scale=1
    expect(text).toContain('$0.02')
    expect(text).toContain('modelPlaza.table.perRequest')
    // 单位后缀跟在价格后(按次 → / 次)
    expect(text).toContain('modelPlaza.table.perUnitRequest')
  })

  it('token 模型阶梯定价内联进输入/输出列,按倍率折算', () => {
    const model = tokenModel({
      pricing: {
        billing_mode: 'token',
        input_price: 3e-6,
        output_price: 1.5e-5,
        cache_write_price: null,
        cache_read_price: null,
        image_input_price: null,
        image_output_price: null,
        per_request_price: null,
        intervals: [
          {
            min_tokens: 0,
            max_tokens: 200000,
            tier_label: '',
            input_price: 3e-6,
            output_price: 1.5e-5,
            cache_write_price: null,
            cache_read_price: null,
            per_request_price: null
          },
          {
            min_tokens: 200000,
            max_tokens: null,
            tier_label: '',
            input_price: 6e-6,
            output_price: 3e-5,
            cache_write_price: null,
            cache_read_price: null,
            per_request_price: null
          }
        ]
      }
    })
    const wrapper = mountTable([model], 0.5)
    const text = wrapper.text()
    // 区间标签按 token 数生成
    expect(text).toContain('≤200K')
    expect(text).toContain('>200K')
    // 折后:输入 1.5 / 3,输出 7.5 / 15
    expect(text).toContain('$1.50')
    expect(text).toContain('$7.50')
    expect(text).toContain('$15.00')
  })

  it('按图模型主行展示阶梯芯片,不把 image_output_price(每 token)当按次价', () => {
    const model = tokenModel({
      name: 'gpt-image-2',
      pricing: {
        billing_mode: 'image',
        input_price: null,
        output_price: null,
        cache_write_price: null,
        cache_read_price: null,
        image_input_price: null,
        // 每 token 图片输出价:不应被当作按次单价展示
        image_output_price: 3e-5,
        per_request_price: null,
        intervals: [
          {
            min_tokens: 0,
            max_tokens: null,
            tier_label: '1K',
            input_price: null,
            output_price: null,
            cache_write_price: null,
            cache_read_price: null,
            per_request_price: 0.01
          },
          {
            min_tokens: 0,
            max_tokens: null,
            tier_label: '2K',
            input_price: null,
            output_price: null,
            cache_write_price: null,
            cache_read_price: null,
            per_request_price: 0.02
          }
        ]
      },
      official_pricing: null
    })
    const wrapper = mountTable([model], 0.1)
    const text = wrapper.text()
    expect(text).toContain('modelPlaza.table.perImage')
    // 芯片:1K $0.001 / 2K $0.002,单位后缀内嵌(按图 → / 张)
    expect(text).toContain('1K')
    expect(text).toContain('$0.001')
    expect(text).toContain('2K')
    expect(text).toContain('$0.002')
    expect(text).toContain('modelPlaza.table.perUnitImage')
    // 旧 bug:image_output_price × 0.1 = 0.000003 被当按次价
    expect(text).not.toContain('$0.000003')
  })

  it('生图独立倍率开启时,按图价格不乘分组或专属倍率', () => {
    const model = tokenModel({
      name: 'gpt-image-2',
      pricing: {
        billing_mode: 'image',
        input_price: null,
        output_price: null,
        cache_write_price: null,
        cache_read_price: null,
        image_input_price: null,
        image_output_price: null,
        per_request_price: null,
        intervals: [{
          min_tokens: 0,
          max_tokens: null,
          tier_label: '1K',
          input_price: null,
          output_price: null,
          cache_write_price: null,
          cache_read_price: null,
          per_request_price: 0.02
        }]
      },
      official_pricing: null
    })
    const wrapper = mountTable([model], 0.1, 0.05, {
      imageRateIndependent: true,
      imageRateMultiplier: 1
    })

    expect(wrapper.text()).toContain('$0.02')
    expect(wrapper.text()).not.toContain('$0.002')
    expect(wrapper.findAll('tbody tr td').at(-1)?.text()).toBe('1x')
  })

  it('生图独立倍率关闭时,按图价格仍使用用户专属倍率', () => {
    const model = tokenModel({
      name: 'gpt-image-2',
      pricing: {
        billing_mode: 'image',
        input_price: null,
        output_price: null,
        cache_write_price: null,
        cache_read_price: null,
        image_input_price: null,
        image_output_price: null,
        per_request_price: 0.2,
        intervals: []
      },
      official_pricing: null
    })
    const wrapper = mountTable([model], 0.1, 0.05, { imageRateIndependent: false })

    expect(wrapper.text()).toContain('$0.01')
    expect(wrapper.findAll('tbody tr td').at(-1)?.text()).toContain('0.05x')
  })

  it('Composite 分组按具体平台分别展示同名模型', () => {
    const wrapper = mount(PlazaModelPricingTable, {
      props: {
        models: [
          tokenModel({ name: 'shared-model', platform: 'anthropic' }),
          tokenModel({ name: 'shared-model', platform: 'openai' })
        ],
        platform: 'composite',
        rateMultiplier: 1
      }
    })

    const rows = wrapper.findAll('tbody tr')
    expect(rows).toHaveLength(2)
    expect(rows.map((row) => row.find('td').text())).toEqual([
      'shared-modelAnthropic',
      'shared-modelOpenAI'
    ])
  })

  it('renders 1h and 12h cache write prices in paid column with currency and effective rate', () => {
    const usdModel = tokenModel({
      name: 'claude-1h-12h',
      pricing: {
        ...tokenModel().pricing!,
        cache_write_price: null,
        cache_write_1h_price: 6e-6,
        cache_write_12h_price: 1.2e-5,
        cache_read_price: null
      },
      official_pricing: null
    })
    const cnyModel = tokenModel({
      name: 'cny-cache-1h',
      currency: 'CNY',
      pricing: {
        ...tokenModel().pricing!,
        cache_write_price: 2e-6,
        cache_write_1h_price: 4e-6,
        cache_write_12h_price: 8e-6,
        cache_read_price: null
      },
      official_pricing: null
    })

    const wrapper = mountTable([usdModel, cnyModel], 0.5)
    const rows = wrapper.findAll('tbody tr')
    const cnyRowText = rows.find((r) => r.text().includes('cny-cache-1h'))!.text()
    const usdRowText = rows.find((r) => r.text().includes('claude-1h-12h'))!.text()

    expect(usdRowText).toContain('(1h $3.00)')
    expect(usdRowText).toContain('(12h $6.00)')
    expect(cnyRowText).toContain('¥1.00')
    expect(cnyRowText).toContain('(1h ¥2.00)')
    expect(cnyRowText).toContain('(12h ¥4.00)')
  })

  it('truncates long time pricing badges while keeping the full title tooltip', () => {
    const model = tokenModel({
      name: 'deepseek-peak',
      pricing: {
        ...tokenModel().pricing!,
        time_pricing: {
          timezone: 'Asia/Shanghai',
          weekdays_only: true,
          periods: [
            { start_time: '09:00', end_time: '12:00', multiplier: 2 },
            { start_time: '14:00', end_time: '18:00', multiplier: 2 }
          ]
        }
      }
    })
    const wrapper = mountTable([model], 1)
    const badge = wrapper.get('[data-testid="plaza-time-pricing"]')
    expect(badge.classes()).toContain('max-w-full')
    expect(badge.classes()).toContain('truncate')
    expect(badge.attributes('title')).toContain('09:00-12:00 ×2')
    expect(badge.attributes('title')).toContain('Asia/Shanghai')
  })
})


it('shows independent video rates instead of the user or image rate', () => {
  const model = tokenModel({ name: 'video-test', pricing: { ...tokenModel().pricing!, billing_mode: 'video', per_request_price: 2 } })
  const wrapper = mountTable([model], 0.8, 0.2, { imageRateIndependent: true, imageRateMultiplier: 0.1, videoRateIndependent: true, videoRateMultiplier: 0.5 })
  expect(wrapper.text()).toContain('$1.00')
  expect(wrapper.text()).toContain('modelPlaza.table.perVideo')
  expect(wrapper.text()).toContain('modelPlaza.table.perUnitSecond')
  expect(wrapper.text()).toContain('0.5x')
  expect(wrapper.text()).not.toContain('0.2x')
})
