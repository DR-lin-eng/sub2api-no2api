import {
  MAX_MEDIA_STUDIO_REFERENCE_BYTES,
  MAX_MEDIA_STUDIO_REFERENCE_TOTAL_BYTES,
  mediaStudioReferenceTypeAllowed,
} from '@/features/media-studio/data/datasources/mediaStudioBrowserMedia'

import { videoLinkFormatAllowed } from '@/core/utils/videoReferenceFormats'
import type { MediaStudioMediaType, MediaStudioResolvedLimits } from '@/features/media-studio/data/datasources/mediaStudioDatasource'

export interface MediaStudioImageAttachment {
  id: string
  file: File
  name: string
  mimeType: string
  size: number
  previewUrl: string
}

// Reference files stay in browser memory/IndexedDB until the generation request.
export interface MediaStudioReferenceAttachment {
  id: string
  file?: File
  name: string
  kind: MediaStudioMediaType
  mimeType: string
  size: number
  previewUrl: string
  url: string
  cacheKey?: string
  status: 'uploading' | 'ready' | 'failed'
  error: string
}

export type MediaStudioAttachmentRejectionReason =
  | 'type' | 'size' | 'count' | 'total' | 'empty' | 'unreadable' | 'complex' | 'characters' | 'missing' | 'history'

// 拒绝原因交给调用方翻译，避免在数据层硬编码用户可见文案。
export interface MediaStudioAttachmentRejection {
  name: string
  reason: MediaStudioAttachmentRejectionReason
  limit: number
}

export const MEDIA_STUDIO_MAX_IMAGE_ATTACHMENTS = 9
export const MEDIA_STUDIO_MAX_IMAGE_FILE_BYTES = 20 * 1024 * 1024
export const MEDIA_STUDIO_MAX_IMAGE_TOTAL_BYTES = 80 * 1024 * 1024

export interface MediaStudioImageAttachmentLimits {
  maxFiles: number
  maxFileSizeBytes: number
  maxTotalBytes: number
}

export const MEDIA_STUDIO_DEFAULT_IMAGE_ATTACHMENT_LIMITS: MediaStudioImageAttachmentLimits = {
  maxFiles: MEDIA_STUDIO_MAX_IMAGE_ATTACHMENTS,
  maxFileSizeBytes: MEDIA_STUDIO_MAX_IMAGE_FILE_BYTES,
  maxTotalBytes: MEDIA_STUDIO_MAX_IMAGE_TOTAL_BYTES,
}

export interface MediaStudioReferenceLimits {
  urlsOnly?: boolean
  enabled: MediaStudioMediaType[]
  mimeTypes: Record<MediaStudioMediaType, string[] | undefined>
  maxFiles: Record<MediaStudioMediaType, number>
  maxFileSizeMB: Record<MediaStudioMediaType, number>
  maxTotalFiles: number
  maxTotalFileSizeMB: number
}

export function attachmentID(file: File): string {
  return `${file.name}:${file.size}:${file.lastModified}:${file.type}`
}

function attachmentPreviewURL(file: File): string {
  const createObjectURL = globalThis.URL?.createObjectURL
  return typeof createObjectURL === 'function' ? createObjectURL.call(globalThis.URL, file) : ''
}

export function checkAttachmentLimits(
  file: Pick<File, 'name' | 'size'>,
  current: Array<{ size: number }>,
  limits: MediaStudioImageAttachmentLimits,
): MediaStudioAttachmentRejection | null {
  if (limits.maxFiles === 0) return { name: file.name, reason: 'type', limit: 0 }
  const maxSize = Math.min(limits.maxFileSizeBytes, MEDIA_STUDIO_MAX_IMAGE_FILE_BYTES)
  if (file.size > maxSize) return { name: file.name, reason: 'size', limit: Math.round(maxSize / (1024 * 1024)) }
  const maxFiles = Math.min(limits.maxFiles, MEDIA_STUDIO_MAX_IMAGE_ATTACHMENTS)
  if (current.length >= maxFiles) return { name: file.name, reason: 'count', limit: maxFiles }
  const maxTotal = Math.min(limits.maxTotalBytes, MEDIA_STUDIO_MAX_IMAGE_TOTAL_BYTES)
  const totalBytes = current.reduce((total, attachment) => total + attachment.size, 0)
  if (totalBytes + file.size > maxTotal) return { name: file.name, reason: 'total', limit: Math.round(maxTotal / (1024 * 1024)) }
  return null
}

export function addMediaStudioImageAttachments(
  current: MediaStudioImageAttachment[],
  files: File[],
  limits: MediaStudioImageAttachmentLimits = MEDIA_STUDIO_DEFAULT_IMAGE_ATTACHMENT_LIMITS,
  documents: Array<{ id: string; size: number }> = [],
): { attachments: MediaStudioImageAttachment[]; rejected: MediaStudioAttachmentRejection[] } {
  const next = [...current]
  const rejected: MediaStudioAttachmentRejection[] = []
  const seen = new Set([...next, ...documents].map(attachment => attachment.id))
  for (const file of files) {
    const id = attachmentID(file)
    if (seen.has(id)) continue
    if (!file.type.startsWith('image/') || !mediaStudioReferenceTypeAllowed(file.type)) {
      rejected.push({ name: file.name, reason: 'type', limit: 0 }); continue
    }
    const rejection = checkAttachmentLimits(file, [...next, ...documents], limits)
    if (rejection) { rejected.push(rejection); continue }
    seen.add(id)
    next.push({ id, file, name: file.name || 'pasted-image', mimeType: file.type, size: file.size, previewUrl: attachmentPreviewURL(file) })
  }
  return { attachments: next, rejected }
}

export async function addMediaStudioReferenceAttachments(
  current: MediaStudioReferenceAttachment[],
  files: File[],
  limits: MediaStudioReferenceLimits,
  kindOf: (file: File) => MediaStudioMediaType | '',
): Promise<{ attachments: MediaStudioReferenceAttachment[]; rejected: MediaStudioAttachmentRejection[] }> {
  const next = [...current]
  const rejected: MediaStudioAttachmentRejection[] = []
  const seen = new Set(next.map(attachment => attachment.id))
  let totalBytes = next.reduce((total, attachment) => total + attachment.size, 0)
  for (const file of files) {
    const id = attachmentID(file)
    if (seen.has(id)) continue
    const kind = kindOf(file)
    if (!file.size || limits.urlsOnly || !kind || kind === 'chat' || !limits.enabled.includes(kind) ||
      !file.type.startsWith(kind + '/') || !mediaStudioReferenceTypeAllowed(file.type, limits.mimeTypes[kind])) {
      rejected.push({ name: file.name, reason: 'type', limit: 0 }); continue
    }
    const maxSize = Math.min(limits.maxFileSizeMB[kind] * 1024 * 1024, MAX_MEDIA_STUDIO_REFERENCE_BYTES)
    if (file.size > maxSize) {
      rejected.push({ name: file.name, reason: 'size', limit: Math.round(maxSize / (1024 * 1024)) }); continue
    }
    const kindCount = next.filter(attachment => attachment.kind === kind).length
    const maxFiles = limits.maxFiles[kind]
    if (kindCount >= maxFiles) {
      rejected.push({ name: file.name, reason: 'count', limit: maxFiles }); continue
    }
    if (next.length >= limits.maxTotalFiles) {
      rejected.push({ name: file.name, reason: 'count', limit: limits.maxTotalFiles }); continue
    }
    const maxTotalBytes = Math.min(limits.maxTotalFileSizeMB * 1024 * 1024, MAX_MEDIA_STUDIO_REFERENCE_TOTAL_BYTES)
    if (totalBytes + file.size > maxTotalBytes) {
      rejected.push({ name: file.name, reason: 'total', limit: Math.round(maxTotalBytes / (1024 * 1024)) }); continue
    }
    seen.add(id)
    totalBytes += file.size
    next.push({ id, file, name: file.name || kind, kind, mimeType: file.type, size: file.size, previewUrl: attachmentPreviewURL(file), url: '', status: 'uploading', error: '' })
  }
  return { attachments: next, rejected }
}

export function revokeMediaStudioPreviewURLs(attachments: Array<{ previewUrl: string }>): void {
  const revokeObjectURL = globalThis.URL?.revokeObjectURL
  if (typeof revokeObjectURL !== 'function') return
  for (const attachment of attachments) {
    if (attachment.previewUrl.startsWith('blob:')) {
      revokeObjectURL.call(globalThis.URL, attachment.previewUrl)
    }
  }
}

export function revokeMediaStudioImageAttachments(attachments: MediaStudioImageAttachment[]): void {
  revokeMediaStudioPreviewURLs(attachments)
}

// Re-evaluate the entire draft when a model changes or history is restored.
// This never discards references and never loads external URLs.
export function videoDraftIssue(limits: MediaStudioResolvedLimits, refs: MediaStudioReferenceAttachment[]) {
  if (limits.invalidDuration) return 'duration'
  if (limits.unsupportedResolution) return 'resolution'
  const min = limits.minFiles
  const max = limits.maxFiles
  const visualNeeded = limits.audioRequiresVisual && min.audio > 0 && min.image + min.video === 0
  if (min.image > max.image || min.video > max.video || min.audio > max.audio ||
    min.image + min.video + min.audio + (visualNeeded ? 1 : 0) > limits.maxTotalFiles ||
    (visualNeeded && max.image + max.video === 0)) return 'conflict'
  const counts = { image: 0, video: 0, audio: 0 }
  let totalBytes = 0
  for (const item of refs) {
    const kind = item.kind
    if (kind === 'chat' || !limits.allowUpload || !limits.fileTypes.includes(kind) || ++counts[kind] > limits.maxFiles[kind]) return 'incompatible'
    if (item.status !== 'ready' || !item.url) return 'pending'
    const link = item.mimeType === 'text/uri-list'
    if (!!limits.referenceURLsOnly !== link) return 'incompatible'
    if (link) {
      try {
        const url = new URL(item.url)
        if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password ||
          !videoLinkFormatAllowed(url, kind, limits.mimeTypes[kind])) return 'incompatible'
      } catch { return 'incompatible' }
    } else {
      const size = item.file?.size ?? item.size
      const type = item.file?.type || item.mimeType
      if (!size || !mediaStudioReferenceTypeAllowed(type, limits.mimeTypes[kind]) ||
        size > limits.maxFileSizeMB[kind] * 1024 * 1024) return 'incompatible'
      totalBytes += size
    }
  }
  if (refs.length > limits.maxTotalFiles || totalBytes > limits.maxTotalFileSizeMB * 1024 * 1024) return 'incompatible'
  if (counts.image < limits.minFiles.image || counts.video < limits.minFiles.video || counts.audio < limits.minFiles.audio) return 'minimum'
  if (limits.audioRequiresVisual && counts.audio > 0 && counts.image + counts.video === 0) return 'visual'
  return ''
}
