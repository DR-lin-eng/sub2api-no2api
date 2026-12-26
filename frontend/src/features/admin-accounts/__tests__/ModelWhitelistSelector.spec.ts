import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const syncMock = vi.hoisted(() => vi.fn())
vi.mock('../data/datasources/adminAccountActions', () => ({ syncUpstreamModels: syncMock, syncUpstreamModelsPreview: syncMock }))

const copyToClipboard = vi.fn().mockResolvedValue(true)

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => (key === 'common.copy' ? '复制' : key)
    })
  }
})

const messages = vi.hoisted(() => ({ showError: vi.fn(), showSuccess: vi.fn(), showInfo: vi.fn() }))
vi.mock('@/core/stores/appStore', () => ({ useAppStore: () => messages }))

vi.mock('@/common/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard
  })
}))

import ModelWhitelistSelector from '../presentation/widgets/ModelWhitelistSelector.vue'
import { allModels, getModelsByPlatform } from '../presentation/composables/useModelWhitelist'

function mountSelector(overrides: Record<string, unknown> = {}) {
  return mount(ModelWhitelistSelector, {
    props: {
      modelValue: [],
      platform: 'openai',
      ...overrides
    },
    global: {
      stubs: {
        ModelIcon: true
      }
    }
  })
}

function findModelRow(wrapper: ReturnType<typeof mountSelector>, modelId: string) {
  const row = wrapper
    .findAll('[data-testid="model-option"]')
    .find(candidate => candidate.text().includes(modelId))

  if (!row) {
    throw new Error(`Model row not found: ${modelId}`)
  }

  return row
}

describe('ModelWhitelistSelector', () => {
  beforeEach(() => {
    copyToClipboard.mockClear()
  })

  it('copies a model ID without selecting the model', async () => {
    const wrapper = mountSelector()
    await wrapper.get('div.cursor-pointer').trigger('click')

    const row = findModelRow(wrapper, 'gpt-5.6-sol')

    const copyButton = row.get('[data-testid="copy-model-id"]')
    expect(copyButton.attributes('aria-label')).toBe('复制 gpt-5.6-sol')

    await copyButton.trigger('click')
    await flushPromises()

    expect(copyToClipboard).toHaveBeenCalledWith('gpt-5.6-sol')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })

  it('keeps the existing model selection behavior', async () => {
    const wrapper = mountSelector()
    await wrapper.get('div.cursor-pointer').trigger('click')

    const row = findModelRow(wrapper, 'gpt-5.6-sol')
    await row.get('[data-testid="select-model"]').trigger('click')

    expect(wrapper.emitted('update:modelValue')).toEqual([[['gpt-5.6-sol']]])
    expect(copyToClipboard).not.toHaveBeenCalled()
  })

  it('uses only the supplied region catalog for Seedance suggestions and fill', async () => {
    const suggestedModels = ['dreamina-seedance-2-6-261215', 'dreamina-seedance-2-0-260128']
    const wrapper = mountSelector({ platform: 'multimodal', suggestedModels, modelValue: ['custom'] })
    await wrapper.get('div.cursor-pointer').trigger('click')
    expect(wrapper.findAll('[data-testid="model-option"]').map(row => row.text())).toEqual(suggestedModels)
    await wrapper.findAll('button').find(button => button.text().includes('fillRelatedModels'))!.trigger('click')
    expect(wrapper.emitted('update:modelValue')).toEqual([[['custom', ...suggestedModels]]])
    expect(wrapper.text()).not.toContain('syncUpstreamModels')
  })

  it.each(['openai'])('lists both GPT Image 2.6 models for %s accounts', async (platform) => {
    const wrapper = mountSelector({ platform })
    await wrapper.get('div.cursor-pointer').trigger('click')
    expect(findModelRow(wrapper, 'gpt-image-2.6-flare').exists()).toBe(true)
    expect(findModelRow(wrapper, 'gpt-image-2.6-sunburst').exists()).toBe(true)
  })

  it('offers the OpenAI defaults in channel order and selects gpt-reserve', async () => {
    const wrapper = mountSelector()
    await wrapper.get('div.cursor-pointer').trigger('click')

    const ids = wrapper.findAll('[data-testid="select-model"]').map(button => button.text())
    expect(ids).toEqual(getModelsByPlatform('openai'))
    expect(ids.slice(0, 4)).toEqual(['codex-auto-review', 'gpt-5.6-luna', 'gpt-5.6-sol', 'gpt-5.6-terra'])
    expect(ids.at(-1)).toBe('gpt-reserve')
    expect(ids).not.toContain('gpt-5.4')
    expect(ids).not.toContain('gpt-5.2')
    await findModelRow(wrapper, 'gpt-reserve').get('[data-testid="select-model"]').trigger('click')
    expect(wrapper.emitted('update:modelValue')).toEqual([[['gpt-reserve']]])
  })

  it('fills OpenAI defaults while preserving existing custom and legacy selections', async () => {
    const selected = ['custom-openai-model', 'gpt-5.4', 'gpt-6.2-sol']
    const wrapper = mountSelector({ modelValue: selected })
    const fill = wrapper.findAll('button').find(button => button.text() === 'admin.accounts.fillRelatedModels')!
    await fill.trigger('click')

    const models = wrapper.emitted('update:modelValue')![0][0] as string[]
    expect(models.slice(0, 3)).toEqual(selected)
    expect(models).toEqual([...new Set([...selected, ...getModelsByPlatform('openai')])])
    expect(models.filter(model => model === 'gpt-6.2-sol')).toHaveLength(1)
    expect(models.at(-1)).toBe('gpt-reserve')
    expect(models).not.toContain('gpt-5.2')
    expect(selected).toEqual(['custom-openai-model', 'gpt-5.4', 'gpt-6.2-sol'])
  })

  it('keeps the complete catalog when no platform is selected', async () => {
    const wrapper = mountSelector({ platform: undefined })
    await wrapper.get('div.cursor-pointer').trigger('click')

    const ids = wrapper.findAll('[data-testid="select-model"]').map(button => button.text())
    expect(ids).toEqual(allModels.map(model => model.value))
    expect(ids).toContain('gpt-5.4')
    expect(ids).toContain('gpt-5.2')
    expect(ids).not.toContain('gpt-reserve')

    await wrapper.setProps({ platforms: ['openai', 'grok'] })
    const platformIds = wrapper.findAll('[data-testid="select-model"]').map(button => button.text())
    expect(platformIds).toContain('gpt-reserve')
    expect(platformIds).toContain('grok-4.6')
    expect(platformIds).not.toContain('gpt-5.2')
  })
})


it('preserves a mapped target when adding the same source as a whitelist model', async () => {
  const wrapper = mountSelector({ modelMappings: [{ from: 'gpt-latest', to: 'deepseek-chat' }] })
  const input = wrapper.get('input[placeholder="admin.accounts.enterCustomModelName"]')
  await input.setValue(' gpt-latest ')
  await input.trigger('keydown.enter')
  expect(wrapper.emitted('update:modelValue')).toBeUndefined()
})
it('allows an identity mapping in the whitelist', async () => {
  const wrapper = mountSelector({ modelMappings: [{ from: 'gpt-latest', to: 'gpt-latest' }] })
  const input = wrapper.get('input[placeholder="admin.accounts.enterCustomModelName"]')
  await input.setValue('gpt-latest')
  await input.trigger('keydown.enter')
  expect(wrapper.emitted('update:modelValue')).toEqual([[['gpt-latest']]])
})

it('offers Grok catalog IDs without changing the selected whitelist', async () => {
  syncMock.mockResolvedValue({ models: ['grok-custom-new'] })
  const wrapper = mountSelector({ platform: 'grok', accountId: 1, modelValue: ['grok-existing-custom'] })
  const sync = wrapper.findAll('button').find(button => button.text() === 'admin.accounts.syncUpstreamModels')!
  await sync.trigger('click'); await flushPromises()
  expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  await wrapper.get('div.cursor-pointer').trigger('click')
  expect(wrapper.text()).toContain('grok-custom-new')
  expect(wrapper.text()).toContain('grok-existing-custom')
  await wrapper.setProps({ accountId: 2 })
  expect(wrapper.findAll('[data-testid="model-option"]').some(row => row.text().includes('grok-custom-new'))).toBe(false)
})

it('ignores an upstream result after the selector unmounts', async () => {
  vi.clearAllMocks()
  let resolve!: (value: { models: string[] }) => void
  syncMock.mockReturnValueOnce(new Promise(done => { resolve = done }))
  const wrapper = mountSelector({ platform: 'grok', accountId: 1 })
  const sync = wrapper.findAll('button').find(button => button.text() === 'admin.accounts.syncUpstreamModels')!
  await sync.trigger('click'); wrapper.unmount()
  resolve({ models: ['grok-4.6'] }); await flushPromises()
  expect(messages.showInfo).not.toHaveBeenCalled()
  expect(messages.showSuccess).not.toHaveBeenCalled()
  expect(wrapper.emitted('update:modelValue')).toBeUndefined()
})

it('loads third-party video choices from the configured provider and retains exact IDs', async () => {
  syncMock.mockResolvedValueOnce({ models: ['channel/clip-15s-gz', 'channel/clip-2img'] })
  const credentials = { platform: 'multimodal', media_protocol: 'third_party_video', type: 'apikey', base_url: 'https://video.example', api_key: 'test-key' }
  const wrapper = mountSelector({ platform: 'multimodal', videoProvider: true, syncCredentials: credentials })
  await wrapper.get('div.cursor-pointer').trigger('click')
  expect(wrapper.findAll('[data-testid="model-option"]')).toHaveLength(0)
  await wrapper.findAll('button').find(button => button.text() === 'admin.accounts.syncUpstreamModels')!.trigger('click')
  await flushPromises()
  expect(syncMock).toHaveBeenCalledWith(credentials)
  expect(wrapper.emitted('update:modelValue')).toEqual([[['channel/clip-15s-gz', 'channel/clip-2img']]])
  expect(wrapper.text()).not.toContain('gpt-image')
  expect(wrapper.text()).toContain('channel/clip-15s-gz')
})

it('offers upstream model sync for DeepSeek accounts', () => {
  const wrapper = mountSelector({ platform: 'deepseek', accountId: 1 })
  expect(wrapper.findAll('button').some(button => button.text() === 'admin.accounts.syncUpstreamModels')).toBe(true)
})


it('keeps multimodal choices dynamic and offers mapping recommendations for explicit application', async () => {
  const mappings = [{ from: 'manual', to: 'manual-target' }]
  const provider = '破甲图片-Seedream-5.0-pro2k'
  syncMock.mockResolvedValueOnce({ models: [provider, 'opaque video'], recommended_mappings: { 'Seedream-5.0-pro2': provider, manual: 'different-target' } })
  const wrapper = mountSelector({ platform: 'multimodal', accountId: 11, modelMappings: mappings })
  await wrapper.get('div.cursor-pointer').trigger('click')
  expect(wrapper.findAll('[data-testid="model-option"]')).toHaveLength(0)
  await wrapper.findAll('button').find(button => button.text() === 'admin.accounts.syncUpstreamModels')!.trigger('click')
  await flushPromises()
  expect(wrapper.emitted('update:modelValue')![0]).toEqual([[provider, 'opaque video']])
  expect(wrapper.emitted('apply-mappings')).toBeUndefined()
  await wrapper.setProps({ modelValue: [provider, 'opaque video'] })
  await wrapper.get('[data-testid="apply-recommended-mappings"]').trigger('click')
  expect(wrapper.emitted('apply-mappings')).toEqual([[[{ from: 'Seedream-5.0-pro2', to: provider }]]])
  expect(wrapper.emitted('update:modelValue')!.at(-1)).toEqual([['opaque video']])
  expect(mappings).toEqual([{ from: 'manual', to: 'manual-target' }])
  await wrapper.setProps({ accountId: 12 })
  expect(wrapper.find('[data-testid="apply-recommended-mappings"]').exists()).toBe(false)
})
