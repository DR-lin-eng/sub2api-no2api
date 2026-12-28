import { apiClient } from '@/core/networks/client'
import type { MediaStudioModelLimits } from '@/features/media-studio/data/datasources/mediaStudioDatasource'

export interface AccountVideoTestModel {
  id: string
  limits?: MediaStudioModelLimits
}
export interface AccountVideoTestOptions {
  channel_id?: number
  group_id: number
  groups: { id: number; name: string }[]
  models: AccountVideoTestModel[]
}
export interface AccountVideoTestTask {
  id: string
  provider_task_id?: string
  group_id: number
  model: string
  status: 'unknown' | 'queued' | 'in_progress' | 'completed' | 'failed'
  progress: number
  duration: number
  resolution: string
  aspect_ratio: string
  message?: string
  created_at: string
  replayed?: boolean
}
export interface AccountVideoTestRequest {
  channel_id?: number
  group_id: number
  model: string
  prompt: string
  duration: number
  resolution: string
  aspect_ratio: string
  images?: string[]
  videos?: string[]
  audios?: string[]
  confirm_charge: boolean
}
function base(id: number) { return '/admin/accounts/' + id + '/video-test' }
export const accountVideoTestDatasource = {
  async options(id: number, group: number, signal?: AbortSignal, channel?: number) {
    const { data } = await apiClient.get<AccountVideoTestOptions>(base(id) + '/options', { params: { group_id: group, channel_id: channel }, signal })
    return data
  },
  async submit(id: number, requestID: string, body: AccountVideoTestRequest, signal?: AbortSignal) {
    const { data } = await apiClient.post<AccountVideoTestTask>(base(id), body, {
      headers: { 'Idempotency-Key': requestID }, timeout: 75000, signal,
    })
    return data
  },
  async status(id: number, requestID: string, signal?: AbortSignal) {
    const { data } = await apiClient.get<AccountVideoTestTask>(base(id) + '/' + encodeURIComponent(requestID), { signal })
    return data
  },
  async content(id: number, requestID: string, signal?: AbortSignal) {
    const { data } = await apiClient.get<Blob>(base(id) + '/' + encodeURIComponent(requestID) + '/content', {
      responseType: 'blob', timeout: 150000, signal,
    })
    return data
  },
}
