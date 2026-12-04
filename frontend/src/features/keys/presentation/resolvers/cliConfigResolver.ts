import type { GroupPlatform } from '@/types'

export type CodexAuthMode = 'legacy' | 'api-key'

export interface FileConfig {
  path: string
  content: string
  hint?: string
  tokens?: Array<{ text: string; className: string }>
}

export interface CliTranslator {
  (key: string): string
}

export interface ResolveCliFilesInput {
  platform: GroupPlatform
  clientTab: string
  shellTab: string
  baseUrl: string
  apiKey: string
  codexAuthMode: CodexAuthMode
  codexRemoteModelCatalog: boolean
  t: CliTranslator
}

const CODEX_PROVIDER_ID = 'sub2api_openai'
const CODEX_API_KEY_ENV = 'OPENAI_API_KEY'
const CODEX_DEFAULT_MODELS: Partial<Record<GroupPlatform, string>> = {
  anthropic: 'claude-sonnet-4-6',
  antigravity: 'claude-sonnet-4-6',
  deepseek: 'deepseek-chat',
  kimi: 'kimi-k2-0905-preview',
  zhipu: 'glm-4.6',
  minimax: 'MiniMax-M1'
}

export function supportsCodexModelCatalog(platform?: GroupPlatform | null): boolean {
  return platform === 'openai' || platform === 'composite'
}

export function normalizeGatewayBaseUrls(rawBaseUrl: string) {
  const baseUrl = rawBaseUrl || (typeof window !== 'undefined' ? window.location.origin : '')
  const baseRoot = baseUrl.replace(/\/v1\/?$/, '').replace(/\/+$/, '')
  const ensureV1 = (value: string) => {
    const trimmed = value.replace(/\/+$/, '')
    return trimmed.endsWith('/v1') ? trimmed : `${trimmed}/v1`
  }
  const ensureV1Beta = (value: string) => {
    const trimmed = value.replace(/\/+$/, '')
    return trimmed.endsWith('/v1beta') ? trimmed : `${trimmed}/v1beta`
  }

  return {
    baseUrl,
    baseRoot,
    apiBase: ensureV1(baseRoot),
    antigravityRoot: `${baseRoot}/antigravity`,
    antigravityBase: ensureV1(`${baseRoot}/antigravity`),
    antigravityGeminiBase: ensureV1Beta(`${baseRoot}/antigravity`),
    geminiBase: ensureV1Beta(baseRoot)
  }
}

export function generateSystemOneCurl(baseUrl: string, apiKey: string, shellTab: string): FileConfig {
  const endpoint = `${baseUrl}/v1/systemone`
  const payload = `{
  "model": "jev-latest",
  "state": "Text to evaluate",
  "questions": {
    "safety": {
      "type": "noul",
      "instructions": "Evaluate whether the text is unsafe"
    }
  }
}`
  if (shellTab === 'powershell') {
    return {
      path: 'PowerShell',
      content: `$headers = @{ Authorization = "Bearer ${apiKey}" }
$body = @'
${payload}
'@
Invoke-RestMethod -Method Post -Uri "${endpoint}" -Headers $headers -ContentType "application/json" -Body $body`
    }
  }
  if (shellTab === 'cmd') {
    return {
      path: 'Command Prompt',
      content: String.raw`curl -X POST "${endpoint}" ^
  -H "Authorization: Bearer ${apiKey}" ^
  -H "Content-Type: application/json" ^
  --data "{\"model\":\"jev-latest\",\"state\":\"Text to evaluate\",\"questions\":{\"safety\":{\"type\":\"noul\",\"instructions\":\"Evaluate whether the text is unsafe\"}}}"`
    }
  }
  return {
    path: 'Terminal',
    content: `curl -X POST "${endpoint}" \\
  -H "Authorization: Bearer ${apiKey}" \\
  -H "Content-Type: application/json" \\
  --data '${payload}'`
  }
}

export function generateAnthropicFiles(
  baseUrl: string,
  apiKey: string,
  shellTab: string,
  t: CliTranslator
): FileConfig[] {
  let path: string
  let content: string

  switch (shellTab) {
    case 'unix':
      path = 'Terminal'
      content = `export ANTHROPIC_BASE_URL="${baseUrl}"
export ANTHROPIC_AUTH_TOKEN="${apiKey}"
export CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`
      break
    case 'cmd':
      path = 'Command Prompt'
      content = `set ANTHROPIC_BASE_URL=${baseUrl}
set ANTHROPIC_AUTH_TOKEN=${apiKey}
set CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`
      break
    case 'powershell':
      path = 'PowerShell'
      content = `$env:ANTHROPIC_BASE_URL="${baseUrl}"
$env:ANTHROPIC_AUTH_TOKEN="${apiKey}"
$env:CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`
      break
    default:
      path = 'Terminal'
      content = ''
  }

  const vscodeSettingsPath =
    shellTab === 'unix' ? '~/.claude/settings.json' : '%USERPROFILE%\\.claude\\settings.json'

  const vscodeContent = `{
  "$schema": "https://json.schemastore.org/claude-code-settings.json",
  "env": {
    "ANTHROPIC_BASE_URL": "${baseUrl}",
    "ANTHROPIC_AUTH_TOKEN": "${apiKey}",
    "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1"
  }
}`

  return [
    { path, content },
    {
      path: vscodeSettingsPath,
      content: vscodeContent,
      hint: t('keys.useKeyModal.claudeSettingsHint')
    }
  ]
}

export function generateGrokClaudeFiles(
  baseUrl: string,
  apiKey: string,
  shellTab: string,
  t: CliTranslator
): FileConfig[] {
  const environment = {
    ANTHROPIC_BASE_URL: baseUrl,
    ANTHROPIC_AUTH_TOKEN: apiKey,
    ANTHROPIC_MODEL: 'grok-4.5',
    ANTHROPIC_DEFAULT_OPUS_MODEL: 'grok-4.5',
    ANTHROPIC_DEFAULT_SONNET_MODEL: 'grok-4.5',
    ANTHROPIC_DEFAULT_HAIKU_MODEL: 'grok-4.5',
    ANTHROPIC_DEFAULT_FABLE_MODEL: 'grok-4.5',
    CLAUDE_CODE_SUBAGENT_MODEL: 'grok-4.5',
    CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC: '1'
  }
  let path: string
  let content: string

  switch (shellTab) {
    case 'unix':
      path = 'Terminal'
      content = Object.entries(environment)
        .map(([name, value]) => `export ${name}="${value}"`)
        .join('\n')
      break
    case 'cmd':
      path = 'Command Prompt'
      content = Object.entries(environment)
        .map(([name, value]) => `set ${name}=${value}`)
        .join('\n')
      break
    case 'powershell':
      path = 'PowerShell'
      content = Object.entries(environment)
        .map(([name, value]) => `$env:${name}="${value}"`)
        .join('\n')
      break
    default:
      path = 'Terminal'
      content = ''
  }

  const settingsPath =
    shellTab === 'unix' ? '~/.claude/settings.json' : '%USERPROFILE%\\.claude\\settings.json'

  return [
    { path, content },
    {
      path: settingsPath,
      content: JSON.stringify(
        {
          $schema: 'https://json.schemastore.org/claude-code-settings.json',
          env: environment
        },
        null,
        2
      ),
      hint: t('keys.useKeyModal.claudeSettingsHint')
    }
  ]
}

function generateGeminiCliContent(
  baseUrl: string,
  apiKey: string,
  shellTab: string,
  t: CliTranslator
): FileConfig {
  const shells = {
    unix: { path: 'Terminal', prefix: 'export ', quote: '"' },
    cmd: { path: 'Command Prompt', prefix: 'set ', quote: '' },
    powershell: { path: 'PowerShell', prefix: '$env:', quote: '"' }
  }
  if (shellTab !== 'unix' && shellTab !== 'cmd' && shellTab !== 'powershell') {
    return { path: 'Terminal', content: '' }
  }

  const { path, prefix, quote } = shells[shellTab]
  const tokens: NonNullable<FileConfig['tokens']> = []
  for (const [name, value] of [
    ['GOOGLE_GEMINI_BASE_URL', baseUrl],
    ['GEMINI_API_KEY', apiKey],
    ['GEMINI_MODEL', 'gemini-2.0-flash']
  ]) {
    if (tokens.length) tokens.push({ text: '\n', className: '' })
    tokens.push(
      { text: prefix, className: 'text-emerald-300' },
      { text: name, className: 'text-sky-200' },
      { text: '=', className: 'text-slate-400' },
      { text: `${quote}${value}${quote}`, className: 'text-amber-200' }
    )
  }
  if (shellTab !== 'cmd') {
    tokens.push({
      text: `  # ${t('keys.useKeyModal.gemini.modelComment')}`,
      className: 'text-slate-500'
    })
  }
  return { path, content: tokens.map(({ text }) => text).join(''), tokens }
}

function buildCodexModelCatalogUrl(baseUrl: string): string {
  const root = baseUrl.replace(/\/+$/, '').replace(/\/v1$/, '')
  return `${root}/backend-api/codex/models`
}

function escapeTomlBasicString(value: string): string {
  return value.replace(/\\/g, '\\\\').replace(/"/g, '\\"')
}

function generateCodexProviderAuthConfig(codexAuthMode: CodexAuthMode, openAIExtensions: boolean): string {
  if (codexAuthMode === 'api-key') {
    const actorHeader = openAIExtensions
      ? '\nhttp_headers = { "x-openai-actor-authorization" = "local-image-extension" }'
      : ''
    return `env_key = "${CODEX_API_KEY_ENV}"
requires_openai_auth = false${actorHeader}`
  }
  return 'requires_openai_auth = true'
}

function generateCodexEnvironmentFile(apiKey: string, shellTab: string): FileConfig {
  const isWindows = shellTab === 'windows'
  return {
    path: isWindows ? 'PowerShell' : 'Terminal',
    content: isWindows
      ? `$env:${CODEX_API_KEY_ENV}="${apiKey}"`
      : `export ${CODEX_API_KEY_ENV}="${apiKey}"`
  }
}

function generateOpenAIConfigContent(
  baseUrl: string,
  { platform, codexAuthMode, codexRemoteModelCatalog }: ResolveCliFilesInput,
  supportsWebSockets: boolean
): string {
  const openAIExtensions = supportsCodexModelCatalog(platform) || platform === 'multimodal'
  const model = CODEX_DEFAULT_MODELS[platform] ?? 'gpt-5.6-sol'
  const websocketConfig = supportsWebSockets ? '\nsupports_websockets = true' : ''
  const catalogConfig = codexRemoteModelCatalog && supportsCodexModelCatalog(platform)
    ? `\nmodel_catalog_url = "${escapeTomlBasicString(buildCodexModelCatalogUrl(baseUrl))}"`
    : ''
  const openAIConfig = openAIExtensions
    ? '\nweb_search = "live"\nmodel_reasoning_effort = "xhigh"\nmodel_context_window = 1000000'
    : '\nweb_search = "disabled"'

  return `model_provider = "${CODEX_PROVIDER_ID}"
model = "${model}"
review_model = "${model}"${openAIConfig}

[model_providers.${CODEX_PROVIDER_ID}]
name = "OpenAI"
base_url = "${escapeTomlBasicString(baseUrl)}"
wire_api = "responses"${websocketConfig}${catalogConfig}
${generateCodexProviderAuthConfig(codexAuthMode, openAIExtensions)}

[features]
${openAIExtensions && codexAuthMode === 'api-key' ? 'image_generation = true\n' : ''}goals = true`
}

function generateOpenAIFiles(
  baseUrl: string,
  input: ResolveCliFilesInput,
  supportsWebSockets = false
): FileConfig[] {
  const { apiKey, shellTab, codexAuthMode, t } = input
  const isWindows = shellTab === 'windows'
  const configDir = isWindows ? '%userprofile%\\.codex' : '~/.codex'

  const files: FileConfig[] = [
    {
      path: `${configDir}/config.toml`,
      content: generateOpenAIConfigContent(baseUrl, input, supportsWebSockets),
      hint: t('keys.useKeyModal.openai.configTomlHint')
    }
  ]

  if (codexAuthMode === 'api-key') {
    files.push(generateCodexEnvironmentFile(apiKey, shellTab))
    return files
  }

  files.push({
    path: `${configDir}/auth.json`,
    content: `{
  "OPENAI_API_KEY": "${apiKey}"
}`
  })
  return files
}

export function generateGrokFiles(
  baseUrl: string,
  apiKey: string,
  shellTab: string,
  t: CliTranslator
): FileConfig[] {
  const isWindows = shellTab === 'windows'
  const configDir = isWindows ? '%userprofile%\\.grok' : '~/.grok'
  const configContent = `[models]
default = "grok"
web_search = "grok"

[model."grok"]
model = "grok-4.5"
base_url = "${baseUrl}"
name = "Grok 4.5"
api_key = "${apiKey}"
api_backend = "responses"
context_window = 1000000
supports_backend_search = true`

  return [
    {
      path: `${configDir}/config.toml`,
      content: configContent,
      hint: t('keys.useKeyModal.grok.configTomlHint')
    }
  ]
}

export function generateGrokCodexFiles(
  baseUrl: string,
  apiKey: string,
  shellTab: string,
  t: CliTranslator
): FileConfig[] {
  const isWindows = shellTab === 'windows'
  const configPath = isWindows
    ? '%USERPROFILE%\\.codex\\config.toml'
    : '~/.codex/config.toml'
  const configContent = `model_provider = "sub2api_grok"
model = "grok-4.5"
review_model = "grok-4.5"
web_search = "live"
model_reasoning_effort = "xhigh"
model_context_window = 1000000

[model_providers.sub2api_grok]
name = "Sub2API Grok"
base_url = "${baseUrl}"
env_key = "SUB2API_API_KEY"
wire_api = "responses"
supports_websockets = true`
  const environmentContent = isWindows
    ? `$env:SUB2API_API_KEY="${apiKey}"`
    : `export SUB2API_API_KEY="${apiKey}"`

  return [
    {
      path: configPath,
      content: configContent,
      hint: t('keys.useKeyModal.grok.codexConfigTomlHint')
    },
    {
      path: isWindows ? 'PowerShell' : 'Terminal',
      content: environmentContent
    }
  ]
}

export function resolveCliFiles(input: ResolveCliFilesInput): FileConfig[] {
  const { platform, clientTab, shellTab, apiKey, t } = input
  const { baseRoot, apiBase, antigravityRoot } =
    normalizeGatewayBaseUrls(input.baseUrl)

  if (platform === 'typesafe') {
    return [generateSystemOneCurl(baseRoot, apiKey, shellTab)]
  }

  switch (platform) {
    case 'openai':
      if (clientTab === 'claude') {
        return generateAnthropicFiles(baseRoot, apiKey, shellTab, t)
      }
      return generateOpenAIFiles(apiBase, input, clientTab === 'codex-ws')
    case 'gemini':
      if (clientTab === 'claude') {
        return generateAnthropicFiles(baseRoot, apiKey, shellTab, t)
      }
      return [generateGeminiCliContent(baseRoot, apiKey, shellTab, t)]
    case 'antigravity':
      if (clientTab === 'gemini') {
        return [generateGeminiCliContent(antigravityRoot, apiKey, shellTab, t)]
      }
      if (clientTab === 'codex') {
        return generateOpenAIFiles(apiBase, input)
      }
      return generateAnthropicFiles(antigravityRoot, apiKey, shellTab, t)
    case 'grok':
      if (clientTab === 'claude') {
        return generateGrokClaudeFiles(baseRoot, apiKey, shellTab, t)
      }
      if (clientTab === 'codex') {
        return generateGrokCodexFiles(apiBase, apiKey, shellTab, t)
      }
      return generateGrokFiles(apiBase, apiKey, shellTab, t)
    case 'kimi':
    case 'zhipu':
    case 'deepseek':
    case 'minimax':
    case 'opencode_go':
    case 'command_code':
    case 'cline':
    case 'multimodal':
    case 'anthropic':
    case 'composite':
    default:
      return clientTab === 'codex'
        ? generateOpenAIFiles(apiBase, input)
        : generateAnthropicFiles(baseRoot, apiKey, shellTab, t)
  }
}
