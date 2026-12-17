import type { ManifestConfig } from '../data/dtos/adminGroupDtos'

export function manifestDraft(source?: ManifestConfig) {
  return {
    enabled: source?.enabled === true,
    ids: source?.account_ids?.join(', ') ?? '',
    fallback: source?.fallback_to_scheduler === true
  }
}

export function parseManifestDraft(draft: ReturnType<typeof manifestDraft>): ManifestConfig | null {
  const ids = [...new Set(draft.ids.split(/[，,\s]+/).filter(Boolean))]
  if ((draft.enabled && !ids.length) || ids.length > 10 ||
    ids.some(id => !/^[1-9]\d*$/.test(id) || !Number.isSafeInteger(Number(id)))) return null
  return { enabled: draft.enabled, account_ids: ids.map(Number), fallback_to_scheduler: draft.fallback }
}
