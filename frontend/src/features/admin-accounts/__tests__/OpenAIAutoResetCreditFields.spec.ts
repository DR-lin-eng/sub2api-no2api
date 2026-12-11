import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import Fields from '../presentation/widgets/edit/OpenAIAutoResetCreditFields.vue'
import { readAutoResetCredit } from '../presentation/accountAutoResetCredit'
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
describe('automatic reset window controls', () => {
  it('disables all controls until enabled and keeps a disabled window threshold inactive', async () => {
    const wrapper = mount(Fields, { props: { modelValue: readAutoResetCredit() } })
    expect(wrapper.get('[data-testid="auto-reset-credit-5h-condition"]').attributes('disabled')).toBeDefined()
    await wrapper.setProps({ modelValue: { ...readAutoResetCredit(), enabled: true, selected5h: false } })
    expect(wrapper.get('[data-testid="auto-reset-credit-5h-threshold"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="auto-reset-credit-7d-threshold"]').attributes('disabled')).toBeUndefined()
    await wrapper.get('[data-testid="auto-reset-credit-7d-condition"]').setValue(false)
    expect(wrapper.emitted('update:modelValue')?.at(-1)?.[0]).toMatchObject({ enabled: true, selected5h: false, selected7d: false })
  })
})
