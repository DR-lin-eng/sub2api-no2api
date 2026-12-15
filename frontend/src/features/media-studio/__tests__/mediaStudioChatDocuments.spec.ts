import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '@/core/i18n/locales/zh/mediaStudio'
import MediaStudioDocumentCard from '../presentation/widgets/MediaStudioDocumentCard.vue'
import { strToU8, zipSync } from 'fflate'
import * as XLSX from 'xlsx'
import {
  CHAT_UPLOAD_ACCEPT,
  chatDocumentFormat,
  MAX_CHAT_DOCUMENT_CHARS,
  prepareChatDocument,
  readChatText,
} from '../data/datasources/mediaStudioChatDocuments'
import { useMediaStudioController } from '../presentation/composables/useMediaStudioController'
import type { MediaStudioModelLimits } from '../data/datasources/mediaStudioDatasource'

const cache = vi.hoisted(() => new Map<string, Blob>())
vi.mock('../data/datasources/mediaStudioImageStore', async (importActual) => ({
  ...await importActual<typeof import('../data/datasources/mediaStudioImageStore')>(),
  storeMediaStudioReference: async (key: string, blob: Blob, owner: number) => {
    cache.set(owner + ':' + key, blob)
    return true
  },
  loadMediaStudioReference: async (key: string, owner: number) => cache.get(owner + ':' + key) ?? null,
  deleteMediaStudioReferences: async (keys: string[], owner: number) => {
    keys.forEach(key => cache.delete(owner + ':' + key))
  },
}))

afterEach(() => {
  vi.unstubAllGlobals()
  localStorage.clear()
  cache.clear()
})

async function studio(limits?: MediaStudioModelLimits) {
  const controller = useMediaStudioController({
    ownerID: 37,
    storage: localStorage,
    getConfig: vi.fn().mockResolvedValue({ storage_available: true, groups: [
      { group_id: 1, group_name: 'Chat', media_type: 'chat', models: ['test-model'] },
      { group_id: 2, group_name: 'Image', media_type: 'image', models: ['gpt-image-2'] },
    ] }),
    listModels: vi.fn().mockResolvedValue({ data: [{ id: 'test-model', limits }] }),
    createSession: vi.fn(async (media_type, group_id) => ({ authenticated: true, media_type, group_id })),
    estimateCost: vi.fn(),
  })
  await controller.loadMediaGroups()
  await controller.selectMode('chat')
  return controller
}

function mockGateway() {
  const fetch = vi.fn().mockImplementation(async () => new Response(
    'data: {"choices":[{"delta":{"content":"done"}}]}\n\ndata: [DONE]\n\n',
    { headers: { 'Content-Type': 'text/event-stream' } },
  ))
  vi.stubGlobal('fetch', fetch)
  return fetch
}

describe('chat document formats', () => {
  it('previews the exact extracted text without rendering the file as HTML', async () => {
    const text = '<h1>A title</h1>\n<em>sample</em>'
    const doc = { id: 'id', kind: 'text', name: 'example.html', size: text.length, blob: new Blob([text]) }
    const wrapper = mount(MediaStudioDocumentCard, {
      props: { document: doc, removable: true },
      global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...zh, common: { close: '关闭' } } } })] },
    })
    try {
      await wrapper.get('button[aria-label^="预览"]').trigger('click')
      await vi.waitFor(() => expect(document.querySelector('[role="dialog"] pre')?.textContent).toBe(text))
      expect(document.querySelector('[role="dialog"] pre h1')).toBeNull()
      await wrapper.get('button[aria-label^="移除"]').trigger('click')
      expect(wrapper.emitted('remove')).toEqual([['id']])
    } finally {
      wrapper.unmount()
    }
  })

  it.each(['TXT', 'md', 'json', 'JSONL', 'tsv', 'py', 'go', 'ts', 'vue', 'xml', 'yaml', 'sql', 'log', 'srt'])(
    'offers and recognizes .%s even without browser MIME information', ext => {
      expect(CHAT_UPLOAD_ACCEPT).toContain('.' + ext.toLowerCase())
      expect(chatDocumentFormat(new File(['ok'], '示例.' + ext))).toBe('text')
    },
  )

  it('recognizes CSV labelled as Excel and decodes UTF-16 with a BOM', async () => {
    const file = new File([new Uint8Array([255, 254, 65, 0, 44, 0, 66, 0])], 'list.csv', { type: 'application/vnd.ms-excel' })
    expect(chatDocumentFormat(file)).toBe('text')
    expect(await readChatText(file)).toBe('A,B')
  })

  it('extracts Word text runs and paragraph breaks without headers or embedded content', async () => {
    const file = new File([zipSync({
      'word/document.xml': strToU8('<w:document xmlns:w="word"><w:p><w:t>测试</w:t><w:t>正文</w:t></w:p><w:p><w:t>A &amp; B</w:t></w:p></w:document>'),
      'word/header1.xml': strToU8('ignored'),
    })], '报告.docx')
    const result = await prepareChatDocument(file, 'docx')
    expect(await readChatText(result.blob)).toBe('测试正文\nA & B')
  })

  it('extracts slide text in numeric order and excludes speaker notes', async () => {
    const slide = (title: string) => strToU8('<a:p xmlns:a="text"><a:t>' + title + '</a:t></a:p>')
    const file = new File([zipSync({
      'ppt/slides/slide10.xml': slide('ten'),
      'ppt/slides/slide2.xml': slide('two'),
      'ppt/notesSlides/notesSlide1.xml': slide('notes'),
    })], 'test.pptx')
    expect(await readChatText((await prepareChatDocument(file, 'pptx')).blob)).toBe('two\n\nten')
  })

  it.each(['xlsx', 'xls'] as const)('reads visible %s sheets as named CSV sections', async format => {
    const book = XLSX.utils.book_new()
    const sheet = XLSX.utils.aoa_to_sheet([['日期', '值'], ['Mon', 123]])
    if (format === 'xlsx') {
      XLSX.utils.sheet_add_aoa(sheet, [['hidden row', 1]], { origin: 'A3' })
      sheet['!rows'] = [{}, {}, { hidden: true }]
    }
    XLSX.utils.book_append_sheet(book, sheet, 'Data')
    XLSX.utils.book_append_sheet(book, XLSX.utils.aoa_to_sheet([['hidden']]), 'Internal')
    XLSX.utils.book_set_sheet_visibility(book, 'Internal', XLSX.utils.consts.SHEET_HIDDEN)
    const file = new File([XLSX.write(book, { type: 'array', bookType: format })], 'table.' + format)
    expect(await readChatText((await prepareChatDocument(file, format)).blob)).toBe('[Data]\n日期,值\nMon,123')
  })

  it('rejects invalid, oversized and unreadable documents instead of sending truncated text', async () => {
    await expect(prepareChatDocument(new File(['wrong'], 'test.pdf'), 'pdf')).rejects.toMatchObject({ reason: 'unreadable' })
    await expect(prepareChatDocument(new File(['text\0more'], 'test.txt'), 'text')).rejects.toMatchObject({ reason: 'unreadable' })
    await expect(prepareChatDocument(new File(['  '], 'blank.md'), 'text')).rejects.toMatchObject({ reason: 'empty' })
    const text = 'T'.repeat(MAX_CHAT_DOCUMENT_CHARS + 1)
    await expect(prepareChatDocument(new File([text], 'large.md'), 'text')).rejects.toMatchObject({ reason: 'characters' })
    const archive = zipSync({ 'word/document.xml': new Uint8Array(8 * 1024 * 1024 + 1) })
    await expect(prepareChatDocument(new File([archive], 'large.docx'), 'docx')).rejects.toMatchObject({ reason: 'complex' })
  })
})

describe('chat document lifecycle', () => {
  it('submits mixed images, PDF and text, with no upload before send and no bytes in localStorage', async () => {
    const fetch = mockGateway()
    const controller = await studio()
    const pdf = new File(['%PDF-1.4\nsample'], '报告.PDF')
    const txt = new File(['private text'], 'task.md')
    const image = new File(['image'], 'screenshot.png', { type: 'image/png' })
    controller.prompt.value = 'Compare'
    const pending = controller.addImageAttachments([txt, image, pdf, txt])
    expect(controller.canSubmit.value).toBe(false)
    await controller.submitPrompt()
    await pending
    expect(fetch).not.toHaveBeenCalled()
    expect(cache.size).toBe(0)
    expect(controller.canSubmit.value).toBe(true)
    expect(controller.chatDocuments.value).toHaveLength(2)
    await controller.submitPrompt()
    expect(controller.chatDocuments.value).toHaveLength(0)
    expect(fetch).toHaveBeenCalledTimes(1)
    const [url, request] = fetch.mock.calls[0]
    expect(url).toMatch(/\/v1\/chat\/completions$/)
    expect(request.headers['X-Media-Studio-Session']).toBe('1')
    expect(request.headers.Authorization).toBeUndefined()
    expect(JSON.parse(request.body)).toMatchObject({
      stream: true,
      messages: [{ role: 'user', content: [
        { type: 'text', text: 'Compare' },
        { type: 'text', text: expect.stringContaining('task.md') },
        { type: 'file', file: { filename: '报告.PDF', file_data: 'data:application/pdf;base64,' + btoa('%PDF-1.4\nsample') } },
        { type: 'image_url', image_url: { url: 'data:image/png;base64,' + btoa('image') } },
      ] }],
    })
    expect(request.body).toContain('private text')
    expect(controller.conversation.value.messages[1].content).toBe('done')
    const snapshot = localStorage.getItem('sub2api.mediaStudio.v2.user.37')!
    expect(snapshot).toContain('报告.PDF')
    expect(snapshot).not.toMatch(/base64|private text|"blob"/)
    expect([...cache.keys()]).toHaveLength(2)
    expect([...cache.keys()].every(key => key.startsWith('37:chat_document_'))).toBe(true)
  })

  it('supports file-only sends, replay after reload, history opt-out and per-message cleanup', async () => {
    const fetch = mockGateway()
    const first = await studio()
    await first.addImageAttachments([new File(['attachment body'], 'q.md')])
    expect(first.canSubmit.value).toBe(true)
    await first.submitPrompt()
    expect(first.sessionList.value[0].title).toBe('q.md')
    const restored = await studio()
    const assistant = restored.conversation.value.messages[1]
    await restored.retryMessage(assistant)
    expect(fetch).toHaveBeenCalledTimes(2)
    expect(fetch.mock.calls[1][1].body).toBe(fetch.mock.calls[0][1].body)
    expect(restored.conversation.value.messages).toHaveLength(2)
    restored.prompt.value = 'follow-up'
    await restored.submitPrompt()
    const history = JSON.parse(fetch.mock.calls[2][1].body).messages
    expect(history).toHaveLength(3)
    expect(history[0].content[0].text).toContain('attachment body')
    restored.chatIncludeHistory.value = false
    restored.prompt.value = 'new topic'
    await restored.submitPrompt()
    expect(JSON.parse(fetch.mock.calls[3][1].body).messages).toEqual([{ role: 'user', content: 'new topic' }])
    await restored.deleteMessages([restored.conversation.value.messages[0].id])
    expect(cache.size).toBe(0)
  })

  it('does not remove the original turn or resubmit an incomplete retry after local cache loss', async () => {
    const fetch = mockGateway()
    const controller = await studio()
    controller.prompt.value = 'analyze'
    await controller.addImageAttachments([new File(['secret'], 'file.txt')])
    await controller.submitPrompt()
    cache.clear()
    const restored = await studio()
    await restored.retryMessage(restored.conversation.value.messages[1])
    expect(restored.attachmentRejection.value?.reason).toBe('missing')
    expect(restored.conversation.value.messages).toHaveLength(2)
    expect(fetch).toHaveBeenCalledTimes(1)
  })

  it('keeps a new draft separate when regenerating the previous response', async () => {
    const fetch = mockGateway()
    const controller = await studio()
    await controller.addImageAttachments([new File(['first content'], 'first.txt')])
    await controller.submitPrompt()
    await controller.addImageAttachments([new File(['next content'], 'next.txt')])
    controller.prompt.value = 'new draft'
    await controller.retryMessage(controller.conversation.value.messages[1])
    expect(fetch.mock.calls[1][1].body).toBe(fetch.mock.calls[0][1].body)
    expect(controller.prompt.value).toBe('new draft')
    expect(controller.chatDocuments.value[0].name).toBe('next.txt')
    expect(cache.size).toBe(1)
    controller.clearConversation()
    expect(controller.chatDocuments.value).toHaveLength(0)
    expect(cache.size).toBe(0)
  })

  it('keeps a complete file at the text limit and reports excess and unavailable history', async () => {
    const fetch = mockGateway()
    const controller = await studio()
    const text = 'x'.repeat(MAX_CHAT_DOCUMENT_CHARS)
    await controller.addImageAttachments([new File([text], 'max.txt')])
    await controller.addImageAttachments([new File(['!'], 'extra.txt')])
    expect(controller.chatDocuments.value).toHaveLength(1)
    expect(controller.attachmentRejection.value?.reason).toBe('characters')
    await controller.submitPrompt()
    expect(fetch.mock.calls[0][1].body).toContain(text)
    cache.clear()
    controller.prompt.value = 'next'
    await controller.submitPrompt()
    expect(fetch.mock.calls[1][1].body).not.toContain(text)
    expect(controller.attachmentRejection.value).toMatchObject({ name: 'max.txt', reason: 'history' })
  })

  it('honors a disabled upload policy when adding files and when switching models', async () => {
    const controller = await studio({ allow_upload: false })
    const file = new File(['data'], 'example.md')
    await controller.addImageAttachments([file])
    expect(controller.attachmentRejection.value?.reason).toBe('type')
    expect(controller.chatDocuments.value).toHaveLength(0)
    controller.model.value = 'other'
    await controller.addImageAttachments([file])
    expect(controller.canSubmit.value).toBe(true)
    controller.model.value = 'test-model'
    expect(controller.canSubmit.value).toBe(false)
    await controller.submitPrompt()
    expect(controller.chatDocuments.value).toHaveLength(1)
  })

  it('prioritizes the latest complete attachments and drops the reply for a skipped file-only turn', async () => {
    const fetch = mockGateway()
    const controller = await studio()
    for (const name of ['first.txt', 'second.txt', 'third.txt']) {
      await controller.addImageAttachments([new File(['x'.repeat(MAX_CHAT_DOCUMENT_CHARS)], name)])
      await controller.submitPrompt()
    }
    const request = fetch.mock.calls[2][1].body
    expect(request).not.toContain('first.txt')
    expect(request).toContain('second.txt')
    expect(request).toContain('third.txt')
    expect(JSON.parse(request).messages.map((m: { role: string }) => m.role)).toEqual(['user', 'assistant', 'user'])
    expect(controller.attachmentRejection.value).toMatchObject({ name: 'first.txt', reason: 'history' })
  })

  it('shares image limits, keeps valid items and clears removed or abandoned drafts', async () => {
    const controller = await studio({ max_files: { image: 2 } })
    const png = new File(['png'], 'view.png', { type: 'image/png' })
    const txt = new File(['test'], 'sample.txt')
    await controller.addImageAttachments([txt, png, new File(['extra'], 'extra.json')])
    expect(controller.attachmentRejection.value).toMatchObject({ name: 'extra.json', reason: 'count', limit: 2 })
    expect(controller.chatDocuments.value).toHaveLength(1)
    expect(controller.imageAttachments.value).toHaveLength(1)
    controller.removeChatDocument(controller.chatDocuments.value[0].id)
    expect(cache.size).toBe(0)
    await controller.addImageAttachments([txt])
    await controller.selectMode('image')
    expect(controller.chatDocuments.value).toEqual([])
    expect(cache.size).toBe(0)
    await controller.addImageAttachments([txt])
    expect(controller.attachmentRejection.value?.reason).toBe('type')
    expect(controller.imageAttachments.value).toHaveLength(1)
  })

  it('ignores pending reads across conversations, and rejects unsupported and empty files', async () => {
    const controller = await studio()
    const pending = controller.addImageAttachments([new File(['outgoing'], 'old.txt')])
    controller.newConversation()
    await pending
    expect(cache.size).toBe(0)
    expect(controller.chatDocuments.value).toHaveLength(0)
    for (const [file, reason] of [
      [new File(['zip'], 'a.zip'), 'type'],
      [new File(['<svg/>'], 'a.svg', { type: 'image/svg+xml' }), 'type'],
      [new File([], 'b.md'), 'empty'],
      [new File(['no'], 'old.docx'), 'unreadable'],
      [new File([new Uint8Array(1024 * 1024 + 1)], 'test.log'), 'size'],
    ] as const) {
      await controller.addImageAttachments([file])
      expect(controller.attachmentRejection.value).toMatchObject({ name: file.name, reason })
      expect(controller.canSubmit.value).toBe(false)
    }
  })
})
