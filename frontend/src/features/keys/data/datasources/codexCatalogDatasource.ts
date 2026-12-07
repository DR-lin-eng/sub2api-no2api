import { apiClient } from '@/core/networks/client'

export function buildCodexModelsManifestUrl(baseUrl: string, clientVersion?: string): string {
  const base = baseUrl.trim().replace(/\/+$/, '')
  const endpoint = base.endsWith('/v1') ? `${base}/models` : `${base}/v1/models`
  return `${endpoint}?${new URLSearchParams(clientVersion ? { client_version: clientVersion, format: 'codex' } : { format: 'codex' })}`
}

export async function fetchCodexModelsManifest(baseUrl: string, apiKey: string): Promise<string> {
  const response = await apiClient.get<string>(buildCodexModelsManifestUrl(baseUrl), {
    gatewayCredential: true,
    withCredentials: false,
    headers: { Authorization: `Bearer ${apiKey}`, Accept: 'application/json' },
    responseType: 'text',
    transformResponse: [(data: string) => data],
  })
  if (new TextEncoder().encode(response.data).byteLength > 8 * 1024 * 1024) throw new Error('Catalog exceeds 8 MiB')
  const parsed = JSON.parse(response.data) as { models?: unknown }
  if (!Array.isArray(parsed.models)) throw new Error('Invalid model catalog')
  return JSON.stringify(parsed, null, 2)
}
