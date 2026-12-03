import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import AccountViewSettingsPopover from '@/features/admin-accounts/presentation/widgets/AccountViewSettingsPopover.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key })
}))

describe('AccountViewSettingsPopover', () => {
  it('switches view presets, row density, toggles columns, and resets defaults', async () => {
    const wrapper = mount(AccountViewSettingsPopover, {
      props: {
        show: true,
        activePreset: 'operations',
        density: 'standard',
        toggleableColumns: [
          { key: 'status', label: 'Status' },
          { key: 'proxy', label: 'Proxy' }
        ],
        isColumnVisible: (key: string) => key === 'status'
      },
      global: { stubs: { Icon: true } }
    })

    await wrapper.get('[data-test="view-preset-billing"]').trigger('click')
    expect(wrapper.emitted('apply-preset')?.[0]).toEqual(['billing'])

    await wrapper.get('[data-test="density-compact"]').trigger('click')
    expect(wrapper.emitted('update:density')?.[0]).toEqual(['compact'])

    await wrapper.get('[data-test="toggle-column-proxy"]').trigger('click')
    expect(wrapper.emitted('toggle-column')?.[0]).toEqual(['proxy'])

    await wrapper.get('[data-test="view-settings-reset"]').trigger('click')
    expect(wrapper.emitted('reset')).toHaveLength(1)
  })
})
