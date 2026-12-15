// Keep the picker and drop/paste paths on the same allowlist. In particular,
// browsers often provide no MIME type for source files and CSV may be labelled Excel.
const textExtensions = [
  'txt', 'md', 'markdown', 'mdx', 'rst', 'log', 'csv', 'tsv', 'json', 'jsonl', 'ndjson',
  'xml', 'yaml', 'yml', 'toml', 'ini', 'conf', 'sql', 'html', 'htm', 'css', 'scss', 'less',
  'js', 'jsx', 'mjs', 'cjs', 'ts', 'tsx', 'vue', 'svelte', 'py', 'go', 'rs', 'java', 'kt',
  'swift', 'c', 'h', 'cpp', 'hpp', 'cs', 'php', 'rb', 'sh', 'bash', 'zsh', 'ps1', 'lua',
  'r', 'dart', 'scala', 'tex', 'diff', 'patch', 'srt', 'vtt',
]
const officeTypes = {
  docx: 'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
  pptx: 'application/vnd.openxmlformats-officedocument.presentationml.presentation',
  xlsx: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
  xls: 'application/vnd.ms-excel',
}
type OfficeFormat = keyof typeof officeTypes
export type ChatDocumentFormat = 'text' | 'pdf' | OfficeFormat
export const CHAT_UPLOAD_ACCEPT = [
  'image/png', 'image/jpeg', 'image/webp', 'image/gif', 'image/avif', 'application/pdf',
  ...Object.values(officeTypes), ...['pdf', ...Object.keys(officeTypes), ...textExtensions].map(ext => '.' + ext),
].join(',')

export const MAX_CHAT_DOCUMENT_CHARS = 100_000
export const MAX_CHAT_DOCUMENT_BYTES = 20 * 1024 * 1024
export const MAX_CHAT_TEXT_BYTES = 1024 * 1024

export interface MediaStudioChatDocument {
  id: string
  name: string
  size: number
  kind: 'text' | 'pdf'
  chars?: number
  cacheKey?: string
  // Only keep bytes in memory until cached, or if IndexedDB is unavailable.
  blob?: Blob
}

export function chatDocumentFormat(file: File): ChatDocumentFormat | undefined {
  const name = file.name.toLowerCase()
  const ext = name.includes('.') ? name.slice(name.lastIndexOf('.') + 1) : ''
  if (ext === 'pdf') return 'pdf'
  if (Object.prototype.hasOwnProperty.call(officeTypes, ext)) return ext as OfficeFormat
  if (textExtensions.includes(ext) || ['dockerfile', 'makefile'].includes(name)) return 'text'
  if (ext) return
  const mime = file.type.split(';')[0].toLowerCase()
  if (mime === 'application/pdf') return 'pdf'
  if (mime.startsWith('text/') || ['application/json', 'application/xml', 'application/yaml'].includes(mime)) return 'text'
  return (Object.keys(officeTypes) as OfficeFormat[]).find(key => officeTypes[key] === mime)
}

export class ChatDocumentError extends Error {
  constructor(readonly reason: 'empty' | 'unreadable' | 'characters' | 'complex') {
    super(reason)
  }
}

function readBytes(blob: Blob): Promise<ArrayBuffer> {
  if (typeof blob.arrayBuffer === 'function') return blob.arrayBuffer()
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(reader.result as ArrayBuffer)
    reader.onerror = reader.onabort = () => reject(new ChatDocumentError('unreadable'))
    reader.readAsArrayBuffer(blob)
  })
}

export async function readChatText(blob: Blob): Promise<string> {
  if (blob.size > MAX_CHAT_TEXT_BYTES) throw new ChatDocumentError('characters')
  const bytes = new Uint8Array(await readBytes(blob))
  const encoding = bytes[0] === 0xff && bytes[1] === 0xfe ? 'utf-16le'
    : bytes[0] === 0xfe && bytes[1] === 0xff ? 'utf-16be' : 'utf-8'
  const text = new TextDecoder(encoding, { fatal: true }).decode(bytes)
  for (let i = 0; i < text.length; i++) {
    const code = text.charCodeAt(i)
    if (code < 32 && (code < 9 || code > 13)) throw new ChatDocumentError('unreadable')
  }
  return text
}

export async function prepareChatDocument(file: File, format: ChatDocumentFormat) {
  if (!file.size) throw new ChatDocumentError('empty')
  if (file.size > MAX_CHAT_DOCUMENT_BYTES) throw new ChatDocumentError('complex')
  if (format === 'pdf') {
    const header = new Uint8Array(await readBytes(file.slice(0, 5)))
    if (String.fromCharCode(...header) !== '%PDF-') throw new ChatDocumentError('unreadable')
    return { blob: file.slice(0, file.size, 'application/pdf'), chars: 0 }
  }
  const text = format === 'text'
    ? await readChatText(file)
    : await (await import('./mediaStudioOfficeText')).extractOfficeText(new Uint8Array(await readBytes(file)), format)
  if (text.length > MAX_CHAT_DOCUMENT_CHARS) throw new ChatDocumentError('characters')
  if (!text.trim()) throw new ChatDocumentError('empty')
  return { blob: new Blob([text], { type: 'text/plain' }), chars: text.length }
}
