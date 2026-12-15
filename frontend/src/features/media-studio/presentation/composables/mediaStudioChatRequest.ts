import { readMediaStudioDataURL } from '../../data/datasources/mediaStudioBrowserMedia'
import {
  MAX_CHAT_DOCUMENT_CHARS,
  readChatText,
  type MediaStudioChatDocument,
} from '../../data/datasources/mediaStudioChatDocuments'
import type { MediaStudioChatContentPart, MediaStudioChatRequestMessage } from '../../data/datasources/mediaStudioDatasource'
import { loadMediaStudioImage } from '../../data/datasources/mediaStudioImageStore'
import { persistedImageSource, type MediaStudioMessage } from './mediaStudioConversation'
import { MEDIA_STUDIO_MAX_IMAGE_TOTAL_BYTES, type MediaStudioImageAttachment } from './useMediaStudioAttachments'
import { loadChatDocument } from './useMediaStudioChatAttachments'

const MAX_CHAT_HISTORY_MESSAGES = 20
const MAX_CHAT_REQUEST_DOCUMENT_CHARS = 2 * MAX_CHAT_DOCUMENT_CHARS

interface ChatRequestInput {
  ownerID: number
  system: string
  history: MediaStudioMessage[]
  text: string
  images: MediaStudioImageAttachment[]
  documents: MediaStudioChatDocument[]
  signal: AbortSignal
  onHistorySkipped: (name: string) => void
}

export class ChatFileReadError extends Error {}

// Reserve the new turn first, then fill the remaining attachment budget from
// the most recent messages. Never truncate a document to fit the history.
export async function buildChatRequestMessages(input: ChatRequestInput): Promise<MediaStudioChatRequestMessage[]> {
  const { ownerID, system, history, images, documents, text, signal, onHistorySkipped } = input
  let remainingBytes = MEDIA_STUDIO_MAX_IMAGE_TOTAL_BYTES - images.reduce((n, image) => n + image.size, 0)
  let remainingChars = MAX_CHAT_REQUEST_DOCUMENT_CHARS

  async function appendDocument(parts: MediaStudioChatContentPart[], doc: MediaStudioChatDocument) {
    if (doc.kind === 'pdf' ? doc.size > remainingBytes : (doc.chars ?? 0) > remainingChars) return false
    const blob = await loadChatDocument(doc, ownerID)
    if (!blob) return false
    if (doc.kind === 'pdf') {
      const dataURL = await readMediaStudioDataURL(blob)
      if (!dataURL) return false
      parts.push({ type: 'file', file: { filename: doc.name, file_data: dataURL } })
      remainingBytes -= blob.size
    } else {
      const content = await readChatText(blob)
      if (!content.trim() || content.length > remainingChars) return false
      remainingChars -= content.length
      parts.push({ type: 'text', text: '[' + JSON.stringify(doc.name) + ']\n' + content })
    }
    return true
  }

  const latest: MediaStudioChatContentPart[] = []
  if (text) latest.push({ type: 'text', text })
  for (const doc of documents) {
    signal.throwIfAborted()
    if (!await appendDocument(latest, doc).catch(() => false)) throw new ChatFileReadError(doc.name)
  }
  for (const image of images) {
    signal.throwIfAborted()
    const url = await readMediaStudioDataURL(image.file)
    if (!url) throw new ChatFileReadError(image.name)
    latest.push({ type: 'image_url', image_url: { url } })
  }

  const messages: MediaStudioChatRequestMessage[] = []
  const recent = history.filter(msg => msg.mode === 'chat' && (
    msg.role === 'user' || (msg.status === 'completed' && !!msg.content?.trim())
  )).slice(-MAX_CHAT_HISTORY_MESSAGES)
  for (const msg of recent.reverse()) {
    signal.throwIfAborted()
    if (msg.role === 'assistant') {
      messages.unshift({ role: 'assistant', content: msg.content || '' })
      continue
    }
    const parts: MediaStudioChatContentPart[] = []
    if (msg.prompt.trim()) parts.push({ type: 'text', text: msg.prompt })
    for (const doc of msg.inputDocuments ?? []) {
      const added = await appendDocument(parts, doc).catch(() => false)
      signal.throwIfAborted()
      if (!added) onHistorySkipped(doc.name)
    }
    for (const image of msg.inputImages ?? []) {
      const url = image.cacheKey ? await loadMediaStudioImage(image.cacheKey, ownerID) : persistedImageSource(image.src)
      signal.throwIfAborted()
      const bytes = url.startsWith('data:') ? Math.ceil(url.length * 0.75) : 0
      if (!url || bytes > remainingBytes) {
        onHistorySkipped(image.name)
        continue
      }
      remainingBytes -= bytes
      parts.push({ type: 'image_url', image_url: { url } })
    }
    if (!parts.length) {
      // A file-only turn with no available files has no prompt to answer.
      if (messages[0]?.role === 'assistant') messages.shift()
      continue
    }
    messages.unshift({ role: 'user', content: parts.length === 1 && msg.prompt.trim() ? msg.prompt : parts })
  }

  if (system.trim()) messages.unshift({ role: 'system', content: system.trim() })
  messages.push({ role: 'user', content: images.length || documents.length ? latest : text })
  return messages
}
