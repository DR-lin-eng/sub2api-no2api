/**
 * Model Plaza API（公开端点，可匿名访问）
 * 以分组为中心的模型价目：分组信息 + 模型渠道定价 + LiteLLM 官方参考价。
 * 带 token 请求时后端会额外返回专属分组与用户专属倍率。
 */

import { apiClient } from '@/core/networks/client'
import type { UserSupportedModelPricing } from '@/features/channels-user/data/datasources/channelsUserDatasource'

/** LiteLLM 官方参考价（USD per token，字段缺失 = 官方数据未覆盖）。 */
export interface PlazaOfficialPricing {
  input_price: number | null
  output_price: number | null
  /** 5m 缓存写入（= LiteLLM cache_creation）。 */
  cache_write_price: number | null
  /** 1h 缓存写入（LiteLLM cache_creation_above_1hr），多数模型缺失。 */
  cache_write_1h_price?: number | null
  cache_read_price: number | null
  /** 'CNY' = official RMB price list; absent = USD. */
  currency?: string
}

/** 模型能力元信息（compact=1 顶层去重返回）。 */
export interface PlazaModelCapabilities {
  mode?: string
  supports_prompt_caching?: boolean
  long_context_threshold?: number
  supports_vision?: boolean
  supports_reasoning?: boolean
}

export interface PlazaModel {
  name: string
  platform: string
  /** Per-group output capability. Video can be billed per second, request or token. */
  supports_video?: boolean
  pricing: UserSupportedModelPricing | null
  official_pricing: PlazaOfficialPricing | null
  /** 'CNY' when pricing is the official RMB price billed as-is; absent = USD. */
  currency?: string
}

export interface ModelPlazaGroup {
  id: number
  name: string
  description: string
  platform: string
  /** 'standard' | 'subscription' */
  subscription_type: string
  rate_multiplier: number
  /** 管理端配置的排序优先级（数值越小越靠前）。 */
  sort_order?: number
  /** 登录且管理员为该用户配了专属倍率时返回；生效倍率 = user_rate ?? rate_multiplier。 */
  user_rate_multiplier?: number
  peak_rate_enabled: boolean
  peak_start: string
  peak_end: string
  peak_rate_multiplier: number
  is_exclusive: boolean
  /** 图片计费模型使用独立倍率，不取分组或用户专属倍率。 */
  image_rate_independent: boolean
  image_rate_multiplier: number
  video_rate_independent?: boolean
  video_rate_multiplier?: number
  models: PlazaModel[]
}

export interface ModelPlazaResponse {
  /** 管理员配置的全局价格说明（Markdown）。 */
  description: string
  health_enabled?: boolean
  /** compact=1 返回的顶层官方参考价字典（key = lowercase(model.name)）。 */
  official_catalog?: Record<string, PlazaOfficialPricing | null>
  /** compact=1 返回的顶层模型能力字典（key = lowercase(model.name)）。 */
  model_capabilities?: Record<string, PlazaModelCapabilities | null>
  groups: ModelPlazaGroup[]
}

export type PlazaHealthStatus = 'healthy' | 'degraded' | 'unhealthy' | 'idle'

export interface PlazaModelHealth {
  status: PlazaHealthStatus
  success_rate: number | null
  p50_ttft_ms: number | null
  p95_ttft_ms: number | null
  avg_tps: number | null
  avg_duration_ms: number | null
  sample_count: number
  window_used: '15m' | '60m' | string
  buckets_6h: string
}

export interface PlazaGroupHealth {
  status: PlazaHealthStatus
  success_rate: number | null
  p50_ttft_ms: number | null
  sample_count: number
  window_used: '15m' | '60m' | string
  degraded_models: number
  unhealthy_models: number
  buckets_6h: string
  models: Record<string, PlazaModelHealth>
}

export interface PlazaHealthSnapshot {
  updated_at: string
  trend_updated_at?: string
  groups: Record<string, PlazaGroupHealth>
}

/** 将 compact=1 响应中顶层 official_catalog O(1) 还原到每个模型条目的 official_pricing。 */
export function hydrateModelPlazaResponse(raw: ModelPlazaResponse): ModelPlazaResponse {
  const catalog = raw.official_catalog
  if (!catalog) {
    return raw
  }
  const groups = (raw.groups ?? []).map((group) => ({
    ...group,
    models: (group.models ?? []).map((model) => {
      if (model.official_pricing !== undefined) {
        return model
      }
      const key = model.name.trim().toLowerCase()
      return {
        ...model,
        official_pricing: catalog[key] ?? null
      }
    })
  }))
  return {
    ...raw,
    groups
  }
}

/** 获取模型广场数据（默认使用 compact=1 载荷去重模式）。开关未启用时后端返回 404。 */
export async function getModelPlaza(options?: {
  signal?: AbortSignal
  compact?: boolean
}): Promise<ModelPlazaResponse> {
  const useCompact = options?.compact !== false
  const { data } = await apiClient.get<ModelPlazaResponse>('/model-plaza', {
    params: useCompact ? { compact: 1 } : undefined,
    signal: options?.signal
  })
  return hydrateModelPlazaResponse(data)
}

/** 获取模型广场各可见分组/模型的被动健康度与性能快照。 */
export async function getModelPlazaHealth(options?: {
  signal?: AbortSignal
}): Promise<PlazaHealthSnapshot> {
  const { data } = await apiClient.get<PlazaHealthSnapshot>('/model-plaza/health', {
    signal: options?.signal
  })
  return data
}

export const modelPlazaAPI = { getModelPlaza, getModelPlazaHealth }

export default modelPlazaAPI
