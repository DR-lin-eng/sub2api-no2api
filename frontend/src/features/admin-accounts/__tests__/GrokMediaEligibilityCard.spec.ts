import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import GrokMediaEligibilityCard from '../presentation/widgets/GrokMediaEligibilityCard.vue'

const { getMock, updateMock } = vi.hoisted(() => ({ getMock: vi.fn(), updateMock: vi.fn() }))

vi.mock('@/features/admin-accounts/data/datasources/grokDatasource', () => ({
  getGrokMediaEligibility: getMock,
  updateGrokMediaEligibility: updateMock,
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key, te: () => true }) }
})

const SelectStub = defineComponent({
  name: 'SelectStub',
  props: {
    modelValue: {
      type: [String, Number, Boolean, null],
      default: '',
    },
    options: {
      type: Array as () => Array<{ value: string; label: string }>,
      default: () => [],
    },
    disabled: {
      type: Boolean,
      default: false,
    },
  },
  emits: ['update:modelValue'],
  template: `
    <select
      v-bind="$attrs"
      :value="modelValue"
      :disabled="disabled"
      @change="$emit('update:modelValue', $event.target.value)"
    >
      <option v-for="option in options" :key="option.value" :value="option.value">
        {{ option.label }}
      </option>
    </select>
  `,
})

function mountCard(accountId = 7) {
  return mount(GrokMediaEligibilityCard, {
    props: { accountId },
    global: {
      stubs: {
        Select: SelectStub,
        Icon: true,
      },
    },
  })
}

describe('GrokMediaEligibilityCard', () => {
  beforeEach(() => {
    getMock.mockReset()
    updateMock.mockReset()
  })

  it('loads the current mode and decision with a semantic badge', async () => {
    getMock.mockResolvedValue({ account_id: 7, mode: 'disabled', eligible: false, reason: 'override_disabled' })
    const wrapper = mountCard(7)
    await flushPromises()

    expect(getMock).toHaveBeenCalledWith(7)
    expect((wrapper.get('[data-testid="grok-media-eligibility-mode"]').element as HTMLSelectElement).value).toBe('disabled')
    expect(wrapper.get('[data-testid="grok-media-eligibility-status"]').text()).toContain('reasons.override_disabled')
    expect(wrapper.get('[data-testid="grok-media-eligibility-badge"]').classes()).toContain('bg-amber-100')
  })

  it('saves a changed mode and reports it to the parent', async () => {
    getMock.mockResolvedValue({ account_id: 7, mode: 'auto', eligible: false, reason: 'billing_unobserved' })
    updateMock.mockResolvedValue({ account_id: 7, mode: 'enabled', eligible: true, reason: 'override_enabled' })
    const wrapper = mountCard(7)
    await flushPromises()

    await wrapper.get('[data-testid="grok-media-eligibility-mode"]').setValue('enabled')
    await flushPromises()

    expect(updateMock).toHaveBeenCalledWith(7, 'enabled')
    expect(wrapper.emitted('updated')).toEqual([['enabled']])
    expect(wrapper.text()).toContain('forceEnableWarning')
    expect(wrapper.get('[data-testid="grok-media-eligibility-badge"]').classes()).toContain('bg-emerald-100')
  })

  it('restores the previous mode when saving fails', async () => {
    getMock.mockResolvedValue({ account_id: 7, mode: 'auto', eligible: false, reason: 'billing_unobserved' })
    updateMock.mockRejectedValue(new Error('boom'))
    const wrapper = mountCard(7)
    await flushPromises()

    await wrapper.get('[data-testid="grok-media-eligibility-mode"]').setValue('disabled')
    await flushPromises()

    expect((wrapper.get('[data-testid="grok-media-eligibility-mode"]').element as HTMLSelectElement).value).toBe('auto')
    expect(wrapper.emitted('updated')).toBeUndefined()
    expect(wrapper.get('[role="alert"]').text()).toContain('saveFailed')
  })

  it('guards saving state against stale save completions when accountId changes', async () => {
    let resolveSave!: (value: unknown) => void
    getMock
      .mockResolvedValueOnce({ account_id: 7, mode: 'auto', eligible: false, reason: 'billing_unobserved' })
      .mockResolvedValueOnce({ account_id: 8, mode: 'disabled', eligible: false, reason: 'override_disabled' })
    updateMock.mockReturnValueOnce(new Promise((resolve) => { resolveSave = resolve }))

    const wrapper = mountCard(7)
    await flushPromises()

    await wrapper.get('[data-testid="grok-media-eligibility-mode"]').setValue('enabled')
    await wrapper.setProps({ accountId: 8 })
    await flushPromises()

    resolveSave({ account_id: 7, mode: 'enabled', eligible: true, reason: 'override_enabled' })
    await flushPromises()

    expect((wrapper.get('[data-testid="grok-media-eligibility-mode"]').element as HTMLSelectElement).value).toBe('disabled')
    expect((wrapper.get('[data-testid="grok-media-eligibility-mode"]').element as HTMLSelectElement).disabled).toBe(false)
    expect(wrapper.emitted('updated')).toBeUndefined()
  })
})
