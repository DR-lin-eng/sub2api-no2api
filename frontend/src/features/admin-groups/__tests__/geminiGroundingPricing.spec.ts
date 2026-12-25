import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { reactive } from 'vue'
import GroupEditorProviderFields from '../presentation/widgets/GroupEditorProviderFields.vue'
import type { GroupEditorDialogContext } from '../presentation/groupEditorContext'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('Gemini grounding pricing editor', () => {
  it('edits the existing search price field without Grok defaults', async () => {
    const form = reactive({ platform: 'gemini', search_price_per_1k: null })
    const context = { form, fallbackOptions: [], webSearchFinalPricePreview: '' } as unknown as GroupEditorDialogContext
    const wrapper = mount(GroupEditorProviderFields, { props: { context } })
    expect(wrapper.text()).toContain('admin.groups.geminiGroundingPricing.title')
    expect(wrapper.text()).not.toContain('admin.groups.grokSearchPricing.title')
    await wrapper.get('[data-testid="group-search-price-per-1k"]').setValue('2.5')
    expect(form.search_price_per_1k).toBe(2.5)
    wrapper.unmount()
  })
})
