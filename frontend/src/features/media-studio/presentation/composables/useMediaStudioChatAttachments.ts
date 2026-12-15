import { computed, reactive, ref, watch, type ComputedRef, type Ref } from 'vue'
import {
  ChatDocumentError,
  chatDocumentFormat,
  MAX_CHAT_DOCUMENT_CHARS,
  MAX_CHAT_TEXT_BYTES,
  prepareChatDocument,
  type ChatDocumentFormat,
  type MediaStudioChatDocument,
} from '../../data/datasources/mediaStudioChatDocuments'
import {
  deleteMediaStudioReferences,
  loadMediaStudioReference,
  storeMediaStudioReference,
} from '../../data/datasources/mediaStudioImageStore'
import {
  addMediaStudioImageAttachments,
  attachmentID,
  checkAttachmentLimits,
  type MediaStudioAttachmentRejection,
  type MediaStudioImageAttachment,
  type MediaStudioImageAttachmentLimits,
} from './useMediaStudioAttachments'
import { makeId } from './mediaStudioConversation'
import type { MediaStudioModeId } from './useMediaStudioPreview'

export function useMediaStudioChatAttachments(options: {
  ownerID: number
  selectedModeId: Ref<MediaStudioModeId>
  imageAttachments: Ref<MediaStudioImageAttachment[]>
  imageAttachmentLimits: ComputedRef<MediaStudioImageAttachmentLimits>
  attachmentRejection: Ref<MediaStudioAttachmentRejection | null>
  isDisposed: () => boolean
}) {
  const { ownerID, selectedModeId, imageAttachments, imageAttachmentLimits, attachmentRejection, isDisposed } = options
  const documents = ref<MediaStudioChatDocument[]>([])
  const preparing = computed(() => documents.value.some(doc => !doc.blob))
  let pending: Promise<void> = Promise.resolve()

  function validate(images: MediaStudioImageAttachment[], docs: MediaStudioChatDocument[]) {
    const current: Array<{ size: number }> = []
    for (const file of [...images, ...docs]) {
      const rejection = checkAttachmentLimits(file, current, imageAttachmentLimits.value)
      if (rejection) return rejection
      current.push(file)
    }
    return null
  }

  const limitError = computed(() => selectedModeId.value === 'chat'
    ? validate(imageAttachments.value, documents.value) : null)

  function clearDraft() {
    documents.value = []
    attachmentRejection.value = null
  }

  watch(selectedModeId, clearDraft, { flush: 'sync' })

  function removeDocument(id: string) {
    documents.value = documents.value.filter(item => item.id !== id)
  }

  async function prepare(doc: MediaStudioChatDocument, file: File, format: ChatDocumentFormat) {
    // Use object identity so removing and immediately re-adding a file cannot
    // let the first read update the second draft or a different conversation.
    const active = () => !isDisposed() && documents.value.includes(doc)
    if (!active()) return
    try {
      const { blob, chars } = await prepareChatDocument(file, format)
      if (!active()) return
      const used = documents.value.reduce((sum, item) => sum + (item.chars || 0), 0)
      if (used + chars > MAX_CHAT_DOCUMENT_CHARS) throw new ChatDocumentError('characters')
      doc.chars = chars
      doc.blob = blob
    } catch (error) {
      if (!active()) return
      removeDocument(doc.id)
      const reason = error instanceof ChatDocumentError ? error.reason : 'unreadable'
      attachmentRejection.value ??= { name: doc.name, reason, limit: MAX_CHAT_DOCUMENT_CHARS }
    }
  }

  async function addFiles(files: File[]) {
    if (isDisposed() || selectedModeId.value !== 'chat') return
    attachmentRejection.value = null
    const limits = imageAttachmentLimits.value
    for (const file of files) {
      const id = attachmentID(file)
      const current = [...imageAttachments.value, ...documents.value]
      if (current.some(item => item.id === id)) continue
      if (!file.size) {
        attachmentRejection.value ??= { name: file.name, reason: 'empty', limit: 0 }
        continue
      }
      if (file.type.startsWith('image/')) {
        const result = addMediaStudioImageAttachments(imageAttachments.value, [file], limits, documents.value)
        imageAttachments.value = result.attachments
        attachmentRejection.value ??= result.rejected[0] ?? null
        continue
      }
      const format = chatDocumentFormat(file)
      if (!format) {
        attachmentRejection.value ??= { name: file.name, reason: 'type', limit: 0 }
        continue
      }
      const rejection = checkAttachmentLimits(file, current, format === 'text'
        ? { ...limits, maxFileSizeBytes: Math.min(limits.maxFileSizeBytes, MAX_CHAT_TEXT_BYTES) }
        : limits)
      if (rejection) {
        attachmentRejection.value ??= rejection
        continue
      }
      const doc = reactive<MediaStudioChatDocument>({
        id, name: file.name, size: file.size, kind: format === 'pdf' ? 'pdf' : 'text',
      })
      documents.value.push(doc)
      // Process in selection order so the same documents always fit the
      // text budget, and only one Office archive is expanded at a time.
      pending = pending.then(() => prepare(doc, file, format))
    }
    await pending
  }

  // Drafts are memory-only. A retry transfers the existing cache entries
  // to its replacement message instead of duplicating the files.
  async function cacheSubmitted(
    submitted: MediaStudioChatDocument[],
    update: (docs: MediaStudioChatDocument[]) => boolean,
  ) {
    const newKeys: string[] = []
    const cached = await Promise.all(submitted.map(async doc => {
      if (doc.cacheKey) return { ...doc, blob: undefined }
      if (!doc.blob) return doc
      const cacheKey = makeId('chat_document')
      if (!await storeMediaStudioReference(cacheKey, doc.blob, ownerID).catch(() => false)) return doc
      newKeys.push(cacheKey)
      return { ...doc, cacheKey, blob: undefined }
    }))
    if (!update(cached) && newKeys.length) await deleteMediaStudioReferences(newKeys, ownerID)
  }

  async function restoreDocuments(originals: MediaStudioChatDocument[]) {
    const restored: MediaStudioChatDocument[] = []
    for (const doc of originals) {
      const blob = await loadChatDocument(doc, ownerID)
      if (!blob) {
        attachmentRejection.value = { name: doc.name, reason: 'missing', limit: 0 }
        return null
      }
      restored.push({ ...doc, blob })
    }
    return restored
  }

  return {
    documents, preparing, limitError, validate, addFiles, removeDocument, clearDraft,
    cacheSubmitted, restoreDocuments, attachmentRejection,
  }
}

export type MediaStudioChatAttachments = ReturnType<typeof useMediaStudioChatAttachments>

export async function loadChatDocument(doc: MediaStudioChatDocument, ownerID: number) {
  if (doc.blob) return doc.blob
  if (!doc.cacheKey) return null
  const blob = await loadMediaStudioReference(doc.cacheKey, ownerID).catch(() => null)
  if (!blob?.size) return null
  if (doc.kind === 'pdf') return blob.type === 'application/pdf' && blob.size === doc.size ? blob : null
  return blob.type === 'text/plain' && blob.size <= MAX_CHAT_TEXT_BYTES ? blob : null
}
