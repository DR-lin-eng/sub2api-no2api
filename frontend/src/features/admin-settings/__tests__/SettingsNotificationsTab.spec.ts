import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { NotificationConfig } from '../data/dtos/notificationDtos'
import SettingsNotificationsTab from '../presentation/widgets/settings-tabs/SettingsNotificationsTab.vue'

const { get, put, post, stepUp, success } = vi.hoisted(() => ({
  get: vi.fn(), put: vi.fn(), post: vi.fn(), success: vi.fn(),
  stepUp: vi.fn(async (action: () => Promise<unknown>) => action())
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, args?: Record<string, unknown>) => args ? key + JSON.stringify(args) : key,
    locale: { value: 'zh' }
  })
}))
vi.mock('@/core/stores/appStore', () => ({ useAppStore: () => ({ showSuccess: success }) }))
vi.mock('@/core/networks/client', () => ({ apiClient: { get, put, post } }))
vi.mock('@/features/admin-settings/presentation/composables/settingsPageContext', () => ({
  useSettingsPageContext: () => ({ settingsStepUp: { run: stepUp } })
}))

const config: NotificationConfig = {
  enabled: false, channel_ids: [], status_enabled: true, recovery_enabled: true,
  degraded_enabled: false, balance_enabled: true, cooldown_minutes: 60, hourly_enabled: true,
  report_minute: 0, language: 'zh', timezone: 'Asia/Shanghai',
  channels: [{ id: 9, name: 'Primary', active: true }],
  targets: {
    email: { enabled: false, configured: false },
    bark: { enabled: true, configured: true },
    serverchan: { enabled: false, configured: false },
    pushplus: { enabled: false, configured: false }
  }
}
const root = '/admin/settings/notifications'
const save = '[data-testid="notify-save"]'
const minute = '[data-testid="notify-minute"]'

describe('admin notification settings', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    get.mockResolvedValue({ data: structuredClone(config) })
    put.mockResolvedValue({ data: structuredClone(config) })
    post.mockResolvedValue({ data: { sent: true } })
  })

  it('saves an hourly policy with a scoped channel and retains unchanged keys', async () => {
    const wrapper = mount(SettingsNotificationsTab)
    await flushPromises()
    expect(get).toHaveBeenCalledWith(root)
    expect(wrapper.text()).toContain('Asia/Shanghai')
    expect(wrapper.get<HTMLInputElement>(minute).element.value).toBe('0')
    await wrapper.get('[data-testid="notify-enabled"]').trigger('click')
    await wrapper.get(minute).setValue(25)
    await wrapper.get('[data-testid="notify-scope"]').setValue('selected')
    await wrapper.get(save).trigger('click')
    expect(put).not.toHaveBeenCalled()
    await wrapper.get('input[value="9"]').setValue(true)
    await wrapper.get('#notify-serverchan').setValue('SCTtest')
    await wrapper.get('[data-testid="notify-toggle-serverchan"]').trigger('click')
    await wrapper.get(save).trigger('click')
    await flushPromises()
    expect(stepUp).toHaveBeenCalledOnce()
    expect(put).toHaveBeenCalledWith(root, expect.objectContaining({
      enabled: true, hourly_enabled: true, report_minute: 25, channel_ids: [9],
      targets: expect.objectContaining({
        bark: { enabled: true, secret: '', clear: false },
        serverchan: { enabled: true, secret: 'SCTtest', clear: false }
      })
    }))
    expect(put.mock.calls[0][1]).not.toHaveProperty('channels')
    expect(wrapper.get<HTMLInputElement>('#notify-serverchan').element.value).toBe('')
  })

  it('allows testing saved and draft destinations separately without enabling or saving', async () => {
    const wrapper = mount(SettingsNotificationsTab)
    await flushPromises()
    await wrapper.get('[data-testid="notify-test-bark"]').trigger('click')
    await flushPromises()
    expect(post).toHaveBeenCalledWith(root + '/test', { provider: 'bark', secret: '', language: 'zh' }, expect.anything())
    await wrapper.get('#notify-email').setValue('ops@example.test')
    await wrapper.get('[data-testid="notify-test-email"]').trigger('click')
    await flushPromises()
    expect(post).toHaveBeenLastCalledWith(root + '/test', { provider: 'email', secret: 'ops@example.test', language: 'zh' }, expect.anything())
    expect(stepUp).toHaveBeenCalledTimes(2)
    expect(put).not.toHaveBeenCalled()
  })

  it('prevents invalid minutes and retains drafts on save failure', async () => {
    const wrapper = mount(SettingsNotificationsTab)
    await flushPromises()
    await wrapper.get(minute).setValue(60)
    await wrapper.get(save).trigger('click')
    expect(put).not.toHaveBeenCalled()
    expect(wrapper.get('[role="alert"]').text()).toContain('invalidTime')
    await wrapper.get(minute).setValue(59)
    await wrapper.get('#notify-bark').setValue('draft-key')
    put.mockRejectedValueOnce(new Error('fail'))
    await wrapper.get(save).trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('saveFailed')
    expect(wrapper.get<HTMLInputElement>('#notify-bark').element.value).toBe('draft-key')
  })

  it('does not allow a failed initial load to overwrite the policy', async () => {
    get.mockRejectedValueOnce(new Error('offline'))
    const wrapper = mount(SettingsNotificationsTab)
    await flushPromises()
    expect(wrapper.find(save).exists()).toBe(false)
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.find(save).exists()).toBe(true)
  })
})
