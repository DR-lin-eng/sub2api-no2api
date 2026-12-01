/**
 * User-facing Channel Monitor API endpoints
 * Read-only views for end users to inspect channel availability/status.
 */

import { apiClient } from '@/core/networks/client'
import type { Provider, MonitorMode, MonitorStatus } from '@/features/admin-channel-monitor/data/datasources/adminChannelMonitorDatasource'

export type { Provider, MonitorMode, MonitorStatus } from '@/features/admin-channel-monitor/data/datasources/adminChannelMonitorDatasource'

export interface UserMonitorExtraModel {
  model: string
  status: MonitorStatus
  latency_ms: number | null
}

export interface MonitorTimelinePoint {
  status: MonitorStatus
  latency_ms: number | null
  ping_latency_ms: number | null
  checked_at: string
}

export interface UserMonitorView {
  id: number
  name: string
  provider: Provider
  monitor_mode?: MonitorMode
  group_name: string
  primary_model: string
  primary_status: MonitorStatus
  primary_latency_ms: number | null
  primary_ping_latency_ms: number | null
  availability_7d: number
  extra_models: UserMonitorExtraModel[]
  timeline: MonitorTimelinePoint[]
}

export interface UserMonitorListResponse {
  items: UserMonitorView[]
}

export interface UserMonitorModelDetail {
  model: string
  latest_status: MonitorStatus
  latest_latency_ms: number | null
  availability_7d: number
  availability_15d: number
  availability_30d: number
  avg_latency_7d_ms: number | null
}

export interface UserMonitorDetail {
  id: number
  name: string
  provider: Provider
  monitor_mode?: MonitorMode
  group_name: string
  models: UserMonitorModelDetail[]
}

/**
 * List all monitor views available to the current user.
 */
export async function list(options?: { signal?: AbortSignal }): Promise<UserMonitorListResponse> {
  const { data } = await apiClient.get<UserMonitorListResponse>('/channel-monitors', {
    signal: options?.signal,
  })
  return data
}

export async function listShared(options?: { signal?: AbortSignal }): Promise<UserMonitorListResponse> {
  const { data } = await apiClient.get<UserMonitorListResponse>('/channel-status-share', {
    signal: options?.signal,
  })
  return data
}

/**
 * Get detailed status (multi-window availability + latency) for a single monitor.
 */
export async function status(id: number): Promise<UserMonitorDetail> {
  const { data } = await apiClient.get<UserMonitorDetail>(`/channel-monitors/${id}/status`)
  return data
}

export async function statusShared(id: number): Promise<UserMonitorDetail> {
  const { data } = await apiClient.get<UserMonitorDetail>(`/channel-status-share/${id}/status`)
  return data
}

export async function statusBatch(ids: number[]): Promise<UserMonitorDetail[]> {
  const { data } = await apiClient.post<{ items: UserMonitorDetail[] }>(
    '/channel-monitors/status/batch',
    { ids }
  )
  return data.items
}

export async function statusBatchShared(ids: number[]): Promise<UserMonitorDetail[]> {
  const { data } = await apiClient.post<{ items: UserMonitorDetail[] }>(
    '/channel-status-share/status/batch',
    { ids }
  )
  return data.items
}

export type MonitorRankingWindow = '1h' | '24h'

export interface MonitorUserRankingItem {
  rank: number
  user_id?: number
  display_label: string
  is_self: boolean
  request_count: number
  success_count: number
  failure_count: number
  success_rate: number | null
  avg_ttft_ms: number | null
}

export interface MonitorUserRanking {
  enabled: boolean
  window: MonitorRankingWindow
  items: MonitorUserRankingItem[]
}

/**
 * Passive monitor user ranking. Non-admin viewers get masked labels and an
 * empty, disabled result unless the administrator enabled user ranking.
 */
export async function userRanking(
  id: number,
  window: MonitorRankingWindow,
  options?: { signal?: AbortSignal },
): Promise<MonitorUserRanking> {
  const { data } = await apiClient.get<MonitorUserRanking>(`/channel-monitors/${id}/user-ranking`, {
    params: { window },
    signal: options?.signal,
  })
  return data
}

export const channelMonitorUserAPI = {
  list,
  listShared,
  status,
  statusShared,
  statusBatch,
  statusBatchShared,
  userRanking,
}

export default channelMonitorUserAPI
