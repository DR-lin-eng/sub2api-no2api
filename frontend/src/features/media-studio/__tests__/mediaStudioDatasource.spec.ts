import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  VideoPreviewUnavailable,
  getVideoGenerationContent,
  getVideoGenerationTask,
  normalizeMediaStudioVideoTask,
  submitImageGeneration,
  submitImageEdit,
  submitVideoGeneration,
} from '@/features/media-studio/data/datasources/mediaStudioDatasource'
import {
	isMediaStudioImageModel,
	isMediaStudioVideoModel,
} from '@/features/custom-model-config/domain/services/modelCapabilityService'

function jsonResponse(body: unknown, init: ResponseInit = {}) {
  return new Response(JSON.stringify(body), {
    status: init.status ?? 200,
    headers: { 'Content-Type': 'application/json', ...(init.headers || {}) },
  })
}

describe('media studio datasource', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('forwards 2.6 GIF frames and SVG author options in JSON and multipart', async () => {
    const fetchMock = vi.fn().mockImplementation(async () => jsonResponse({ data: [{ b64_json: 'AAAA' }] }))
    vi.stubGlobal('fetch', fetchMock)
    const gif = { model: 'gpt-image-2.6-flare', prompt: 'animate', output_format: 'gif' as const, frame_count: 4, frame_duration_ms: 120 }
    const task = await submitImageGeneration('fixture', gif, 'gif-26')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toMatchObject(gif)
    expect(task.result?.output_format).toBe('gif')
    await submitImageEdit('fixture', [new File(['image'], 'input.png', { type: 'image/png' })], gif, 'gif-edit')
    const form = fetchMock.mock.calls[1][1].body as FormData
    expect(form.get('output_format')).toBe('gif')
    expect(form.get('frame_count')).toBe('4')
    expect(form.get('frame_duration_ms')).toBe('120')
    const svg = { model: gif.model, prompt: 'logo', output_format: 'svg' as const, svg: { model: 'gpt-6-astra', reasoning: { effort: 'high' } } }
    await submitImageGeneration('fixture', svg, 'svg-26')
    expect(JSON.parse(fetchMock.mock.calls[2][1].body)).toMatchObject(svg)
  })

  it('forwards GPT Image 2.6 complexity in JSON and multipart requests', async () => {
    const fetchMock = vi.fn().mockImplementation(async () => jsonResponse({ data: [{ b64_json: 'AAAA' }] }))
    vi.stubGlobal('fetch', fetchMock)
    const payload = { model: 'gpt-image-2.6-flare', prompt: 'map', quality: 'xhigh', complexity: 'medium' as const }
    await submitImageGeneration('fixture', payload, 'generate-26')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toMatchObject(payload)
    await submitImageEdit('fixture', [new File(['image'], 'map.png', { type: 'image/png' })], payload, 'edit-26')
    const form = fetchMock.mock.calls[1][1].body as FormData
    expect(form.get('complexity')).toBe('medium')
    expect(form.get('quality')).toBe('xhigh')
  })

  it('uses the synchronous image endpoint without persisting output', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({
      created: 11,
      data: [{ url: 'https://cdn.example/sync.png' }],
    }))
    vi.stubGlobal('fetch', fetchMock)

    const task = await submitImageGeneration('sk-demo', {
      model: 'gpt-image-2', prompt: 'cat', response_format: 'b64_json',
    }, 'idem-sync')

    expect(String(fetchMock.mock.calls[0][0])).toMatch(/\/v1\/images\/generations$/)
    expect(fetchMock.mock.calls[0][1].headers.Authorization).toBe('Bearer sk-demo')
    expect(task.status).toBe('completed')
  })

  it('submits and polls normalized video tasks with bounded request ids', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(jsonResponse({ request_id: 'video-task_1', status: 'queued' }))
      .mockResolvedValueOnce(jsonResponse({ id: 'video-task_1', status: 'succeeded', video_url: 'https://untrusted.example/video.mp4' }))
    vi.stubGlobal('fetch', fetchMock)

    const submitted = await submitVideoGeneration('sk-demo', {
      model: 'grok-imagine-video', prompt: 'waves', resolution: '720p', duration: 6, aspect_ratio: '16:9',
    }, 'video-idem')
    const completed = await getVideoGenerationTask('sk-demo', submitted.id)

    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toMatchObject({ aspect_ratio: '16:9' })
    expect(submitted).toMatchObject({ id: 'video-task_1', status: 'processing' })
    expect(completed).toMatchObject({ id: 'video-task_1', status: 'completed' })
    expect(completed.progress).toBeUndefined()
    expect(String(fetchMock.mock.calls[0][0])).toMatch(/\/v1\/videos\/generations$/)
    expect(fetchMock.mock.calls[0][1].headers['Idempotency-Key']).toBe('video-idem')
    expect(String(fetchMock.mock.calls[1][0])).toMatch(/\/v1\/videos\/video-task_1$/)
    expect(() => normalizeMediaStudioVideoTask({ request_id: '../escape' })).toThrow(/invalid request id/)
  })

  it('rejects a late JSON error after HTTP 200 keepalive without creating a polling task', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ error: { type: 'upstream_error', message: 'Upstream request failed' } }))
    vi.stubGlobal('fetch', fetchMock)
    await expect(submitVideoGeneration('fixture', { model: 'seedance-2.0-15s', prompt: 'mountain' }, 'one-video'))
      .rejects.toThrow('Upstream request failed')
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(() => normalizeMediaStudioVideoTask({ status: 'queued' })).toThrow('invalid request id')
  })

  it('keeps polling when the status payload omits the task id', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(jsonResponse({ request_id: 'video-task_1', status: 'queued' }))
      .mockResolvedValueOnce(jsonResponse({
        model: 'grok-imagine-video',
        status: 'done',
        progress: 100,
        video: { url: '/v1/videos/video-task_1/content' },
      }))
    vi.stubGlobal('fetch', fetchMock)

    const submitted = await submitVideoGeneration('sk-demo', {
      model: 'grok-imagine-video', prompt: 'dog', resolution: '480p', duration: 1, aspect_ratio: '9:16',
    }, 'video-idem')
    const completed = await getVideoGenerationTask('sk-demo', submitted.id)

    expect(completed).toMatchObject({ id: 'video-task_1', status: 'completed', progress: 100 })
  })

  it('fetches protected video content and rejects active content types', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(new Blob(['video'], { type: 'video/mp4' }), {
        headers: { 'Content-Type': 'video/mp4', 'Content-Length': '5' },
      }))
      .mockResolvedValueOnce(new Response('<script>alert(1)</script>', {
        headers: { 'Content-Type': 'text/html' },
      }))
    vi.stubGlobal('fetch', fetchMock)

    const blob = await getVideoGenerationContent('sk-demo', 'video-task_1')
    expect(blob.type).toBe('video/mp4')
    expect(fetchMock.mock.calls[0][1].headers.Authorization).toBe('Bearer sk-demo')
    expect(String(fetchMock.mock.calls[0][0])).toMatch(/\/v1\/videos\/video-task_1\/content$/)

    await expect(getVideoGenerationContent('sk-demo', 'video-task_1')).rejects.toThrow(/unsafe content type/)
  })

  it('requests a settled Ark URL from the gateway then reads the CDN without session headers', async () => {
    const id = 's2m1.ark.a12b3456789cdef0.cgt-123'
    const url = 'https://cdn.example/result.mp4?signature=local'
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(jsonResponse({ url }))
      .mockResolvedValueOnce(new Response('video', { headers: { 'Content-Type': 'video/mp4' } }))
    vi.stubGlobal('fetch', fetchMock)
    const blob = await getVideoGenerationContent('sk-demo', id)
    expect(blob.type).toBe('video/mp4')
    expect(String(fetchMock.mock.calls[0][0])).toMatch(/\/content\?response_format=url$/)
    expect(fetchMock.mock.calls[0][1]).toMatchObject({
      credentials: 'include', redirect: 'error', headers: { Authorization: 'Bearer sk-demo', 'X-Media-Studio-Session': '1' },
    })
    expect(fetchMock.mock.calls[1]).toEqual([url, {
      credentials: 'omit', referrerPolicy: 'no-referrer', cache: 'no-store', redirect: 'error',
    }])
  })

  it('offers the original HTTPS file only for unavailable previews, never unsafe responses', async () => {
    const id = 's2m1.ark.a12b3456789cdef0.cgt-123'
    const url = 'https://cdn.example/result.mp4?signature=local'
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(jsonResponse({ url }))
      .mockRejectedValueOnce(new TypeError('Failed to fetch'))
      .mockResolvedValueOnce(jsonResponse({ url }))
      .mockResolvedValueOnce(new Response('html', { headers: { 'Content-Type': 'text/html' } }))
    vi.stubGlobal('fetch', fetchMock)
    const error = await getVideoGenerationContent('sk-demo', id).catch(error => error)
    expect(error).toBeInstanceOf(VideoPreviewUnavailable)
    expect(error.downloadURL).toBe(url)
    expect(error.message).not.toContain(url)
    await expect(getVideoGenerationContent('sk-demo', id)).rejects.toThrow(/unsafe content type/)
    for (const invalid of ['http://cdn.example/path', 'https://user@cdn.example/file', 'https://cdn.example/file#part', 'data:text/html,x']) {
      fetchMock.mockResolvedValueOnce(jsonResponse({ url: invalid }))
      await expect(getVideoGenerationContent('sk-demo', id)).rejects.toThrow(/invalid signed video URL/)
    }
    expect(fetchMock).toHaveBeenCalledTimes(8)
  })

  it('cancels unknown-length video streams as soon as they exceed the preview limit', async () => {
    const cancel = vi.fn().mockResolvedValue(undefined)
    const releaseLock = vi.fn()
    const read = vi.fn().mockResolvedValue({
      done: false,
      value: { byteLength: Number.MAX_SAFE_INTEGER },
    })
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      headers: new Headers({ 'Content-Type': 'video/mp4' }),
      body: { getReader: () => ({ read, cancel, releaseLock }) },
    } as unknown as Response)
    vi.stubGlobal('fetch', fetchMock)

    await expect(getVideoGenerationContent('sk-demo', 'video-task_1')).rejects.toThrow(/too large/)
    expect(read).toHaveBeenCalledTimes(1)
    expect(cancel).toHaveBeenCalled()
    expect(releaseLock).toHaveBeenCalled()
  })

  it('separates image and video model capabilities', () => {
    expect(isMediaStudioImageModel('gpt-image-2')).toBe(true)
    expect(isMediaStudioImageModel('grok-imagine-image')).toBe(true)
    expect(isMediaStudioImageModel('seedream')).toBe(true)
    expect(isMediaStudioVideoModel('grok-imagine-video-1.5')).toBe(true)
    expect(isMediaStudioVideoModel('seedance')).toBe(true)
    expect(isMediaStudioVideoModel('dreamina-seedance-2-0')).toBe(true)
    expect(isMediaStudioVideoModel('gpt-image-2')).toBe(false)
  })
})
