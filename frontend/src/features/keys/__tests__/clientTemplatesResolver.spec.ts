import { describe, expect, it } from 'vitest'
import {
  buildChatboxDeeplink,
  buildCherryStudioDeeplink,
  resolveClientEndpoints,
  resolveGuiImportCards,
  resolveIdeGuides,
  resolveSdkFiles
} from '../presentation/resolvers/clientTemplatesResolver'

function decodeBase64Json(encoded: string) {
  const binary = atob(decodeURIComponent(encoded))
  const bytes = Uint8Array.from(binary, (c) => c.charCodeAt(0))
  return JSON.parse(new TextDecoder().decode(bytes))
}

describe('clientTemplatesResolver', () => {
  it('resolves protocol-specific endpoints and starter models per platform', () => {
    expect(resolveClientEndpoints('anthropic', 'https://gw.example.com/v1')).toMatchObject({
      protocol: 'anthropic',
      anthropicBaseUrl: 'https://gw.example.com',
      openaiBaseUrl: 'https://gw.example.com/v1',
      defaultModel: 'claude-sonnet-4-6'
    })
    expect(resolveClientEndpoints('gemini', 'https://gw.example.com/')).toMatchObject({
      protocol: 'gemini',
      geminiBaseUrl: 'https://gw.example.com/v1beta',
      defaultModel: 'gemini-2.5-flash'
    })
    expect(resolveClientEndpoints('antigravity', 'https://gw.example.com')).toMatchObject({
      protocol: 'anthropic',
      anthropicBaseUrl: 'https://gw.example.com/antigravity',
      openaiBaseUrl: 'https://gw.example.com/v1'
    })
  })

  it('builds valid Cherry Studio and Chatbox UTF-8 base64 deep links', () => {
    const input = {
      platform: 'anthropic' as const,
      baseUrl: 'https://gw.example.com/v1',
      apiKey: 'sk-gui-demo-1234',
      providerName: '子网关 Sub2API'
    }

    const cherry = buildCherryStudioDeeplink(input)
    expect(cherry.startsWith('cherrystudio://providers/api-keys?v=1&data=')).toBe(true)
    const cherryData = decodeBase64Json(cherry.split('data=')[1])
    expect(cherryData).toMatchObject({
      name: '子网关 Sub2API',
      baseUrl: 'https://gw.example.com',
      apiKey: 'sk-gui-demo-1234',
      type: 'anthropic'
    })

    const chatbox = buildChatboxDeeplink(input)
    expect(chatbox.startsWith('chatbox://provider/import?config=')).toBe(true)
    const chatboxData = decodeBase64Json(chatbox.split('config=')[1])
    expect(chatboxData).toMatchObject({
      name: '子网关 Sub2API',
      type: 'openai',
      iconUrl: 'https://gw.example.com/logo.svg',
      settings: {
        apiHost: 'https://gw.example.com',
        apiKey: 'sk-gui-demo-1234'
      }
    })
    expect(chatboxData.settings.models[0].modelId).toBe('claude-sonnet-4-6')
  })

  it('returns GUI import cards and IDE guides for Cursor, Cline, and Roo Code', () => {
    const input = {
      platform: 'openai' as const,
      baseUrl: 'https://gw.example.com',
      apiKey: 'sk-ide-demo'
    }

    const guiCards = resolveGuiImportCards(input)
    expect(guiCards.map((c) => c.id)).toEqual(['cherry-studio', 'chatbox'])
    expect(guiCards[0].baseUrl).toBe('https://gw.example.com/v1')

    const guides = resolveIdeGuides(input)
    expect(guides.map((g) => g.id)).toEqual(['cursor', 'cline', 'roo-code'])
    expect(guides[0].baseUrl).toBe('https://gw.example.com/v1')
    expect(guides[1].providerLabel).toBe('OpenAI Compatible')
  })

  it('generates minimal Python and Node.js SDK snippets matching platform protocol', () => {
    const anthropicPy = resolveSdkFiles(
      { platform: 'anthropic', baseUrl: 'https://gw.example.com/v1', apiKey: 'sk-a' },
      'python'
    )[0]
    expect(anthropicPy.content).toContain('from anthropic import Anthropic')
    expect(anthropicPy.content).toContain('base_url="https://gw.example.com"')

    const openaiNode = resolveSdkFiles(
      { platform: 'openai', baseUrl: 'https://gw.example.com', apiKey: 'sk-o' },
      'node'
    )[0]
    expect(openaiNode.content).toContain('import OpenAI from "openai"')
    expect(openaiNode.content).toContain('baseURL: "https://gw.example.com/v1"')

    const geminiPy = resolveSdkFiles(
      { platform: 'gemini', baseUrl: 'https://gw.example.com', apiKey: 'sk-g' },
      'python'
    )[0]
    expect(geminiPy.content).toContain('from google import genai')
    expect(geminiPy.content).toContain('base_url="https://gw.example.com"')
  })
})
