import type { GroupPlatform } from '@/types'

export type CodexAuthMode = 'legacy' | 'api-key'

export interface FileConfig {
  path: string
  content: string
  hint?: string
  highlighted?: string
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

const escapeHtml = (value: string) =>
  value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')

const wrapToken = (className: string, value: string) =>
  `<span class="${className}">${escapeHtml(value)}</span>`

const keyword = (value: string) => wrapToken('text-emerald-300', value)
const variable = (value: string) => wrapToken('text-sky-200', value)
const operator = (value: string) => wrapToken('text-slate-400', value)
const stringToken = (value: string) => wrapToken('text-amber-200', value)
const comment = (value: string) => wrapToken('text-slate-500', value)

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

export function generateGeminiCliContent(
  baseUrl: string,
  apiKey: string,
  shellTab: string,
  t: CliTranslator
): FileConfig {
  const model = 'gemini-2.0-flash'
  const modelComment = t('keys.useKeyModal.gemini.modelComment')
  let path: string
  let content: string
  let highlighted: string

  switch (shellTab) {
    case 'unix':
      path = 'Terminal'
      content = `export GOOGLE_GEMINI_BASE_URL="${baseUrl}"
export GEMINI_API_KEY="${apiKey}"
export GEMINI_MODEL="${model}"  # ${modelComment}`
      highlighted = `${keyword('export')} ${variable('GOOGLE_GEMINI_BASE_URL')}${operator('=')}${stringToken(`"${baseUrl}"`)}
${keyword('export')} ${variable('GEMINI_API_KEY')}${operator('=')}${stringToken(`"${apiKey}"`)}
${keyword('export')} ${variable('GEMINI_MODEL')}${operator('=')}${stringToken(`"${model}"`)}  ${comment(`# ${modelComment}`)}`
      break
    case 'cmd':
      path = 'Command Prompt'
      content = `set GOOGLE_GEMINI_BASE_URL=${baseUrl}
set GEMINI_API_KEY=${apiKey}
set GEMINI_MODEL=${model}`
      highlighted = `${keyword('set')} ${variable('GOOGLE_GEMINI_BASE_URL')}${operator('=')}${stringToken(baseUrl)}
${keyword('set')} ${variable('GEMINI_API_KEY')}${operator('=')}${stringToken(apiKey)}
${keyword('set')} ${variable('GEMINI_MODEL')}${operator('=')}${stringToken(model)}
${comment(`REM ${modelComment}`)}`
      break
    case 'powershell':
      path = 'PowerShell'
      content = `$env:GOOGLE_GEMINI_BASE_URL="${baseUrl}"
$env:GEMINI_API_KEY="${apiKey}"
$env:GEMINI_MODEL="${model}"  # ${modelComment}`
      highlighted = `${keyword('$env:')}${variable('GOOGLE_GEMINI_BASE_URL')}${operator('=')}${stringToken(`"${baseUrl}"`)}
${keyword('$env:')}${variable('GEMINI_API_KEY')}${operator('=')}${stringToken(`"${apiKey}"`)}
${keyword('$env:')}${variable('GEMINI_MODEL')}${operator('=')}${stringToken(`"${model}"`)}  ${comment(`# ${modelComment}`)}`
      break
    default:
      path = 'Terminal'
      content = ''
      highlighted = ''
  }

  return { path, content, highlighted }
}

function buildCodexModelCatalogUrl(baseUrl: string): string {
  const root = baseUrl.replace(/\/+$/, '').replace(/\/v1$/, '')
  return `${root}/backend-api/codex/models`
}

function escapeTomlBasicString(value: string): string {
  return value.replace(/\\/g, '\\\\').replace(/"/g, '\\"')
}

function generateCodexProviderAuthConfig(codexAuthMode: CodexAuthMode): string {
  if (codexAuthMode === 'api-key') {
    return `env_key = "${CODEX_API_KEY_ENV}"
requires_openai_auth = false
http_headers = { "x-openai-actor-authorization" = "local-image-extension" }`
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

export function generateOpenAIConfigContent(
  baseUrl: string,
  codexAuthMode: CodexAuthMode,
  codexRemoteModelCatalog: boolean,
  supportsWebSockets = false
): string {
  const websocketConfig = supportsWebSockets ? '\nsupports_websockets = true' : ''
  const catalogConfig = codexRemoteModelCatalog
    ? `\nmodel_catalog_url = "${escapeTomlBasicString(buildCodexModelCatalogUrl(baseUrl))}"`
    : ''

  return `model_provider = "${CODEX_PROVIDER_ID}"
model = "gpt-5.6-sol"
review_model = "gpt-5.6-sol"
web_search = "live"
model_reasoning_effort = "xhigh"
model_context_window = 1000000

[model_providers.${CODEX_PROVIDER_ID}]
name = "OpenAI"
base_url = "${baseUrl}"
wire_api = "responses"${websocketConfig}${catalogConfig}
${generateCodexProviderAuthConfig(codexAuthMode)}

[features]
${codexAuthMode === 'api-key' ? 'image_generation = true\n' : ''}goals = true`
}

export function generateOpenAIFiles(
  baseUrl: string,
  apiKey: string,
  shellTab: string,
  codexAuthMode: CodexAuthMode,
  codexRemoteModelCatalog: boolean,
  t: CliTranslator,
  supportsWebSockets = false
): FileConfig[] {
  const isWindows = shellTab === 'windows'
  const configDir = isWindows ? '%userprofile%\\.codex' : '~/.codex'

  const files: FileConfig[] = [
    {
      path: `${configDir}/config.toml`,
      content: generateOpenAIConfigContent(
        baseUrl,
        codexAuthMode,
        codexRemoteModelCatalog,
        supportsWebSockets
      ),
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
  const {
    platform,
    clientTab,
    shellTab,
    apiKey,
    codexAuthMode,
    codexRemoteModelCatalog,
    t
  } = input
  const { baseUrl, baseRoot, apiBase, antigravityRoot, antigravityBase } =
    normalizeGatewayBaseUrls(input.baseUrl)

  if (platform === 'typesafe') {
    return [generateSystemOneCurl(baseRoot, apiKey, shellTab)]
  }

  switch (platform) {
    case 'openai':
      if (clientTab === 'claude') {
        return generateAnthropicFiles(baseRoot, apiKey, shellTab, t)
      }
      if (clientTab === 'codex-ws') {
        return generateOpenAIFiles(
          apiBase,
          apiKey,
          shellTab,
          codexAuthMode,
          codexRemoteModelCatalog,
          t,
          true
        )
      }
      return generateOpenAIFiles(
        apiBase,
        apiKey,
        shellTab,
        codexAuthMode,
        codexRemoteModelCatalog,
        t,
        false
      )
    case 'gemini':
      if (clientTab === 'claude') {
        return generateAnthropicFiles(baseRoot, apiKey, shellTab, t)
      }
      if (clientTab === 'codex') {
        return generateOpenAIFiles(
          apiBase,
          apiKey,
          shellTab,
          codexAuthMode,
          codexRemoteModelCatalog,
          t,
          false
        )
      }
      return [generateGeminiCliContent(baseUrl, apiKey, shellTab, t)]
    case 'antigravity':
      if (clientTab === 'gemini') {
        return [generateGeminiCliContent(antigravityRoot, apiKey, shellTab, t)]
      }
      if (clientTab === 'codex') {
        return generateOpenAIFiles(
          antigravityBase,
          apiKey,
          shellTab,
          codexAuthMode,
          codexRemoteModelCatalog,
          t,
          false
        )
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
        ? generateOpenAIFiles(
            apiBase,
            apiKey,
            shellTab,
            codexAuthMode,
            codexRemoteModelCatalog,
            t,
            false
          )
        : generateAnthropicFiles(baseRoot, apiKey, shellTab, t)
  }
}
