import type {
  PlazaGroupHealth,
  PlazaHealthSnapshot,
  PlazaHealthStatus,
  PlazaModelHealth
} from '../../data/datasources/modelPlazaDatasource'

export type BucketCode = 'g' | 'w' | 'r' | 'i'

export interface AggregatedModelHealth {
  status: PlazaHealthStatus
  healthyCount: number
  degradedCount: number
  unhealthyCount: number
  idleCount: number
  totalCount: number
  bestSuccessRate: number | null
  bestP50TtftMs: number | null
  avgTps: number | null
  avgDurationMs: number | null
  totalSamples: number
}

export interface HealthOfferRef {
  groupId: number
  modelName: string
}

export function normalizeHealthModelKey(modelName: string): string {
  return modelName.trim().toLowerCase()
}

export function lookupGroupHealth(
  snapshot: PlazaHealthSnapshot | null | undefined,
  groupId: number
): PlazaGroupHealth | null {
  if (!snapshot?.groups) return null
  return snapshot.groups[String(groupId)] ?? null
}

export function lookupModelHealth(
  snapshot: PlazaHealthSnapshot | null | undefined,
  groupId: number,
  modelName: string
): PlazaModelHealth | null {
  const group = lookupGroupHealth(snapshot, groupId)
  if (!group?.models) return null
  const key = normalizeHealthModelKey(modelName)
  return group.models[key] ?? null
}

export function statusSortRank(status: PlazaHealthStatus): number {
  switch (status) {
    case 'healthy':
      return 0
    case 'degraded':
      return 1
    case 'idle':
      return 2
    case 'unhealthy':
      return 3
    default:
      return 4
  }
}

/**
 * 聚合同一模型在多个分组下的健康状态与性能摘要：
 * - 状态优先级：任一 healthy => healthy；否则任一 degraded => degraded；否则任一 unhealthy => unhealthy；否则 idle
 * - bestP50TtftMs：优先取健康分组中的最快 P50 TTFT；若无健康分组，再回退到所有有数据的分组
 * - avgTps / avgDurationMs：优先按健康分组样本量加权平均；若无健康分组，回退到全部有效样本
 */
export function aggregateModelHealth(
  snapshot: PlazaHealthSnapshot | null | undefined,
  offers: HealthOfferRef[]
): AggregatedModelHealth | null {
  if (!snapshot || offers.length === 0) return null

  let healthyCount = 0
  let degradedCount = 0
  let unhealthyCount = 0
  let idleCount = 0
  let totalSamples = 0

  const entries: PlazaModelHealth[] = []
  const healthyEntries: PlazaModelHealth[] = []
  const seenKeys = new Set<string>()
  let uniqueOfferCount = 0

  for (const offer of offers) {
    const dedupKey = `${offer.groupId}:${normalizeHealthModelKey(offer.modelName)}`
    if (seenKeys.has(dedupKey)) continue
    seenKeys.add(dedupKey)
    uniqueOfferCount++

    const mh = lookupModelHealth(snapshot, offer.groupId, offer.modelName)
    if (!mh) {
      idleCount++
      continue
    }
    entries.push(mh)
    totalSamples += mh.sample_count ?? 0
    switch (mh.status) {
      case 'healthy':
        healthyCount++
        healthyEntries.push(mh)
        break
      case 'degraded':
        degradedCount++
        break
      case 'unhealthy':
        unhealthyCount++
        break
      default:
        idleCount++
        break
    }
  }

  let status: PlazaHealthStatus = 'idle'
  if (healthyCount > 0) status = 'healthy'
  else if (degradedCount > 0) status = 'degraded'
  else if (unhealthyCount > 0) status = 'unhealthy'

  const preferredPool = healthyEntries.length > 0 ? healthyEntries : entries

  const bestP50TtftMs = minMetric(preferredPool, (m) => m.p50_ttft_ms)
    ?? minMetric(entries, (m) => m.p50_ttft_ms)

  const avgTps = weightedAverageMetric(preferredPool, (m) => m.avg_tps)
    ?? weightedAverageMetric(entries, (m) => m.avg_tps)

  const avgDurationMs = weightedAverageMetric(preferredPool, (m) => m.avg_duration_ms)
    ?? weightedAverageMetric(entries, (m) => m.avg_duration_ms)

  const bestSuccessRate = maxMetric(preferredPool, (m) => m.success_rate)
    ?? maxMetric(entries, (m) => m.success_rate)

  return {
    status,
    healthyCount,
    degradedCount,
    unhealthyCount,
    idleCount,
    totalCount: uniqueOfferCount,
    bestSuccessRate,
    bestP50TtftMs,
    avgTps: avgTps != null ? Math.round(avgTps * 10) / 10 : null,
    avgDurationMs: avgDurationMs != null ? Math.round(avgDurationMs) : null,
    totalSamples
  }
}

function minMetric(
  list: PlazaModelHealth[],
  getter: (m: PlazaModelHealth) => number | null | undefined
): number | null {
  let best: number | null = null
  for (const item of list) {
    const v = getter(item)
    if (v != null && Number.isFinite(v) && v > 0) {
      if (best === null || v < best) best = v
    }
  }
  return best
}

function maxMetric(
  list: PlazaModelHealth[],
  getter: (m: PlazaModelHealth) => number | null | undefined
): number | null {
  let best: number | null = null
  for (const item of list) {
    const v = getter(item)
    if (v != null && Number.isFinite(v)) {
      if (best === null || v > best) best = v
    }
  }
  return best
}

function weightedAverageMetric(
  list: PlazaModelHealth[],
  getter: (m: PlazaModelHealth) => number | null | undefined
): number | null {
  let weightedSum = 0
  let weightTotal = 0
  for (const item of list) {
    const v = getter(item)
    if (v != null && Number.isFinite(v) && v > 0) {
      const weight = item.sample_count > 0 ? item.sample_count : 1
      weightedSum += v * weight
      weightTotal += weight
    }
  }
  if (weightTotal <= 0) return null
  return weightedSum / weightTotal
}

export function formatTtft(ms: number | null | undefined): string {
  if (ms == null || !Number.isFinite(ms) || ms <= 0) return '-'
  if (ms < 1000) return `${Math.round(ms)}ms`
  return `${(ms / 1000).toFixed(1)}s`
}

export function formatDuration(ms: number | null | undefined): string {
  if (ms == null || !Number.isFinite(ms) || ms <= 0) return '-'
  if (ms < 1000) return `${Math.round(ms)}ms`
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)}s`
  const mins = Math.floor(ms / 60_000)
  const secs = Math.round((ms % 60_000) / 1000)
  return `${mins}m${secs}s`
}

export function formatTps(tps: number | null | undefined): string {
  if (tps == null || !Number.isFinite(tps) || tps <= 0) return '-'
  return `${Math.round(tps)} tok/s`
}

export function formatSuccessRate(rate: number | null | undefined): string {
  if (rate == null || !Number.isFinite(rate)) return '-'
  return `${rate.toFixed(1)}%`
}

export function parseBuckets6h(buckets: string | null | undefined): BucketCode[] {
  const out: BucketCode[] = []
  const raw = (buckets ?? '').trim()
  for (let i = 0; i < 12; i++) {
    const ch = raw[i]
    if (ch === 'g' || ch === 'w' || ch === 'r' || ch === 'i') {
      out.push(ch)
    } else {
      out.push('i')
    }
  }
  return out
}
