import { describe, expect, it } from 'vitest'
import { resolveMediaStudioModelLimits, mediaStudioUploadAccept, mediaStudioFileKind } from '../data/datasources/mediaStudioDatasource'
import { addMediaStudioReferenceAttachments, videoDraftIssue, type MediaStudioReferenceAttachment } from '../presentation/composables/useMediaStudioAttachments'
import { conversationForPersistence } from '../presentation/composables/mediaStudioConversation'

const provider = {
  reference_urls_only: true, min_images: 0, no_video_reference: false, min_duration: 4, max_duration: 45,
  resolution: '', max_images: 50, max_videos: 10, max_audios: 10, max_prompt_chars: 15000, max_total_files: 70,
}

function link(index: number): MediaStudioReferenceAttachment {
  return {
    id: String(index), name: 'cdn.example', kind: 'image', mimeType: 'text/uri-list', previewUrl: '',
    size: 0, url: 'https://cdn.example/' + index + '.png', status: 'ready', error: '',
  }
}

describe('video reference policy', () => {
  it('takes the intersection of category flags, admin overrides and provider limits, including zero', () => {
    const limits = resolveMediaStudioModelLimits({
      video_provider: provider, max_files: { image: 2, video: 0 }, min_files: { image: 1 },
      max_total_files: 2, max_prompt_chars: 16000, duration: { min: 1, max: 40 },
    })
    expect(limits.maxFiles).toMatchObject({ image: 2, video: 0, audio: 10 })
    expect(limits.duration).toEqual({ min: 4, max: 40 })
    expect(limits.maxPromptChars).toBe(15000)
    expect(limits.fileTypes).toEqual(['image', 'audio'])
    expect(videoDraftIssue(limits, [])).toBe('minimum')
    expect(videoDraftIssue(limits, [link(1)])).toBe('')
    expect(videoDraftIssue(limits, [link(1), link(2), { ...link(3), kind: 'audio', url: 'https://cdn.example/a.mp3' }])).toBe('incompatible')
    expect(resolveMediaStudioModelLimits({ video_provider: provider, file_types: [] }).fileTypes).toEqual([])
    expect(resolveMediaStudioModelLimits({ video_provider: provider, allow_upload: false }).maxTotalFiles).toBe(0)
    expect(resolveMediaStudioModelLimits({ video_provider: provider, duration: { min: 1, max: 3 } }).invalidDuration).toBe(true)
  })

  it('reports impossible requirements before asking the user for any other input', () => {
    const unavailable = resolveMediaStudioModelLimits({
      min_files: { image: 1, video: 1 }, video_provider: { ...provider, no_video_reference: true },
    })
    expect(videoDraftIssue(unavailable, [])).toBe('conflict')
    expect(videoDraftIssue(unavailable, [link(1)])).toBe('conflict')
    const capped = resolveMediaStudioModelLimits({
      min_files: { video: 1 }, video_provider: { ...provider, min_images: 2 }, max_total_files: 2,
    })
    expect(videoDraftIssue(capped, [])).toBe('conflict')
    const visual = resolveMediaStudioModelLimits({
      min_files: { audio: 1 }, video_provider: { ...provider, audio_requires_visual: true }, file_types: ['audio'],
    })
    expect(videoDraftIssue(visual, [])).toBe('conflict')
    expect(videoDraftIssue(resolveMediaStudioModelLimits({
      min_files: { image: 1 }, video_provider: provider, reference_source: 'inline',
    }), [])).toBe('conflict')
    expect(videoDraftIssue(resolveMediaStudioModelLimits({ video_provider: provider, allow_upload: false }), [])).toBe('')
  })

  it('keeps all references and 45 seconds across history, and blocks incompatible drafts on model change', () => {
    const limits = resolveMediaStudioModelLimits({ video_provider: provider })
    const refs = Array.from({ length: 50 }, (_, i) => link(i))
    expect(videoDraftIssue(limits, refs)).toBe('')
    expect(videoDraftIssue(limits, [...refs, link(51)])).toBe('incompatible')
    const restricted = resolveMediaStudioModelLimits({ video_provider: provider, mime_types: { image: ['image/jpeg'] } })
    expect(videoDraftIssue(restricted, refs)).toBe('incompatible')
    expect(videoDraftIssue(restricted, [{ ...link(1), url: 'https://cdn.example/signed?sig=x' }])).toBe('')
    const saved = conversationForPersistence({ id: 'history', updatedAt: 1, messages: [{
      id: 'user', role: 'user', prompt: 'sky', mode: 'video', duration: 45, createdAt: 1,
      inputReferences: refs.map(item => ({ ...item, src: '', kind: 'image' as const })),
    }] })
    expect(saved?.messages[0].inputReferences).toHaveLength(50)
    expect(saved?.messages[0].duration).toBe(45)
  })

  it('checks inline formats, actual sizes and total limits again after switching models', async () => {
    const limits = resolveMediaStudioModelLimits({
      allow_upload: true, file_types: ['image', 'audio'], mime_types: { image: ['image/png'], audio: ['audio/mpeg'] },
      max_files: { image: 12 }, max_total_files: 12, max_total_file_size_mb: 1,
    })
    expect(mediaStudioUploadAccept(limits)).toBe('image/png,audio/mpeg,audio/mp3')
    const files = Array.from({ length: 11 }, (_, i) => new File(['png'], i + '.png', { type: 'image/png' }))
    files.push(new File(['jpeg'], 'img.jpeg', { type: 'image/jpeg' }))
    files.push(new File([new Uint8Array(1024 * 1024)], 'big.png', { type: 'image/png' }))
    const result = await addMediaStudioReferenceAttachments([], files, {
      ...limits, enabled: limits.fileTypes, mimeTypes: { ...limits.mimeTypes, chat: undefined },
    }, mediaStudioFileKind)
    expect(result.attachments).toHaveLength(11)
    expect(result.rejected.map(item => item.reason)).toEqual(['type', 'total'])
    const ready = result.attachments.map(item => ({ ...item, status: 'ready' as const, url: 'data:image/png;base64,iVBORw0KGgo=' }))
    expect(videoDraftIssue(limits, ready)).toBe('')
    expect(videoDraftIssue({ ...limits, allowUpload: false }, ready)).toBe('incompatible')
    expect(videoDraftIssue({ ...limits, referenceURLsOnly: true }, ready)).toBe('incompatible')
    expect(videoDraftIssue({ ...limits, maxTotalFiles: 10 }, ready)).toBe('incompatible')
  })
})
