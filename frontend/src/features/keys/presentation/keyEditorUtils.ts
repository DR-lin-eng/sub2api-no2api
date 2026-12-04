import type { ApiKey } from '@/types'
import type { KeyFormState } from './keysPageContext'

export const OPEN_USE_KEY_AFTER_CREATE_STORAGE_KEY = 'api-key-open-use-key-after-create'

export function createEmptyKeyFormState(): KeyFormState {
  return {
    name: '',
    group_id: null,
    group_bindings: [],
    status: 'active',
    use_custom_key: false,
    custom_key: '',
    enable_ip_restriction: false,
    ip_whitelist: '',
    ip_blacklist: '',
    enable_quota: false,
    quota: null,
    concurrency_limit: 0,
    enable_rate_limit: false,
    rate_limit_5h: null,
    rate_limit_1d: null,
    rate_limit_7d: null,
    enable_expiration: false,
    expiration_preset: '30',
    expiration_date: ''
  }
}

export function serializeKeyFormState(state: KeyFormState): string {
  return JSON.stringify({
    name: state.name,
    group_bindings: state.group_bindings.map((b) => ({
      group_id: b.group_id,
      max_rate_multiplier: b.max_rate_multiplier ?? null
    })),
    status: state.status,
    use_custom_key: state.use_custom_key,
    custom_key: state.custom_key,
    enable_ip_restriction: state.enable_ip_restriction,
    ip_whitelist: state.ip_whitelist,
    ip_blacklist: state.ip_blacklist,
    quota: state.quota ?? null,
    concurrency_limit: Number(state.concurrency_limit) || 0,
    enable_rate_limit: state.enable_rate_limit,
    rate_limit_5h: state.rate_limit_5h ?? null,
    rate_limit_1d: state.rate_limit_1d ?? null,
    rate_limit_7d: state.rate_limit_7d ?? null,
    enable_expiration: state.enable_expiration,
    expiration_preset: state.expiration_preset,
    expiration_date: state.expiration_date
  })
}

export function formatDateTimeLocal(dateInput: Date | string): string {
  const date = typeof dateInput === 'string' ? new Date(dateInput) : dateInput
  if (Number.isNaN(date.getTime())) return ''
  const pad = (n: number) => n.toString().padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

export function formatReadableDateTime(dateInput: Date | string): string {
  const date = typeof dateInput === 'string' ? new Date(dateInput) : dateInput
  if (Number.isNaN(date.getTime())) return ''
  const pad = (n: number) => n.toString().padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

export function buildKeyExpirationPayload(
  form: KeyFormState,
  editing: boolean,
  existingExpiration?: string | null
): { expiresInDays?: number; expiresAt?: string } {
  if (!form.enable_expiration || !form.expiration_date) {
    return { expiresAt: editing ? '' : undefined }
  }
  if (editing) {
    if (existingExpiration && form.expiration_date === formatDateTimeLocal(existingExpiration)) {
      return {}
    }
    return { expiresAt: new Date(form.expiration_date).toISOString() }
  }
  const days = Math.ceil((new Date(form.expiration_date).getTime() - Date.now()) / 86_400_000)
  return { expiresInDays: days > 0 ? days : 1 }
}

function isValidIPv4(value: string): boolean {
  const parts = value.split('.')
  if (parts.length !== 4) return false
  for (const part of parts) {
    if (!/^(0|[1-9]\d{0,2})$/.test(part)) return false
    const num = Number(part)
    if (num < 0 || num > 255) return false
  }
  return true
}

function isValidIPv6(value: string): boolean {
  if (!value || !value.includes(':')) return false
  // Disallow zone identifiers or triple colons
  if (value.includes('%') || value.includes(':::')) return false

  const doubleColonParts = value.split('::')
  if (doubleColonParts.length > 2) return false

  const parseSide = (side: string): number | null => {
    if (!side) return 0
    const groups = side.split(':')
    let count = 0
    for (let i = 0; i < groups.length; i++) {
      const g = groups[i]
      if (g.includes('.')) {
        // IPv4-embedded IPv6 must be the final segment
        if (i !== groups.length - 1 || !isValidIPv4(g)) return null
        count += 2
      } else {
        if (!/^[0-9a-fA-F]{1,4}$/.test(g)) return null
        count += 1
      }
    }
    return count
  }

  if (doubleColonParts.length === 1) {
    const total = parseSide(doubleColonParts[0])
    return total === 8
  }

  const left = parseSide(doubleColonParts[0])
  const right = parseSide(doubleColonParts[1])
  if (left === null || right === null) return false
  return left + right < 8
}

export function isValidIPOrCIDR(rawLine: string): boolean {
  const line = rawLine.trim()
  if (!line) return true
  const slashIdx = line.indexOf('/')
  if (slashIdx === -1) {
    return isValidIPv4(line) || isValidIPv6(line)
  }
  if (line.indexOf('/', slashIdx + 1) !== -1) return false

  const host = line.slice(0, slashIdx)
  const prefixRaw = line.slice(slashIdx + 1)
  if (!/^(0|[1-9]\d{0,2})$/.test(prefixRaw)) return false
  const prefix = Number(prefixRaw)

  if (isValidIPv4(host)) {
    return prefix >= 0 && prefix <= 32
  }
  if (isValidIPv6(host)) {
    return prefix >= 0 && prefix <= 128
  }
  return false
}

export function findInvalidIPLines(rawText: string): string[] {
  return rawText
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0 && !isValidIPOrCIDR(line))
}

export function parseIPList(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((ip) => ip.trim())
    .filter((ip) => ip.length > 0)
}

export function buildEditKeyFormState(key: ApiKey): KeyFormState {
  const hasIPRestriction = (key.ip_whitelist?.length > 0) || (key.ip_blacklist?.length > 0)
  const hasExpiration = !!key.expires_at
  const groupBindings = key.group_bindings?.length
    ? key.group_bindings.map((binding) => ({ ...binding }))
    : key.group_id
      ? [{ group_id: key.group_id, max_rate_multiplier: null }]
      : []

  return {
    name: key.name,
    group_id: groupBindings[0]?.group_id ?? null,
    group_bindings: groupBindings,
    status: key.status === 'quota_exhausted' || key.status === 'expired' ? 'inactive' : key.status,
    use_custom_key: false,
    custom_key: '',
    enable_ip_restriction: hasIPRestriction,
    ip_whitelist: (key.ip_whitelist || []).join('\n'),
    ip_blacklist: (key.ip_blacklist || []).join('\n'),
    enable_quota: key.quota > 0,
    quota: key.quota > 0 ? key.quota : null,
    concurrency_limit: key.concurrency_limit ?? 0,
    enable_rate_limit: (key.rate_limit_5h > 0) || (key.rate_limit_1d > 0) || (key.rate_limit_7d > 0),
    rate_limit_5h: key.rate_limit_5h || null,
    rate_limit_1d: key.rate_limit_1d || null,
    rate_limit_7d: key.rate_limit_7d || null,
    enable_expiration: hasExpiration,
    expiration_preset: 'custom',
    expiration_date: key.expires_at ? formatDateTimeLocal(key.expires_at) : ''
  }
}
