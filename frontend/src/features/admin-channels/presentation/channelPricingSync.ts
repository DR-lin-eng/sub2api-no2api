import type { BillingMode, BillingModelSource } from '@/core/constants/channel'
import type { PricingCandidate, PricingCandidatesRequest } from '../data/datasources/adminChannelsDatasource'
import { newPricingEntry, type PricingFormEntry } from './adminChannelSignals'
import type { PlatformSection } from './channelFormCodec'
import type { ChannelPlatform } from './channelProviders'

export const MAX_RULE_MODELS = 100
export type PricingSelectionTarget = { section: PlatformSection; index: number }
export interface PricingRow extends PricingCandidate {
  key: string
  coveredBy?: string
}

// Same identity as domain.NormalizeChannelPricingModelName. Mapping sources
// deliberately do not use this normalization.
export function pricingKey(name: string): string {
  const lower = name.trim().toLowerCase()
  return lower.startsWith('claude-') ? lower.replace(/\./g, '-') : lower
}

export function pricingRequest(
  sections: PlatformSection[], source: BillingModelSource, channelID?: number
): PricingCandidatesRequest {
  return {
    channel_id: channelID,
    billing_model_source: source,
    sections: sections.filter(s => s.enabled && s.group_ids.length).map(s => ({
      platform: s.platform,
      group_ids: [...new Set(s.group_ids)],
      model_mapping: { ...s.model_mapping },
    })),
  }
}

function coverage(entries: PricingFormEntry[]) {
  const exact = new Map<string, string>()
  const prefixes = new Map<string, string>()
  for (const entry of entries) {
    for (const raw of entry.models) {
      const name = raw.trim()
      if (name.endsWith('*')) prefixes.set(pricingKey(name.slice(0, -1)), name)
      else if (name) exact.set(pricingKey(name), name)
    }
  }
  return (id: string) => {
    const match = exact.get(id)
    if (match) return match
    for (const [prefix, pattern] of prefixes) {
      if (id.startsWith(prefix)) return pattern
    }
    return undefined
  }
}

export function pricingRows(sections: PlatformSection[], models: PricingCandidate[]): PricingRow[] {
  const byPlatform = new Map(sections.filter(s => s.enabled).map(s => [s.platform, {
    groups: new Set(s.group_ids), covered: coverage(s.model_pricing),
  }]))
  const result = new Map<string, PricingRow>()
  for (const item of models) {
    const section = byPlatform.get(item.platform)
    const model = item.model.trim()
    if (!section || !model || model.includes('*') || !item.group_ids.some(id => section.groups.has(id))) continue
    const id = pricingKey(model)
    const key = item.platform + '/' + id
    if (!result.has(key)) result.set(key, { ...item, model, key, coveredBy: section.covered(id) })
  }
  return [...result.values()]
}

export function missingCatalogModels(entries: PricingFormEntry[], models: string[]): string[] {
  const covered = coverage(entries)
  const missing = new Map<string, string>()
  for (const model of models) {
    const id = pricingKey(model)
    if (id && !model.includes('*') && !covered(id) && !missing.has(id)) missing.set(id, model.trim())
  }
  return [...missing.values()]
}

// Recheck the current draft at confirmation time, including any intervening
// platform catalog sync. Only append names the administrator selected.
export function applyPricingSelection(
  sections: PlatformSection[], selected: PricingCandidate[], shared: boolean, mode: BillingMode,
  target?: PricingSelectionTarget,
): number {
  const names = new Map<ChannelPlatform, string[]>()
  for (const row of pricingRows(sections, selected)) {
    if (row.coveredBy) continue
    const list = names.get(row.platform) ?? []
    list.push(row.model)
    names.set(row.platform, list)
  }
  if (target) {
    const { section, index } = target
    const entry = section.model_pricing[index]
    const added = names.get(section.platform)
    if (!sections.includes(section) || !entry || !added || entry.models.length + added.length > MAX_RULE_MODELS) return 0
    section.model_pricing[index] = { ...entry, models: [...entry.models, ...added] }
    return added.length
  }
  let count = 0
  for (const section of sections) {
    const list = names.get(section.platform)
    if (!section.enabled || !list) continue
    const size = shared ? MAX_RULE_MODELS : 1
    for (let start = 0; start < list.length; start += size) {
      const entry = newPricingEntry(list.slice(start, start + size))
      entry.billing_mode = mode
      section.model_pricing.push(entry)
    }
    count += list.length
  }
  return count
}
