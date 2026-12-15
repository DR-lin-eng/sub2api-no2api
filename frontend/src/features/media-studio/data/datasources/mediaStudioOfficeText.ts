import { unzipSync } from 'fflate'
import {
  ChatDocumentError,
  MAX_CHAT_DOCUMENT_CHARS,
  type ChatDocumentFormat,
} from './mediaStudioChatDocuments'

const MAX_XML_BYTES = 8 * 1024 * 1024
const MAX_WORKBOOK_BYTES = 32 * 1024 * 1024
const MAX_CELLS = 100_000

function documentText(bytes: Uint8Array): string {
  const xml = new TextDecoder('utf-8', { fatal: true }).decode(bytes)
  if (/<!DOCTYPE/i.test(xml)) throw new ChatDocumentError('unreadable')
  const doc = new DOMParser().parseFromString(xml, 'application/xml')
  if (doc.querySelector('parsererror')) throw new ChatDocumentError('unreadable')
  // Read runs in order, without rendering markup or following relationships.
  const parts: string[] = []
  for (const node of doc.querySelectorAll('*')) {
    switch (node.localName) {
      case 'p':
      case 'br': parts.push('\n'); break
      case 'tab': parts.push('\t'); break
      case 't': parts.push(node.textContent || ''); break
    }
  }
  return parts.join('').trim()
}

async function workbookText(bytes: Uint8Array): Promise<string> {
  const XLSX = await import('xlsx')
  const book = XLSX.read(bytes, { type: 'array', cellHTML: false, cellFormula: false, cellStyles: true })
  let text = ''
  let cells = 0
  for (const [index, name] of book.SheetNames.entries()) {
    if (book.Workbook?.Sheets?.[index]?.Hidden) continue
    const sheet = book.Sheets[name]
    if (!sheet?.['!ref']) continue
    const { s, e } = XLSX.utils.decode_range(sheet['!ref'])
    cells += (e.r - s.r + 1) * (e.c - s.c + 1)
    if (!Number.isSafeInteger(cells) || cells > MAX_CELLS) throw new ChatDocumentError('complex')
    const rows = XLSX.utils.sheet_to_csv(sheet, { blankrows: false, skipHidden: true })
    if (rows.trim()) text += '[' + name + ']\n' + rows + '\n\n'
    if (text.length > MAX_CHAT_DOCUMENT_CHARS) throw new ChatDocumentError('characters')
  }
  return text.trim()
}

export async function extractOfficeText(
  bytes: Uint8Array,
  format: Exclude<ChatDocumentFormat, 'pdf' | 'text'>,
): Promise<string> {
  if (format === 'xls') {
    const signature = [0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1]
    if (!signature.every((byte, i) => bytes[i] === byte)) throw new ChatDocumentError('unreadable')
    return workbookText(bytes)
  }

  // Check expanded sizes before allocation. Word and PowerPoint only need the
  // main text XML, so embedded media and unrelated archive entries are skipped.
  let entries = 0
  let expanded = 0
  let workbook = false
  const files = unzipSync(bytes, {
    filter({ name, originalSize }) {
      if (++entries > 4096) throw new ChatDocumentError('complex')
      if (format === 'xlsx') {
        if (name === 'xl/workbook.xml') workbook = true
        expanded += originalSize
        if (expanded > MAX_WORKBOOK_BYTES) throw new ChatDocumentError('complex')
        return false
      }
      const wanted = format === 'docx' ? name === 'word/document.xml' : /^ppt\/slides\/slide\d+\.xml$/.test(name)
      if (!wanted) return false
      expanded += originalSize
      if (expanded > MAX_XML_BYTES) throw new ChatDocumentError('complex')
      return true
    },
  })
  if (format === 'xlsx') {
    if (!workbook) throw new ChatDocumentError('unreadable')
    return workbookText(bytes)
  }
  const names = Object.keys(files).sort((a, b) => a.localeCompare(b, 'en', { numeric: true }))
  if (!names.length) throw new ChatDocumentError('unreadable')
  return names.map(name => documentText(files[name])).filter(Boolean).join('\n\n')
}
