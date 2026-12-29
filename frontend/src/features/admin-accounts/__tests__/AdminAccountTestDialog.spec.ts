import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { clearTokenMemory, setAccessToken } from '@/core/networks/tokenStore'
import AccountTestModal from '@/features/admin-accounts/presentation/widgets/AdminAccountTestDialog.vue'

const { getAvailableModels, copyToClipboard } = vi.hoisted(() => ({
  getAvailableModels: vi.fn(),
  copyToClipboard: vi.fn()
}))

vi.mock('@/features/admin-accounts/data/datasources/adminAccountQueries', () => ({
  getAvailableModels
}))

vi.mock('@/common/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard
  })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  const messages: Record<string, string> = {
    'admin.accounts.imagePromptDefault': 'Generate a cute orange cat astronaut sticker on a clean pastel background.'
  }
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, string | number>) => {
        if (key === 'admin.accounts.imageReceived' && params?.count) {
          return `received-${params.count}`
        }
        return messages[key] || key
      }
    })
  }
})

function createStreamResponse(lines: string[]) {
  const encoder = new TextEncoder()
  const chunks = lines.map((line) => encoder.encode(line))
  let index = 0

  return {
    ok: true,
    body: {
      getReader: () => ({
        read: vi.fn().mockImplementation(async () => {
          if (index < chunks.length) {
            return { done: false, value: chunks[index++] }
          }
          return { done: true, value: undefined }
        })
      })
    }
  } as Response
}

function mountModal(account: Record<string, unknown> = {
  id: 42,
  name: 'Gemini Image Test',
  platform: 'gemini',
  type: 'apikey',
  status: 'active'
}, realSelect = false) {
  return mount(AccountTestModal, {
    props: {
      show: false,
      account
    } as any,
    global: {
      stubs: {
        BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' },
        ...(realSelect ? {} : { Select: { template: '<div class="select-stub"></div>' } }),
        TextArea: {
          props: ['modelValue'],
          emits: ['update:modelValue'],
          template: '<textarea class="textarea-stub" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />'
        },
        Icon: true
      }
    }
  })
}

describe('AccountTestModal', () => {
  beforeEach(() => {
    getAvailableModels.mockResolvedValue([
      { id: 'gemini-2.0-flash', display_name: 'Gemini 2.0 Flash' },
      { id: 'gemini-2.5-flash-image', display_name: 'Gemini 2.5 Flash Image' },
      { id: 'gemini-3.1-flash-image', display_name: 'Gemini 3.1 Flash Image' }
    ])
    copyToClipboard.mockReset()
    setAccessToken('test-token')
    Object.defineProperty(globalThis, 'localStorage', {
      value: {
        getItem: vi.fn(() => null),
        setItem: vi.fn(),
        removeItem: vi.fn(),
        clear: vi.fn()
      },
      configurable: true
    })
    global.fetch = vi.fn().mockResolvedValue(
      createStreamResponse([
        'data: {"type":"test_start","model":"gemini-2.5-flash-image"}\n',
        'data: {"type":"image","image_url":"data:image/png;base64,QUJD","mime_type":"image/png"}\n',
        'data: {"type":"test_complete","success":true}\n'
      ])
    ) as any
  })

  afterEach(() => {
    clearTokenMemory()
    vi.restoreAllMocks()
  })

  it('tests Seedance access without a paid model request', async () => {
    getAvailableModels.mockClear()
    const wrapper = mountModal({ id: 42, name: 'Ark', platform: 'multimodal', type: 'apikey', credentials: { media_protocol: 'ark' } })
    await wrapper.setProps({ show: true })
    expect(wrapper.get('[data-testid="media-probe-hint"]').text()).toContain('admin.accounts.multimodal.probeArk')
    expect(getAvailableModels).not.toHaveBeenCalled()
    expect(wrapper.find('textarea').exists()).toBe(false)
    global.fetch = vi.fn().mockResolvedValue(createStreamResponse([
      'data: {"type":"test_start"}\n',
      'data: {"type":"content","text":"connected"}\n',
      'data: {"type":"test_complete","success":true}\n',
    ])) as any
    await (wrapper.vm as any).startTest()
    const request = (global.fetch as any).mock.calls[0][1]
    expect(JSON.parse(request.body)).toMatchObject({ model_id: '', prompt: '' })
    expect(wrapper.text()).toContain('admin.accounts.multimodal.probeSuccess')
  })

  it.each(['gif', 'svg'])('tests 2.6 %s files through the account page dialog', async (format) => {
    getAvailableModels.mockResolvedValue([{ id: 'gpt-image-2.6-sunburst', display_name: 'Sunburst 2.6' }])
    const wrapper = mountModal({ id: 42, name: 'Native Images', platform: 'openai', type: 'apikey', status: 'active' })
    await wrapper.setProps({ show: true })
    await flushPromises()
    ;(wrapper.vm as any).selectedModelId = 'gpt-image-2.6-sunburst'
    await flushPromises()
    await wrapper.get('[data-testid="image-output-format"]').setValue(format)
    await (wrapper.vm as any).startTest()
    const request = (global.fetch as any).mock.calls[0][1]
    expect(JSON.parse(request.body)).toMatchObject({ model_id: 'gpt-image-2.6-sunburst', output_format: format, mode: 'default' })
    if (format === 'gif') expect(JSON.parse(request.body)).toMatchObject({ frame_count: 9, frame_duration_ms: 200 })
    wrapper.unmount()
  })

  it('submits a manually entered model when the catalog is empty and shows its mapped image options', async () => {
    getAvailableModels.mockResolvedValue([])
    const wrapper = mountModal({
      id: 42,
      name: 'Native Images',
      platform: 'openai',
      type: 'apikey',
      status: 'active',
      credentials: {
        model_mapping: { 'paint-*': 'gpt-image-2.5-flare', 'paint-pro-*': '  gpt-image-2.6-sunburst  ' },
      },
      extra: { openai_passthrough: false, openai_oauth_passthrough: true },
    }, true)
    await wrapper.setProps({ show: true })
    await flushPromises()
    expect(wrapper.text()).toContain('admin.accounts.emptyTestModelsHint')

    const startButton = wrapper.findAll('button').find(button => button.text().includes('admin.accounts.startTest'))!
    expect(startButton.attributes('disabled')).toBeDefined()
    try {
      await wrapper.get('button.select-trigger').trigger('click')
      const input = document.body.querySelector<HTMLInputElement>('.select-search-input')!
      input.value = ' paint-pro-natural '
      input.dispatchEvent(new Event('input'))
      await flushPromises()
      const custom = document.body.querySelector<HTMLElement>('[role="option"]')!
      expect(custom.textContent).toContain('"paint-pro-natural"')
      custom.click()
      await flushPromises()

      expect(startButton.attributes('disabled')).toBeUndefined()
      await wrapper.get('[data-testid="image-output-format"]').setValue('gif')
      await wrapper.get('textarea.textarea-stub').setValue('draw a small green circle')
      await startButton.trigger('click')
      await flushPromises()

      expect(global.fetch).toHaveBeenCalledTimes(1)
      const [, request] = vi.mocked(global.fetch).mock.calls[0]
      expect(JSON.parse(String(request?.body))).toMatchObject({
        model_id: 'paint-pro-natural',
        prompt: 'draw a small green circle',
        mode: 'default',
        output_format: 'gif',
      })
    } finally {
      wrapper.unmount()
    }
  })

  it('gemini 图片模型测试会携带提示词并渲染图片预览', async () => {
    const wrapper = mountModal()
    await wrapper.setProps({ show: true })
    await flushPromises()

    const promptInput = wrapper.find('textarea.textarea-stub')
    expect(promptInput.exists()).toBe(true)
    await promptInput.setValue('draw a tiny orange cat astronaut')

    const buttons = wrapper.findAll('button')
    const startButton = buttons.find((button) => button.text().includes('admin.accounts.startTest'))
    expect(startButton).toBeTruthy()

    await startButton!.trigger('click')
    await flushPromises()
    await flushPromises()

    expect(global.fetch).toHaveBeenCalledTimes(1)
    const [, request] = (global.fetch as any).mock.calls[0]
    expect(request.headers.Authorization).toBe('Bearer test-token')
    expect(JSON.parse(request.body)).toEqual({
      model_id: 'gemini-3.1-flash-image',
      prompt: 'draw a tiny orange cat astronaut'
    })

    const preview = wrapper.find('img[alt="test-image-1"]')
    expect(preview.exists()).toBe(true)
    expect(preview.attributes('src')).toBe('data:image/png;base64,QUJD')
  })

  it('内存中没有 access token 时不会发送测试请求', async () => {
    clearTokenMemory()
    const wrapper = mountModal()
    await wrapper.setProps({ show: true })
    await flushPromises()

    const startButton = wrapper
      .findAll('button')
      .find((button) => button.text().includes('admin.accounts.startTest'))
    expect(startButton).toBeTruthy()

    await startButton!.trigger('click')
    await flushPromises()

    expect(global.fetch).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('Authentication required')
  })

  it('grok 账号测试默认选择 Grok 模型', async () => {
    getAvailableModels.mockResolvedValue([
      { id: 'grok-4.3', display_name: 'Grok 4.3' },
      { id: 'grok-build-0.1', display_name: 'Grok Build 0.1' }
    ])
    global.fetch = vi.fn().mockResolvedValue(
      createStreamResponse([
        'data: {"type":"test_start","model":"grok-4.3"}\n',
        'data: {"type":"content","text":"ok"}\n',
        'data: {"type":"test_complete","success":true}\n'
      ])
    ) as any

    const wrapper = mountModal({
      id: 13,
      name: 'Grok Account',
      platform: 'grok',
      type: 'oauth',
      status: 'active'
    })
    await wrapper.setProps({ show: true })
    await flushPromises()

    const buttons = wrapper.findAll('button')
    const startButton = buttons.find((button) => button.text().includes('admin.accounts.startTest'))
    expect(startButton).toBeTruthy()

    await startButton!.trigger('click')
    await flushPromises()

    expect(global.fetch).toHaveBeenCalledTimes(1)
    const [, request] = (global.fetch as any).mock.calls[0]
    expect(JSON.parse(request.body)).toEqual({
      model_id: 'grok-4.3',
      prompt: ''
    })
  })

  it('OpenAI Compact 探测会携带 compact 测试模式', async () => {
    getAvailableModels.mockResolvedValue([
      { id: 'gpt-5.4', display_name: 'GPT-5.4' }
    ])
    global.fetch = vi.fn().mockResolvedValue(
      createStreamResponse([
        'data: {"type":"test_complete","success":true}\n'
      ])
    ) as any

    const wrapper = mountModal({
      id: 42,
      name: 'OpenAI OAuth',
      platform: 'openai',
      type: 'oauth',
      status: 'active'
    })
    await wrapper.setProps({ show: true })
    await flushPromises()

    expect((wrapper.vm as any).openAITestModeOptions.map((option: { value: string }) => option.value))
      .toEqual(['default', 'compact'])
    ;(wrapper.vm as any).selectedModelId = 'gpt-5.4'
    ;(wrapper.vm as any).testMode = 'compact'
    await (wrapper.vm as any).startTest()
    await flushPromises()

    expect(global.fetch).toHaveBeenCalledTimes(1)
    const [, request] = (global.fetch as any).mock.calls[0]
    expect(JSON.parse(request.body)).toMatchObject({
      model_id: 'gpt-5.4',
      prompt: '',
      mode: 'compact'
    })
  })

  it.each([
    ['responses', 'custom responses prompt'],
    ['chat_completions', 'custom chat prompt']
  ] as const)('OpenAI API Key 可选择 %s 并携带自定义提示词', async (mode, prompt) => {
    getAvailableModels.mockResolvedValue([
      { id: 'gpt-5.4', display_name: 'GPT-5.4' }
    ])
    const wrapper = mountModal({
      id: 43,
      name: 'OpenAI API Key',
      platform: 'openai',
      type: 'apikey',
      status: 'active'
    })
    await wrapper.setProps({ show: true })
    await flushPromises()

    expect((wrapper.vm as any).openAITestModeOptions.map((option: { value: string }) => option.value))
      .toEqual(['default', 'responses', 'chat_completions', 'compact'])
    ;(wrapper.vm as any).selectedModelId = 'gpt-5.4'
    ;(wrapper.vm as any).testMode = mode
    ;(wrapper.vm as any).testPrompt = prompt
    await (wrapper.vm as any).startTest()
    await flushPromises()

    expect(global.fetch).toHaveBeenCalledTimes(1)
    const [, request] = (global.fetch as any).mock.calls[0]
    expect(JSON.parse(request.body)).toMatchObject({
      model_id: 'gpt-5.4',
      prompt,
      mode
    })
  })
})
