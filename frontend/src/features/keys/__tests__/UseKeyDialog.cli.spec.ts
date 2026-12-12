import { describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import type { GroupPlatform } from '@/types'

const { copyToClipboardMock } = vi.hoisted(() => ({
  copyToClipboardMock: vi.fn().mockResolvedValue(true)
}))

vi.mock('@/features/keys/data/datasources/codexCatalogDatasource', () => ({ fetchCodexModelsManifest: vi.fn() }))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key })
}))

vi.mock('@/common/composables/useClipboard', () => ({
  useClipboard: () => ({ copyToClipboard: copyToClipboardMock })
}))

import UseKeyModal from '../presentation/widgets/UseKeyDialog.vue'

function mountDialog(platform: GroupPlatform, baseUrl = 'https://example.com/v1', apiKey = 'sk-test') {
  return mount(UseKeyModal, {
    props: { show: true, apiKey, baseUrl, platform },
    global: {
      stubs: {
        BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' },
        Icon: { template: '<span />' }
      }
    }
  })
}

const clickTab = async (wrapper: VueWrapper, label: string) => {
  const btn = wrapper.findAll('button').find((b) => b.text().includes(label))
  expect(btn, label).toBeDefined()
  await btn!.trigger('click')
  await nextTick()
}

describe('UseKeyModal CLI and OpenCode matrix', () => {
  it('maps every group platform to the expected OpenCode provider, path, and base URL', async () => {
    const cases: Array<{
      platform: GroupPlatform
      files: Array<{ provider: string; path: string; baseURL: string }>
    }> = [
      { platform: 'anthropic', files: [{ provider: 'anthropic', path: 'opencode.json', baseURL: 'https://example.com/root/v1' }] },
      { platform: 'openai', files: [{ provider: 'openai', path: 'opencode.json', baseURL: 'https://example.com/root/v1' }] },
      { platform: 'gemini', files: [{ provider: 'gemini', path: 'opencode.json', baseURL: 'https://example.com/root/v1beta' }] },
      {
        platform: 'antigravity',
        files: [
          { provider: 'antigravity-claude', path: 'opencode.json (Claude)', baseURL: 'https://example.com/root/antigravity/v1' },
          { provider: 'antigravity-gemini', path: 'opencode.json (Gemini)', baseURL: 'https://example.com/root/antigravity/v1beta' }
        ]
      },
      { platform: 'grok', files: [{ provider: 'grok', path: 'opencode.json', baseURL: 'https://example.com/root/v1' }] },
      { platform: 'composite', files: [{ provider: 'openai', path: 'opencode.json', baseURL: 'https://example.com/root/v1' }] }
    ]

    for (const testCase of cases) {
      const wrapper = mountDialog(testCase.platform, 'https://example.com/root/', 'sk-platform-map')
      await clickTab(wrapper, 'keys.useKeyModal.cliTabs.opencode')

      const configs = wrapper.findAll('pre code').map((code) => JSON.parse(code.text()))
      expect(configs).toHaveLength(testCase.files.length)
      testCase.files.forEach((expected, idx) => {
        expect(Object.keys(configs[idx].provider)).toEqual([expected.provider])
        expect(configs[idx].provider[expected.provider].options).toEqual({
          baseURL: expected.baseURL,
          apiKey: 'sk-platform-map'
        })
        expect(wrapper.text()).toContain(expected.path)
      })
      wrapper.unmount()
    }
  })

  it('renders Grok Build, Grok Claude Code, Grok Codex, and OpenCode configs cleanly', async () => {
    copyToClipboardMock.mockClear()
    const wrapper = mountDialog('grok', 'https://example.com/v1', 'sk-grok-test')

    const grokConfig = wrapper.findAll('pre code').map((c) => c.text()).find((c) => c.includes('[model."grok"]'))
    expect(grokConfig).toContain('model = "grok-4.5"')
    expect(grokConfig).toContain('api_backend = "responses"')

    await clickTab(wrapper, 'keys.useKeyModal.cliTabs.claudeCode')
    expect(wrapper.findAll('pre code').map((c) => c.text()).join('\n')).toContain('export ANTHROPIC_MODEL="grok-4.5"')
    await clickTab(wrapper, 'PowerShell')
    expect(wrapper.text()).toContain('%USERPROFILE%\\.claude\\settings.json')

    await clickTab(wrapper, 'keys.useKeyModal.cliTabs.codexCli')
    expect(wrapper.findAll('pre code').map((c) => c.text()).join('\n')).toContain('[model_providers.sub2api_grok]')
    expect(wrapper.findAll('pre code').map((c) => c.text())).toContain('export SUB2API_API_KEY="sk-grok-test"')

    await clickTab(wrapper, 'keys.useKeyModal.cliTabs.opencode')
    const parsed = JSON.parse(wrapper.find('pre code').text())
    expect(parsed.provider.grok.models['grok-4.5']).toBeDefined()
    wrapper.unmount()
  })

  it('exposes GPT-6 / GPT-5.6 / GPT-5.4 Mini and Antigravity Claude Fable adaptive thinking in OpenCode', async () => {
    const openaiWrapper = mountDialog('openai')
    await clickTab(openaiWrapper, 'keys.useKeyModal.cliTabs.opencode')
    const openaiModels = JSON.parse(openaiWrapper.find('pre code').text()).provider.openai.models
    expect(openaiModels['gpt-5.4-mini'].name).toBe('GPT-5.4 Mini')
    expect(openaiModels['gpt-6.3-astra'].variants).toEqual({ low: {}, medium: {}, high: {}, xhigh: {}, max: {} })
    expect(openaiModels['gpt-6.2-sol'].variants).toEqual({ low: {}, medium: {}, high: {}, xhigh: {}, max: {} })
    expect(openaiModels['gpt-6.1-terra'].variants).toHaveProperty('none')
    expect(openaiModels['gpt-5.6'].name).toBe('GPT-5.6 (Sol)')
    openaiWrapper.unmount()

    const antiWrapper = mountDialog('antigravity')
    await clickTab(antiWrapper, 'keys.useKeyModal.cliTabs.opencode')
    const claudeCfg = antiWrapper.findAll('pre code').map((c) => c.text()).find((c) => c.includes('"antigravity-claude"'))
    const fable51 = JSON.parse(claudeCfg!).provider['antigravity-claude'].models['claude-fable-5-1']
    expect(fable51.options.thinking).toEqual({ type: 'adaptive' })
    antiWrapper.unmount()
  })
})
