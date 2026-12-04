import { describe, expect, it } from 'vitest'
import type { PlazaHealthSnapshot } from '../data/datasources/modelPlazaDatasource'
import {
  aggregateModelHealth,
  formatDuration,
  formatSuccessRate,
  formatTps,
  formatTtft,
  parseBuckets6h
} from '../presentation/utils/plazaHealth'

describe('plazaHealth aggregation and formatting', () => {
  it('prioritizes healthy offers for fastest P50 TTFT and weighted TPS', () => {
    const snapshot: PlazaHealthSnapshot = {
      updated_at: '2026-12-04T12:00:00Z',
      groups: {
        '1': {
          status: 'healthy',
          success_rate: 99.5,
          p50_ttft_ms: 1200,
          sample_count: 100,
          window_used: '15m',
          degraded_models: 0,
          unhealthy_models: 0,
          buckets_6h: 'gggggggggggg',
          models: {
            'claude-sonnet-4-5': {
              status: 'healthy',
              success_rate: 99.5,
              p50_ttft_ms: 1200,
              p95_ttft_ms: 2500,
              avg_tps: 80,
              avg_duration_ms: null,
              sample_count: 100,
              window_used: '15m',
              buckets_6h: 'gggggggggggg'
            }
          }
        },
        '2': {
          status: 'healthy',
          success_rate: 98.0,
          p50_ttft_ms: 900,
          sample_count: 300,
          window_used: '15m',
          degraded_models: 0,
          unhealthy_models: 0,
          buckets_6h: 'gggggggggggg',
          models: {
            'claude-sonnet-4-5': {
              status: 'healthy',
              success_rate: 98.0,
              p50_ttft_ms: 900,
              p95_ttft_ms: 2100,
              avg_tps: 100,
              avg_duration_ms: null,
              sample_count: 300,
              window_used: '15m',
              buckets_6h: 'gggggggggggg'
            }
          }
        },
        '3': {
          status: 'unhealthy',
          success_rate: 40.0,
          p50_ttft_ms: 400, // faster than healthy, but unhealthy so must NOT win
          sample_count: 20,
          window_used: '15m',
          degraded_models: 0,
          unhealthy_models: 1,
          buckets_6h: 'rrrrrrrrrrrr',
          models: {
            'claude-sonnet-4-5': {
              status: 'unhealthy',
              success_rate: 40.0,
              p50_ttft_ms: 400,
              p95_ttft_ms: 900,
              avg_tps: 10,
              avg_duration_ms: null,
              sample_count: 20,
              window_used: '15m',
              buckets_6h: 'rrrrrrrrrrrr'
            }
          }
        }
      }
    }

    const agg = aggregateModelHealth(snapshot, [
      { groupId: 1, modelName: 'Claude-Sonnet-4-5' },
      { groupId: 2, modelName: 'claude-sonnet-4-5' },
      { groupId: 3, modelName: 'claude-sonnet-4-5' }
    ])

    expect(agg).not.toBeNull()
    expect(agg!.status).toBe('healthy')
    expect(agg!.healthyCount).toBe(2)
    expect(agg!.unhealthyCount).toBe(1)
    expect(agg!.bestP50TtftMs).toBe(900)
    // Weighted average of healthy pool: (80*100 + 100*300) / 400 = 95
    expect(agg!.avgTps).toBe(95)
    expect(agg!.bestSuccessRate).toBe(99.5)
  })

  it('handles media models with avg_duration_ms and formats metrics cleanly', () => {
    const snapshot: PlazaHealthSnapshot = {
      updated_at: '2026-12-04T12:00:00Z',
      groups: {
        '5': {
          status: 'healthy',
          success_rate: 99.0,
          p50_ttft_ms: null,
          sample_count: 15,
          window_used: '60m',
          degraded_models: 0,
          unhealthy_models: 0,
          buckets_6h: 'iiiiiiiggggg',
          models: {
            'gpt-image-1': {
              status: 'healthy',
              success_rate: 99.0,
              p50_ttft_ms: null,
              p95_ttft_ms: null,
              avg_tps: null,
              avg_duration_ms: 12400,
              sample_count: 15,
              window_used: '60m',
              buckets_6h: 'iiiiiiiggggg'
            }
          }
        }
      }
    }

    const agg = aggregateModelHealth(snapshot, [{ groupId: 5, modelName: 'gpt-image-1' }])
    expect(agg!.avgDurationMs).toBe(12400)
    expect(agg!.bestP50TtftMs).toBeNull()
    expect(agg!.avgTps).toBeNull()

    expect(formatTtft(840)).toBe('840ms')
    expect(formatTtft(1250)).toBe('1.3s')
    expect(formatTtft(null)).toBe('-')
    expect(formatTps(86.4)).toBe('86 tok/s')
    expect(formatDuration(12400)).toBe('12.4s')
    expect(formatSuccessRate(99.42)).toBe('99.4%')
    expect(parseBuckets6h('gwr')).toEqual([
      'g', 'w', 'r', 'i', 'i', 'i', 'i', 'i', 'i', 'i', 'i', 'i'
    ])
  })
})
