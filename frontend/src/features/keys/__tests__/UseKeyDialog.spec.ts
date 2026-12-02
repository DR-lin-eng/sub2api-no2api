import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import type { GroupPlatform } from '@/types'

const { copyToClipboardMock } = vi.hoisted(() => ({
  copyToClipboardMock: vi.fn().mockResolvedValue(true)
}))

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

describe('UseKeyModal', () => {
  it('shows only Claude Code for Claude Code-only groups on any platform', async () => {
    const wrapper = mount(UseKeyModal, {
      props: { show: true, platform: 'anthropic', apiKey: 'fixture-key', baseUrl: 'https://example.com/v1' },
      global: { stubs: { Teleport: true } }
    })
    const clientTabs = () => wrapper.findAll('button').map((button) => button.text())
    expect(clientTabs()).toContain('keys.useKeyModal.cliTabs.opencode')
    await wrapper.setProps({ claudeCodeOnly: true })
    expect(clientTabs()).toContain('keys.useKeyModal.cliTabs.claudeCode')
    expect(clientTabs()).not.toContain('keys.useKeyModal.cliTabs.opencode')
    await wrapper.setProps({ platform: 'openai' })
    expect(clientTabs()).toContain('keys.useKeyModal.cliTabs.claudeCode')
    expect(clientTabs()).not.toContain('keys.useKeyModal.cliTabs.codexCli')
    expect(clientTabs()).not.toContain('keys.useKeyModal.cliTabs.opencode')
    expect(wrapper.find('pre code').text()).toContain('ANTHROPIC_BASE_URL')
    await wrapper.setProps({ claudeCodeOnly: false })
    expect(clientTabs()).toContain('keys.useKeyModal.cliTabs.codexCli')
    wrapper.unmount()
  })

  it('offers only native TypeSafe examples with copyable Unix, CMD and PowerShell payloads', async () => {
    const wrapper = mount(UseKeyModal, {
      props: { show: true, platform: 'typesafe', apiKey: 'fixture-key', baseUrl: 'https://example.com/root/v1' },
      global: { stubs: { Teleport: true } }
    })
    const unix = wrapper.find('pre code').text()
    expect(unix).toContain('https://example.com/root/v1/systemone')
    expect(unix).toContain('"model": "jev-latest"')
    expect(wrapper.text()).not.toContain('keys.useKeyModal.cliTabs.codex')
    const cmd = wrapper.findAll('button').find(button => button.text().trim() === 'Windows CMD')
    expect(cmd).toBeDefined()
    await cmd!.trigger('click')
    expect(wrapper.find('pre code').text()).toContain(String.raw`\"model\":\"jev-latest\"`)
    const ps = wrapper.findAll('button').find(button => button.text().trim() === 'PowerShell')
    expect(ps).toBeDefined()
    await ps!.trigger('click')
    expect(wrapper.find('pre code').text()).toContain('Invoke-RestMethod -Method Post')
    wrapper.unmount()
  })

  it('maps every group platform to the existing OpenCode provider, path, and base URL', async () => {
    const cases: Array<{
      platform: GroupPlatform
      files: Array<{ provider: string; path: string; baseURL: string }>
    }> = [
      {
        platform: 'anthropic',
        files: [{ provider: 'anthropic', path: 'opencode.json', baseURL: 'https://example.com/root/v1' }]
      },
      {
        platform: 'openai',
        files: [{ provider: 'openai', path: 'opencode.json', baseURL: 'https://example.com/root/v1' }]
      },
      {
        platform: 'gemini',
        files: [{ provider: 'gemini', path: 'opencode.json', baseURL: 'https://example.com/root/v1beta' }]
      },
      {
        platform: 'antigravity',
        files: [
          {
            provider: 'antigravity-claude',
            path: 'opencode.json (Claude)',
            baseURL: 'https://example.com/root/antigravity/v1'
          },
          {
            provider: 'antigravity-gemini',
            path: 'opencode.json (Gemini)',
            baseURL: 'https://example.com/root/antigravity/v1beta'
          }
        ]
      },
      {
        platform: 'grok',
        files: [{ provider: 'grok', path: 'opencode.json', baseURL: 'https://example.com/root/v1' }]
      },
      {
        platform: 'composite',
        files: [{ provider: 'openai', path: 'opencode.json', baseURL: 'https://example.com/root/v1' }]
      }
    ]

    for (const testCase of cases) {
      const wrapper = mount(UseKeyModal, {
        props: {
          show: true,
          apiKey: 'sk-platform-map',
          baseUrl: 'https://example.com/root/',
          platform: testCase.platform
        },
        global: {
          stubs: {
            BaseDialog: {
              template: '<div><slot /><slot name="footer" /></div>'
            },
            Icon: {
              template: '<span />'
            }
          }
        }
      })
      const opencodeTab = wrapper.findAll('button').find((button) =>
        button.text().includes('keys.useKeyModal.cliTabs.opencode')
      )

      expect(opencodeTab, testCase.platform).toBeDefined()
      await opencodeTab!.trigger('click')
      await nextTick()

      const configs = wrapper.findAll('pre code').map((code) => JSON.parse(code.text()))
      expect(configs).toHaveLength(testCase.files.length)
      testCase.files.forEach((expected, index) => {
        expect(Object.keys(configs[index].provider)).toEqual([expected.provider])
        expect(configs[index].provider[expected.provider].options).toEqual({
          baseURL: expected.baseURL,
          apiKey: 'sk-platform-map'
        })
        expect(wrapper.text()).toContain(expected.path)
      })
      expect(wrapper.text()).toContain('keys.useKeyModal.opencode.hint')
      wrapper.unmount()
    }
  })

  it('renders Grok Build and OpenCode setup for Grok groups', async () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-grok-test',
        baseUrl: 'https://example.com/v1',
        platform: 'grok'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const grokTab = wrapper.findAll('button').find((button) =>
      button.text().includes('keys.useKeyModal.cliTabs.grokCli')
    )
    expect(grokTab).toBeDefined()

    const grokConfig = wrapper.findAll('pre code')
      .map((code) => code.text())
      .find((content) => content.includes('[model."grok"]'))
    expect(grokConfig).toBeDefined()
    expect(grokConfig).toContain('model = "grok-4.5"')
    expect(grokConfig).toContain('base_url = "https://example.com/v1"')
    expect(grokConfig).toContain('api_key = "sk-grok-test"')
    expect(grokConfig).toContain('api_backend = "responses"')

    const windowsTab = wrapper.findAll('button').find(
      (button) => button.text().trim() === 'Windows'
    )
    expect(windowsTab).toBeDefined()
    await windowsTab!.trigger('click')
    await nextTick()
    expect(wrapper.text()).toContain('%userprofile%\\.grok/config.toml')

    const opencodeTab = wrapper.findAll('button').find((button) =>
      button.text().includes('keys.useKeyModal.cliTabs.opencode')
    )
    expect(opencodeTab).toBeDefined()
    await opencodeTab!.trigger('click')
    await nextTick()

    const parsed = JSON.parse(wrapper.find('pre code').text())
    expect(parsed.provider.grok.npm).toBe('@ai-sdk/openai')
    expect(parsed.provider.grok.options).toEqual({
      baseURL: 'https://example.com/v1',
      apiKey: 'sk-grok-test'
    })
    expect(parsed.provider.grok.models['grok-4.5']).toBeDefined()
    expect(parsed.provider.grok.models['grok-build-0.1']).toBeDefined()
    expect(parsed.provider.grok.models['grok-composer-2.5-fast']).toBeDefined()
    expect(parsed.provider.grok.models['gpt-5.6']).toBeUndefined()
  })

  it('renders copyable Claude Code setup through the Grok Messages gateway', async () => {
    copyToClipboardMock.mockClear()
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-grok-claude-test',
        baseUrl: 'https://example.com/v1',
        platform: 'grok'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const claudeTab = wrapper.findAll('button').find((button) =>
      button.text().includes('keys.useKeyModal.cliTabs.claudeCode')
    )
    expect(claudeTab).toBeDefined()
    await claudeTab!.trigger('click')
    await nextTick()

    let codeBlocks = wrapper.findAll('pre code').map((code) => code.text())
    expect(codeBlocks.join('\n')).toContain('ANTHROPIC_BASE_URL="https://example.com"')
    expect(codeBlocks.join('\n')).toContain('ANTHROPIC_AUTH_TOKEN="sk-grok-claude-test"')
    const unixConfig = codeBlocks.find((content) => content.startsWith('export ANTHROPIC_BASE_URL'))
    expect(unixConfig).toBeDefined()
    for (const name of [
      'ANTHROPIC_MODEL',
      'ANTHROPIC_DEFAULT_OPUS_MODEL',
      'ANTHROPIC_DEFAULT_SONNET_MODEL',
      'ANTHROPIC_DEFAULT_HAIKU_MODEL',
      'ANTHROPIC_DEFAULT_FABLE_MODEL',
      'CLAUDE_CODE_SUBAGENT_MODEL'
    ]) {
      expect(unixConfig).toContain(`export ${name}="grok-4.5"`)
    }
    const settingsConfig = codeBlocks.find((content) => content.includes('"$schema"'))
    expect(settingsConfig).toBeDefined()
    const parsedSettings = JSON.parse(settingsConfig!)
    expect(parsedSettings.$schema).toBe('https://json.schemastore.org/claude-code-settings.json')
    expect(parsedSettings.env.ANTHROPIC_MODEL).toBe('grok-4.5')
    expect(codeBlocks.join('\n')).not.toContain('CLAUDE_CODE_ATTRIBUTION_HEADER')
    expect(parsedSettings.env.CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC).toBe('1')
    expect(parsedSettings.env).not.toHaveProperty('CLAUDE_CODE_ATTRIBUTION_HEADER')
    expect(wrapper.text()).toContain('keys.useKeyModal.claudeSettingsHint')
    expect(wrapper.text()).toContain('keys.useKeyModal.grok.claudeNote')
    expect(wrapper.find('nav[aria-label="Client"]').classes()).toContain('min-w-max')
    expect(wrapper.find('nav[aria-label="Client"]').element.parentElement?.classList.contains('overflow-x-auto')).toBe(true)

    const cmdTab = wrapper.findAll('button').find(
      (button) => button.text().trim() === 'Windows CMD'
    )
    expect(cmdTab).toBeDefined()
    await cmdTab!.trigger('click')
    await nextTick()

    codeBlocks = wrapper.findAll('pre code').map((code) => code.text())
    expect(codeBlocks.join('\n')).toContain('set ANTHROPIC_MODEL=grok-4.5')
    expect(codeBlocks.join('\n')).toContain('set ANTHROPIC_DEFAULT_FABLE_MODEL=grok-4.5')
    expect(codeBlocks.join('\n')).toContain('set CLAUDE_CODE_SUBAGENT_MODEL=grok-4.5')

    const powershellTab = wrapper.findAll('button').find(
      (button) => button.text().trim() === 'PowerShell'
    )
    expect(powershellTab).toBeDefined()
    await powershellTab!.trigger('click')
    await nextTick()

    codeBlocks = wrapper.findAll('pre code').map((code) => code.text())
    expect(codeBlocks.join('\n')).toContain('$env:ANTHROPIC_BASE_URL="https://example.com"')
    expect(codeBlocks.join('\n')).toContain('$env:ANTHROPIC_MODEL="grok-4.5"')
    expect(codeBlocks.join('\n')).toContain('$env:ANTHROPIC_DEFAULT_FABLE_MODEL="grok-4.5"')
    expect(codeBlocks.join('\n')).toContain('$env:CLAUDE_CODE_SUBAGENT_MODEL="grok-4.5"')
    expect(wrapper.text()).toContain('%USERPROFILE%\\.claude\\settings.json')

    const copyButton = wrapper.findAll('button').find((button) =>
      button.text().includes('keys.useKeyModal.copy')
    )
    expect(copyButton).toBeDefined()
    await copyButton!.trigger('click')
    expect(copyToClipboardMock).toHaveBeenCalledWith(
      expect.stringContaining('ANTHROPIC_AUTH_TOKEN="sk-grok-claude-test"'),
      'keys.copied'
    )
  })

  it('renders Codex custom provider setup through the Grok Responses gateway', async () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-grok-codex-test',
        baseUrl: 'https://example.com/v1',
        platform: 'grok'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const codexTab = wrapper.findAll('button').find((button) =>
      button.text().includes('keys.useKeyModal.cliTabs.codexCli')
    )
    expect(codexTab).toBeDefined()
    await codexTab!.trigger('click')
    await nextTick()

    let codeBlocks = wrapper.findAll('pre code').map((code) => code.text())
    const configToml = codeBlocks.find((content) => content.includes('[model_providers.sub2api_grok]'))
    expect(configToml).toBeDefined()
    expect(configToml).toContain('model_provider = "sub2api_grok"')
    expect(configToml).toContain('model = "grok-4.5"')
    expect(configToml).toContain('model_context_window = 1000000')
    expect(configToml).toContain('base_url = "https://example.com/v1"')
    expect(configToml).toContain('env_key = "SUB2API_API_KEY"')
    expect(configToml).toContain('wire_api = "responses"')
    expect(configToml).toContain('supports_websockets = true')
    expect(configToml).not.toContain('requires_openai_auth')
    expect(configToml).not.toContain('disable_response_storage')
    expect(configToml).not.toContain('network_access')
    expect(configToml).not.toContain('windows_wsl_setup_acknowledged')
    expect(configToml).not.toContain('[features]')
    expect(configToml).not.toContain('responses_websockets_v2')
    expect(configToml).not.toContain('goals = true')
    expect(codeBlocks).toContain('export SUB2API_API_KEY="sk-grok-codex-test"')
    expect(wrapper.text()).not.toContain('auth.json')

    const windowsTab = wrapper.findAll('button').find(
      (button) => button.text().trim() === 'Windows'
    )
    expect(windowsTab).toBeDefined()
    await windowsTab!.trigger('click')
    await nextTick()

    codeBlocks = wrapper.findAll('pre code').map((code) => code.text())
    expect(wrapper.text()).toContain('%USERPROFILE%\\.codex\\config.toml')
    expect(codeBlocks).toContain('$env:SUB2API_API_KEY="sk-grok-codex-test"')
  })

  it('renders GPT-5.6 Sol and goals feature in OpenAI Codex config', () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-test',
        baseUrl: 'https://example.com/v1',
        platform: 'openai'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const codeBlocks = wrapper.findAll('pre code').map((code) => code.text())
    const configToml = codeBlocks.find((content) => content.includes('[model_providers.sub2api_openai]'))

    expect(configToml).toBeDefined()
    expect(configToml).toContain('model_provider = "sub2api_openai"')
    expect(configToml).toContain('model = "gpt-5.6-sol"')
    expect(configToml).toContain('review_model = "gpt-5.6-sol"')
    expect(configToml).not.toMatch(/^model = "gpt-5\.6"$/m)
    expect(configToml).not.toMatch(/^review_model = "gpt-5\.6"$/m)
    expect(configToml).not.toContain('model = "gpt-5.4"')
    expect(configToml).toContain('model_context_window = 1000000')
    expect(configToml).not.toContain('model_auto_compact_token_limit')
    expect(configToml).not.toContain('disable_response_storage')
    expect(configToml).not.toContain('network_access =')
    expect(configToml).not.toContain('windows_wsl_setup_acknowledged')
    expect(configToml).toContain('requires_openai_auth = true')
    expect(configToml).not.toContain('x-openai-actor-authorization')
    expect(configToml).not.toContain('env_key')
    expect(configToml).not.toContain('image_generation')
    expect(configToml).not.toContain('supports_websockets')
    expect(configToml).not.toContain('responses_websockets_v2')
    expect(configToml).toContain('goals = true')
    expect(codeBlocks).toContain('{\n  "OPENAI_API_KEY": "sk-test"\n}')
    expect(wrapper.text()).toContain('auth.json')
    expect(wrapper.find('[data-testid="codex-api-key-restart-notice"]').exists()).toBe(false)
  })

  it('renders API Key Mode authorization in OpenAI Codex config', async () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-test',
        baseUrl: 'https://example.com/v1',
        platform: 'openai'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const apiKeyMode = wrapper.get('[data-testid="codex-auth-mode-api-key"]')
    await apiKeyMode.trigger('click')
    await nextTick()

    const codeBlocks = wrapper.findAll('pre code').map((code) => code.text())
    const configToml = codeBlocks.find((content) => content.includes('[model_providers.sub2api_openai]'))

    expect(apiKeyMode.attributes('aria-checked')).toBe('true')
    expect(configToml).toBeDefined()
    expect(configToml).toContain('model_provider = "sub2api_openai"')
    expect(configToml).toContain('requires_openai_auth = false')
    expect(configToml).toContain('http_headers = { "x-openai-actor-authorization" = "local-image-extension" }')
    expect(configToml).toContain('env_key = "OPENAI_API_KEY"')
    expect(configToml).not.toContain('disable_response_storage')
    expect(configToml).not.toContain('network_access =')
    expect(configToml).not.toContain('windows_wsl_setup_acknowledged')
    expect(configToml).toContain('image_generation = true')
    expect(codeBlocks).toContain('export OPENAI_API_KEY="sk-test"')
    expect(wrapper.text()).not.toContain('auth.json')
    expect(wrapper.text()).toContain('keys.useKeyModal.openai.apiKeyNote')

    const windowsTab = wrapper.findAll('button').find(
      (button) => button.text().trim() === 'Windows'
    )
    expect(windowsTab).toBeDefined()
    await windowsTab!.trigger('click')
    await nextTick()
    expect(wrapper.findAll('pre code').map((code) => code.text())).toContain(
      '$env:OPENAI_API_KEY="sk-test"'
    )
    expect(wrapper.text()).toContain('keys.useKeyModal.openai.apiKeyNoteWindows')

    const restartNotice = wrapper.get('[data-testid="codex-api-key-restart-notice"]')
    expect(restartNotice.text()).toContain(
      'keys.useKeyModal.openai.authModeApiKeyRestartNotice'
    )

    await wrapper.get('[data-testid="codex-auth-mode-legacy"]').trigger('click')
    await nextTick()

    expect(wrapper.find('[data-testid="codex-api-key-restart-notice"]').exists()).toBe(false)
    expect(wrapper.findAll('pre code').map((code) => code.text()).join('\n')).not.toContain(
      'x-openai-actor-authorization'
    )
  })

  it('renders GPT-5.6 Sol and goals feature in OpenAI Codex WebSocket config', async () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-test',
        baseUrl: 'https://example.com/v1',
        platform: 'openai'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const wsTab = wrapper.findAll('button').find((button) =>
      button.text().includes('keys.useKeyModal.cliTabs.codexCliWs')
    )

    expect(wsTab).toBeDefined()
    await wsTab!.trigger('click')
    await nextTick()

    const codeBlocks = wrapper.findAll('pre code').map((code) => code.text())
    const configToml = codeBlocks.find((content) => content.includes('[model_providers.sub2api_openai]'))

    expect(configToml).toBeDefined()
    expect(configToml).toContain('model = "gpt-5.6-sol"')
    expect(configToml).toContain('review_model = "gpt-5.6-sol"')
    expect(configToml).not.toMatch(/^model = "gpt-5\.6"$/m)
    expect(configToml).not.toMatch(/^review_model = "gpt-5\.6"$/m)
    expect(configToml).not.toContain('model = "gpt-5.4"')
    expect(configToml).toContain('model_context_window = 1000000')
    expect(configToml).not.toContain('model_auto_compact_token_limit')
    expect(configToml).not.toContain('disable_response_storage')
    expect(configToml).not.toContain('network_access =')
    expect(configToml).not.toContain('windows_wsl_setup_acknowledged')
    expect(configToml).toContain('requires_openai_auth = true')
    expect(configToml).not.toContain('x-openai-actor-authorization')
    expect(configToml).not.toContain('env_key')
    expect(configToml).not.toContain('image_generation')
    expect(configToml).toContain('supports_websockets = true')
    expect(configToml).toContain('goals = true')
    expect(configToml).not.toContain('responses_websockets_v2')
    expect(codeBlocks).toContain('{\n  "OPENAI_API_KEY": "sk-test"\n}')
    expect(wrapper.text()).toContain('auth.json')
  })

  it('preserves API Key Mode when switching to OpenAI Codex WebSocket config', async () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-test',
        baseUrl: 'https://example.com/v1',
        platform: 'openai'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const apiKeyMode = wrapper.get('[data-testid="codex-auth-mode-api-key"]')
    await apiKeyMode.trigger('click')

    const wsTab = wrapper.findAll('button').find((button) =>
      button.text().includes('keys.useKeyModal.cliTabs.codexCliWs')
    )
    expect(wsTab).toBeDefined()
    await wsTab!.trigger('click')
    await nextTick()

    const codeBlocks = wrapper.findAll('pre code').map((code) => code.text())
    const configToml = codeBlocks.find((content) => content.includes('[model_providers.sub2api_openai]'))

    expect(wrapper.get('[data-testid="codex-auth-mode-api-key"]').attributes('aria-checked')).toBe('true')
    expect(configToml).toBeDefined()
    expect(configToml).toContain('model_provider = "sub2api_openai"')
    expect(configToml).toContain('requires_openai_auth = false')
    expect(configToml).toContain('http_headers = { "x-openai-actor-authorization" = "local-image-extension" }')
    expect(configToml).toContain('env_key = "OPENAI_API_KEY"')
    expect(configToml).toContain('image_generation = true')
    expect(configToml).not.toContain('disable_response_storage')
    expect(configToml).not.toContain('network_access =')
    expect(configToml).not.toContain('windows_wsl_setup_acknowledged')
    expect(configToml).toContain('supports_websockets = true')
    expect(configToml).toContain('goals = true')
    expect(configToml).not.toContain('responses_websockets_v2')
    expect(codeBlocks).toContain('export OPENAI_API_KEY="sk-test"')
  })

  it('resets Codex authentication mode when the modal reopens or platform changes', async () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-test',
        baseUrl: 'https://example.com/v1',
        platform: 'openai'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    await wrapper.get('[data-testid="codex-auth-mode-api-key"]').trigger('click')
    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true })
    await nextTick()

    expect(wrapper.get('[data-testid="codex-auth-mode-legacy"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.findAll('pre code').map((code) => code.text()).join('\n')).toContain('requires_openai_auth = true')

    await wrapper.get('[data-testid="codex-auth-mode-api-key"]').trigger('click')
    await wrapper.setProps({ platform: 'gemini' })
    await wrapper.setProps({ platform: 'openai' })
    await nextTick()

    expect(wrapper.get('[data-testid="codex-auth-mode-legacy"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.findAll('pre code').map((code) => code.text()).join('\n')).not.toContain('x-openai-actor-authorization')
  })

  it('renders GPT-5.4 mini entry in OpenCode config', async () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-test',
        baseUrl: 'https://example.com/v1',
        platform: 'openai'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const opencodeTab = wrapper.findAll('button').find((button) =>
      button.text().includes('keys.useKeyModal.cliTabs.opencode')
    )

    expect(opencodeTab).toBeDefined()
    await opencodeTab!.trigger('click')
    await nextTick()

    const codeBlock = wrapper.find('pre code')
    expect(codeBlock.exists()).toBe(true)
    expect(codeBlock.text()).toContain('"name": "GPT-5.4 Mini"')
    expect(codeBlock.text()).not.toContain('"name": "GPT-5.4 Nano"')
  })

  it('renders GPT-5.6 alias and max variants in OpenCode config', async () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-test',
        baseUrl: 'https://example.com/v1',
        platform: 'openai'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const opencodeTab = wrapper.findAll('button').find((button) =>
      button.text().includes('keys.useKeyModal.cliTabs.opencode')
    )
    expect(opencodeTab).toBeDefined()
    await opencodeTab!.trigger('click')
    await nextTick()

    const parsed = JSON.parse(wrapper.find('pre code').text())
    const models = parsed.provider.openai.models
    for (const family of ['astra', 'sol']) {
      expect(models[`gpt-6.2-${family}`]).toMatchObject({
        name: `GPT-6.2 ${family === 'astra' ? 'Astra' : 'Sol'}`,
        limit: { context: 1050000, output: 128000 },
        modalities: { input: ['text', 'image'], output: ['text'] },
        variants: { low: {}, medium: {}, high: {}, xhigh: {}, max: {} }
      })
      expect(models[`gpt-6.2-${family}`].variants).not.toHaveProperty('none')
    }
    expect(models['gpt-6-astra']).toMatchObject({
      name: 'GPT-6 Astra',
      limit: { context: 1050000, output: 128000 },
      modalities: { input: ['text', 'image'], output: ['text'] }
    })
    expect(models['gpt-6-astra'].variants).toEqual({ low: {}, medium: {}, high: {}, xhigh: {}, max: {} })
    expect(models['gpt-6.1-terra']).toMatchObject({
      name: 'GPT-6.1 Terra',
      limit: { context: 1050000, output: 128000 },
      modalities: { input: ['text', 'image'], output: ['text'] }
    })
    expect(models['gpt-6.1-terra'].variants).toEqual({ none: {}, low: {}, medium: {}, high: {}, xhigh: {}, max: {} })
    for (const model of ['gpt-6.1-sol', 'gpt-6-sol', 'gpt-6-luna']) {
      expect(models[model]).toMatchObject({
        name: model === 'gpt-6.1-sol' ? 'GPT-6.1 Sol' : model === 'gpt-6-sol' ? 'GPT-6 Sol' : 'GPT-6 Luna',
        limit: { context: 1050000, output: 128000 },
        modalities: { input: ['text', 'image'], output: ['text'] }
      })
      expect(models[model].variants).toEqual({ low: {}, medium: {}, high: {}, xhigh: {}, max: {} })
    }
    for (const model of ['gpt-5.6', 'gpt-5.6-sol', 'gpt-5.6-terra', 'gpt-5.6-luna']) {
      expect(models[model]).toBeDefined()
      expect(models[model].variants).toHaveProperty('max')
      expect(models[model].variants).toHaveProperty('xhigh')
    }
    expect(models['gpt-5.6'].name).toBe('GPT-5.6 (Sol)')
  })

  it('renders Claude Fable models in OpenCode config with adaptive thinking', async () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-test',
        baseUrl: 'https://example.com/v1',
        platform: 'antigravity'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const opencodeTab = wrapper.findAll('button').find((button) =>
      button.text().includes('keys.useKeyModal.cliTabs.opencode')
    )

    expect(opencodeTab).toBeDefined()
    await opencodeTab!.trigger('click')
    await nextTick()

    const claudeConfig = wrapper.findAll('pre code')
      .map((code) => code.text())
      .find((content) => content.includes('"antigravity-claude"'))

    expect(claudeConfig).toBeDefined()
    const parsed = JSON.parse(claudeConfig!)
    const fable51 = parsed.provider['antigravity-claude'].models['claude-fable-5-1']
    const fable = parsed.provider['antigravity-claude'].models['claude-fable-5']

    expect(fable51.name).toBe('Claude Fable 5.1')
    expect(fable51.limit).toEqual({ context: 1048576, output: 128000 })
    expect(fable51.options.thinking).toEqual({ type: 'adaptive' })
    expect(fable.name).toBe('Claude Fable 5')
    expect(fable.limit).toEqual({ context: 1048576, output: 128000 })
    expect(fable.options.thinking).toEqual({ type: 'adaptive' })
    expect(fable.options.thinking).not.toHaveProperty('budgetTokens')
  })

  it('adds the gateway Codex model catalog URL only when the user opts in', async () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-test',
        baseUrl: 'https://example.com/v1',
        platform: 'openai'
      },
      global: {
        stubs: {
          BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' },
          Icon: { template: '<span />' }
        }
      }
    })
    const configToml = () => wrapper.findAll('pre code').map((code) => code.text())
      .find((content) => content.includes('[model_providers.sub2api_openai]'))

    expect(configToml()).toBeDefined()
    expect(configToml()).not.toContain('model_catalog_url')

    await wrapper.get('[data-testid="codex-remote-model-catalog"]').setValue(true)
    await nextTick()

    expect(configToml()).toContain(
      'wire_api = "responses"\nmodel_catalog_url = "https://example.com/backend-api/codex/models"'
    )
  })

  it('supports command_code and cline multi-protocol tabs, /v1 Codex base_url, and tab-matched notes', async () => {
    for (const platform of ['command_code', 'cline', 'kimi'] as const) {
      const wrapper = mount(UseKeyModal, {
        props: {
          show: true,
          apiKey: 'sk-multi-test',
          baseUrl: 'https://example.com',
          platform
        },
        global: {
          stubs: {
            BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' },
            Icon: { template: '<span />' }
          }
        }
      })

      const tabLabels = wrapper.findAll('button').map((button) => button.text())
      expect(tabLabels).toContain('keys.useKeyModal.cliTabs.claudeCode')
      expect(tabLabels).toContain('keys.useKeyModal.cliTabs.codexCli')
      expect(tabLabels).toContain('keys.useKeyModal.cliTabs.opencode')

      // Defaults to Codex CLI with /v1 apiBase and OpenAI description/note
      const codexBlocks = wrapper.findAll('pre code').map((code) => code.text()).join('\n')
      expect(codexBlocks).toContain('base_url = "https://example.com/v1"')
      expect(wrapper.text()).toContain('keys.useKeyModal.openai.description')
      expect(wrapper.text()).toContain('keys.useKeyModal.openai.note')

      const windowsTab = wrapper.findAll('button').find((button) => button.text().trim() === 'Windows')
      expect(windowsTab).toBeDefined()
      await windowsTab!.trigger('click')
      await nextTick()
      expect(wrapper.text()).toContain('keys.useKeyModal.openai.noteWindows')

      // Switching to Claude Code updates description/note and generates Claude env config
      const claudeTab = wrapper.findAll('button').find((button) =>
        button.text().includes('keys.useKeyModal.cliTabs.claudeCode')
      )
      expect(claudeTab).toBeDefined()
      await claudeTab!.trigger('click')
      await nextTick()

      expect(wrapper.text()).toContain('keys.useKeyModal.description')
      expect(wrapper.text()).toContain('keys.useKeyModal.note')
      expect(wrapper.findAll('pre code').map((code) => code.text()).join('\n')).toContain(
        'ANTHROPIC_BASE_URL="https://example.com"'
      )

      wrapper.unmount()
    }
  })
})
