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

  it('renders the dedicated setup panel per platform', () => {
    const wrapper = mount(ModelRoutedProviderSetup, { props: { platform: 'cline' } })
    expect(wrapper.text()).toContain('admin.accounts.modelRoutedProvider.cline.routing')
    expect(wrapper.find('[data-testid="model-routed-provider-models"]').text()).toContain('cline-pass/glm-5.3')
  })
})
