import type { GPTImageOutputOptions } from '@/core/utils/gptImageOutput'
import { acceptsVideoReferenceFormat, videoReferenceFormats, type MediaFileKind } from '@/core/utils/videoReferenceFormats'
import { isMediaStudioAudioModel, isMediaStudioImageModel, isMediaStudioVideoModel } from '@/features/custom-model-config/domain/services/modelCapabilityService'
import { mediaStudioBlobDataURL, MAX_MEDIA_STUDIO_REFERENCE_BYTES, MAX_MEDIA_STUDIO_REFERENCE_TOTAL_BYTES, MAX_MEDIA_STUDIO_REFERENCE_TOTAL_FILES } from './mediaStudioBrowserMedia'
import { apiClient, buildGatewayUrl } from '@/core/networks/client'
import type { ModelAttributeBlock, ModelAttributeValues } from '@/common/widgets/model-attributes/types'

export type {
  ModelAttributeBlock,
  ModelAttributeField,
  ModelAttributeFieldType,
  ModelAttributeRenderMode,
  ModelAttributeValues,
} from '@/common/widgets/model-attributes/types'

export type MediaStudioMediaType = 'image' | 'video' | 'audio' | 'chat'

export const MEDIA_STUDIO_SESSION_HEADER = 'X-Media-Studio-Session'
export const MEDIA_STUDIO_COOKIE_SESSION_TOKEN = '__cookie_session__'

export interface MediaStudioImagePricing {
  price_1k?: number
  price_2k?: number
  price_4k?: number
  min_price?: number
  max_price?: number
  currency?: string
}

export interface MediaStudioGroupOption {
  openai_images_protocol?: "chatgpt_app" | "legacy"
  group_id: number
  group_name: string
  platform: string
  media_type: MediaStudioMediaType
  rate_multiplier?: number
  image_pricing?: Record<string, MediaStudioImagePricing>
  models?: string[]
}

export interface MediaStudioConfig {
  openai_images_protocol?: "chatgpt_app" | "legacy"
  groups: MediaStudioGroupOption[]
  storage_available?: boolean
}

export interface MediaStudioSession {
  authenticated?: boolean
  api_key?: string
  group_id: number
  media_type: MediaStudioMediaType
}

export interface MediaStudioModel {
  id: string
  video_resolutions?: MediaStudioVideoResolution[]
  max_video_seconds?: number
  object?: string
  display_name?: string
  displayName?: string
  owned_by?: string
  ownedBy?: string
  attributes?: ModelAttributeBlock
  limits?: MediaStudioModelLimits
  [key: string]: unknown
}

// 模型配置里的媒体限制原始结构；缺省字段表示「未配置」，由前端回退默认值。
export interface MediaStudioModelLimits {
  video_provider?: {
    reference_urls_only: boolean
    min_images: number
    no_video_reference: boolean
    min_duration: number
    max_duration: number
    resolution: string
    min_videos?: number
    audio_formats?: string[]
    audio_requires_visual?: boolean
    resolutions?: MediaStudioVideoResolution[]
    max_images?: number
    max_videos?: number
    max_audios?: number
    max_total_files?: number
    max_prompt_chars?: number
  }
  note?: string
  reference_source?: 'inline' | 'url'
  resolutions?: MediaStudioVideoResolution[]
  aspect_ratios?: MediaStudioVideoAspectRatio[]
  allow_upload?: boolean
  file_types?: MediaStudioMediaType[]
  mime_types?: Partial<Record<'image' | 'video' | 'audio', string[]>>
  min_files?: Partial<Record<MediaFileKind, number>>
  max_files?: Partial<Record<MediaStudioMediaType, number>>
  max_file_size_mb?: Partial<Record<MediaStudioMediaType, number>>
  max_total_files?: number
  max_total_file_size_mb?: number
  max_prompt_chars?: number
  duration?: { min?: number; max?: number } | null
}

// 归一化后的限制：所有字段都有值，便于渲染与校验直接使用。
export interface MediaStudioResolvedLimits {
  videoResolutions?: MediaStudioVideoResolution[]
  referenceURLsOnly?: boolean
  note?: string
  aspectRatios?: MediaStudioVideoAspectRatio[]
  minFiles: Record<MediaFileKind, number>
  audioRequiresVisual?: boolean
  providerResolutions?: MediaStudioVideoResolution[]
  unsupportedResolution?: boolean
  fixedResolution?: MediaStudioVideoResolution
  invalidDuration?: boolean
  configured: boolean
  allowUpload: boolean
  fileTypes: MediaStudioMediaType[]
  mimeTypes: Record<MediaFileKind, string[]>
  maxFiles: Record<MediaStudioMediaType, number>
  maxFileSizeMB: Record<MediaStudioMediaType, number>
  maxTotalFiles: number
  maxTotalFileSizeMB: number
  maxPromptChars: number
  duration: { min: number; max: number }
}

export const MEDIA_STUDIO_MEDIA_KINDS: MediaFileKind[] = ['image', 'video', 'audio']

// 未配置模型限制时沿用的默认值（与媒体工坊既有行为保持一致）。
export const MEDIA_STUDIO_DEFAULT_MAX_FILES: Record<MediaStudioMediaType, number> = {
  image: 9,
  video: 3,
  audio: 3,
  chat: 9,
}
export const MEDIA_STUDIO_DEFAULT_MAX_FILE_SIZE_MB: Record<MediaStudioMediaType, number> = {
  image: 20,
  video: 256,
  audio: 50,
  chat: 20,
}
const videoFileCaps: Record<MediaFileKind, number> = { image: 50, video: 10, audio: 10 }
export const MEDIA_STUDIO_MAX_VIDEO_SECONDS = 45
export const MEDIA_STUDIO_DEFAULT_PROMPT_MAX_CHARS = 18000
export const MEDIA_STUDIO_DEFAULT_DURATION_RANGE = { min: 1, max: 15 }

function positiveInteger(value: unknown, fallback: number): number {
  const numeric = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(numeric) || numeric <= 0) return fallback
  return Math.trunc(numeric)
}

export function resolveMediaStudioModelLimits(
  limits?: MediaStudioModelLimits | null,
): MediaStudioResolvedLimits {
  const resolved: MediaStudioResolvedLimits = {
    configured: false,
    allowUpload: true,
    fileTypes: [...MEDIA_STUDIO_MEDIA_KINDS],
    minFiles: { image: 0, video: 0, audio: 0 },
    mimeTypes: {
      image: [...videoReferenceFormats.image],
      video: [...videoReferenceFormats.video],
      audio: [...videoReferenceFormats.audio],
    },
    maxFiles: { ...MEDIA_STUDIO_DEFAULT_MAX_FILES },
    maxFileSizeMB: { ...MEDIA_STUDIO_DEFAULT_MAX_FILE_SIZE_MB },
    maxTotalFiles: MAX_MEDIA_STUDIO_REFERENCE_TOTAL_FILES,
    maxTotalFileSizeMB: MAX_MEDIA_STUDIO_REFERENCE_TOTAL_BYTES / (1024 * 1024),
    maxPromptChars: MEDIA_STUDIO_DEFAULT_PROMPT_MAX_CHARS,
    duration: { ...MEDIA_STUDIO_DEFAULT_DURATION_RANGE },
  }
  const config = limits ?? {}
  const provider = config.video_provider
  resolved.note = config.note
  resolved.aspectRatios = config.aspect_ratios
  resolved.referenceURLsOnly = provider?.reference_urls_only || config.reference_source === 'url'
  const incompatibleSource = provider?.reference_urls_only && config.reference_source === 'inline'
  resolved.configured = Object.keys(config).length > 0
  resolved.allowUpload = config.allow_upload !== false
  const providerMax = { image: provider?.max_images, video: provider?.max_videos, audio: provider?.max_audios }
  const providerMin = { image: provider?.min_images, video: provider?.min_videos, audio: 0 }
  for (const kind of MEDIA_STUDIO_MEDIA_KINDS) {
    const declared = config.max_files?.[kind]
    const cap = providerMax[kind]
    const enabled = !incompatibleSource && resolved.allowUpload && (!Array.isArray(config.file_types) || config.file_types.includes(kind)) &&
      !(kind === 'video' && provider?.no_video_reference)
    const max = typeof cap === 'number' ? cap : declared ?? Math.max(resolved.maxFiles[kind], config.min_files?.[kind] ?? 0)
    resolved.maxFiles[kind] = enabled ? Math.max(0, Math.min(videoFileCaps[kind], max, declared ?? max)) : 0
    resolved.minFiles[kind] = Math.max(config.min_files?.[kind] ?? 0, providerMin[kind] ?? 0)
    resolved.maxFileSizeMB[kind] = Math.min(
      MAX_MEDIA_STUDIO_REFERENCE_BYTES / (1024 * 1024),
      positiveInteger(config.max_file_size_mb?.[kind], resolved.maxFileSizeMB[kind]),
    )
    resolved.mimeTypes[kind] = videoReferenceFormats[kind].filter(type =>
      acceptsVideoReferenceFormat(type, config.mime_types?.[kind]) &&
      (kind !== 'audio' || acceptsVideoReferenceFormat(type, provider?.audio_formats)),
    )
    if (!resolved.mimeTypes[kind].length) resolved.maxFiles[kind] = 0
  }
  resolved.fileTypes = MEDIA_STUDIO_MEDIA_KINDS.filter(kind => resolved.maxFiles[kind] > 0)
  resolved.maxTotalFiles = Math.min(
    resolved.maxTotalFiles, config.max_total_files ?? Infinity, provider?.max_total_files ?? Infinity,
    MEDIA_STUDIO_MEDIA_KINDS.reduce((sum, kind) => sum + resolved.maxFiles[kind], 0),
  )
  resolved.maxTotalFileSizeMB = Math.min(resolved.maxTotalFileSizeMB, positiveInteger(config.max_total_file_size_mb, Infinity))
  resolved.maxPromptChars = Math.min(
    resolved.maxPromptChars, positiveInteger(config.max_prompt_chars, Infinity), positiveInteger(provider?.max_prompt_chars, Infinity),
  )
  const min = Math.max(positiveInteger(config.duration?.min, 1), positiveInteger(provider?.min_duration, 1))
  const max = Math.min(
    positiveInteger(config.duration?.max, provider ? MEDIA_STUDIO_MAX_VIDEO_SECONDS : MEDIA_STUDIO_DEFAULT_DURATION_RANGE.max),
    provider ? Math.min(MEDIA_STUDIO_MAX_VIDEO_SECONDS, positiveInteger(provider.max_duration, 15)) : 600,
  )
  if (min > max) resolved.invalidDuration = true
  else resolved.duration = { min, max }
  if (provider) {
    resolved.audioRequiresVisual = provider.audio_requires_visual
    resolved.providerResolutions = provider.resolutions
    const tier = provider.resolution
    if (tier === '480p' || tier === '720p' || tier === '1080p') resolved.fixedResolution = tier
    else if (tier) resolved.unsupportedResolution = true
  }
  if (config.resolutions?.length) {
    resolved.providerResolutions = config.resolutions.filter(tier =>
      (!provider?.reference_urls_only || tier !== '4k') &&
      (!resolved.fixedResolution || tier === resolved.fixedResolution) &&
      (!provider?.resolutions || provider.resolutions.includes(tier)),
    )
    if (!resolved.providerResolutions.length) resolved.unsupportedResolution = true
    if (resolved.providerResolutions.length === 1) resolved.fixedResolution = resolved.providerResolutions[0]
  }
  return resolved
}

export function mediaStudioKindEnabled(
  limits: MediaStudioResolvedLimits,
  kind: MediaStudioMediaType,
): boolean {
  return limits.allowUpload && limits.fileTypes.includes(kind) && limits.maxFiles[kind] > 0
}

export function mediaStudioUploadAccept(limits: MediaStudioResolvedLimits): string {
  return MEDIA_STUDIO_MEDIA_KINDS
    .filter(kind => mediaStudioKindEnabled(limits, kind))
    .flatMap(kind => limits.mimeTypes[kind])
    .join(',')
}

export function mediaStudioFileKind(file: File): MediaStudioMediaType | '' {
  const mimeType = (file.type || '').toLowerCase()
  if (mimeType.startsWith('image/')) return 'image'
  if (mimeType.startsWith('video/')) return 'video'
  if (mimeType.startsWith('audio/')) return 'audio'
  return ''
}

// 媒体工坊硬编码参数控件与请求字段的绑定：模板声明了同名字段时，局部覆盖模式下该控件被替换。
export type MediaStudioParameterControl =
  | 'image.size'
  | 'image.quality'
  | 'image.complexity'
  | 'image.count'
  | 'image.outputFormat'
  | 'image.frameCount'
  | 'image.frameDuration'
  | 'image.svg'
  | 'video.resolution'
  | 'video.aspectRatio'
  | 'video.duration'

export const MEDIA_STUDIO_PARAMETER_BINDINGS: Record<MediaStudioParameterControl, string> = {
  'image.size': 'size',
  'image.quality': 'quality',
  'image.complexity': 'complexity',
  'image.count': 'n',
  'image.outputFormat': 'output_format',
  'image.frameCount': 'frame_count',
  'image.frameDuration': 'frame_duration_ms',
  'image.svg': 'svg',
  'video.resolution': 'resolution',
  'video.aspectRatio': 'aspect_ratio',
  'video.duration': 'duration',
}

// 请求模板里可屏蔽的内置参数：由绑定表按模态派生，避免参数名重复维护。
export const MEDIA_STUDIO_HIDE_CANDIDATES: Record<MediaStudioMediaType, string[]> = {
  image: [],
  video: [],
  audio: [],
  chat: [],
}

for (const [control, key] of Object.entries(MEDIA_STUDIO_PARAMETER_BINDINGS)) {
  const modality = control.split('.', 1)[0] as MediaStudioMediaType
  MEDIA_STUDIO_HIDE_CANDIDATES[modality].push(key)
}

export interface MediaStudioModelsResponse {
  object: string
  data: MediaStudioModel[]
}

export interface MediaStudioImageSubmitRequest extends GPTImageOutputOptions {
  model: string
  prompt: string
  n?: number
  size?: string
  quality?: string
  complexity?: 'low' | 'medium' | 'high'
  response_format?: 'b64_json' | 'url'
  attributes?: ModelAttributeValues
}

export async function getMediaStudioConfig(): Promise<MediaStudioConfig> {
  const { data } = await apiClient.get<MediaStudioConfig>('/media-studio/config')
  return {
    ...data,
    groups: data.groups.map(group => {
      if (group.media_type === 'image' || group.media_type === 'video' || group.media_type === 'audio' || group.media_type === 'chat') return group
      for (const model of group.models ?? []) {
        if (isMediaStudioVideoModel(model)) return { ...group, media_type: 'video' as const }
        if (isMediaStudioAudioModel(model)) return { ...group, media_type: 'audio' as const }
        if (isMediaStudioImageModel(model)) return { ...group, media_type: 'image' as const }
      }
      return { ...group, media_type: 'image' as const }
    }),
  }
}

export async function createMediaStudioSession(
  mediaType: MediaStudioMediaType,
  groupId: number,
): Promise<MediaStudioSession> {
  const { data } = await apiClient.post<MediaStudioSession>('/media-studio/session', {
    media_type: mediaType,
    group_id: groupId,
  })
  return data
}

// 提交前预估消耗：金额由后端 sub2api 本地计价链路算出，前端不自行推算价格。
export interface MediaStudioCostEstimateRequest {
  has_video_input?: boolean
  output_format?: GPTImageOutputOptions['output_format']
  frame_count?: number
  media_type: MediaStudioMediaType
  group_id: number
  model: string
  resolution?: string
  duration?: number
  size?: string
  count?: number
}

export interface MediaStudioCostEstimate {
  amount: number
  currency: string
  billing_mode: string
  model: string
  resolution?: string
  duration_seconds?: number
  image_count?: number
}

export async function estimateMediaStudioCost(
  request: MediaStudioCostEstimateRequest,
): Promise<MediaStudioCostEstimate> {
  const { data } = await apiClient.post<MediaStudioCostEstimate>('/media-studio/estimate', request)
  return data
}

export interface MediaStudioGeneratedImage {
  url?: string
  b64_json?: string
  revised_prompt?: string
  output_format?: string
}

export interface MediaStudioImageResult {
  created?: number
  output_format?: string
  data?: MediaStudioGeneratedImage[]
  [key: string]: unknown
}

export type MediaStudioVideoResolution = '480p' | '720p' | '1080p' | '4k'
export type MediaStudioVideoAspectRatio = '16:9' | '9:16' | '1:1' | '4:3' | '3:4' | '21:9' | '9:21'

export interface MediaStudioVideoSubmitRequest {
  model: string
  prompt: string
  resolution?: MediaStudioVideoResolution
  duration?: number
  aspect_ratio?: MediaStudioVideoAspectRatio
  images?: string[]
  videos?: string[]
  audios?: string[]
  attributes?: ModelAttributeValues
}

// 参考素材上传结果：url 可直接作为视频请求的 images/videos/audios 元素。
export interface MediaStudioUpload {
  url: string
  name: string
  kind: MediaStudioMediaType
  size: number
  content_type: string
}

export type MediaStudioVideoTaskStatus = 'processing' | 'completed' | 'failed'

export interface MediaStudioVideoTask {
  id: string
  status: MediaStudioVideoTaskStatus
  progress?: number
  error?: string
  // 本次视频的扣费金额与币种；处理中为冻结金额，完成后为实际结算金额。
  cost?: number
  currency?: string
  raw: Record<string, unknown>
}

export type MediaStudioImageTaskStatus = 'processing' | 'completed' | 'failed' | string

export interface MediaStudioImageTask {
  id: string
  task_id: string
  object: string
  status: MediaStudioImageTaskStatus
  http_status?: number
  image_url?: string
  result?: MediaStudioImageResult
  error?: {
    type?: string
    code?: string
    message?: string
    [key: string]: unknown
  } | Record<string, unknown> | string | null
  created_at: number
  completed_at?: number | null
  expires_at: number
  poll_url?: string
}

export interface MediaStudioDatasourceError extends Error {
  status?: number
  code?: string | number
  requestId?: string
}

async function parseMediaStudioError(response: Response): Promise<MediaStudioDatasourceError> {
  try {
    const body = await response.json()
    const message = body?.error?.message || body?.message || response.statusText || `HTTP ${response.status}`
    const error = new Error(message) as MediaStudioDatasourceError
    error.code = body?.error?.code || body?.error?.type || response.status
    error.status = response.status
    error.requestId = response.headers.get('X-Request-Id') || ''
    return error
  } catch {
    const error = new Error(response.statusText || `HTTP ${response.status}`) as MediaStudioDatasourceError
    error.code = response.status
    error.status = response.status
    error.requestId = response.headers.get('X-Request-Id') || ''
    return error
  }
}

function authHeaders(apiKey: string, extra?: HeadersInit): HeadersInit {
  const headers: Record<string, string> = {
    [MEDIA_STUDIO_SESSION_HEADER]: '1',
  }
  const token = (apiKey || '').trim()
  if (token && token !== MEDIA_STUDIO_COOKIE_SESSION_TOKEN) {
    headers.Authorization = `Bearer ${token}`
  }
  if (extra) {
    if (extra instanceof Headers) {
      extra.forEach((value, key) => { headers[key] = value })
    } else if (Array.isArray(extra)) {
      for (const [key, value] of extra) headers[key] = value
    } else {
      Object.assign(headers, extra)
    }
  }
  return headers
}

// 模型属性按字段名平铺到请求体顶层，固定字段优先，避免属性覆盖 model/prompt 等。
function serializeSubmitPayload(payload: { attributes?: ModelAttributeValues }): string {
  const { attributes, ...rest } = payload
  return JSON.stringify({ ...(attributes ?? {}), ...rest })
}

const MAX_VIDEO_BYTES = 256 * 1024 * 1024
const MAX_VIDEO_CHUNKS = 65_536

function recordValue(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? value as Record<string, unknown>
    : {}
}

function firstString(...values: unknown[]): string {
  for (const value of values) {
    if (typeof value === 'string' && value.trim()) return value.trim()
  }
  return ''
}

function normalizeVideoRequestID(value: unknown): string {
  const id = firstString(value)
  if (!id || id.length > 256 || !/^[A-Za-z0-9._:-]+$/.test(id)) {
    throw new Error('video generation returned an invalid request id')
  }
  return id
}

function extractVideoTaskID(raw: Record<string, unknown>): string {
  const data = recordValue(raw.data)
  const result = recordValue(raw.result)
  const video = recordValue(raw.video)

  // 支持多个可能的位置
  const taskID = raw.request_id ?? raw.requestId ?? raw.id ??
    data.request_id ?? data.id ??
    video.request_id ?? video.id ??
    result.request_id ?? result.id ??
    raw.task_id ?? data.task_id ?? video.task_id

  // 轮询响应可能只带 status/progress，不带任务 ID；此时交给调用方的 fallbackID 兜底。
  const normalized = firstString(taskID)
  if (!normalized) return ''
  return normalizeVideoRequestID(normalized)
}

function normalizeVideoStatus(value: unknown): MediaStudioVideoTaskStatus {
  const status = firstString(value).toLowerCase()
  if (['completed', 'complete', 'succeeded', 'success', 'done'].includes(status)) return 'completed'
  if (['failed', 'failure', 'error', 'cancelled', 'canceled', 'expired'].includes(status)) return 'failed'
  return 'processing'
}

function extractVideoError(raw: Record<string, unknown>): string | undefined {
  const error = recordValue(raw.error)
  const data = recordValue(raw.data)
  const result = recordValue(raw.result)

  // 检查多个可能的错误位置
  const errorMessage = firstString(
    error.message,
    raw.message,
    raw.error_message,
    data.error,
    result.error
  )

  return errorMessage || undefined
}

function normalizeVideoProgress(value: unknown): number | undefined {
  const numeric = typeof value === 'number'
    ? value
    : typeof value === 'string' && value.trim()
      ? Number(value)
      : Number.NaN
  if (!Number.isFinite(numeric)) return undefined
  return Math.min(100, Math.max(0, Math.round(numeric)))
}

function normalizeVideoCost(value: unknown): number | undefined {
  const numeric = typeof value === 'number'
    ? value
    : typeof value === 'string' && value.trim()
      ? Number(value)
      : Number.NaN
  if (!Number.isFinite(numeric) || numeric < 0) return undefined
  return numeric
}

export function normalizeMediaStudioVideoTask(value: unknown, fallbackID = ''): MediaStudioVideoTask {
  const raw = recordValue(value)
  const data = recordValue(raw.data)
  const result = recordValue(raw.result)
  const video = recordValue(raw.video)

  const id = extractVideoTaskID(raw) || fallbackID
  if (!id) {
    throw new Error(extractVideoError(raw) || 'invalid request id')
  }

  return {
    id,
    status: normalizeVideoStatus(raw.status ?? data.status ?? result.status),
    progress: normalizeVideoProgress(raw.progress ?? data.progress ?? result.progress ?? video.progress),
    error: extractVideoError(raw),
    cost: normalizeVideoCost(raw.cost ?? data.cost ?? result.cost ?? video.cost),
    currency: firstString(raw.currency, data.currency, result.currency, video.currency) || undefined,
    raw,
  }
}

export async function listMediaStudioModels(
  _apiKey: string,
  mediaType?: MediaStudioMediaType,
  groupId?: number,
): Promise<MediaStudioModelsResponse> {
  if (mediaType && groupId) {
    const { data } = await apiClient.get<MediaStudioModelsResponse>('/media-studio/models', {
      params: { media_type: mediaType, group_id: groupId },
    })
    return data
  }
  const response = await fetch(buildGatewayUrl('/v1/models'), {
    credentials: 'include',
    headers: authHeaders(_apiKey),
  })
  if (!response.ok) throw await parseMediaStudioError(response)
  return response.json()
}

// Kept as a compatibility entry point: preparing a reference performs no HTTP upload.
export async function uploadMediaStudioFile(
  _model: string,
  kind: MediaStudioMediaType,
  file: File,
): Promise<MediaStudioUpload> {
  return { url: await mediaStudioBlobDataURL(file), name: file.name, kind, size: file.size, content_type: file.type }
}

export async function submitAsyncImageGeneration(
  apiKey: string,
  payload: MediaStudioImageSubmitRequest,
  idempotencyKey: string,
): Promise<MediaStudioImageTask> {
  const response = await fetch(buildGatewayUrl('/v1/images/generations/async'), {
    method: 'POST',
    credentials: 'include',
    headers: authHeaders(apiKey, {
      'Content-Type': 'application/json',
      'Idempotency-Key': idempotencyKey,
    }),
    body: JSON.stringify(payload),
  })
  if (!response.ok) throw await parseMediaStudioError(response)
  return response.json()
}

export async function submitImageGeneration(
  apiKey: string,
  payload: MediaStudioImageSubmitRequest,
  idempotencyKey: string,
): Promise<MediaStudioImageTask> {
  const response = await fetch(buildGatewayUrl('/v1/images/generations'), {
    method: 'POST',
    credentials: 'include',
    headers: authHeaders(apiKey, {
      'Content-Type': 'application/json',
      'Idempotency-Key': idempotencyKey,
    }),
    body: serializeSubmitPayload(payload),
  })
  if (!response.ok) throw await parseMediaStudioError(response)
  const result = await response.json() as MediaStudioImageResult
  if (payload.output_format && !result.output_format) result.output_format = payload.output_format
  const createdAt = typeof result.created === 'number' ? result.created : Math.floor(Date.now() / 1000)
  const imageURL = result.data?.find(item => typeof item.url === 'string' && item.url.trim())?.url || ''
  const id = `imgsync_${idempotencyKey.replace(/[^a-zA-Z0-9_]/g, '').slice(-32) || Date.now()}`
  return {
    id,
    task_id: id,
    object: 'image.generation.task',
    status: 'completed',
    http_status: response.status,
    image_url: imageURL,
    result,
    created_at: createdAt,
    completed_at: Math.floor(Date.now() / 1000),
    expires_at: Math.floor(Date.now() / 1000) + 86400,
  }
}

export async function submitImageEdit(
  apiKey: string,
  files: File[],
  payload: Omit<MediaStudioImageSubmitRequest, 'response_format'>,
  idempotencyKey: string,
): Promise<MediaStudioImageTask> {
  const form = new FormData()
  form.append('model', payload.model)
  form.append('prompt', payload.prompt)
  if (payload.n !== undefined) form.append('n', String(payload.n))
  if (payload.size) form.append('size', payload.size)
  if (payload.quality) form.append('quality', payload.quality)
  if (payload.complexity) form.append('complexity', payload.complexity)
  if (payload.output_format) form.append('output_format', payload.output_format)
  if (payload.frame_count !== undefined) form.append('frame_count', String(payload.frame_count))
  if (payload.frame_duration_ms !== undefined) form.append('frame_duration_ms', String(payload.frame_duration_ms))
  if (payload.svg) form.append('svg', JSON.stringify(payload.svg))
  for (const [key, value] of Object.entries(payload.attributes ?? {})) form.append(key, String(value))
  for (const file of files) form.append('image', file, file.name)

  const response = await fetch(buildGatewayUrl('/v1/images/edits'), {
    method: 'POST',
    credentials: 'include',
    headers: authHeaders(apiKey, {
      'Idempotency-Key': idempotencyKey,
    }),
    body: form,
  })
  if (!response.ok) throw await parseMediaStudioError(response)
  const result = await response.json() as MediaStudioImageResult
  if (payload.output_format && !result.output_format) result.output_format = payload.output_format
  const createdAt = typeof result.created === 'number' ? result.created : Math.floor(Date.now() / 1000)
  const imageURL = result.data?.find(item => typeof item.url === 'string' && item.url.trim())?.url || ''
  const id = `imgedit_${idempotencyKey.replace(/[^a-zA-Z0-9_]/g, '').slice(-32) || Date.now()}`
  return {
    id,
    task_id: id,
    object: 'image.generation.task',
    status: 'completed',
    http_status: response.status,
    image_url: imageURL,
    result,
    created_at: createdAt,
    completed_at: Math.floor(Date.now() / 1000),
    expires_at: Math.floor(Date.now() / 1000) + 86400,
  }
}

export async function getAsyncImageTask(apiKey: string, taskId: string): Promise<MediaStudioImageTask> {
  const response = await fetch(buildGatewayUrl(`/v1/images/tasks/${encodeURIComponent(taskId)}`), {
    credentials: 'include',
    headers: authHeaders(apiKey),
  })
  if (!response.ok) throw await parseMediaStudioError(response)
  return response.json()
}

export async function submitVideoGeneration(
  apiKey: string,
  payload: MediaStudioVideoSubmitRequest,
  idempotencyKey: string,
  signal?: AbortSignal,
): Promise<MediaStudioVideoTask> {
  const response = await fetch(buildGatewayUrl('/v1/videos/generations'), {
    method: 'POST',
    credentials: 'include',
    signal,
    headers: authHeaders(apiKey, {
      'Content-Type': 'application/json',
      'Idempotency-Key': idempotencyKey,
    }),
    body: serializeSubmitPayload(payload),
  })
  if (!response.ok) throw await parseMediaStudioError(response)
  return normalizeMediaStudioVideoTask(await response.json())
}

export async function getVideoGenerationTask(apiKey: string, taskId: string): Promise<MediaStudioVideoTask> {
  const normalizedID = normalizeVideoRequestID(taskId)
  const response = await fetch(buildGatewayUrl(`/v1/videos/${encodeURIComponent(normalizedID)}`), {
    credentials: 'include',
    headers: authHeaders(apiKey),
  })
  if (!response.ok) throw await parseMediaStudioError(response)
  return normalizeMediaStudioVideoTask(await response.json(), normalizedID)
}

async function cancelVideoResponse(response: Response): Promise<void> {
  try {
    await response.body?.cancel()
  } catch {
    // The response may already be cancelled or errored.
  }
}

async function readBoundedVideoBlob(response: Response, mimeType: string): Promise<Blob> {
  if (!response.body) {
    throw new Error('generated video has an invalid size')
  }

  const reader = response.body.getReader()
  const chunks: Uint8Array[] = []
  let totalBytes = 0
  let cancelled = false
  try {
    while (true) {
      const { done, value } = await reader.read()
      if (done) break
      if (!value?.byteLength) continue
      if (value.byteLength > MAX_VIDEO_BYTES - totalBytes || chunks.length >= MAX_VIDEO_CHUNKS) {
        cancelled = true
        await reader.cancel('generated video exceeded the preview size limit')
        throw new Error('generated video is too large to preview safely')
      }
      chunks.push(value)
      totalBytes += value.byteLength
    }
  } catch (error) {
    if (!cancelled) {
      try {
        await reader.cancel(error)
      } catch {
        // The stream may already be cancelled or errored.
      }
    }
    throw error
  } finally {
    reader.releaseLock()
  }

  if (totalBytes <= 0) {
    throw new Error('generated video has an invalid size')
  }
  return new Blob(chunks, { type: mimeType })
}

// The signed URL is short lived. Only the current workspace can use it as a
// manual download fallback if the CDN prevents a cross-origin preview.
export class VideoPreviewUnavailable extends Error {
  constructor(readonly downloadURL: string) {
    super('video preview unavailable')
  }
}

async function readArkVideoLocation(response: Response): Promise<string> {
  const { url } = await response.json()
  if (typeof url !== 'string' || !url.startsWith('https://') || /[\s\\#]/.test(url)) {
    throw new Error('invalid signed video URL')
  }
  const parsed = new URL(url)
  if (!parsed.hostname || parsed.username || parsed.password) throw new Error('invalid signed video URL')
  return url
}

// Resolve Ark content on the authenticated gateway first. A separate request
// to the CDN avoids carrying the session header or cookies across a 302.
export async function getVideoGenerationContent(apiKey: string, taskId: string): Promise<Blob> {
  const normalizedID = normalizeVideoRequestID(taskId)
  const ark = /^s2m1\.ark\.[a-f0-9]{16}\.[A-Za-z0-9_-]+$/.test(normalizedID)
  const path = `/v1/videos/${encodeURIComponent(normalizedID)}/content`
  let response = await fetch(buildGatewayUrl(ark ? path + '?response_format=url' : path), {
    credentials: 'include',
    headers: authHeaders(apiKey),
    ...(ark ? { redirect: 'error' as const, cache: 'no-store' as const } : {}),
  })
  if (!response.ok) throw await parseMediaStudioError(response)
  let location = ''
  if (ark) {
    location = await readArkVideoLocation(response)
    try {
      response = await fetch(location, {
        credentials: 'omit', referrerPolicy: 'no-referrer', cache: 'no-store', redirect: 'error',
      })
    } catch {
      throw new VideoPreviewUnavailable(location)
    }
    if (!response.ok) {
      await cancelVideoResponse(response)
      throw new Error('video download failed')
    }
  }
  const mimeType = (response.headers.get('Content-Type') || '').split(';', 1)[0].trim().toLowerCase()
  if (mimeType && !mimeType.startsWith('video/') && mimeType !== 'application/octet-stream') {
    await cancelVideoResponse(response)
    throw new Error('generated video returned an unsafe content type')
  }
  try {
    const declaredSize = Number(response.headers.get('Content-Length') || 0)
    if (Number.isFinite(declaredSize) && declaredSize > MAX_VIDEO_BYTES) {
      await cancelVideoResponse(response)
      throw new Error('generated video is too large to preview safely')
    }
    return await readBoundedVideoBlob(response, mimeType)
  } catch (error) {
    if (location) throw new VideoPreviewUnavailable(location)
    throw error
  }
}

export function mediaStudioErrorMessage(error: unknown, fallback: string): string {
  if (error instanceof Error && error.message.trim()) return error.message
  if (typeof error === 'string' && error.trim()) return error
  // apiClient 拒绝的是普通对象而不是 Error，需要显式读取 message/reason。
  if (error && typeof error === 'object') {
    const candidate = error as { message?: unknown; reason?: unknown }
    if (typeof candidate.message === 'string' && candidate.message.trim()) return candidate.message
    if (typeof candidate.reason === 'string' && candidate.reason.trim()) return candidate.reason
  }
  return fallback
}

export function mediaStudioPriceNotConfigured(error: unknown): boolean {
  const candidate = error && typeof error === 'object'
    ? error as { code?: unknown; reason?: unknown }
    : undefined
  return [candidate?.code, candidate?.reason, mediaStudioErrorMessage(error, '')].some(value => (
    typeof value === 'string' && /(?:IMAGE|VIDEO)_PRICE_NOT_CONFIGURED|(?:image|video) price is not configured/i.test(value)
  ))
}

export function mediaStudioErrorStatus(error: unknown): number | undefined {
  if (error && typeof error === 'object') {
    const status = (error as { status?: unknown }).status
    if (typeof status === 'number') return status
  }
  return undefined
}

export type MediaStudioChatContentPart =
  | { type: 'text'; text: string }
  | { type: 'image_url'; image_url: { url: string } }
  | { type: 'file'; file: { filename: string; file_data: string } }

export interface MediaStudioChatRequestMessage {
  role: 'system' | 'user' | 'assistant'
  content: string | MediaStudioChatContentPart[]
}

export type MediaStudioReasoningEffort = '' | 'low' | 'medium' | 'high' | 'xhigh' | 'max'

export interface MediaStudioChatSubmitRequest {
  model: string
  messages: MediaStudioChatRequestMessage[]
  stream?: boolean
  temperature?: number
  max_tokens?: number
  reasoning_effort?: Exclude<MediaStudioReasoningEffort, ''>
  stream_options?: { include_usage: boolean }
}

export interface MediaStudioChatUsage {
  promptTokens?: number
  completionTokens?: number
  totalTokens?: number
}

export interface MediaStudioChatDelta {
  content?: string
  reasoning?: string
  usage?: MediaStudioChatUsage
}

export interface MediaStudioChatResult {
  content: string
  reasoning: string
  usage?: MediaStudioChatUsage
}

function parseChatUsage(raw: unknown): MediaStudioChatUsage | undefined {
  const usage = recordValue(raw)
  const promptTokens = typeof usage.prompt_tokens === 'number' && Number.isFinite(usage.prompt_tokens)
    ? usage.prompt_tokens
    : undefined
  const completionTokens = typeof usage.completion_tokens === 'number' && Number.isFinite(usage.completion_tokens)
    ? usage.completion_tokens
    : undefined
  const totalTokens = typeof usage.total_tokens === 'number' && Number.isFinite(usage.total_tokens)
    ? usage.total_tokens
    : undefined
  if (promptTokens === undefined && completionTokens === undefined && totalTokens === undefined) return undefined
  return { promptTokens, completionTokens, totalTokens }
}

function extractDeltaText(value: unknown): string {
  if (typeof value === 'string') return value
  if (Array.isArray(value)) {
    return value
      .map((part) => {
        if (typeof part === 'string') return part
        const item = recordValue(part)
        return typeof item.text === 'string' ? item.text : ''
      })
      .join('')
  }
  return ''
}

export async function streamChatCompletion(
  apiKey: string,
  payload: MediaStudioChatSubmitRequest,
  options: {
    signal?: AbortSignal
    onDelta?: (delta: MediaStudioChatDelta) => void
  } = {},
): Promise<MediaStudioChatResult> {
  const body: MediaStudioChatSubmitRequest = {
    ...payload,
    stream: true,
    stream_options: { include_usage: true },
  }
  const response = await fetch(buildGatewayUrl('/v1/chat/completions'), {
    method: 'POST',
    credentials: 'include',
    signal: options.signal,
    headers: authHeaders(apiKey, {
      'Content-Type': 'application/json',
      Accept: 'text/event-stream, application/json',
    }),
    body: JSON.stringify(body),
  })
  if (!response.ok) throw await parseMediaStudioError(response)

  const contentType = (response.headers.get('Content-Type') || '').toLowerCase()
  if (contentType.includes('application/json') || !response.body) {
    const json = recordValue(await response.json())
    const choices = Array.isArray(json.choices) ? json.choices : []
    const first = recordValue(choices[0])
    const message = recordValue(first.message)
    const content = extractDeltaText(message.content)
    const reasoning = extractDeltaText(message.reasoning_content ?? message.reasoning)
    const usage = parseChatUsage(json.usage)
    if (content || reasoning || usage) options.onDelta?.({ content, reasoning, usage })
    return { content, reasoning, usage }
  }

  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  let fullContent = ''
  let fullReasoning = ''
  let latestUsage: MediaStudioChatUsage | undefined

  const consumeLine = (rawLine: string) => {
    const line = rawLine.trim()
    if (!line || line.startsWith(':')) return
    if (!line.startsWith('data:')) return
    const dataText = line.slice(5).trim()
    if (!dataText || dataText === '[DONE]') return
    let parsed: Record<string, unknown>
    try {
      parsed = recordValue(JSON.parse(dataText))
    } catch {
      return
    }
    if (parsed.error) {
      const errObj = recordValue(parsed.error)
      const message = firstString(errObj.message, parsed.message) || 'chat stream failed'
      const err = new Error(message) as MediaStudioDatasourceError
      err.code = firstString(errObj.code, errObj.type) || 'stream_error'
      throw err
    }
    const usage = parseChatUsage(parsed.usage)
    if (usage) latestUsage = usage

    const choices = Array.isArray(parsed.choices) ? parsed.choices : []
    const first = recordValue(choices[0])
    const delta = recordValue(first.delta)
    const contentChunk = extractDeltaText(delta.content)
    const reasoningChunk = extractDeltaText(delta.reasoning_content ?? delta.reasoning)
    if (contentChunk) fullContent += contentChunk
    if (reasoningChunk) fullReasoning += reasoningChunk
    if (contentChunk || reasoningChunk || usage) {
      options.onDelta?.({
        ...(contentChunk ? { content: contentChunk } : {}),
        ...(reasoningChunk ? { reasoning: reasoningChunk } : {}),
        ...(usage ? { usage } : {}),
      })
    }
  }

  try {
    while (true) {
      const { done, value } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })
      const lines = buffer.split(/\r?\n/)
      buffer = lines.pop() ?? ''
      for (const line of lines) consumeLine(line)
    }
    buffer += decoder.decode()
    if (buffer.trim()) {
      for (const line of buffer.split(/\r?\n/)) consumeLine(line)
    }
  } finally {
    reader.releaseLock()
  }

  return { content: fullContent, reasoning: fullReasoning, usage: latestUsage }
}
