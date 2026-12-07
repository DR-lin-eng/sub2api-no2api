import { describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import type { GroupPlatform } from '@/types'

const { copyToClipboardMock } = vi.hoisted(() => ({
  copyToClipboardMock: vi.fn().mockResolvedValue(true)
}))

vi.mock('@/features/keys/data/datasources/codexCatalogDatasource', () => ({ fetchCodexModelsManifest: vi.fn() }))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string) => key
  })
}))

vi.mock('@/common/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard: copyToClipboardMock
  })
}))

import UseKeyModal from '../presentation/widgets/UseKeyDialog.vue'

interface MountOptions {
  platform: GroupPlatform | null
  apiKey?: string
  baseUrl?: string
  claudeCodeOnly?: boolean
  allowMessagesDispatch?: boolean
  justCreated?: boolean
  siteName?: string
}

function mountUseKeyDialog(options: MountOptions) {
  return mount(UseKeyModal, {
    props: {
      show: true,
      apiKey: options.apiKey ?? 'sk-test',
      baseUrl: options.baseUrl ?? 'https://example.com/v1',
      platform: options.platform,
      claudeCodeOnly: options.claudeCodeOnly,
      allowMessagesDispatch: options.allowMessagesDispatch,
      justCreated: options.justCreated,
      siteName: options.siteName
    },
    global: {
      stubs: {
        BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' },
        Icon: { template: '<span />' }
      }
    }
  })
}

const codeTexts = (wrapper: VueWrapper) =>
  wrapper.findAll('pre code').map((code) => code.text())

const clickButtonContaining = async (wrapper: VueWrapper, label: string) => {
  const btn = wrapper.findAll('button').find((b) => b.text().includes(label))
  expect(btn, `Expected button containing "${label}"`).toBeDefined()
  await btn!.trigger('click')
  await nextTick()
}

describe('UseKeyModal', () => {
  it('restricts tabs for claudeCodeOnly and native TypeSafe groups', async () => {
    const wrapper = mountUseKeyDialog({ platform: 'anthropic', apiKey: 'fixture-key' })
    const tabLabels = () => wrapper.findAll('button').map((b) => b.text())

    expect(tabLabels()).toContain('keys.useKeyModal.cliTabs.opencode')
    expect(tabLabels()).toContain('keys.useKeyModal.cliTabs.guiClients')

    await wrapper.setProps({ claudeCodeOnly: true })
    expect(tabLabels()).toContain('keys.useKeyModal.cliTabs.claudeCode')
    expect(tabLabels()).not.toContain('keys.useKeyModal.cliTabs.opencode')
    expect(tabLabels()).not.toContain('keys.useKeyModal.cliTabs.guiClients')

    await wrapper.setProps({ platform: 'openai' })
    expect(wrapper.find('pre code').text()).toContain('ANTHROPIC_BASE_URL')
    await wrapper.setProps({ claudeCodeOnly: false })
    expect(tabLabels()).toContain('keys.useKeyModal.cliTabs.codexCli')
    wrapper.unmount()

    const tsWrapper = mountUseKeyDialog({
      platform: 'typesafe',
      apiKey: 'fixture-key',
      baseUrl: 'https://example.com/root/v1'
    })
    expect(tsWrapper.find('pre code').text()).toContain('https://example.com/root/v1/systemone')
    expect(tsWrapper.text()).not.toContain('keys.useKeyModal.cliTabs.guiClients')
    await clickButtonContaining(tsWrapper, 'Windows CMD')
    expect(tsWrapper.find('pre code').text()).toContain(String.raw`\"model\":\"jev-latest\"`)
    await clickButtonContaining(tsWrapper, 'PowerShell')
    expect(tsWrapper.find('pre code').text()).toContain('Invoke-RestMethod -Method Post')
    tsWrapper.unmount()
  })

  it('shows post-create ready banner with quick copy when justCreated is true', async () => {
    copyToClipboardMock.mockClear()
    const wrapper = mountUseKeyDialog({
      platform: 'anthropic',
      apiKey: 'sk-fresh-created-1234',
      justCreated: true
    })

    expect(wrapper.find('[data-test="use-key-created-banner"]').exists()).toBe(true)
    expect(wrapper.get('[data-test="use-key-created-banner"]').text()).toContain('sk-fresh-created-1234')
    await wrapper.get('[data-test="use-key-banner-copy"]').trigger('click')
    expect(copyToClipboardMock).toHaveBeenCalledWith('sk-fresh-created-1234', 'keys.copied')
    wrapper.unmount()
  })

  it('renders GUI Clients (Cherry Studio / Chatbox deep links), IDE/Agent guides, and Python/Node SDK snippets', async () => {
    copyToClipboardMock.mockClear()
    const wrapper = mountUseKeyDialog({
      platform: 'anthropic',
      apiKey: 'sk-gui-test-key',
      baseUrl: 'https://gw.example.com/v1',
      siteName: 'Sub2API'
    })

    // GUI Clients tab
    await wrapper.get('[data-test="use-key-tab-gui"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-test="use-key-gui-panel"]').exists()).toBe(true)
    expect(wrapper.get('[data-test="deeplink-cherry-studio"]').attributes('href')).toMatch(
      /^cherrystudio:\/\/providers\/api-keys\?v=1&data=/
    )
    expect(wrapper.get('[data-test="deeplink-chatbox"]').attributes('href')).toMatch(
      /^chatbox:\/\/provider\/import\?config=/
    )
    await wrapper.get('[data-test="gui-copy-api-key"]').trigger('click')
    expect(copyToClipboardMock).toHaveBeenCalledWith('sk-gui-test-key', 'keys.copied')

    // IDE / Agent tab (Cursor, Cline, Roo Code)
    await wrapper.get('[data-test="use-key-tab-ide"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-test="use-key-ide-panel"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('https://gw.example.com/v1')
    await wrapper.get('[data-test="ide-select-cline"]').trigger('click')
    await nextTick()
    expect(wrapper.get('[data-test="ide-select-cline"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-test="ide-select-cline"]').classes()).toContain('text-primary-700')
    expect(wrapper.get('[data-test="ide-select-cursor"]').classes()).not.toContain('text-primary-700')
    expect(wrapper.text()).toContain('Anthropic (Use custom base URL)')
    await wrapper.get('[data-test="ide-select-roo-code"]').trigger('click')
    await nextTick()
    expect(wrapper.text()).toContain('keys.useKeyModal.ide.rooCodeSteps')

    // Python / Node SDK tab
    await wrapper.get('[data-test="use-key-tab-sdk"]').trigger('click')
    await nextTick()
    expect(codeTexts(wrapper)[0]).toContain('from anthropic import Anthropic')
    expect(codeTexts(wrapper)[0]).toContain('sk-gui-test-key')

    await wrapper.get('[data-test="use-key-subtab-node"]').trigger('click')
    await nextTick()
    expect(codeTexts(wrapper)[0]).toContain('import Anthropic from "@anthropic-ai/sdk"')
    wrapper.unmount()
  })

  it('handles OpenAI Codex legacy vs API Key Mode, WebSocket, model catalog, and modal reset', async () => {
    const wrapper = mountUseKeyDialog({ platform: 'openai' })
    const getCodexToml = () => codeTexts(wrapper).find((c) => c.includes('[model_providers.sub2api_openai]'))

    // Default legacy mode
    expect(getCodexToml()).toContain('model = "gpt-5.6-sol"')
    expect(getCodexToml()).toContain('requires_openai_auth = true')
    expect(getCodexToml()).toContain('goals = true')
    expect(getCodexToml()).not.toContain('model_catalog_url')
    expect(codeTexts(wrapper)).toContain('{\n  "OPENAI_API_KEY": "sk-test"\n}')

    // Opt-in remote model catalog
    await wrapper.get('[data-testid="codex-remote-model-catalog"]').setValue(true)
    await nextTick()
    expect(getCodexToml()).toContain('model_catalog_url = "https://example.com/backend-api/codex/models"')

    // Switch to API Key Mode & preserve across WebSocket tab
    await wrapper.get('[data-testid="codex-auth-mode-api-key"]').trigger('click')
    await nextTick()
    expect(getCodexToml()).toContain('requires_openai_auth = false')
    expect(getCodexToml()).toContain('env_key = "OPENAI_API_KEY"')
    expect(getCodexToml()).toContain('image_generation = true')
    expect(wrapper.find('[data-testid="codex-api-key-restart-notice"]').exists()).toBe(true)

    await clickButtonContaining(wrapper, 'keys.useKeyModal.cliTabs.codexCliWs')
    expect(getCodexToml()).toContain('supports_websockets = true')
    expect(getCodexToml()).toContain('env_key = "OPENAI_API_KEY"')

    // Reopen resets mode to legacy
    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true })
    await nextTick()
    expect(wrapper.get('[data-testid="codex-auth-mode-legacy"]').attributes('aria-checked')).toBe('true')
    expect(getCodexToml()).toContain('requires_openai_auth = true')
    wrapper.unmount()
  })

  it('offers both original CLI templates across standard gateway groups', async () => {
    const platforms: GroupPlatform[] = [
      'anthropic',
      'openai',
      'gemini',
      'antigravity',
      'grok',
      'deepseek',
      'kimi',
      'zhipu',
      'minimax',
      'opencode_go',
      'command_code',
      'cline',
      'composite',
      'multimodal'
    ]
    for (const platform of platforms) {
      const wrapper = mountUseKeyDialog({
        platform,
        apiKey: 'sk-cross-proto',
        baseUrl: 'https://example.com',
        allowMessagesDispatch: true
      })
      expect(wrapper.find('[data-test="use-key-tab-claude"]').exists(), `${platform} should show Claude Code`).toBe(true)
      expect(wrapper.find('[data-test="use-key-tab-codex"]').exists(), `${platform} should show Codex CLI`).toBe(true)

      await wrapper.get('[data-test="use-key-tab-codex"]').trigger('click')
      await nextTick()
      expect(codeTexts(wrapper).join('\n')).toContain('wire_api = "responses"')
      expect(wrapper.find('[data-testid="codex-auth-mode-legacy"]').exists()).toBe(platform !== 'grok')
      expect(wrapper.find('[data-testid="codex-remote-model-catalog"]').exists())
        .toBe(platform !== 'grok')
      if (platform !== 'grok') {
        expect(codeTexts(wrapper).join('\n')).toContain('model = "gpt-5.6-sol"')
        await wrapper.get('[data-testid="codex-auth-mode-api-key"]').trigger('click')
        expect(codeTexts(wrapper).join('\n')).toContain('image_generation = true')
      }
      if (platform === 'antigravity') {
        expect(codeTexts(wrapper).join('\n')).toContain('base_url = "https://example.com/v1"')
      }

      await wrapper.get('[data-test="use-key-tab-claude"]').trigger('click')
      await nextTick()
      expect(codeTexts(wrapper).join('\n')).toContain('ANTHROPIC_BASE_URL')
      wrapper.unmount()
    }
  })

  it('includes text templates while explaining gateway prerequisites', async () => {
    const wrapper = mountUseKeyDialog({ platform: 'openai', apiKey: 'sk-demo', baseUrl: 'https://example.com' })
    await wrapper.get('[data-test="use-key-tab-claude"]').trigger('click')
    expect(wrapper.text()).toContain('keys.useKeyModal.openai.messagesDispatchNote')
    await wrapper.setProps({ platform: 'gemini' })
    expect(wrapper.find('[data-test="use-key-tab-claude"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="use-key-tab-codex"]').exists()).toBe(true)
    expect(wrapper.get('pre code').text()).toContain('GOOGLE_GEMINI_BASE_URL')
    await wrapper.setProps({ platform: 'multimodal' })
    for (const tab of ['codex', 'claude', 'gui', 'ide', 'sdk']) {
      expect(wrapper.find(`[data-test="use-key-tab-${tab}"]`).exists()).toBe(true)
    }
    await wrapper.get('[data-test="use-key-tab-sdk"]').trigger('click')
    expect(wrapper.get('pre code').text()).toContain('client.chat.completions.create')
    expect(wrapper.text()).toContain('keys.useKeyModal.multimodal.note')
    wrapper.unmount()
  })

  it('supports multi-protocol platforms (command_code, cline, kimi) with tab-matched notes', async () => {
    for (const platform of ['command_code', 'cline', 'kimi'] as const) {
      const wrapper = mountUseKeyDialog({ platform, apiKey: 'sk-multi-test', baseUrl: 'https://example.com' })
      expect(codeTexts(wrapper).join('\n')).toContain('base_url = "https://example.com/v1"')
      await clickButtonContaining(wrapper, 'Windows')
      expect(wrapper.text()).toContain('keys.useKeyModal.openai.noteWindows')
      await clickButtonContaining(wrapper, 'keys.useKeyModal.cliTabs.claudeCode')
      expect(codeTexts(wrapper).join('\n')).toContain('ANTHROPIC_BASE_URL="https://example.com"')
      wrapper.unmount()
    }
  })
})
