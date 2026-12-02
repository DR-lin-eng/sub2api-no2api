import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

import { getModelsByPlatform, getPresetMappingsByPlatform } from '../presentation/composables/useModelWhitelist'
import { CLINE_MODELS, COMMAND_CODE_MODELS, modelRoutedBalanceSupported } from '../presentation/modelRoutedProviderCatalog'
import ModelRoutedProviderSetup from '../presentation/widgets/ModelRoutedProviderSetup.vue'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

describe('model-routed provider catalog', () => {
  it('seeds Command Code and Cline whitelists without Claude presets', () => {
    expect(getModelsByPlatform('command_code')).toEqual(COMMAND_CODE_MODELS)
    expect(getModelsByPlatform('cline')).toEqual(CLINE_MODELS)
    expect(getPresetMappingsByPlatform('command_code')).toEqual([])
    expect(getPresetMappingsByPlatform('cline')).toEqual([])
  })

  it('queries balance only on official hosts', () => {
    expect(modelRoutedBalanceSupported('command_code', '', 'https://api.commandcode.ai/provider/v1')).toBe(true)
    expect(modelRoutedBalanceSupported('cline', 'https://api.cline.bot/api/v1', '')).toBe(true)
    expect(modelRoutedBalanceSupported('cline', 'https://relay.example/v1', 'https://api.cline.bot/api/v1')).toBe(false)
    expect(modelRoutedBalanceSupported('kimi', 'https://api.cline.bot', '')).toBe(false)
  })

  it('renders platform-aware colors and monospace model tags per platform', () => {
    const clineWrapper = mount(ModelRoutedProviderSetup, { props: { platform: 'cline' } })
    expect(clineWrapper.text()).toContain('admin.accounts.modelRoutedProvider.cline.routing')
    expect(clineWrapper.get('[data-testid="model-routed-provider-setup"]').classes()).toContain('border-stone-500/35')
    expect(clineWrapper.get('[data-testid="model-routed-provider-setup"]').classes()).not.toContain('border-sky-200')
    const clineModelsEl = clineWrapper.get('[data-testid="model-routed-provider-models"]')
    expect(clineModelsEl.classes()).toEqual(expect.arrayContaining(['flex', 'flex-wrap', 'gap-1']))
    expect(clineModelsEl.findAll('span.font-mono').length).toBe(CLINE_MODELS.length)
    expect(clineModelsEl.text()).toContain('cline-pass/glm-5.3')

    const commandCodeWrapper = mount(ModelRoutedProviderSetup, { props: { platform: 'command_code' } })
    expect(commandCodeWrapper.get('[data-testid="model-routed-provider-setup"]').classes()).toContain('border-sky-500/35')
    expect(commandCodeWrapper.get('[data-testid="model-routed-provider-models"]').findAll('span.font-mono').length).toBe(COMMAND_CODE_MODELS.length)
  })
})
