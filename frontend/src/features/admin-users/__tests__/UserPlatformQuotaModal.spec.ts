import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

const apiMocks = vi.hoisted(() => ({
  getPlatformQuotas: vi.fn(),
  updatePlatformQuotas: vi.fn(),
  resetPlatformQuotaWindow: vi.fn(),
}))

vi.mock('@/features/admin-users/data/datasources/adminUsersDatasource', () => ({
  getPlatformQuotas: apiMocks.getPlatformQuotas,
  updatePlatformQuotas: apiMocks.updatePlatformQuotas,
  resetPlatformQuotaWindow: apiMocks.resetPlatformQuotaWindow,
}))

vi.mock('@/core/stores/appStore', () => ({
  useAppStore: () => ({
    showError: vi.fn(),
    showSuccess: vi.fn(),
  }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, string>) => {
        if (params) {
          return key.replace(/\{(\w+)\}/g, (_, k) => params[k] ?? '')
        }
        return key
      },
    }),
  }
})

vi.mock('@/common/widgets/feedback/BaseDialog.vue', () => ({
  default: {
    name: 'BaseDialog',
    props: ['show', 'title', 'width'],
    template: '<div v-if="show"><slot /><slot name="footer" /></div>',
  },
}))

import UserPlatformQuotaModal from '@/features/admin-users/presentation/widgets/UserPlatformQuotaDialog.vue'
import type { UserSubscription } from '@/types'

function makeUser(overrides: { subscriptions?: UserSubscription[] } = {}) {
  return { id: 99, email: 'u@example.com', ...overrides } as any
}

const ConfirmDialogStub = {
  name: 'ConfirmDialog',
  props: ['show', 'title', 'message', 'danger'],
  emits: ['confirm', 'cancel'],
  template: `
    <div v-if="show" data-test="confirm-dialog">
      <p data-test="confirm-message">{{ message }}</p>
      <button type="button" data-test="confirm-ok" @click="$emit('confirm')">ok</button>
      <button type="button" data-test="confirm-cancel" @click="$emit('cancel')">cancel</button>
    </div>
  `,
}

/** 挂载并触发 show：false → true，确保 watch 被激活 */
async function mountAndOpen(extraProps: Record<string, unknown> = {}) {
  const w = mount(UserPlatformQuotaModal, {
    props: { show: false, user: makeUser(), ...extraProps },
    global: {
      stubs: {
        ConfirmDialog: ConfirmDialogStub,
        PlatformIcon: true,
      },
    },
  })
  await w.setProps({ show: true })
  await flushPromises()
  return w
}

beforeEach(() => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
  apiMocks.getPlatformQuotas.mockResolvedValue({ platform_quotas: [] })
  apiMocks.updatePlatformQuotas.mockResolvedValue({ platform_quotas: [] })
  apiMocks.resetPlatformQuotaWindow.mockResolvedValue({ platform_quotas: [] })
})

describe('UserPlatformQuotaModal', () => {
  it('挂载并 show=true 时调用 getPlatformQuotas', async () => {
    await mountAndOpen()
    expect(apiMocks.getPlatformQuotas).toHaveBeenCalledWith(99)
  })

  it('空数据渲染 platform 行并显示友好名称', async () => {
    const w = await mountAndOpen()
    const html = w.html()
    expect(html).toContain('Anthropic')
    expect(html).toContain('OpenAI')
    expect(html).toContain('Gemini')
    expect(html).toContain('Antigravity')
    expect(html).toContain('Grok')
  })

  it('加载失败时禁用保存按钮并提供重试', async () => {
    apiMocks.getPlatformQuotas.mockRejectedValueOnce({ message: 'network error' })
    const w = await mountAndOpen()
    expect(w.find('[data-test="load-error"]').exists()).toBe(true)
    const saveBtn = w.findAll('button').find((b) => b.text() === 'admin.users.platformQuota.save')
    expect(saveBtn?.attributes('disabled')).toBeDefined()

    apiMocks.getPlatformQuotas.mockResolvedValueOnce({ platform_quotas: [] })
    await w.get('[data-test="retry-load"]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test="load-error"]').exists()).toBe(false)
    expect(w.findAll('button').find((b) => b.text() === 'admin.users.platformQuota.save')?.attributes('disabled')).toBeUndefined()
  })

  it('已有数据正确填充 limit input', async () => {
    apiMocks.getPlatformQuotas.mockResolvedValueOnce({
      platform_quotas: [
        { platform: 'anthropic', daily_limit_usd: 10, weekly_limit_usd: null, monthly_limit_usd: null,
          daily_usage_usd: 3.2, weekly_usage_usd: 0, monthly_usage_usd: 0 },
      ],
    })
    const w = await mountAndOpen()
    const inputs = w.findAll('input[type=number]')
    // 12 platforms x 3 windows, including TypeSafe and Multimodal.
    expect(inputs.length).toBe(42)
    // 第一个 input 是 anthropic.daily = 10
    expect((inputs[0].element as HTMLInputElement).value).toBe('10')
  })

  it('保存提交完整 platform payload', async () => {
    apiMocks.getPlatformQuotas.mockResolvedValueOnce({
      platform_quotas: [
        { platform: 'openai', daily_limit_usd: null, weekly_limit_usd: 20, monthly_limit_usd: null,
          daily_usage_usd: 0, weekly_usage_usd: 0, monthly_usage_usd: 0 },
      ],
    })
    const w = await mountAndOpen()
    // 找到「保存」按钮（包含中文「保存」字样的按钮）
    const buttons = w.findAll('button')
    const saveBtn = buttons.find((b) => b.text() === 'admin.users.platformQuota.save')
    expect(saveBtn).toBeTruthy()
    await saveBtn!.trigger('click')
    await flushPromises()
    expect(apiMocks.updatePlatformQuotas).toHaveBeenCalledTimes(1)
    const [uid, payload] = apiMocks.updatePlatformQuotas.mock.calls[0]
    expect(uid).toBe(99)
    expect(payload).toHaveLength(14)
    const openai = payload.find((p: any) => p.platform === 'openai')
    expect(openai.weekly_limit_usd).toBe(20)
    expect(payload.find((p: any) => p.platform === 'typesafe')).toEqual({
      platform: 'typesafe', daily_limit_usd: null, weekly_limit_usd: null, monthly_limit_usd: null,
    })
  })

  it('loads and persists TypeSafe daily quota alongside existing platforms', async () => {
    apiMocks.getPlatformQuotas.mockResolvedValueOnce({ platform_quotas: [
      { platform: 'typesafe', daily_limit_usd: 12, weekly_limit_usd: null, monthly_limit_usd: null,
        daily_usage_usd: 1, weekly_usage_usd: 0, monthly_usage_usd: 0 },
    ] })
    const w = await mountAndOpen()
    const inputs = w.findAll('input[type=number]')
    expect((inputs[30].element as HTMLInputElement).value).toBe('12')
    await inputs[30].setValue('15')
    await w.findAll('button').find(b => b.text() === 'admin.users.platformQuota.save')!.trigger('click')
    await flushPromises()
    const [, payload] = apiMocks.updatePlatformQuotas.mock.calls[0]
    expect(payload.find((p: any) => p.platform === 'typesafe')).toEqual({
      platform: 'typesafe', daily_limit_usd: 15, weekly_limit_usd: null, monthly_limit_usd: null,
    })
  })

  it('全部清空把所有 limit 置 null（确认通过）', async () => {
    apiMocks.getPlatformQuotas.mockResolvedValueOnce({
      platform_quotas: [
        { platform: 'anthropic', daily_limit_usd: 10, weekly_limit_usd: 50, monthly_limit_usd: 100,
          daily_usage_usd: 0, weekly_usage_usd: 0, monthly_usage_usd: 0 },
      ],
    })
    const w = await mountAndOpen()
    const buttons = w.findAll('button')
    const clearBtn = buttons.find((b) => b.text() === 'admin.users.platformQuota.clearAll')
    expect(clearBtn).toBeTruthy()
    await clearBtn!.trigger('click')
    await flushPromises()
    expect(w.find('[data-test="confirm-dialog"]').exists()).toBe(true)
    await w.get('[data-test="confirm-ok"]').trigger('click')
    await flushPromises()
    const inputs = w.findAll('input[type=number]')
    for (const inp of inputs) {
      expect((inp.element as HTMLInputElement).value).toBe('')
    }
  })

  it('全部清空 confirm 取消则保持原值', async () => {
    apiMocks.getPlatformQuotas.mockResolvedValueOnce({
      platform_quotas: [
        { platform: 'anthropic', daily_limit_usd: 10, weekly_limit_usd: 50, monthly_limit_usd: 100,
          daily_usage_usd: 0, weekly_usage_usd: 0, monthly_usage_usd: 0 },
      ],
    })
    const w = await mountAndOpen()
    const clearBtn = w.findAll('button').find((b) => b.text() === 'admin.users.platformQuota.clearAll')
    await clearBtn!.trigger('click')
    await flushPromises()
    expect(w.find('[data-test="confirm-dialog"]').exists()).toBe(true)
    await w.get('[data-test="confirm-cancel"]').trigger('click')
    await flushPromises()
    // anthropic daily 应保持 10（未被清空）
    const inputs = w.findAll('input[type=number]')
    const dailyVal = (inputs[0].element as HTMLInputElement).value
    expect(dailyVal).toBe('10')
  })

  it('未持久化平台的重置按钮处于禁用状态', async () => {
    const w = await mountAndOpen()
    const resetBtns = w.findAll('button').filter((b) => b.text() === '↻')
    expect(resetBtns.length).toBeGreaterThan(0)
    expect(resetBtns[0].attributes('disabled')).toBeDefined()
  })

  it('重置按钮 confirm 取消则不调用 API', async () => {
    apiMocks.getPlatformQuotas.mockResolvedValueOnce({
      platform_quotas: [
        { platform: 'anthropic', daily_limit_usd: 10, weekly_limit_usd: null, monthly_limit_usd: null,
          daily_usage_usd: 2, weekly_usage_usd: 0, monthly_usage_usd: 0 },
      ],
    })
    const w = await mountAndOpen()
    const resetBtns = w.findAll('button').filter((b) => b.text() === '↻')
    expect(resetBtns[0].attributes('disabled')).toBeUndefined()
    await resetBtns[0].trigger('click')
    await flushPromises()
    await w.get('[data-test="confirm-cancel"]').trigger('click')
    await flushPromises()
    expect(apiMocks.resetPlatformQuotaWindow).not.toHaveBeenCalled()
  })

  it('重置按钮 confirm 确认则调用 API', async () => {
    apiMocks.getPlatformQuotas.mockResolvedValueOnce({
      platform_quotas: [
        { platform: 'anthropic', daily_limit_usd: 10, weekly_limit_usd: null, monthly_limit_usd: null,
          daily_usage_usd: 2, weekly_usage_usd: 0, monthly_usage_usd: 0 },
      ],
    })
    const w = await mountAndOpen()
    const resetBtns = w.findAll('button').filter((b) => b.text() === '↻')
    await resetBtns[0].trigger('click') // 第一个是 anthropic.daily
    await flushPromises()
    await w.get('[data-test="confirm-ok"]').trigger('click')
    await flushPromises()
    expect(apiMocks.resetPlatformQuotaWindow).toHaveBeenCalledWith(99, 'anthropic', 'daily')
  })

  describe('subscription warning banner', () => {
    it('displays subscription warning when user has active subscription', async () => {
      const w = mount(UserPlatformQuotaModal, {
        props: {
          show: true,
          user: makeUser({
            subscriptions: [
              {
                id: 1, user_id: 99, group_id: 1, status: 'active',
                starts_at: '2026-01-01T00:00:00Z', expires_at: null,
                daily_usage_usd: 0, weekly_usage_usd: 0, monthly_usage_usd: 0,
                daily_window_start: null, weekly_window_start: null, monthly_window_start: null,
                created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z',
              } as UserSubscription,
            ],
          }),
        },
      })
      await flushPromises()
      expect(w.html()).toContain('admin.users.platformQuota.subscriptionWarning')
    })

    it('hides subscription warning when user has only expired subscriptions', async () => {
      const w = mount(UserPlatformQuotaModal, {
        props: {
          show: true,
          user: makeUser({
            subscriptions: [
              {
                id: 2, user_id: 99, group_id: 1, status: 'expired',
                starts_at: '2025-01-01T00:00:00Z', expires_at: '2025-12-31T00:00:00Z',
                daily_usage_usd: 0, weekly_usage_usd: 0, monthly_usage_usd: 0,
                daily_window_start: null, weekly_window_start: null, monthly_window_start: null,
                created_at: '2025-01-01T00:00:00Z', updated_at: '2025-12-31T00:00:00Z',
              } as UserSubscription,
            ],
          }),
        },
      })
      await flushPromises()
      expect(w.html()).not.toContain('admin.users.platformQuota.subscriptionWarning')
    })

    it('hides subscription warning when subscriptions is empty array', async () => {
      const w = mount(UserPlatformQuotaModal, {
        props: {
          show: true,
          user: makeUser({ subscriptions: [] }),
        },
      })
      await flushPromises()
      expect(w.html()).not.toContain('admin.users.platformQuota.subscriptionWarning')
    })
  })
})
