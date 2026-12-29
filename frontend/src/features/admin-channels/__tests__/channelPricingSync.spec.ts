import { describe, expect, it } from 'vitest'
import type { PricingCandidate } from '../data/datasources/adminChannelsDatasource'
import { buildChannelAPIFields, type PlatformSection } from '../presentation/channelFormCodec'
import { newPricingEntry } from '../presentation/adminChannelSignals'
import { applyPricingSelection, missingCatalogModels, pricingRequest, pricingRows } from '../presentation/channelPricingSync'

function section(platform: PlatformSection['platform'] = 'multimodal'): PlatformSection {
  return {
    platform, enabled: true, collapsed: false, group_ids: [7, 7], model_mapping: {},
    model_pricing: [], account_stats_pricing_rules: [], web_search_emulation: false,
    codex_image_generation_bridge: false, bedrock_cc_compat: false,
  }
}
const row = (model: string, platform: PricingCandidate['platform'] = 'multimodal'): PricingCandidate =>
  ({ model, platform, group_ids: [7] })

describe('channel pricing sync', () => {
  it('only sends enabled group selections and copies current mappings, never prices or private notes', () => {
    const media = section()
    media.model_mapping = { film: 'clip' }
    media.model_pricing.push(newPricingEntry(['a']))
    const draft = pricingRequest([media, { ...section('grok'), enabled: false }, { ...section('openai'), group_ids: [] }], 'requested', 11)
    media.model_mapping.film = 'changed'
    expect(draft).toEqual({ channel_id: 11, billing_model_source: 'requested', sections: [
      { platform: 'multimodal', group_ids: [7], model_mapping: { film: 'clip' } },
    ] })
  })

  it('compares like the pricing cache and preserves all manual edits on repeated imports', () => {
    const media = section()
    const other = section('openai')
    const saved = { ...newPricingEntry(['Clip-*', 'Claude-Opus-4.6']), output_price: '0', fast_multiplier: 3 }
    media.model_pricing.push(saved)
    const candidates = [row('clip-A'), row('claude-opus-4-6'), row('movie 2'), row('MOVIE 2'), row('clip-A', 'openai'),
      row('*'), row(''), { ...row('hidden'), group_ids: [8] }]
    expect(pricingRows([media, other], candidates).map(r => r.coveredBy)).toEqual(['Clip-*', 'Claude-Opus-4.6', undefined, undefined])
    expect(applyPricingSelection([media, other], candidates, false, 'token')).toBe(2)
    expect(applyPricingSelection([media, other], candidates, false, 'video')).toBe(0)
    expect(media.model_pricing[0]).toBe(saved)
    expect(media.model_pricing[1]).toEqual(newPricingEntry(['movie 2']))
    expect(other.model_pricing[0].models).toEqual(['clip-A'])
    expect(missingCatalogModels(media.model_pricing, ['Clip-a', 'Claude-opus-4-6', 'MOVIE 2', 'b', 'B'])).toEqual(['b'])
    expect(buildChannelAPIFields([media, other]).model_pricing[0].output_price).toBe(0)
  })

  it('groups by provider and splits after 100 without truncation, or produces separate editable rows', () => {
    const a = section()
    const b = section('grok')
    const models = [...Array.from({ length: 213 }, (_, i) => row('电影 ' + i)), row('电影 0', 'grok')]
    expect(applyPricingSelection([a, b], models, true, 'video')).toBe(214)
    expect(a.model_pricing.map(e => e.models.length)).toEqual([100, 100, 13])
    expect(b.model_pricing[0]).toMatchObject({ models: ['电影 0'], billing_mode: 'video', per_request_price: null })
    const c = section()
    applyPricingSelection([c], models, false, 'token')
    expect(c.model_pricing).toHaveLength(213)
    expect(c.model_pricing[212].models).toEqual(['电影 212'])
  })

  it('can append to an existing tiered rule without replacing its prices or exceeding the cap', () => {
    const a = section()
    const entry = { ...newPricingEntry(['old']), billing_mode: 'video' as const, per_request_price: 3, time_pricing: { timezone: 'UTC', periods: [] } }
    a.model_pricing.push(entry)
    const target = { section: a, index: 0 }
    expect(applyPricingSelection([a], [row('old'), row('new')], false, 'token', target)).toBe(1)
    expect(a.model_pricing[0]).toEqual({ ...entry, models: ['old', 'new'] })
    expect(entry.models).toEqual(['old'])
    expect(applyPricingSelection([a], Array.from({ length: 99 }, (_, i) => row('m' + i)), false, 'token', target)).toBe(0)
    expect(a.model_pricing[0].models).toEqual(['old', 'new'])
  })
})
