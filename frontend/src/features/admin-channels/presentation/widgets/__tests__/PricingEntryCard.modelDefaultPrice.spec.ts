import { flushPromises, shallowMount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import PricingEntryCard from '@/features/admin-channels/presentation/widgets/PricingEntryCard.vue'
import { newPricingEntry, type PricingFormEntry } from '../../adminChannelSignals'
import channelsAPI from '@/features/admin-channels/data/datasources/adminChannelsDatasource'

vi.mock('@/features/admin-channels/data/datasources/adminChannelsDatasource', () => ({
  default: { getModelDefaultPricing: vi.fn() },
}))

vi.mock('vue-i18n', async importOriginal => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))

const getModelDefaultPricing = vi.mocked(channelsAPI.getModelDefaultPricing)

function createEntry(models: string[] = []): PricingFormEntry {
  return newPricingEntry(models)
}

function addModels(entry: PricingFormEntry, models: string[]) {
  const wrapper = shallowMount(PricingEntryCard, {
    props: { entry, onUpdate: (updated: PricingFormEntry) => { void wrapper.setProps({ entry: updated }) } },
  })
  wrapper.findComponent({ name: 'ModelTagInput' }).vm.$emit('update:models', models)
  return wrapper
}

const emittedEntries = (wrapper: ReturnType<typeof shallowMount>) =>
  (wrapper.emitted('update') ?? []).map(e => e[0] as PricingFormEntry)

describe('PricingEntryCard default price auto-fill', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    getModelDefaultPricing.mockResolvedValue({ found: true, input_price: 3e-6, output_price: 15e-6 })
  })

  it('does not turn a Seedance preview rate into a flat manual override', async () => {
    getModelDefaultPricing.mockResolvedValue({ found: true, output_price: 70e-6, currency: 'CNY', video_reference_resolution: '720p' })
    const wrapper = addModels(createEntry(), ['doubao-seedance-2-6-261215'])
    await flushPromises()
    expect(emittedEntries(wrapper)).toHaveLength(1)
    expect(emittedEntries(wrapper)[0].output_price).toBeNull()
  })

  it('auto-fills the default price when a model is added to an empty entry', async () => {
    const wrapper = addModels(createEntry(), ['claude-opus-4-8'])
    await flushPromises()

    expect(getModelDefaultPricing).toHaveBeenCalledTimes(1)
    expect(getModelDefaultPricing).toHaveBeenCalledWith('claude-opus-4-8')
    expect(emittedEntries(wrapper).at(-1)).toMatchObject({
      models: ['claude-opus-4-8'],
      input_price: 3,
      output_price: 15,
    })
  })

  it('does not overwrite prices when appending a model to an entry that already has one', async () => {
    const entry = createEntry(['claude-opus-4-7'])
    const wrapper = addModels(entry, ['claude-opus-4-7', 'claude-opus-4-8'])
    await flushPromises()

    expect(getModelDefaultPricing).not.toHaveBeenCalled()
    expect(emittedEntries(wrapper).at(-1)).toMatchObject({
      models: ['claude-opus-4-7', 'claude-opus-4-8'],
    })
    for (const emitted of emittedEntries(wrapper)) {
      expect(emitted.input_price).toBeNull()
      expect(emitted.output_price).toBeNull()
      expect(emitted.cache_write_price).toBeNull()
      expect(emitted.cache_read_price).toBeNull()
    }
  })

  it('does not auto-fill a shared price when several models are added to an empty entry at once', async () => {
    const wrapper = addModels(createEntry(), ['claude-opus-4-7', 'claude-opus-4-8'])
    await flushPromises()

    expect(getModelDefaultPricing).not.toHaveBeenCalled()
    expect(emittedEntries(wrapper).at(-1)).toMatchObject({
      models: ['claude-opus-4-7', 'claude-opus-4-8'],
      input_price: null,
      output_price: null,
    })
  })

  it.each([
    { models: ['first'], input_price: 22 },
    { models: ['first', 'second'], input_price: null },
  ])('ignores a late lookup after the draft has changed to %o', async (edits) => {
    let finish!: (result: { found: boolean; input_price: number }) => void
    getModelDefaultPricing.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    const wrapper = addModels(createEntry(), ['first'])
    await wrapper.setProps({ entry: { ...createEntry(), ...edits } })
    finish({ found: true, input_price: 1e-6 })
    await flushPromises()
    expect(wrapper.props('entry')).toMatchObject(edits)
    expect(emittedEntries(wrapper)).toHaveLength(1)
  })

  it('keeps manual prices untouched when a model is appended', async () => {
    const entry = { ...createEntry(['claude-opus-4-7']), input_price: '1.5' }
    const wrapper = addModels(entry, ['claude-opus-4-7', 'claude-opus-4-8'])
    await flushPromises()

    expect(getModelDefaultPricing).not.toHaveBeenCalled()
    for (const emitted of emittedEntries(wrapper)) {
      expect(emitted.input_price).toBe('1.5')
    }
  })

  it('does not overwrite manually entered cache_write_1h_price or cache_write_12h_price on first model add', async () => {
    const entry1h = { ...createEntry(), cache_write_1h_price: '7.5' }
    const wrapper1h = addModels(entry1h, ['claude-opus-4-8'])
    await flushPromises()
    expect(getModelDefaultPricing).not.toHaveBeenCalled()
    expect(emittedEntries(wrapper1h).at(-1)?.cache_write_1h_price).toBe('7.5')

    const entry12h = { ...createEntry(), cache_write_12h_price: '9.5' }
    const wrapper12h = addModels(entry12h, ['gpt-5.4'])
    await flushPromises()
    expect(getModelDefaultPricing).not.toHaveBeenCalled()
    expect(emittedEntries(wrapper12h).at(-1)?.cache_write_12h_price).toBe('9.5')
  })
})
