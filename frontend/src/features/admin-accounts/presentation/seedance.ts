export type MediaProtocol = 'relay' | 'ark' | 'third_party_video'

export const SEEDANCE_VOLCENGINE_URL = 'https://ark.cn-beijing.volces.com/api/v3'
export const SEEDANCE_BYTEPLUS_URL = 'https://ark.ap-southeast.bytepluses.com/api/v3'

// Keep the public IDs in sync with internal/modules/mediaprotocol/seedance.go.
// These are suggestions, not a live model discovery result.
const versions = [
  '2-6-261215', '2-5-260628', '2-5-flash-261115',
  '2-0-260128', '2-0-fast-260128', '2-0-mini-260615',
]
const volcengine = versions.map(version => 'doubao-seedance-' + version)
const byteplus = versions.map(version => 'dreamina-seedance-' + version)
export const SEEDANCE_MODELS = [...volcengine, ...byteplus]

export function seedanceRegion(baseURL: string): 'volcengine' | 'byteplus' | 'custom' {
  const base = baseURL.trim().toLowerCase().replace(/\/+$/, '').replace(/\/api\/v3$/, '')
  if (base + '/api/v3' === SEEDANCE_VOLCENGINE_URL) return 'volcengine'
  if (base + '/api/v3' === SEEDANCE_BYTEPLUS_URL) return 'byteplus'
  return 'custom'
}

export function seedanceModels(baseURL: string): string[] {
  switch (seedanceRegion(baseURL)) {
    case 'volcengine': return volcengine
    case 'byteplus': return byteplus
    default: return SEEDANCE_MODELS
  }
}

export function mediaProtocolFromCredentials(credentials?: Record<string, unknown>): MediaProtocol {
  const value = typeof credentials?.media_protocol === 'string' ? credentials.media_protocol.trim() : ''
  return value === 'ark' || value === 'third_party_video' ? value : 'relay'
}

export function changedMediaOrigin(previous: unknown, next: string): boolean {
  if (typeof previous !== 'string' || previous.trim() === next.trim()) return false
  try {
    return new URL(previous).origin !== new URL(next).origin
  } catch {
    return true
  }
}
