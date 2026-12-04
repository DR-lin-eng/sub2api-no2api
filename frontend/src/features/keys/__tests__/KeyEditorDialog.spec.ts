import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { computed, nextTick, ref } from 'vue'
import KeyEditorDialog from '../presentation/widgets/KeyEditorDialog.vue'
import { createEmptyKeyFormState, findInvalidIPLines, isValidIPOrCIDR } from '../presentation/keyEditorUtils'
import type { KeyEditorDialogContext } from '../presentation/keysPageContext'
import type { ApiKey } from '@/types'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, string | number>) => {
        if (!params) return key
        return Object.entries(params).reduce(
          (acc, [k, v]) => `${acc}:${k}=${v}`,
          key
        )
      }
    })
  }
})

const BaseDialogStub = {
  props: ['show', 'title', 'width', 'closeOnClickOutside'],
  emits: ['close'],
  template: `
    <div v-if="show" data-test="dialog-root" :data-width="width" :data-close-outside="String(closeOnClickOutside)">
      <div data-test="dialog-title">{{ title }}</div>
      <slot name="after-title" />
      <slot />
      <slot name="footer" />
    </div>
  `
}

const KeyGroupBindingsEditorStub = {
  props: ['modelValue', 'groupOptions', 'filterByProvider'],
  emits: ['update:modelValue'],
  template: '<div data-tour="key-form-group" />'
}

const SelectStub = {
  props: ['modelValue', 'options', 'placeholder'],
  emits: ['update:modelValue'],
  template: '<select data-test="status-select" :value="modelValue" />'
}

function makeSampleKey(overrides: Partial<ApiKey> = {}): ApiKey {
  return {
    id: 1,
    user_id: 1,
    key: 'sk-test-1234567890abcdef',
    name: 'Prod Key',
    group_id: 1,
    group_bindings: [{ group_id: 1, max_rate_multiplier: null }],
    status: 'active',
    ip_whitelist: [],
    ip_blacklist: [],
    last_used_at: null,
    last_used_ip: null,
    quota: 0,
    quota_used: 0,
    expires_at: null,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    concurrency_limit: 0,
    current_concurrency: 0,
    rate_limit_5h: 0,
    rate_limit_1d: 0,
    rate_limit_7d: 0,
    usage_5h: 0,
    usage_1d: 0,
    usage_7d: 0,
    window_5h_start: null,
    window_1d_start: null,
    window_7d_start: null,
    reset_5h_at: null,
    reset_1d_at: null,
    reset_7d_at: null,
    ...overrides
  }
}

function createContext(overrides: Partial<KeyEditorDialogContext> = {}) {
  const showCreateModal = ref(false)
  const showEditModal = ref(false)
  const selectedKey = ref<ApiKey | null>(null)
  const formData = ref(createEmptyKeyFormState())
  const openUseKeyAfterCreate = ref(true)
  const dirtyFlag = ref(false)
  const fetchCurrentIp = vi.fn().mockResolvedValue('203.0.113.42')
  const setExpirationDays = vi.fn((days: number) => {
    formData.value.expiration_preset = String(days) as '7' | '30' | '90'
    formData.value.expiration_date = '2027-01-03T12:00'
  })

  const context: KeyEditorDialogContext = {
    showCreateModal,
    showEditModal,
    selectedKey,
    formData,
    groupOptions: computed(() => []),
    customKeyError: computed(() => ''),
    statusOptions: computed(() => [
      { value: 'active', label: 'Active' },
      { value: 'inactive', label: 'Inactive' }
    ]),
    submitting: ref(false),
    openUseKeyAfterCreate,
    isFormDirty: computed(() => dirtyFlag.value),
    fetchCurrentIp,
    closeModals: vi.fn(),
    handleSubmit: vi.fn(),
    confirmResetQuota: vi.fn(),
    confirmResetRateLimit: vi.fn(),
    setExpirationDays,
    ...overrides
  }

  return { context, dirtyFlag, fetchCurrentIp, setExpirationDays }
}

function mountDialog(context: KeyEditorDialogContext) {
  return mount(KeyEditorDialog, {
    props: { context },
    global: {
      stubs: {
        BaseDialog: BaseDialogStub,
        KeyGroupBindingsEditor: KeyGroupBindingsEditorStub,
        Select: SelectStub
      }
    }
  })
}

describe('keyEditorUtils IP validation', () => {
  it('validates IPv4, IPv6, and CIDR notations accurately', () => {
    expect(isValidIPOrCIDR('192.168.1.10')).toBe(true)
    expect(isValidIPOrCIDR('10.0.0.0/24')).toBe(true)
    expect(isValidIPOrCIDR('2001:db8::1')).toBe(true)
    expect(isValidIPOrCIDR('2001:db8::/32')).toBe(true)
    expect(isValidIPOrCIDR('::1')).toBe(true)
    expect(isValidIPOrCIDR('256.0.0.1')).toBe(false)
    expect(isValidIPOrCIDR('192.168.1.1/33')).toBe(false)
    expect(isValidIPOrCIDR('not-an-ip')).toBe(false)
    expect(findInvalidIPLines('192.168.1.1\nbad-ip\n2001:db8::/129')).toEqual([
      'bad-ip',
      '2001:db8::/129'
    ])
  })
})

describe('KeyEditorDialog', () => {
  it('collapses advanced settings by default in create mode and preserves tour anchors', async () => {
    const { context } = createContext()
    const wrapper = mountDialog(context)

    context.showCreateModal.value = true
    await nextTick()

    expect(wrapper.get('[data-test="dialog-root"]').attributes('data-width')).toBe('normal')
    expect(wrapper.get('[data-test="key-advanced-toggle"]').attributes('aria-expanded')).toBe('false')
    expect(wrapper.get('[data-test="key-advanced-body"]').isVisible()).toBe(false)
    expect(wrapper.get('[data-test="key-advanced-summary"]').text()).toContain('keys.advancedSummaryNone')

    // Required onboarding & test anchors
    expect(wrapper.find('[data-tour="key-form-name"]').exists()).toBe(true)
    expect(wrapper.find('[data-tour="key-form-group"]').exists()).toBe(true)
    expect(wrapper.find('[data-tour="key-form-submit"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="key-concurrency-limit"]').exists()).toBe(true)
    expect(wrapper.find('#key-form').exists()).toBe(true)

    // Create mode footer checkbox remains visible when toggled off
    const checkbox = wrapper.get('[data-test="key-open-use-after-create"]')
    expect((checkbox.element as HTMLInputElement).checked).toBe(true)
    await checkbox.setValue(false)
    await nextTick()
    expect(wrapper.find('[data-test="key-open-use-after-create"]').exists()).toBe(true)
    expect(context.openUseKeyAfterCreate?.value).toBe(false)
  })

  it('auto-expands advanced settings in edit mode when limits exist and stays collapsed when none exist', async () => {
    const { context } = createContext()
    const wrapper = mountDialog(context)

    // Edit key WITH limits
    context.selectedKey.value = makeSampleKey({
      quota: 50,
      quota_used: 18.5,
      concurrency_limit: 5,
      rate_limit_5h: 5,
      rate_limit_1d: 15,
      rate_limit_7d: 40,
      usage_5h: 3.5
    })
    context.formData.value = {
      ...createEmptyKeyFormState(),
      name: 'Prod Key',
      quota: 50,
      concurrency_limit: 5,
      enable_rate_limit: true,
      rate_limit_5h: 5,
      rate_limit_1d: 15,
      rate_limit_7d: 40
    }
    context.showEditModal.value = true
    await nextTick()

    expect(wrapper.get('[data-test="dialog-root"]').attributes('data-width')).toBe('medium')
    expect(wrapper.get('[data-test="key-advanced-toggle"]').attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('[data-test="key-advanced-body"]').isVisible()).toBe(true)
    expect(wrapper.get('[data-test="key-advanced-summary"]').text()).toContain('keys.summaryBadgeQuota:amount=50')
    expect(wrapper.get('[data-test="key-advanced-summary"]').text()).toContain('keys.summaryBadgeConcurrency:count=5')
    expect(wrapper.get('[data-test="key-advanced-summary"]').text()).toContain('keys.summaryBadgeRateLimit')

    // Close and open edit mode for key WITHOUT limits
    context.showEditModal.value = false
    await nextTick()
    context.selectedKey.value = makeSampleKey()
    context.formData.value = { ...createEmptyKeyFormState(), name: 'Simple Key' }
    context.showEditModal.value = true
    await nextTick()

    expect(wrapper.get('[data-test="key-advanced-toggle"]').attributes('aria-expanded')).toBe('false')
    expect(wrapper.get('[data-test="key-advanced-body"]').isVisible()).toBe(false)
    expect(wrapper.get('[data-test="key-advanced-summary"]').text()).toContain('keys.advancedSummaryNone')
  })

  it('supports quota chips, 3-column rate limit warnings, expiration readable mode, IP validation, and current IP fill', async () => {
    const { context, dirtyFlag, fetchCurrentIp } = createContext()
    const wrapper = mountDialog(context)

    context.showCreateModal.value = true
    await nextTick()

    // Expand advanced settings
    await wrapper.get('[data-test="key-advanced-toggle"]').trigger('click')
    await nextTick()
    expect(wrapper.get('[data-test="dialog-root"]').attributes('data-width')).toBe('medium')

    // Quota chip selection
    await wrapper.get('[data-test="key-quota-chip-50"]').trigger('click')
    expect(context.formData.value.quota).toBe(50)

    // Rate limit accessible switch + soft warning when 5h > 1d
    const rateSwitch = wrapper.get('[data-test="key-rate-limit-switch"]')
    expect(rateSwitch.attributes('role')).toBe('switch')
    expect(rateSwitch.attributes('aria-checked')).toBe('false')
    await rateSwitch.trigger('click')
    await nextTick()
    expect(rateSwitch.attributes('aria-checked')).toBe('true')

    await wrapper.get('[data-test="key-rate-limit-5h"]').setValue('20')
    await wrapper.get('[data-test="key-rate-limit-1d"]').setValue('10')
    await wrapper.get('[data-test="key-rate-limit-7d"]').setValue('60')
    await nextTick()

    const warning = wrapper.get('[data-test="key-rate-limit-warning"]').text()
    expect(warning).toContain('keys.rateLimitWarn5hGt1d')
    expect(warning).toContain('keys.rateLimitWarn7dGtQuota')

    // Expiration toggle defaults to readable preset and reveals datetime-local only on custom
    await wrapper.get('[data-test="key-expiration-switch"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-test="key-expiration-readable"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="key-expiration-custom-input"]').exists()).toBe(false)

    await wrapper.get('[data-test="key-expiration-preset-custom"]').trigger('click')
    await nextTick()
    const customInput = wrapper.get('[data-test="key-expiration-custom-input"]')
    expect(customInput.attributes('min')).toBeTruthy()

    // IP restriction inline validation + current IP fill
    await wrapper.get('[data-test="key-ip-switch"]').trigger('click')
    await nextTick()
    await wrapper.get('[data-test="key-ip-whitelist"]').setValue('not-valid-ip')
    await nextTick()
    expect(wrapper.get('[data-test="key-ip-whitelist-error"]').text()).toContain('not-valid-ip')

    await wrapper.get('[data-test="key-ip-whitelist"]').setValue('')
    await wrapper.get('[data-test="key-fill-current-ip"]').trigger('click')
    await flushPromises()
    expect(fetchCurrentIp).toHaveBeenCalledTimes(1)
    expect(context.formData.value.ip_whitelist).toBe('203.0.113.42')
    expect(wrapper.find('[data-test="key-ip-whitelist-error"]').exists()).toBe(false)

    // Dirty state disables click-outside close and renders dirty badge
    dirtyFlag.value = true
    await nextTick()
    expect(wrapper.get('[data-test="key-editor-dirty-badge"]').exists()).toBe(true)
    expect(wrapper.get('[data-test="dialog-root"]').attributes('data-close-outside')).toBe('false')
  })
})
