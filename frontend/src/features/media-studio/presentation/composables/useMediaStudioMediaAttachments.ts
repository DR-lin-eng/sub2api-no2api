import { ref, type ComputedRef, type Ref } from 'vue'
import {
  mediaStudioErrorMessage,
  mediaStudioFileKind,
  type uploadMediaStudioFile,
} from '@/features/media-studio/data/datasources/mediaStudioDatasource'
import {
  deleteMediaStudioReferences,
  loadMediaStudioImage,
  loadMediaStudioReference,
  mediaStudioImageStorageKey,
  storeMediaStudioImage,
  storeMediaStudioReference,
} from '@/features/media-studio/data/datasources/mediaStudioImageStore'
import {
  addMediaStudioImageAttachments,
  addMediaStudioReferenceAttachments,
  revokeMediaStudioImageAttachments,
  revokeMediaStudioPreviewURLs,
  type MediaStudioAttachmentRejection,
  type MediaStudioImageAttachment,
  type MediaStudioImageAttachmentLimits,
  type MediaStudioReferenceAttachment,
  type MediaStudioReferenceLimits,
} from '@/features/media-studio/presentation/composables/useMediaStudioAttachments'
import {
  makeId,
  now,
  persistedImageSource,
  safeRemoteImageURL,
  type MediaStudioConversation,
  type MediaStudioGeneratedImagePreview,
  type MediaStudioInputImagePreview,
  type MediaStudioMessage,
} from '@/features/media-studio/presentation/composables/mediaStudioConversation'
import type { MediaStudioModeId } from '@/features/media-studio/presentation/composables/useMediaStudioPreview'

export function readImageFileAsDataURL(file: File): Promise<string> {
  return new Promise((resolve) => {
    const reader = new FileReader()
    reader.onload = () => resolve(typeof reader.result === 'string' ? reader.result : '')
    reader.onerror = () => resolve('')
    reader.readAsDataURL(file)
  })
}

export async function imagePreviewToFile(image: MediaStudioGeneratedImagePreview): Promise<File> {
  const source = safeRemoteImageURL(image.url) || persistedImageSource(image.src)
  if (!source) throw new Error('image preview is unavailable')

  const response = await fetch(source)
  if (!response.ok) throw new Error(`failed to load image preview: ${response.status}`)
  const blob = await response.blob()
  const mimeType = blob.type.startsWith('image/') ? blob.type : 'image/png'
  const extension = mimeType.split('/')[1] || 'png'
  return new File([blob], `media-studio-edit.${extension}`, { type: mimeType })
}

export async function cacheGeneratedImages(
  messageID: string,
  images: MediaStudioGeneratedImagePreview[],
  ownerID: number,
): Promise<MediaStudioGeneratedImagePreview[]> {
  return Promise.all(images.map(async (image) => {
    if (safeRemoteImageURL(image.url) || safeRemoteImageURL(image.src)) return image
    const source = persistedImageSource(image.src)
    if (!source.startsWith('data:image/')) return image

    const cacheKey = image.cacheKey || mediaStudioImageStorageKey(messageID, image.id)
    const stored = await storeMediaStudioImage(cacheKey, source, ownerID)
    return stored ? { ...image, cacheKey } : image
  }))
}

export interface UseMediaStudioMediaAttachmentsOptions {
  ownerID: number
  selectedModeId: Ref<MediaStudioModeId>
  model: Ref<string>
  submitError: Ref<string>
  imageAttachments: Ref<MediaStudioImageAttachment[]>
  imageOutputSupported: ComputedRef<boolean>
  imageAttachmentLimits: ComputedRef<MediaStudioImageAttachmentLimits>
  referenceLimits: ComputedRef<MediaStudioReferenceLimits>
  conversation: Ref<MediaStudioConversation>
  isDisposed: () => boolean
  persist: () => void
  selectMode: (id: MediaStudioModeId) => Promise<void>
  uploadFile: typeof uploadMediaStudioFile
}

export function useMediaStudioMediaAttachments(options: UseMediaStudioMediaAttachmentsOptions) {
  const {
    ownerID,
    selectedModeId,
    model,
    submitError,
    imageAttachments,
    imageOutputSupported,
    imageAttachmentLimits,
    referenceLimits,
    conversation,
    isDisposed,
    persist,
    selectMode,
    uploadFile,
  } = options

  const referenceAttachments = ref<MediaStudioReferenceAttachment[]>([])
  const attachmentRejection = ref<MediaStudioAttachmentRejection | null>(null)
  const imageInputFiles = new Map<string, File[]>()

  function updateImageAttachments(attachments: MediaStudioImageAttachment[]) {
    revokeMediaStudioImageAttachments(imageAttachments.value.filter(
      current => !attachments.some(next => next.id === current.id),
    ))
    imageAttachments.value = attachments
  }

  async function addImageAttachments(files: File[]) {
    if (files.length === 0) return
    const result = await addMediaStudioImageAttachments(
      imageAttachments.value,
      files,
      imageAttachmentLimits.value,
    )
    if (isDisposed()) return
    attachmentRejection.value = result.rejected[0] ?? null
    updateImageAttachments(result.attachments)
  }

  function removeImageAttachment(id: string) {
    updateImageAttachments(imageAttachments.value.filter(attachment => attachment.id !== id))
  }

  function updateReferenceAttachments(attachments: MediaStudioReferenceAttachment[]) {
    revokeMediaStudioPreviewURLs(referenceAttachments.value.filter(
      current => !attachments.some(next => next.id === current.id),
    ))
    referenceAttachments.value = attachments
  }

  function patchReferenceAttachment(id: string, patch: Partial<MediaStudioReferenceAttachment>) {
    referenceAttachments.value = referenceAttachments.value.map(item => (
      item.id === id ? { ...item, ...patch } : item
    ))
  }

  async function uploadReferenceAttachment(attachment: MediaStudioReferenceAttachment, modelName: string) {
    const file = attachment.file
    if (!file) return
    try {
      const uploaded = await uploadFile(modelName, attachment.kind, file)
      if (isDisposed() || !referenceAttachments.value.some(item => item.id === attachment.id)) return
      const cacheKey = attachment.cacheKey || makeId('media_reference')
      const stored = await storeMediaStudioReference(cacheKey, file, ownerID)
      if (isDisposed() || !referenceAttachments.value.some(item => item.id === attachment.id)) {
        if (stored) await deleteMediaStudioReferences([cacheKey], ownerID)
        return
      }
      patchReferenceAttachment(attachment.id, {
        url: uploaded.url,
        cacheKey: stored ? cacheKey : undefined,
        status: 'ready',
        error: '',
      })
    } catch (error) {
      if (isDisposed()) return
      patchReferenceAttachment(attachment.id, {
        status: 'failed',
        error: mediaStudioErrorMessage(error, 'upload failed'),
      })
    }
  }

  async function addReferenceAttachments(files: File[]): Promise<MediaStudioAttachmentRejection[]> {
    const existing = new Set(referenceAttachments.value.map(attachment => attachment.id))
    const result = await addMediaStudioReferenceAttachments(
      referenceAttachments.value,
      files,
      referenceLimits.value,
      mediaStudioFileKind,
    )
    if (isDisposed()) return result.rejected
    attachmentRejection.value = result.rejected[0] ?? null
    updateReferenceAttachments(result.attachments)
    const modelName = model.value.trim()
    for (const attachment of result.attachments) {
      if (existing.has(attachment.id) || attachment.status !== 'uploading') continue
      void uploadReferenceAttachment(attachment, modelName)
    }
    return result.rejected
  }

  function removeReferenceAttachment(id: string) {
    const removed = referenceAttachments.value.find(item => item.id === id)
    if (removed?.cacheKey) void deleteMediaStudioReferences([removed.cacheKey], ownerID)
    updateReferenceAttachments(referenceAttachments.value.filter(attachment => attachment.id !== id))
  }

  function retryReferenceUpload(id: string) {
    const attachment = referenceAttachments.value.find(item => item.id === id)
    if (!attachment || attachment.status === 'uploading') return
    const retried: MediaStudioReferenceAttachment = { ...attachment, status: 'uploading', error: '' }
    patchReferenceAttachment(id, { status: 'uploading', error: '' })
    void uploadReferenceAttachment(retried, model.value.trim())
  }

  async function editGeneratedImage(image: MediaStudioGeneratedImagePreview) {
    if (imageOutputSupported.value && image.mimeType === 'image/svg+xml') return
    if (selectedModeId.value !== 'image') await selectMode('image')
    submitError.value = ''
    try {
      const file = await imagePreviewToFile(image)
      const previousCount = imageAttachments.value.length
      const result = await addMediaStudioImageAttachments(
        imageAttachments.value,
        [file],
        imageAttachmentLimits.value,
      )
      updateImageAttachments(result.attachments)
      if (result.attachments.length === previousCount) {
        throw new Error('reference image could not be added')
      }
    } catch (error) {
      submitError.value = mediaStudioErrorMessage(error, 'failed to prepare image edit')
    }
  }

  async function cacheInputImages(assistantMessageID: string, attachments: MediaStudioImageAttachment[]) {
    const assistantIndex = conversation.value.messages.findIndex(message => message.id === assistantMessageID)
    const userIndex = assistantIndex > 0 ? assistantIndex - 1 : -1
    const userMessage = userIndex >= 0 ? conversation.value.messages[userIndex] : undefined
    if (!userMessage || userMessage.role !== 'user' || !userMessage.inputImages?.length) return

    const cached: MediaStudioInputImagePreview[] = []
    for (const image of userMessage.inputImages) {
      const attachment = attachments.find(item => item.id === image.id)
      if (!attachment) {
        cached.push(image)
        continue
      }
      const source = await readImageFileAsDataURL(attachment.file)
      if (!source) {
        cached.push(image)
        continue
      }
      const cacheKey = mediaStudioImageStorageKey(userMessage.id, image.id)
      cached.push(await storeMediaStudioImage(cacheKey, source, ownerID) ? { ...image, cacheKey } : image)
    }

    if (isDisposed()) return
    const messages = [...conversation.value.messages]
    const currentUser = messages[userIndex]
    if (!currentUser || currentUser.id !== userMessage.id) return
    messages[userIndex] = { ...currentUser, inputImages: cached }
    conversation.value = { ...conversation.value, messages, updatedAt: now() }
    persist()
  }

  async function restoreReferenceAttachments(message: MediaStudioMessage): Promise<MediaStudioReferenceAttachment[]> {
    const messages = conversation.value.messages
    const index = messages.findIndex(item => item.id === message.id)
    const promptMessage = index > 0 ? messages[index - 1] : undefined
    if (!promptMessage || promptMessage.role !== 'user') return []
    const restored: MediaStudioReferenceAttachment[] = []
    for (const reference of promptMessage.inputReferences ?? []) {
      const blob = reference.cacheKey ? await loadMediaStudioReference(reference.cacheKey, ownerID) : null
      const file = blob ? new File([blob], reference.name, { type: blob.type || reference.mimeType }) : undefined
      const uploaded = file ? await uploadFile(message.model || '', reference.kind, file) : null
      const url = uploaded?.url || reference.url
      if (!url) throw new Error('reference file is no longer available in this browser')
      restored.push({
        ...reference,
        file,
        size: file?.size || reference.size || 0,
        previewUrl: reference.src || url,
        url,
        status: 'ready',
        error: '',
      })
    }
    return restored
  }

  async function restoreImageAttachments(message: MediaStudioMessage): Promise<MediaStudioImageAttachment[]> {
    const files = imageInputFiles.get(message.id) ?? []
    const messages = conversation.value.messages
    const index = messages.findIndex(item => item.id === message.id)
    const promptMessage = index > 0 ? messages[index - 1] : undefined
    const previews = promptMessage?.role === 'user' ? (promptMessage.inputImages ?? []) : []
    const restored: MediaStudioImageAttachment[] = []
    for (let position = 0; position < Math.max(files.length, previews.length); position += 1) {
      const preview = previews[position]
      let file = files[position]
      if (!file && preview) {
        const source = preview.cacheKey ? await loadMediaStudioImage(preview.cacheKey, ownerID) : preview.src
        if (!source) throw new Error('reference image is no longer available in this browser')
        file = await imagePreviewToFile({ id: preview.id, src: source })
      }
      if (!file) continue
      restored.push({
        id: preview?.cacheKey || preview?.id || makeId('media_image'),
        file,
        name: preview?.name || file.name || 'pasted-image',
        mimeType: preview?.mimeType || file.type,
        size: file.size,
        previewUrl: preview?.src || '',
      })
    }
    return restored
  }

  function releaseDraftAttachments() {
    const draftKeys = referenceAttachments.value.flatMap(item => item.cacheKey ? [item.cacheKey] : [])
    void deleteMediaStudioReferences(draftKeys, ownerID)
    updateImageAttachments([])
    updateReferenceAttachments([])
    imageInputFiles.clear()
  }

  function revokeAllReferencePreviews() {
    revokeMediaStudioPreviewURLs(referenceAttachments.value)
  }

  return {
    imageAttachments,
    referenceAttachments,
    attachmentRejection,
    imageInputFiles,
    updateImageAttachments,
    addImageAttachments,
    removeImageAttachment,
    updateReferenceAttachments,
    addReferenceAttachments,
    removeReferenceAttachment,
    retryReferenceUpload,
    editGeneratedImage,
    cacheInputImages,
    restoreReferenceAttachments,
    restoreImageAttachments,
    releaseDraftAttachments,
    revokeAllReferencePreviews,
  }
}
