import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import PaymentProviderDialog from '@/features/billing/presentation/widgets/PaymentProviderDialog.vue'
import { STRIPE_SDK_API_VERSION } from '@/features/billing/presentation/providerConfigSignals'
import type { ProviderInstance } from '@/features/billing/paymentContracts'

const showError = vi.hoisted(() => vi.fn())

const messages: Record<string, string> = {
  'admin.settings.payment.providerConfig': 'Credentials',
  'admin.settings.payment.modeAsync': 'Async payment',
  'admin.settings.payment.modeSync': 'Synchronous redirect (popup)',
  'admin.settings.payment.modeQRCode': 'QR Code',
  'admin.settings.payment.easypayCustomMethods': 'Custom EasyPay methods',
  'admin.settings.payment.easypayCustomMethodsHint': 'Add provider-specific EasyPay type values.',
  'admin.settings.payment.addCustomMethod': 'Add method',
  'admin.settings.payment.customMethodType': 'Payment type',
  'admin.settings.payment.customMethodUpstreamType': 'Upstream type',
  'admin.settings.payment.customMethodDisplayName': 'Display name',
  'admin.settings.payment.customMethodDisplayNamePlaceholder': '信用卡',
  'admin.settings.payment.paymentGuideTrigger': 'View payment guide',
  'admin.settings.payment.alipayGuideSummary': 'Desktop prefers QR precreate and falls back to cashier; mobile prefers WAP checkout.',
  'admin.settings.payment.wxpayGuideSummary': 'Desktop prefers Native QR; mobile routes to JSAPI or H5 based on browser context.',
  'admin.settings.payment.airwallexGuideSummary': 'Use Payment Acceptance read/write only.',
  'admin.settings.payment.stripeWebhookHint': 'Configure Stripe webhook.',
  'admin.settings.payment.stripeWebhookApiVersionHint': 'Use Stripe API version {version}.',
  'admin.settings.payment.airwallexWebhookHint': 'Select payment_intent.succeeded and use the latest stable API version.',
}

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, string>) => {
      const message = messages[key] ?? key
      if (!params) return message
      return Object.entries(params).reduce(
        (value, [name, replacement]) => value.replaceAll(`{${name}}`, replacement),
        message,
      )
    },
  }),
}))

vi.mock('@/core/stores/appStore', () => ({
  useAppStore: () => ({ showError }),
}))

function providerFactory(overrides: Partial<ProviderInstance> = {}): ProviderInstance {
  return {
    id: 1,
    provider_key: 'airwallex',
    name: 'Airwallex',
    config: {},
    supported_types: ['airwallex'],
    enabled: true,
    payment_mode: '',
    refund_enabled: false,
    allow_user_refund: false,
    limits: '',
    sort_order: 0,
    ...overrides,
  }
}

function mountDialog(options: { editing?: ProviderInstance | null } = {}) {
  return mount(PaymentProviderDialog, {
    props: {
      show: true,
      saving: false,
      editing: options.editing ?? null,
      allKeyOptions: [
        { value: 'easypay', label: 'EasyPay' },
        { value: 'alipay', label: 'Alipay' },
        { value: 'wxpay', label: 'WeChat Pay' },
        { value: 'stripe', label: 'Stripe' },
        { value: 'airwallex', label: 'Airwallex' },
      ],
      enabledKeyOptions: [
        { value: 'easypay', label: 'EasyPay' },
        { value: 'alipay', label: 'Alipay' },
        { value: 'wxpay', label: 'WeChat Pay' },
        { value: 'airwallex', label: 'Airwallex' },
      ],
      allPaymentTypes: [
        { value: 'alipay', label: 'Alipay' },
        { value: 'wxpay', label: 'WeChat Pay' },
      ],
      redirectLabel: 'Redirect',
    },
    global: {
      stubs: {
        BaseDialog: {
          template: '<div><slot /><slot name="footer" /></div>',
        },
        Select: {
          props: ['modelValue', 'options', 'disabled'],
          template: '<div />',
        },
        ToggleSwitch: {
          template: '<div />',
        },
      },
    },
  })
}

describe('PaymentProviderDialog payment guide', () => {
  it.each(['', 'popup', 'api', 'redirect', 'qrcode', 'async'])('preserves EasyPay mode %s when saving unrelated changes', async (paymentMode) => {
    const provider = providerFactory({
      provider_key: 'easypay',
      name: 'EasyPay',
      config: { pid: 'pid-1', apiBase: 'https://pay.example.com' },
      supported_types: ['alipay', 'wxpay'],
      payment_mode: paymentMode,
    })
    const wrapper = mountDialog({ editing: provider })
    await nextTick()

    expect(wrapper.text()).toContain('Async payment')
    expect(wrapper.text()).toContain('Synchronous redirect (popup)')
    expect(wrapper.text()).toContain('QR Code')
    await wrapper.find('form').trigger('submit.prevent')

    expect(wrapper.emitted('save')?.[0]?.[0]).toMatchObject({ payment_mode: paymentMode })
  })

  it('allows an explicit switch from synchronous to async payment and back', async () => {
    const provider = providerFactory({
      provider_key: 'easypay',
      config: { pid: 'pid-1', apiBase: 'https://pay.example.com' },
      payment_mode: 'popup',
    })
    const wrapper = mountDialog({ editing: provider })
    await nextTick()

    const asyncButton = wrapper.findAll('button').find(button => button.text() === 'Async payment')!
    const syncButton = wrapper.findAll('button').find(button => button.text() === 'Synchronous redirect (popup)')!
    expect(syncButton.classes()).toContain('bg-primary-500')
    await asyncButton.trigger('click')
    await wrapper.find('form').trigger('submit.prevent')
    expect(wrapper.emitted('save')?.[0]?.[0]).toMatchObject({ payment_mode: 'async' })
    await syncButton.trigger('click')
    await wrapper.find('form').trigger('submit.prevent')
    expect(wrapper.emitted('save')?.[1]?.[0]).toMatchObject({ payment_mode: 'popup' })
  })

  it('shows no payment guide for providers without a flow guide', () => {
    const wrapper = mountDialog()

    expect(wrapper.text()).not.toContain(messages['admin.settings.payment.alipayGuideSummary'])
    expect(wrapper.text()).not.toContain(messages['admin.settings.payment.wxpayGuideSummary'])
    expect(wrapper.find('button[title="View payment guide"]').exists()).toBe(false)
  })

  it.each([
    ['alipay', 'admin.settings.payment.alipayGuideSummary'],
    ['wxpay', 'admin.settings.payment.wxpayGuideSummary'],
    ['airwallex', 'admin.settings.payment.airwallexGuideSummary'],
  ])('shows the payment guide summary for %s', async (providerKey, summaryKey) => {
    const wrapper = mountDialog()

    ;(wrapper.vm as unknown as { reset: (key: string) => void }).reset(providerKey)
    await nextTick()

    expect(wrapper.text()).toContain(messages[summaryKey])
    expect(wrapper.find('button[title="View payment guide"]').exists()).toBe(true)
  })

  it('shows Airwallex webhook event and API version guidance with the webhook URL', async () => {
    const wrapper = mountDialog()

    ;(wrapper.vm as unknown as { reset: (key: string) => void }).reset('airwallex')
    await nextTick()

    expect(wrapper.text()).toContain(messages['admin.settings.payment.airwallexWebhookHint'])
    expect(wrapper.text()).toContain('/api/v1/payment/webhook/airwallex')
  })

  it('shows Stripe webhook API version guidance with the integrated SDK version', async () => {
    const wrapper = mountDialog()

    ;(wrapper.vm as unknown as { reset: (key: string) => void }).reset('stripe')
    await nextTick()

    expect(wrapper.text()).toContain(messages['admin.settings.payment.stripeWebhookHint'])
    expect(wrapper.text()).toContain(`Use Stripe API version ${STRIPE_SDK_API_VERSION}.`)
    expect(wrapper.text()).toContain('/api/v1/payment/webhook/stripe')
  })

  it('keeps OKX credentials on edit and emits the configured asset without a webhook', async () => {
    const wrapper = mountDialog({ editing: providerFactory({
      provider_key: 'okx', config: { uid: '987654321234567891', asset: 'USDC', currency: 'USD', region: 'global' },
      supported_types: ['crypto_okx_usdc'],
    }) })
    expect(wrapper.findAll('input[type="password"]')).toHaveLength(3)
    await wrapper.get('form').trigger('submit.prevent')
    const saved = wrapper.emitted('save')?.[0]?.[0] as ProviderInstance
    expect(saved.supported_types).toEqual(['crypto_okx_usdc'])
    expect(saved.config.uid).toBe('987654321234567891')
    expect(saved.config).not.toHaveProperty('passphrase')
    expect(saved.config).not.toHaveProperty('notifyUrl')
  })

  it('restores live pricing without clearing stored Binance credentials', async () => {
    const wrapper = mountDialog({
      editing: providerFactory({
        provider_key: 'binancepay',
        supported_types: ['binancepay'],
        config: {
          currency: 'USD', fixedRate: '1.05', feeRate: '2',
          notifyUrl: 'https://pay.example.com/api/v1/payment/webhook/binancepay',
          returnUrl: 'https://pay.example.com/payment/result',
        },
      }),
    })
    expect(wrapper.findAll('input[type="password"]')).toHaveLength(2)
    await wrapper.get('[data-field="fixedRate"] input').setValue('')
    await wrapper.get('[data-field="feeRate"] input').setValue('0')
    await wrapper.find('form').trigger('submit.prevent')
    const saved = wrapper.emitted('save')?.[0]?.[0] as ProviderInstance
    expect(saved.config).toEqual({
      currency: 'USD', fixedRate: '', feeRate: '0',
      notifyUrl: 'https://pay.example.com/api/v1/payment/webhook/binancepay',
      returnUrl: 'https://pay.example.com/payment/result',
    })
    expect(saved.refund_enabled).toBe(false)
    expect(saved.supported_types).toEqual(['binancepay'])
  })

  it('saves the BEpusdt network as a distinct method and rejects invalid prices', async () => {
    const wrapper = mountDialog({
      editing: providerFactory({
        provider_key: 'bepusdt', config: { apiBase: 'https://pay.example.com', tradeType: 'usdc.polygon' },
      }),
    })
    await wrapper.get('[data-field="fixedRate"] input').setValue('-1')
    await wrapper.find('form').trigger('submit.prevent')
    expect(wrapper.emitted('save')).toBeUndefined()
    await wrapper.get('[data-field="fixedRate"] input').setValue('7.05')
    await wrapper.find('form').trigger('submit.prevent')
    expect(wrapper.emitted('save')?.[0]?.[0]).toMatchObject({
      supported_types: ['crypto_usdc_polygon'], config: { fixedRate: '7.05', feeRate: '' },
    })
  })

  it('emits an empty Airwallex accountId when the admin clears it', async () => {
    const provider = providerFactory({
      config: {
        clientId: 'cid_123',
        apiBase: 'https://api.airwallex.com/api/v1',
        countryCode: 'CN',
        currency: 'CNY',
        accountId: 'acct_123',
      },
    })
    const wrapper = mountDialog({ editing: provider })

    await nextTick()

    const accountIdInput = wrapper
      .findAll('input[type="text"]')
      .find(input => (input.element as HTMLInputElement).value === 'acct_123')
    if (!accountIdInput) throw new Error('accountId input not found')

    await accountIdInput.setValue('')
    await wrapper.find('form').trigger('submit.prevent')

    const payload = wrapper.emitted('save')?.[0]?.[0] as { config: Record<string, string> }
    expect(payload.config.accountId).toBe('')
  })

  it('serializes EasyPay custom methods and adds them to supported_types', async () => {
    const provider = providerFactory({
      provider_key: 'easypay',
      name: 'EasyPay',
      config: {
        pid: 'pid-1',
        apiBase: 'https://pay.example.com',
        notifyUrl: 'https://example.com/api/v1/payment/webhook/easypay',
        returnUrl: 'https://example.com/payment/result',
      },
      supported_types: ['alipay', 'wxpay'],
      payment_mode: 'qrcode',
    })
    const wrapper = mountDialog({ editing: provider })

    await nextTick()

    await wrapper.find('button.btn-sm').trigger('click')
    await nextTick()

    const inputs = wrapper.findAll('input[type="text"]')
    const customTypeInputs = inputs.filter(input => (input.element as HTMLInputElement).placeholder === 'credit_card')
    const ldcTypeInput = customTypeInputs[0]
    const upstreamTypeInput = customTypeInputs[1]
    const displayNameInput = inputs.find(input => (input.element as HTMLInputElement).placeholder === '信用卡')
    if (!ldcTypeInput || !upstreamTypeInput || !displayNameInput) {
      throw new Error('custom method inputs not found')
    }

    await ldcTypeInput.setValue('ldc')
    await upstreamTypeInput.setValue('epay')
    await displayNameInput.setValue('LDC')
    await wrapper.find('form').trigger('submit.prevent')

    const payload = wrapper.emitted('save')?.[0]?.[0] as {
      config: Record<string, string>
      supported_types: string[]
    }
    expect(payload.config.customMethods).toBe('[{"type":"ldc","upstreamType":"epay","displayName":"LDC"}]')
    expect(payload.supported_types).toEqual(['alipay', 'wxpay', 'ldc'])
  })

  it('rejects custom EasyPay method types with built-in payment prefixes', async () => {
    const provider = providerFactory({
      provider_key: 'easypay',
      name: 'EasyPay',
      config: {
        pid: 'pid-1',
        apiBase: 'https://pay.example.com',
        notifyUrl: 'https://example.com/api/v1/payment/webhook/easypay',
        returnUrl: 'https://example.com/payment/result',
      },
      supported_types: ['alipay', 'wxpay'],
      payment_mode: 'qrcode',
    })
    const wrapper = mountDialog({ editing: provider })

    await nextTick()

    await wrapper.find('button.btn-sm').trigger('click')
    await nextTick()

    const inputs = wrapper.findAll('input[type="text"]')
    const customTypeInputs = inputs.filter(input => (input.element as HTMLInputElement).placeholder === 'credit_card')
    const typeInput = customTypeInputs[0]
    const upstreamTypeInput = customTypeInputs[1]
    const displayNameInput = inputs.find(input => (input.element as HTMLInputElement).placeholder === '信用卡')
    if (!typeInput || !upstreamTypeInput || !displayNameInput) {
      throw new Error('custom method inputs not found')
    }

    await typeInput.setValue('alipay_hk')
    await upstreamTypeInput.setValue('hkpay')
    await displayNameInput.setValue('Hong Kong Alipay')
    await wrapper.find('form').trigger('submit.prevent')

    expect(wrapper.emitted('save')).toBeUndefined()
    await vi.waitFor(() =>
      expect(showError).toHaveBeenCalledWith(
        'admin.settings.payment.validationEasyPayCustomMethodPrefixReserved',
      ),
    )
  })
})
