const OFFICIAL_OPENAI_API_HOST = 'api.openai.com'

export function isCustomOpenAIBaseUrl(raw: string | null | undefined): boolean {
  const value = (raw ?? '').trim()
  if (!value) return false
  try {
    const url = new URL(value)
    if (url.protocol !== 'http:' && url.protocol !== 'https:') return false
    return url.hostname.toLowerCase().replace(/\.$/, '') !== OFFICIAL_OPENAI_API_HOST
  } catch {
    return false
  }
}
