import type { GroupPlatform } from '@/types'
import { normalizeGatewayBaseUrls, type FileConfig } from './cliConfigResolver'

export type SdkLanguage = 'python' | 'node'

export interface ClientTemplateInput {
  platform: GroupPlatform
  baseUrl: string
  apiKey: string
  providerName?: string
}

export interface ResolvedClientEndpoints {
  /** Base URL used by OpenAI-compatible GUI clients / IDE / SDKs (with /v1). */
  openaiBaseUrl: string
  /** Base URL used by Anthropic-native clients (without trailing /v1). */
  anthropicBaseUrl: string
  /** Base URL used by Gemini-native clients (with /v1beta). */
  geminiBaseUrl: string
  /** Primary protocol family for this platform. */
  protocol: 'anthropic' | 'openai' | 'gemini'
  /** Starter model ID suited for this platform. */
  defaultModel: string
  /** Website / root URL for deep link metadata. */
  websiteUrl: string
}

export interface GuiClientImportCard {
  id: 'cherry-studio' | 'chatbox'
  name: string
  deeplink: string
  providerType: string
  baseUrl: string
  model: string
}

export interface IdeClientGuide {
  id: 'cursor' | 'cline' | 'roo-code'
  name: string
  providerLabel: string
  baseUrl: string
  apiKey: string
  model: string
  stepsKey: string
}

function encodeBase64Utf8(payload: unknown): string {
  const json = JSON.stringify(payload)
  const bytes = new TextEncoder().encode(json)
  let binary = ''
  for (const byte of bytes) {
    binary += String.fromCharCode(byte)
  }
  return btoa(binary)
}

export function resolveClientEndpoints(
  platform: GroupPlatform,
  rawBaseUrl: string
): ResolvedClientEndpoints {
  const { baseRoot, apiBase, antigravityRoot, antigravityGeminiBase, geminiBase } =
    normalizeGatewayBaseUrls(rawBaseUrl)

  switch (platform) {
    case 'anthropic':
      return {
        openaiBaseUrl: apiBase,
        anthropicBaseUrl: baseRoot,
        geminiBaseUrl: geminiBase,
        protocol: 'anthropic',
        defaultModel: 'claude-sonnet-4-6',
        websiteUrl: baseRoot
      }
    case 'antigravity':
      return {
        openaiBaseUrl: apiBase,
        anthropicBaseUrl: antigravityRoot,
        geminiBaseUrl: antigravityGeminiBase,
        protocol: 'anthropic',
        defaultModel: 'claude-sonnet-4-6',
        websiteUrl: baseRoot
      }
    case 'gemini':
      return {
        openaiBaseUrl: apiBase,
        anthropicBaseUrl: baseRoot,
        geminiBaseUrl: geminiBase,
        protocol: 'gemini',
        defaultModel: 'gemini-2.5-flash',
        websiteUrl: baseRoot
      }
    case 'grok':
      return {
        openaiBaseUrl: apiBase,
        anthropicBaseUrl: baseRoot,
        geminiBaseUrl: geminiBase,
        protocol: 'openai',
        defaultModel: 'grok-4.5',
        websiteUrl: baseRoot
      }
    case 'deepseek':
      return {
        openaiBaseUrl: apiBase,
        anthropicBaseUrl: baseRoot,
        geminiBaseUrl: geminiBase,
        protocol: 'openai',
        defaultModel: 'deepseek-chat',
        websiteUrl: baseRoot
      }
    case 'kimi':
      return {
        openaiBaseUrl: apiBase,
        anthropicBaseUrl: baseRoot,
        geminiBaseUrl: geminiBase,
        protocol: 'openai',
        defaultModel: 'kimi-k2-0905-preview',
        websiteUrl: baseRoot
      }
    case 'zhipu':
      return {
        openaiBaseUrl: apiBase,
        anthropicBaseUrl: baseRoot,
        geminiBaseUrl: geminiBase,
        protocol: 'openai',
        defaultModel: 'glm-4.6',
        websiteUrl: baseRoot
      }
    case 'minimax':
      return {
        openaiBaseUrl: apiBase,
        anthropicBaseUrl: baseRoot,
        geminiBaseUrl: geminiBase,
        protocol: 'openai',
        defaultModel: 'MiniMax-M1',
        websiteUrl: baseRoot
      }
    case 'openai':
    default:
      return {
        openaiBaseUrl: apiBase,
        anthropicBaseUrl: baseRoot,
        geminiBaseUrl: geminiBase,
        protocol: 'openai',
        defaultModel: 'gpt-4o',
        websiteUrl: baseRoot
      }
  }
}

function normalizeProviderName(raw?: string): string {
  const trimmed = (raw || '').trim()
  return trimmed || 'Sub2API'
}

function importProviderId(baseUrl: string, platform: GroupPlatform): string {
  const gateway = baseUrl
    .replace(/^https?:\/\//i, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
  return `sub2api-${gateway || 'gateway'}-${platform}`
}

/**
 * Cherry Studio deep link protocol:
 * cherrystudio://providers/api-keys?v=1&data=<base64-json>
 */
export function buildCherryStudioDeeplink(input: ClientTemplateInput): string {
  const endpoints = resolveClientEndpoints(input.platform, input.baseUrl)
  const name = normalizeProviderName(input.providerName)
  const cherryBaseUrl =
    endpoints.protocol === 'anthropic'
      ? endpoints.anthropicBaseUrl
      : endpoints.protocol === 'gemini'
        ? endpoints.geminiBaseUrl
        : endpoints.openaiBaseUrl

  const payload = {
    id: importProviderId(endpoints.websiteUrl, input.platform),
    name,
    baseUrl: cherryBaseUrl,
    apiKey: input.apiKey,
    type: endpoints.protocol
  }

  return `cherrystudio://providers/api-keys?v=1&data=${encodeURIComponent(encodeBase64Utf8(payload))}`
}

/**
 * Chatbox (>= 1.15.1) deep link protocol:
 * chatbox://provider/import?config=<base64-json>
 */
export function buildChatboxDeeplink(input: ClientTemplateInput): string {
  const endpoints = resolveClientEndpoints(input.platform, input.baseUrl)
  const name = normalizeProviderName(input.providerName)
  const apiHost = endpoints.openaiBaseUrl.replace(/\/v1\/?$/, '')

  const payload = {
    id: importProviderId(endpoints.websiteUrl, input.platform),
    name,
    type: 'openai' as const,
    iconUrl: `${endpoints.websiteUrl}/logo.svg`,
    urls: {
      website: endpoints.websiteUrl
    },
    settings: {
      apiHost,
      apiKey: input.apiKey,
      models: [
        {
          modelId: endpoints.defaultModel,
          nickname: endpoints.defaultModel,
          type: 'chat',
          capabilities: ['tool_use']
        }
      ]
    }
  }

  return `chatbox://provider/import?config=${encodeURIComponent(encodeBase64Utf8(payload))}`
}

export function resolveGuiImportCards(input: ClientTemplateInput): GuiClientImportCard[] {
  const endpoints = resolveClientEndpoints(input.platform, input.baseUrl)
  const cherryBaseUrl =
    endpoints.protocol === 'anthropic'
      ? endpoints.anthropicBaseUrl
      : endpoints.protocol === 'gemini'
        ? endpoints.geminiBaseUrl
        : endpoints.openaiBaseUrl

  return [
    {
      id: 'cherry-studio',
      name: 'Cherry Studio',
      deeplink: buildCherryStudioDeeplink(input),
      providerType:
        endpoints.protocol === 'anthropic'
          ? 'Anthropic'
          : endpoints.protocol === 'gemini'
            ? 'Gemini'
            : 'OpenAI Compatible',
      baseUrl: cherryBaseUrl,
      model: endpoints.defaultModel
    },
    {
      id: 'chatbox',
      name: 'Chatbox',
      deeplink: buildChatboxDeeplink(input),
      providerType: 'OpenAI Compatible',
      baseUrl: endpoints.openaiBaseUrl,
      model: endpoints.defaultModel
    }
  ]
}

export function resolveIdeGuides(input: ClientTemplateInput): IdeClientGuide[] {
  const endpoints = resolveClientEndpoints(input.platform, input.baseUrl)
  const isAnthropicNative = endpoints.protocol === 'anthropic'

  return [
    {
      id: 'cursor',
      name: 'Cursor',
      providerLabel: 'OpenAI API Key + Override OpenAI Base URL',
      baseUrl: endpoints.openaiBaseUrl,
      apiKey: input.apiKey,
      model: endpoints.defaultModel,
      stepsKey: 'keys.useKeyModal.ide.cursorSteps'
    },
    {
      id: 'cline',
      name: 'Cline',
      providerLabel: isAnthropicNative ? 'Anthropic (Use custom base URL)' : 'OpenAI Compatible',
      baseUrl: isAnthropicNative ? endpoints.anthropicBaseUrl : endpoints.openaiBaseUrl,
      apiKey: input.apiKey,
      model: endpoints.defaultModel,
      stepsKey: 'keys.useKeyModal.ide.clineSteps'
    },
    {
      id: 'roo-code',
      name: 'Roo Code',
      providerLabel: isAnthropicNative ? 'Anthropic (Custom Base URL)' : 'OpenAI Compatible',
      baseUrl: isAnthropicNative ? endpoints.anthropicBaseUrl : endpoints.openaiBaseUrl,
      apiKey: input.apiKey,
      model: endpoints.defaultModel,
      stepsKey: 'keys.useKeyModal.ide.rooCodeSteps'
    }
  ]
}

export function resolveSdkFiles(
  input: ClientTemplateInput,
  language: SdkLanguage
): FileConfig[] {
  const endpoints = resolveClientEndpoints(input.platform, input.baseUrl)
  const { apiKey } = input

  if (endpoints.protocol === 'anthropic') {
    if (language === 'node') {
      return [
        {
          path: 'Node.js / TypeScript (Anthropic SDK)',
          hint: 'npm install @anthropic-ai/sdk',
          content: `import Anthropic from "@anthropic-ai/sdk";

const client = new Anthropic({
  apiKey: "${apiKey}",
  baseURL: "${endpoints.anthropicBaseUrl}",
});

const message = await client.messages.create({
  model: "${endpoints.defaultModel}",
  max_tokens: 1024,
  messages: [{ role: "user", content: "Hello from Sub2API!" }],
});

console.log(message.content[0]);`
        }
      ]
    }
    return [
      {
        path: 'Python (Anthropic SDK)',
        hint: 'pip install anthropic',
        content: `from anthropic import Anthropic

client = Anthropic(
    api_key="${apiKey}",
    base_url="${endpoints.anthropicBaseUrl}",
)

message = client.messages.create(
    model="${endpoints.defaultModel}",
    max_tokens=1024,
    messages=[{"role": "user", "content": "Hello from Sub2API!"}],
)

print(message.content[0].text)`
      }
    ]
  }

  if (endpoints.protocol === 'gemini') {
    const geminiRoot = endpoints.geminiBaseUrl.replace(/\/v1beta\/?$/, '')
    if (language === 'node') {
      return [
        {
          path: 'Node.js / TypeScript (@google/genai)',
          hint: 'npm install @google/genai',
          content: `import { GoogleGenAI } from "@google/genai";

const ai = new GoogleGenAI({
  apiKey: "${apiKey}",
  httpOptions: { baseUrl: "${geminiRoot}" },
});

const response = await ai.models.generateContent({
  model: "${endpoints.defaultModel}",
  contents: "Hello from Sub2API!",
});

console.log(response.text);`
        }
      ]
    }
    return [
      {
        path: 'Python (google-genai)',
        hint: 'pip install google-genai',
        content: `from google import genai
from google.genai import types

client = genai.Client(
    api_key="${apiKey}",
    http_options=types.HttpOptions(base_url="${geminiRoot}"),
)

response = client.models.generate_content(
    model="${endpoints.defaultModel}",
    contents="Hello from Sub2API!",
)

print(response.text)`
      }
    ]
  }

  if (language === 'node') {
    return [
      {
        path: 'Node.js / TypeScript (OpenAI SDK)',
        hint: 'npm install openai',
        content: `import OpenAI from "openai";

const client = new OpenAI({
  apiKey: "${apiKey}",
  baseURL: "${endpoints.openaiBaseUrl}",
});

const response = await client.chat.completions.create({
  model: "${endpoints.defaultModel}",
  messages: [{ role: "user", content: "Hello from Sub2API!" }],
});

console.log(response.choices[0].message.content);`
      }
    ]
  }

  return [
    {
      path: 'Python (OpenAI SDK)',
      hint: 'pip install openai',
      content: `from openai import OpenAI

client = OpenAI(
    api_key="${apiKey}",
    base_url="${endpoints.openaiBaseUrl}",
)

response = client.chat.completions.create(
    model="${endpoints.defaultModel}",
    messages=[{"role": "user", "content": "Hello from Sub2API!"}],
)

print(response.choices[0].message.content)`
    }
  ]
}
