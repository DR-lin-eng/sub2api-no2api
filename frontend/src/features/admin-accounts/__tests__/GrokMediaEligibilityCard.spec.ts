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

describe('GrokMediaEligibilityCard', () => {
  beforeEach(() => {
    getMock.mockReset()
    updateMock.mockReset()
  })

  it('loads the current mode and decision', async () => {
    getMock.mockResolvedValue({ account_id: 7, mode: 'disabled', eligible: false, reason: 'override_disabled' })
    const wrapper = mount(GrokMediaEligibilityCard, { props: { accountId: 7 } })
    await flushPromises()

    expect(getMock).toHaveBeenCalledWith(7)
    expect((wrapper.get('[data-testid="grok-media-eligibility-mode"]').element as HTMLSelectElement).value).toBe('disabled')
    expect(wrapper.get('[data-testid="grok-media-eligibility-status"]').text()).toContain('reasons.override_disabled')
  })

  it('saves a changed mode and reports it to the parent', async () => {
    getMock.mockResolvedValue({ account_id: 7, mode: 'auto', eligible: false, reason: 'billing_unobserved' })
    updateMock.mockResolvedValue({ account_id: 7, mode: 'enabled', eligible: true, reason: 'override_enabled' })
    const wrapper = mount(GrokMediaEligibilityCard, { props: { accountId: 7 } })
    await flushPromises()

    await wrapper.get('[data-testid="grok-media-eligibility-mode"]').setValue('enabled')
    await flushPromises()

    expect(updateMock).toHaveBeenCalledWith(7, 'enabled')
    expect(wrapper.emitted('updated')).toEqual([['enabled']])
    expect(wrapper.text()).toContain('forceEnableWarning')
  })

  it('restores the previous mode when saving fails', async () => {
    getMock.mockResolvedValue({ account_id: 7, mode: 'auto', eligible: false, reason: 'billing_unobserved' })
    updateMock.mockRejectedValue(new Error('boom'))
    const wrapper = mount(GrokMediaEligibilityCard, { props: { accountId: 7 } })
    await flushPromises()

    await wrapper.get('[data-testid="grok-media-eligibility-mode"]').setValue('disabled')
    await flushPromises()

    expect((wrapper.get('[data-testid="grok-media-eligibility-mode"]').element as HTMLSelectElement).value).toBe('auto')
    expect(wrapper.emitted('updated')).toBeUndefined()
    expect(wrapper.get('[role="alert"]').text()).toContain('saveFailed')
  })
})
