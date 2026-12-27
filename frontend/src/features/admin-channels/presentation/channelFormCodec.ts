import type {
  AccountStatsPricingRule,
  Channel,
  ChannelModelPricing,
} from '@/features/admin-channels/data/datasources/adminChannelsDatasource'
import {
  apiIntervalsToForm,
  formIntervalsToAPI,
  mTokToPerToken,
  perTokenToMTok,
  type PricingFormEntry,
} from '@/features/admin-channels/presentation/adminChannelSignals'
import type { AdminGroup, GroupPlatform } from '@/types'
import { readVideoRules, serializeVideoRule, type VideoRuleDraft, type ChannelVideoRuleMap } from './channelVideoRules'
import { channelPlatformOrder, supportsChannelOption, type ChannelPlatform } from './channelProviders'

export interface FormPricingRule {
  name: string
  group_ids: number[]
  account_ids: number[]
  pricing: PricingFormEntry[]
}

export interface PlatformSection {
  platform: ChannelPlatform
  enabled: boolean
  collapsed: boolean
  group_ids: number[]
  model_mapping: Record<string, string>
  model_pricing: PricingFormEntry[]
  videoRules?: VideoRuleDraft[]
  web_search_emulation: boolean
  codex_video_read_bridge?: 'inherit' | 'enabled' | 'disabled'
  codex_image_generation_bridge: boolean
  bedrock_cc_compat: boolean
  account_stats_pricing_rules: FormPricingRule[]
}

export interface ChannelAPIFields {
  group_ids: number[]
  model_pricing: ChannelModelPricing[]
  model_mapping: Record<string, Record<string, string>>
  features_config: Record<string, unknown>
}

function pricingFormEntryToAPI(
  entry: PricingFormEntry,
  platform: GroupPlatform,
): ChannelModelPricing {
  return {
    platform,
    models: entry.models,
    billing_mode: entry.billing_mode,
    input_price: mTokToPerToken(entry.input_price),
    output_price: mTokToPerToken(entry.output_price),
    cache_write_price: mTokToPerToken(entry.cache_write_price),
    cache_write_1h_price: mTokToPerToken(entry.cache_write_1h_price),
    cache_write_12h_price: mTokToPerToken(entry.cache_write_12h_price),
    cache_read_price: mTokToPerToken(entry.cache_read_price),
    image_input_price: mTokToPerToken(entry.image_input_price),
    image_output_price: mTokToPerToken(entry.image_output_price),
    per_request_price:
      entry.per_request_price != null && entry.per_request_price !== ''
        ? Number(entry.per_request_price)
        : null,
    fast_multiplier: entry.fast_multiplier != null && entry.fast_multiplier !== '' ? Number(entry.fast_multiplier) : null,
    flex_multiplier: entry.flex_multiplier != null && entry.flex_multiplier !== '' ? Number(entry.flex_multiplier) : null,
    ultrafast_multiplier: entry.ultrafast_multiplier != null && entry.ultrafast_multiplier !== '' ? Number(entry.ultrafast_multiplier) : null,
    ...(entry.inherit_catalog_image_prices === true ? { inherit_catalog_image_prices: true } : {}),
    ...reasoningEffortMultipliersToAPI(entry.reasoning_effort_multipliers),
    intervals: formIntervalsToAPI(entry.intervals || []),
    ...(entry.time_pricing && entry.time_pricing.periods.length > 0
      ? {
          time_pricing: {
            timezone: entry.time_pricing.timezone,
            weekdays_only: entry.time_pricing.weekdays_only === true,
            periods: entry.time_pricing.periods.map(period => ({
              start_time: period.start_time,
              end_time: period.end_time,
              multiplier: Number(period.multiplier)
            }))
          }
        }
      : {}),
  }
}

export const REASONING_EFFORT_BILLING_KEYS = ['minimal', 'low', 'medium', 'high', 'xhigh', 'max'] as const

function reasoningEffortMultipliersToAPI(
  form: Record<string, number | string | null> | null | undefined,
): { reasoning_effort_multipliers?: Record<string, number> } {
  const out: Record<string, number> = {}
  for (const effort of REASONING_EFFORT_BILLING_KEYS) {
    const raw = form?.[effort]
    if (raw == null || raw === '') continue
    const value = Number(raw)
    // Invalid values (0, negative) are sent through so the backend rejects the save
    // instead of silently deleting the configured multiplier.
    out[effort] = value
  }
  return Object.keys(out).length > 0 ? { reasoning_effort_multipliers: out } : {}
}

function pricingAPIEntryToForm(
  entry: ChannelModelPricing,
  cloneModels = false,
): PricingFormEntry {
  return {
    models: cloneModels ? [...(entry.models || [])] : entry.models || [],
    billing_mode: entry.billing_mode,
    input_price: perTokenToMTok(entry.input_price),
    output_price: perTokenToMTok(entry.output_price),
    cache_write_price: perTokenToMTok(entry.cache_write_price),
    cache_write_1h_price: perTokenToMTok(entry.cache_write_1h_price),
    cache_write_12h_price: perTokenToMTok(entry.cache_write_12h_price),
    cache_read_price: perTokenToMTok(entry.cache_read_price),
    image_input_price: perTokenToMTok(entry.image_input_price),
    image_output_price: perTokenToMTok(entry.image_output_price),
    per_request_price: entry.per_request_price,
    fast_multiplier: entry.fast_multiplier ?? null,
    flex_multiplier: entry.flex_multiplier ?? null,
    ultrafast_multiplier: entry.ultrafast_multiplier ?? null,
    inherit_catalog_image_prices: entry.inherit_catalog_image_prices === true,
    reasoning_effort_multipliers: entry.reasoning_effort_multipliers ? { ...entry.reasoning_effort_multipliers } : null,
    intervals: apiIntervalsToForm(entry.intervals || []),
    time_pricing: entry.time_pricing
      ? {
          timezone: entry.time_pricing.timezone,
          weekdays_only: entry.time_pricing.weekdays_only === true,
          periods: (entry.time_pricing.periods || []).map(period => ({ ...period }))
        }
      : null,
  }
}

export function buildAccountStatsPricingRules(
  sections: PlatformSection[],
): AccountStatsPricingRule[] {
  const rules: AccountStatsPricingRule[] = []
  for (const section of sections) {
    if (!section.enabled) continue
    for (const rule of section.account_stats_pricing_rules) {
      rules.push({
        name: rule.name,
        group_ids: rule.group_ids,
        account_ids: rule.account_ids,
        pricing: rule.pricing
          .filter(entry => entry.models.length > 0)
          .map(entry => pricingFormEntryToAPI(entry, section.platform)),
      })
    }
  }
  return rules
}

export function buildChannelAPIFields(
  sections: PlatformSection[],
  existingFeaturesConfig?: Record<string, unknown>,
  options?: { expose_response_model?: boolean },
): ChannelAPIFields {
  const groupIds: number[] = []
  const modelPricing: ChannelModelPricing[] = []
  const modelMapping: Record<string, Record<string, string>> = {}
  const featuresConfig: Record<string, unknown> = existingFeaturesConfig
    ? { ...existingFeaturesConfig }
    : {}

  for (const section of sections) {
    if (!section.enabled) continue
    groupIds.push(...section.group_ids)

    if (Object.keys(section.model_mapping).length > 0) {
      modelMapping[section.platform] = { ...section.model_mapping }
    }

    for (const entry of section.model_pricing) {
      if (entry.models.length === 0) continue
      modelPricing.push(pricingFormEntryToAPI(entry, section.platform))
    }
  }

  const videoRules: ChannelVideoRuleMap = { ...(existingFeaturesConfig?.video_model_rules as ChannelVideoRuleMap | undefined) }
  for (const section of sections) {
    if (section.enabled && section.videoRules?.length) {
      videoRules[section.platform] = Object.fromEntries(section.videoRules.map(rule => [rule.model.trim(), serializeVideoRule(rule)]))
    } else if (!section.enabled || section.videoRules) {
      delete videoRules[section.platform]
    }
  }
  // Explicit {} clears the last rule. Old clients omitting this key preserve it.
  if (existingFeaturesConfig?.video_model_rules || Object.keys(videoRules).length) featuresConfig.video_model_rules = videoRules

  const existingWebSearchEmulation = existingFeaturesConfig?.web_search_emulation
  const webSearchEmulation: Record<string, unknown> =
    existingWebSearchEmulation && typeof existingWebSearchEmulation === 'object'
      ? { ...(existingWebSearchEmulation as Record<string, unknown>) }
      : {}
  let webSearchTouched = false
  const codexImageGenerationBridge: Record<string, boolean> = {}
  for (const section of sections) {
    if (supportsChannelOption(section.platform, 'web_search_emulation')) {
      webSearchEmulation[section.platform] = section.enabled ? !!section.web_search_emulation : false
      webSearchTouched = true
    }
    if (!section.enabled) continue
    if (supportsChannelOption(section.platform, 'codex_image_generation_bridge')) {
      codexImageGenerationBridge[section.platform] = !!section.codex_image_generation_bridge
    }
  }

  if (webSearchTouched || Object.keys(webSearchEmulation).length > 0) {
    featuresConfig.web_search_emulation = webSearchEmulation
  }
  if (Object.keys(codexImageGenerationBridge).length > 0) {
    featuresConfig.codex_image_generation_bridge = codexImageGenerationBridge
  } else {
    delete featuresConfig.codex_image_generation_bridge
  }
  const video = sections.find(section => section.enabled && section.platform === 'openai')?.codex_video_read_bridge
  const previous = featuresConfig.codex_video_read_bridge
  const overrides = previous && typeof previous === 'object' ? { ...previous } as Record<string, unknown> : {}
  if (video === 'enabled' || video === 'disabled') overrides.openai = video === 'enabled'
  else delete overrides.openai
  if (Object.keys(overrides).length) featuresConfig.codex_video_read_bridge = overrides
  else delete featuresConfig.codex_video_read_bridge
  featuresConfig.bedrock_cc_compat = sections.some(
    section => section.enabled && supportsChannelOption(section.platform, 'bedrock_cc_compat') && section.bedrock_cc_compat
  )
  if (options?.expose_response_model !== undefined) {
    featuresConfig.expose_response_model = !!options.expose_response_model
  }

  return {
    group_ids: Array.from(new Set(groupIds)),
    model_pricing: modelPricing,
    model_mapping: modelMapping,
    features_config: featuresConfig,
  }
}

export function channelToPlatformSections(
  channel: Channel,
  groups: AdminGroup[],
  platformOrder: readonly ChannelPlatform[] = channelPlatformOrder,
): PlatformSection[] {
  const groupPlatformMap = new Map<number, GroupPlatform>()
  for (const group of groups) {
    groupPlatformMap.set(group.id, group.platform)
  }

  const activePlatforms = new Set<GroupPlatform>()
  for (const groupId of channel.group_ids || []) {
    const platform = groupPlatformMap.get(groupId)
    if (platform === 'composite') {
      platformOrder.forEach(candidate => activePlatforms.add(candidate))
    } else if (platform) {
      activePlatforms.add(platform)
    }
  }
  for (const pricing of channel.model_pricing || []) {
    if (pricing.platform) activePlatforms.add(pricing.platform as GroupPlatform)
  }
  for (const platform of Object.keys(channel.model_mapping || {})) {
    if (platformOrder.includes(platform as ChannelPlatform)) {
      activePlatforms.add(platform as GroupPlatform)
    }
  }

  const sections: PlatformSection[] = []
  for (const platform of platformOrder) {
    if (!activePlatforms.has(platform)) continue

    const groupIds = (channel.group_ids || []).filter(groupId => {
      const groupPlatform = groupPlatformMap.get(groupId)
      return groupPlatform === platform || groupPlatform === 'composite'
    })
    const pricing = (channel.model_pricing || [])
      .filter(entry => (entry.platform || 'anthropic') === platform)
      .map(entry => pricingAPIEntryToForm(entry))
    const featuresConfig = channel.features_config
    const webSearchEmulation = featuresConfig?.web_search_emulation as
      | Record<string, boolean>
      | undefined
    const video = featuresConfig?.codex_video_read_bridge
    const override = typeof video === 'boolean' ? video : (video as Record<string, unknown> | undefined)?.[platform]
    const codexImageGenerationBridge = featuresConfig?.codex_image_generation_bridge as
      | Record<string, boolean>
      | undefined

    sections.push({
      platform,
      enabled: true,
      collapsed: false,
      group_ids: groupIds,
      model_mapping: { ...(channel.model_mapping || {})[platform] },
      model_pricing: pricing,
      videoRules: readVideoRules(featuresConfig, platform),
      web_search_emulation: webSearchEmulation?.[platform] === true,
      codex_video_read_bridge: override === true ? 'enabled' : override === false ? 'disabled' : 'inherit',
      codex_image_generation_bridge: codexImageGenerationBridge?.[platform] === true,
      bedrock_cc_compat: featuresConfig?.bedrock_cc_compat === true,
      account_stats_pricing_rules: [],
    })
  }

  return sections
}

export function distributeAccountStatsPricingRules(
  sections: PlatformSection[],
  apiRules: AccountStatsPricingRule[],
  groups: AdminGroup[],
): void {
  const groupPlatformMap = new Map<number, GroupPlatform>()
  for (const group of groups) {
    groupPlatformMap.set(group.id, group.platform)
  }

  for (const apiRule of apiRules) {
    const platforms = new Set<GroupPlatform>()
    for (const groupId of apiRule.group_ids || []) {
      const platform = groupPlatformMap.get(groupId)
      if (platform && platform !== 'composite') platforms.add(platform)
    }
    if (platforms.size === 0 && apiRule.pricing?.length > 0) {
      const platform = apiRule.pricing[0].platform as GroupPlatform | undefined
      if (platform) platforms.add(platform)
    }
    const targetPlatform = platforms.size >= 1 ? [...platforms][0] : null
    if (!targetPlatform) continue

    const section = sections.find(candidate => candidate.platform === targetPlatform)
    if (!section) continue
    section.account_stats_pricing_rules.push({
      name: apiRule.name || '',
      group_ids: [...(apiRule.group_ids || [])],
      account_ids: [...(apiRule.account_ids || [])],
      pricing: (apiRule.pricing || []).map(entry => pricingAPIEntryToForm(entry, true)),
    })
  }
}
