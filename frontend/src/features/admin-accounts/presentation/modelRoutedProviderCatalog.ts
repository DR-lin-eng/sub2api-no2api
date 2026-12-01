// Built-in starter model catalogs and official account hosts for the
// model-routed Command Code and Cline platforms. Admins can still add any
// other model; the catalog only seeds the whitelist picker.

export type ModelRoutedProviderPlatform = 'command_code' | 'cline'

export const COMMAND_CODE_MODELS = [
  'claude-sonnet-4-6',
  'gpt-5.5',
  'deepseek/deepseek-v4-flash',
  'deepseek/deepseek-v4-flash-fast',
  'zai-org/GLM-5.3',
]

export const CLINE_MODELS = [
  'deepseek/deepseek-v4-flash',
  'cline-pass/glm-5.3-flash',
  'cline-pass/glm-5.3',
]

const OFFICIAL_HOSTS: Record<ModelRoutedProviderPlatform, string> = {
  command_code: 'api.commandcode.ai',
  cline: 'api.cline.bot',
}

export function isModelRoutedProviderPlatform(platform: string): platform is ModelRoutedProviderPlatform {
  return platform === 'command_code' || platform === 'cline'
}

export function modelRoutedProviderModels(platform: ModelRoutedProviderPlatform): string[] {
  return platform === 'command_code' ? COMMAND_CODE_MODELS : CLINE_MODELS
}

// Mirrors backend modelRoutedBalanceSupported: only official HTTPS hosts
// expose the credit balance endpoints; custom relays never receive the key.
export function modelRoutedBalanceSupported(platform: string, baseURL: unknown, fallbackURL: string): boolean {
  if (!isModelRoutedProviderPlatform(platform)) return false
  const raw = typeof baseURL === 'string' && baseURL.trim() ? baseURL.trim() : fallbackURL
  try {
    const parsed = new URL(raw)
    return parsed.protocol === 'https:' && parsed.hostname.toLowerCase() === OFFICIAL_HOSTS[platform]
  } catch {
    return false
  }
}
