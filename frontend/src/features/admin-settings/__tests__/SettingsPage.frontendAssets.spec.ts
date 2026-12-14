import { beforeEach, describe, expect, it } from 'vitest'
import { baseSettingsResponse } from './helpers/settingsPageTestFixtures'
import { flushPromises } from '@vue/test-utils'
import {
  getSettings,
  mountView,
  resetSettingsPageMocks,
  updateSettings,
} from './helpers/settingsPageTestHarness'

describe('frontend asset delivery settings', () => {
  beforeEach(() => resetSettingsPageMocks())

  it('defaults to embedded assets with two approved origins and submits only edits', async () => {
    const wrapper = mountView()
    await flushPromises()
    const toggle = wrapper.get('[data-testid="frontend-assets-enable"]')
    const china = wrapper.get('[data-testid="frontend-assets-china_origin"]')
    const global = wrapper.get('[data-testid="frontend-assets-global_origin"]')
    expect((toggle.element as HTMLInputElement).checked).toBe(false)
    expect((china.element as HTMLSelectElement).value).toBe('https://sub2apicdnjs.linzefeng.top')
    expect((global.element as HTMLSelectElement).value).toBe('https://sub2apiword.chatapi.dpdns.org')
    await wrapper.get('form').trigger('submit.prevent')
    await flushPromises()
    expect(updateSettings.mock.calls.at(-1)?.[0]).not.toHaveProperty('frontend_assets')
    await toggle.setValue(true)
    await global.setValue('local')
    await wrapper.get('[data-testid="frontend-assets-unknown"]').setValue('cn')
    await wrapper.get('form').trigger('submit.prevent')
    await flushPromises()
    const payload = updateSettings.mock.calls.at(-1)?.[0]
    expect(payload.frontend_assets).toEqual({ enabled: true, global_origin: 'local', unknown_region: 'cn' })
    expect(payload).not.toHaveProperty('frontend_asset_origins')
    wrapper.unmount()
  })

  it('uses the backend list and preserves an approved custom source on other saves', async () => {
    const settings = {
      ...baseSettingsResponse,
      frontend_assets: { ...baseSettingsResponse.frontend_assets, enabled: true, china_origin: 'https://preview.example.org' },
      frontend_asset_origins: [...baseSettingsResponse.frontend_asset_origins, 'https://preview.example.org'],
    }
    getSettings.mockResolvedValue(settings)
    updateSettings.mockResolvedValue(settings)
    const wrapper = mountView()
    await flushPromises()
    const select = wrapper.get('[data-testid="frontend-assets-china_origin"]')
    expect((select.element as HTMLSelectElement).value).toBe('https://preview.example.org')
    await wrapper.get('form').trigger('submit.prevent')
    await flushPromises()
    expect(updateSettings.mock.calls.at(-1)?.[0]).not.toHaveProperty('frontend_assets')
    await wrapper.get('[data-testid="frontend-assets-enable"]').setValue(false)
    await wrapper.get('form').trigger('submit.prevent')
    await flushPromises()
    expect(updateSettings.mock.calls.at(-1)?.[0].frontend_assets).toEqual({ enabled: false })
    wrapper.unmount()
  })

  it('does not enable a new control against an older API', async () => {
    getSettings.mockResolvedValue({ ...baseSettingsResponse, frontend_assets: undefined, frontend_asset_origins: undefined })
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.find('[data-testid="frontend-assets"]').exists()).toBe(false)
    wrapper.unmount()
  })
})
