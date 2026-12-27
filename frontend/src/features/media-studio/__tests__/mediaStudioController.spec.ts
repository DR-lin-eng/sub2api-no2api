import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import { formatMediaStudioCost } from '../presentation/utils/mediaStudioFormatters'
import { VideoPreviewUnavailable } from '../data/datasources/mediaStudioDatasource'
import { useMediaStudioController as createMediaStudioController, type MediaStudioControllerOptions } from '@/features/media-studio/presentation/composables/useMediaStudioController'
import type {
  MediaStudioConfig,
  MediaStudioSession,
} from '@/features/media-studio/data/datasources/mediaStudioDatasource'

const useMediaStudioController = (options: MediaStudioControllerOptions = {}) => createMediaStudioController({ ownerID: 1, ...options })

// 预估消耗只能由后端计价接口给出，测试里替换掉默认实现，避免防抖预估计时器发起真实请求。
const { estimateMediaStudioCostMock } = vi.hoisted(() => ({
  estimateMediaStudioCostMock: vi.fn(),
}))

vi.mock('@/features/media-studio/data/datasources/mediaStudioDatasource', async (importOriginal) => {
  const actual = await importOriginal<
    typeof import('@/features/media-studio/data/datasources/mediaStudioDatasource')
  >()
  return { ...actual, estimateMediaStudioCost: estimateMediaStudioCostMock }
})

const config: MediaStudioConfig = {
  groups: [
    { group_id: 1, group_name: 'Media', platform: 'openai', media_type: 'image', models: ['gpt-image-2'] },
    { group_id: 2, group_name: 'Video', platform: 'openai', media_type: 'video', models: ['grok-imagine-video'] },
  ],
}

function session(apiKey = 'sk-demo'): MediaStudioSession {
  return { api_key: apiKey, group_id: 1, media_type: 'image' }
}

async function settle() {
  await new Promise(resolve => setTimeout(resolve, 0))
  await nextTick()
}

describe('media studio controller', () => {
  beforeEach(() => {
    estimateMediaStudioCostMock.mockClear()
    estimateMediaStudioCostMock.mockResolvedValue({
      amount: 0.12,
      currency: 'USD',
      billing_mode: 'image',
      model: 'gpt-image-2',
    })
  })

  afterEach(() => {
    localStorage.clear()
    vi.restoreAllMocks()
  })

  it.each(['gif', 'svg'] as const)('submits and restores 2.6 %s files and format parameters', async (format) => {
    const model = 'gpt-image-2.6-flare'
    const submitImage = vi.fn().mockResolvedValue({
      id: 'format-26', task_id: 'format-26', status: 'completed',
      result: { output_format: format, data: [{ url: `https://cdn.example/format.${format}` }] }, created_at: 1, expires_at: 2,
    })
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue({ groups: [{ ...config.groups[0], openai_images_protocol: 'legacy', models: [model] }] }),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: model }] }), submitImage,
    })
    await controller.loadMediaGroups()
    controller.imageResolution.value = '2K'
    controller.imageAspectRatio.value = '16:9'
    controller.imageOutput.value = format === 'gif'
      ? { output_format: 'gif', frame_count: 4, frame_duration_ms: 150 }
      : { output_format: 'svg', svg: { model: 'gpt-6-astra', reasoning: { effort: 'high' } } }
    controller.prompt.value = 'a moving geometric logo'
    await controller.submitPrompt()
    expect(submitImage.mock.calls[0]?.[1]).toMatchObject({ model, n: 1, ...controller.imageOutput.value })
    expect(submitImage.mock.calls[0]?.[1].size).toBe('2048x1152')
    const completed = controller.conversation.value.messages.at(-1)!
    expect(completed).toMatchObject({ status: 'completed', imageOutput: controller.imageOutput.value })
    expect(completed.size).toBe('2048x1152')
    expect(completed.imageResolution).toBe('2K')
    expect(completed.imageAspectRatio).toBe('16:9')
    if (format === 'svg') {
      await controller.editGeneratedImage(completed.images![0])
      expect(controller.imageAttachments.value).toHaveLength(0)
    }
    controller.imageOutput.value = {}
    await controller.retryMessage(completed)
    expect(submitImage.mock.calls.at(-1)?.[1]).toMatchObject({ output_format: format })
    const restored = useMediaStudioController({ storage: localStorage })
    expect(restored.imageOutput.value).toMatchObject({ output_format: format })
  })

  it('loads image models and submits a completed image result', async () => {
    const submitImage = vi.fn().mockResolvedValue({
      id: 'image-1', task_id: 'image-1', object: 'image.generation.task', status: 'completed',
      result: { data: [{ url: 'https://cdn.example/image.png' }] }, created_at: 1, expires_at: 2,
    })
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'gpt-image-2' }] }),
      submitImage,
      pollDelayMs: 0,
    })

    await controller.loadMediaGroups()
    controller.prompt.value = 'a quiet cat'
    await controller.submitPrompt()

    expect(controller.modelOptions.value.map(option => option.id)).toEqual(['gpt-image-2'])
    expect(controller.modelOptions.value[0].fields).toEqual([])
    expect(controller.imageQualityOptions.value.map(option => option.value)).toEqual(['auto', 'low', 'medium', 'high'])
    expect(submitImage).toHaveBeenCalledWith('sk-demo', expect.objectContaining({
      model: 'gpt-image-2', prompt: 'a quiet cat',
    }), expect.stringMatching(/^media_idem_/))
    expect(submitImage.mock.calls[0][1]).not.toHaveProperty('response_format')
    expect(submitImage.mock.calls[0][1]).toHaveProperty('quality', 'auto')
    expect(controller.conversation.value.messages.at(-1)).toMatchObject({
      mode: 'image', status: 'completed', images: [{ src: 'https://cdn.example/image.png' }],
    })

    await nextTick()
    const restoredController = useMediaStudioController({ storage: localStorage })
    expect(restoredController.conversation.value.messages.at(-1)).toMatchObject({
      mode: 'image',
      status: 'completed',
      images: [{ src: 'https://cdn.example/image.png', url: 'https://cdn.example/image.png' }],
    })
  })

  it.each(['gpt-image-2.6-flare', 'gpt-image-2.6-sunburst'])('submits %s quality and complexity and restores retry parameters', async (model) => {
    const submitImage = vi.fn().mockResolvedValue({
      id: 'image-26', task_id: 'image-26', object: 'image.generation.task', status: 'completed',
      result: { data: [{ url: 'https://cdn.example/image.png' }] }, created_at: 1, expires_at: 2,
    })
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue({ groups: [{ ...config.groups[0], models: [model] }] }),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: model }] }),
      submitImage,
    })
    await controller.loadMediaGroups()
    expect(controller.imageQualityOptions.value.map(option => option.value)).toContain('max')
    expect(controller.imageComplexityOptions.value).toEqual(['low', 'medium', 'high'])
    controller.prompt.value = 'a map'
    controller.quality.value = 'max'
    controller.complexity.value = 'low'
    await controller.submitPrompt()
    expect(submitImage).toHaveBeenCalledWith('sk-demo', expect.objectContaining({ model, quality: 'max', complexity: 'low' }), expect.any(String))
    const completed = controller.conversation.value.messages.at(-1)!
    expect(completed).toMatchObject({ quality: 'max', complexity: 'low', status: 'completed' })
    controller.complexity.value = 'high'
    await controller.retryMessage(completed)
    expect(submitImage.mock.calls.at(-1)?.[1]).toMatchObject({ quality: 'max', complexity: 'low' })
    controller.model.value = 'gpt-image-2'
    await nextTick()
    expect(controller.quality.value).toBe('auto')
    expect(controller.imageComplexityOptions.value).toEqual([])
  })

  it('submits the App image protocol without native model controls', async () => {
    const submitImage = vi.fn().mockResolvedValue({
      id: 'app-image', status: 'completed', result: { data: [{ url: 'https://cdn.example/app.png' }] },
    });
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue({ ...config, openai_images_protocol: 'chatgpt_app' }),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'gpt-image-2' }] }),
      submitImage,
    });
    await controller.loadMediaGroups();
    expect(controller.chatgptAppImages.value).toBe(true);
    expect(controller.hiddenParameterControls.value).toEqual(expect.arrayContaining(['image.size', 'image.quality', 'image.complexity']));
    controller.prompt.value = 'App image';
    await controller.submitPrompt();
    const payload = submitImage.mock.calls[0]?.[1];
    expect(payload).toMatchObject({ model: 'gpt-image-2', prompt: 'App image' });
    expect(payload).not.toHaveProperty('size');
    expect(payload).not.toHaveProperty('quality');
    expect(payload).not.toHaveProperty('complexity');
  });

  it('retains native controls for an API-key-only group under the App default', async () => {
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue({ ...config, openai_images_protocol: 'chatgpt_app', groups: [{ ...config.groups[0], openai_images_protocol: 'legacy' }] }),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'gpt-image-2' }] }),
    });
    await controller.loadMediaGroups();
    expect(controller.chatgptAppImages.value).toBe(false);
    expect(controller.imageQualityOptions.value.map(option => option.value)).toContain('high');
    expect(controller.hiddenParameterControls.value).not.toContain('image.size');
  });

  it('submits reference images through the image edits endpoint', async () => {
    const submitImage = vi.fn().mockResolvedValue({
      id: 'generation-1', task_id: 'generation-1', object: 'image.generation.task', status: 'completed',
      result: { data: [{ url: 'https://cdn.example/generated.png' }] }, created_at: 1, expires_at: 2,
    })
    const submitImageEdit = vi.fn().mockResolvedValue({
      id: 'edit-1', task_id: 'edit-1', object: 'image.generation.task', status: 'completed',
      result: { data: [{ url: 'https://cdn.example/edited.png' }] }, created_at: 1, expires_at: 2,
    })
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'gpt-image-2' }] }),
      submitImage,
      submitImageEdit,
    })

    await controller.loadMediaGroups()
    controller.updateImageAttachments([{
      id: 'reference-1',
      file: new File(['reference'], 'reference.png', { type: 'image/png' }),
      name: 'reference.png',
      mimeType: 'image/png',
      size: 9,
      previewUrl: 'blob:reference-1',
    }])
    controller.prompt.value = 'edit the reference image'
    await controller.submitPrompt()

    expect(submitImageEdit).toHaveBeenCalledWith(
      'sk-demo',
      [expect.any(File)],
      expect.objectContaining({
        model: 'gpt-image-2',
        prompt: 'edit the reference image',
        n: 1,
      }),
      expect.stringMatching(/^media_idem_/),
    )
    expect(submitImage).not.toHaveBeenCalled()
  })

  it('retries a failed image edit with its original reference image', async () => {
    const submitImage = vi.fn()
    const submitImageEdit = vi.fn()
      .mockRejectedValueOnce(new Error('temporary edit failure'))
      .mockResolvedValueOnce({
        id: 'edit-retry-1', task_id: 'edit-retry-1', object: 'image.generation.task', status: 'completed',
        result: { data: [{ url: 'https://cdn.example/retry.png' }] }, created_at: 1, expires_at: 2,
      })
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'gpt-image-2' }] }),
      submitImage,
      submitImageEdit,
    })

    await controller.loadMediaGroups()
    const file = new File(['reference'], 'reference.png', { type: 'image/png' })
    controller.updateImageAttachments([{
      id: 'reference-1',
      file,
      name: 'reference.png',
      mimeType: 'image/png',
      size: 9,
      previewUrl: 'blob:reference-1',
    }])
    controller.prompt.value = 'retry this edit'
    await controller.submitPrompt()

    const failedMessage = controller.conversation.value.messages.at(-1)
    expect(failedMessage).toMatchObject({ mode: 'image', status: 'failed' })

    await controller.retryMessage(failedMessage!)

    expect(submitImageEdit).toHaveBeenCalledTimes(2)
    expect(submitImageEdit.mock.calls[1][1]).toEqual([file])
    expect(submitImage).not.toHaveBeenCalled()
    expect(controller.conversation.value.messages.at(-1)).toMatchObject({
      mode: 'image', status: 'completed', images: [{ src: 'https://cdn.example/retry.png' }],
    })
  })

  it('renders each requested image as its independent task completes', async () => {
    let releaseSecond: ((value: unknown) => void) | undefined
    let releaseThird: ((value: unknown) => void) | undefined
    const second = new Promise(resolve => { releaseSecond = resolve })
    const third = new Promise(resolve => { releaseThird = resolve })
    const submitImage = vi.fn()
      .mockResolvedValueOnce({
        id: 'image-1', task_id: 'image-1', object: 'image.generation.task', status: 'completed',
        result: { data: [{ url: 'https://cdn.example/image-1.png' }] }, created_at: 1, expires_at: 2,
      })
      .mockReturnValueOnce(second)
      .mockReturnValueOnce(third)
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'gpt-image-2' }] }),
      submitImage,
    })

    await controller.loadMediaGroups()
    controller.count.value = 3
    controller.prompt.value = 'three independent images'
    const submission = controller.submitPrompt()
    await settle()

    expect(submitImage).toHaveBeenCalledTimes(3)
    expect(submitImage.mock.calls.every(call => call[1].n === 1)).toBe(true)
    expect(controller.conversation.value.messages.at(-1)?.images).toHaveLength(1)
    expect(controller.conversation.value.messages.at(-1)?.status).toBe('processing')

    releaseSecond?.({
      id: 'image-2', task_id: 'image-2', object: 'image.generation.task', status: 'completed',
      result: { data: [{ url: 'https://cdn.example/image-2.png' }] }, created_at: 1, expires_at: 2,
    })
    releaseThird?.({
      id: 'image-3', task_id: 'image-3', object: 'image.generation.task', status: 'completed',
      result: { data: [{ url: 'https://cdn.example/image-3.png' }] }, created_at: 1, expires_at: 2,
    })
    await submission

    expect(controller.conversation.value.messages.at(-1)?.images).toHaveLength(3)
    expect(controller.conversation.value.messages.at(-1)?.status).toBe('completed')

    await nextTick()
    const restoredController = useMediaStudioController({ storage: localStorage })
    expect(restoredController.conversation.value.messages.at(-1)?.images).toHaveLength(3)
  })

  it('uses Seedance limits and the backend reservation currency, including 4K and 30 seconds', async () => {
    const model = 'video-alias'
    const submitVideo = vi.fn().mockResolvedValue({ id: 'ark-task', status: 'processing', raw: {} })
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue({ groups: [{ group_id: 2, group_name: 'Ark', platform: 'multimodal', media_type: 'video', models: [model] }] }),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ data: [{ id: model, video_resolutions: ['720p', '1080p', '4k'], max_video_seconds: 30 }] }),
      submitVideo,
      getVideoTask: vi.fn().mockResolvedValue({ id: 'ark-task', status: 'completed', currency: 'CNY', cost: 0.75, raw: {} }),
      getVideoContent: vi.fn().mockResolvedValue(new Blob(['video'], { type: 'video/mp4' })),
      createObjectURL: vi.fn().mockReturnValue('blob:video-preview'),
      pollDelayMs: 0,
    })
    await controller.loadMediaGroups()
    await controller.selectMode('video')
    await settle()
    expect(controller.activeModelLimits.value.duration).toEqual({ min: 4, max: 30 })
    expect(controller.activeModelLimits.value.fileTypes).toEqual(['image', 'audio'])
    controller.resolution.value = '480p'
    await nextTick()
    expect(controller.resolution.value).toBe('720p')
    controller.duration.value = 30
    controller.resolution.value = '4k'
    await nextTick()
    estimateMediaStudioCostMock.mockResolvedValueOnce({ amount: 9.5, currency: 'CNY', billing_mode: 'token', model })
    await controller.refreshCostEstimate()
    expect(estimateMediaStudioCostMock).toHaveBeenLastCalledWith({ media_type: 'video', model, group_id: 2, resolution: '4k', duration: 30 })
    expect(formatMediaStudioCost(controller.estimatedCost.value!, controller.estimatedCurrency.value)).toBe('¥9.5')
    controller.prompt.value = 'clouds'
    await controller.submitPrompt()
    await settle()
    expect(submitVideo.mock.calls[0][1]).toMatchObject({ model, resolution: '4k', duration: 30 })
    expect(controller.conversation.value.messages.at(-1)).toMatchObject({ currency: 'CNY', cost: 0.75, status: 'completed' })
  })

  it('resumes Seedance status and content independently without repeating a paid generation', async () => {
    const id = 's2m1.ark.a12b3456789cdef0.cgt-123'
    const model = 'doubao-seedance-2-6-261215'
    const url = 'https://cdn.example/result.mp4?signature=local'
    const submitVideo = vi.fn().mockResolvedValue({ id, status: 'processing', currency: 'CNY', cost: 12, raw: {} })
    const getVideoTask = vi.fn()
      .mockRejectedValueOnce(new TypeError('Failed to fetch'))
      .mockResolvedValue({ id, status: 'completed', currency: 'CNY', cost: 0.75, raw: {} })
    const getVideoContent = vi.fn()
      .mockRejectedValueOnce(new VideoPreviewUnavailable(url))
      .mockResolvedValue(new Blob(['video'], { type: 'video/mp4' }))
    const options = {
      storage: localStorage, getConfig: vi.fn().mockResolvedValue({
        groups: [{ group_id: 2, group_name: 'Ark', platform: 'multimodal', media_type: 'video', models: [model] }],
      }),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ data: [{ id: model, video_resolutions: ['720p'], max_video_seconds: 30 }] }),
      submitVideo, getVideoTask, getVideoContent,
      createObjectURL: vi.fn().mockReturnValue('blob:video-preview'), pollDelayMs: 0,
    }
    const controller = useMediaStudioController(options)
    await controller.loadMediaGroups()
    await controller.selectMode('video')
    await settle()
    controller.prompt.value = 'waves'
    await controller.submitPrompt()
    await settle()
    const interrupted = controller.conversation.value.messages.at(-1)!
    expect(interrupted).toMatchObject({ status: 'failed', videoPollInterrupted: true, taskId: id })
    await controller.retryMessage(interrupted)
    const settled = controller.conversation.value.messages.at(-1)!
    expect(settled).toMatchObject({ status: 'completed', cost: 0.75, currency: 'CNY', videoDownloadURL: url })
    expect(JSON.stringify(localStorage)).not.toContain('signature=local')
    const restored = useMediaStudioController(options)
    await restored.loadMediaGroups()
    await settle()
    const previous = restored.conversation.value.messages.at(-1)!
    expect(previous.videoDownloadURL).toBeUndefined()
    expect(previous).toMatchObject({ status: 'completed', cost: 0.75, currency: 'CNY', taskId: id })
    await restored.retryMessage(previous)
    expect(restored.conversation.value.messages.at(-1)?.video?.src).toBe('blob:video-preview')
    expect(restored.conversation.value.messages.at(-1)?.completedAt).toBe(previous.completedAt)
    expect(submitVideo).toHaveBeenCalledOnce()
    expect(getVideoTask).toHaveBeenCalledTimes(2)
    expect(getVideoContent).toHaveBeenCalledTimes(2)
    expect(getVideoContent).toHaveBeenLastCalledWith('sk-demo', id)
  })

  it('runs video submit, polling, authenticated content loading, and URL cleanup', async () => {
    const createObjectURL = vi.fn().mockReturnValue('blob:video-preview')
    const revokeObjectURL = vi.fn()
    const getVideoContent = vi.fn().mockResolvedValue(new Blob(['video'], { type: 'video/mp4' }))
    const createSession = vi.fn().mockResolvedValue(session())
    const submitVideo = vi.fn().mockResolvedValue({ id: 'video-1', status: 'processing', raw: {} })
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue(config),
      createSession,
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'grok-imagine-video' }] }),
      submitVideo,
      getVideoTask: vi.fn().mockResolvedValue({ id: 'video-1', status: 'completed', raw: {} }),
      getVideoContent,
      createObjectURL,
      revokeObjectURL,
      pollDelayMs: 0,
    })

    await controller.loadMediaGroups()
    controller.selectMode('video')
    await settle()
    controller.resolution.value = '1080p'
    controller.videoAspectRatio.value = '9:16'
    controller.duration.value = 15
    controller.prompt.value = 'slow camera move'
    await controller.submitPrompt()
    await settle()

    expect(controller.modelOptions.value.map(option => option.id)).toEqual(['grok-imagine-video'])
    expect(createSession).toHaveBeenLastCalledWith('video', 2)
    expect(submitVideo).toHaveBeenCalledWith('sk-demo', expect.objectContaining({ aspect_ratio: '9:16' }), expect.any(String), expect.any(AbortSignal))
    expect(getVideoContent).toHaveBeenCalledWith('sk-demo', 'video-1')
    expect(controller.conversation.value.messages.at(-1)).toMatchObject({
      mode: 'video', status: 'completed', resolution: '1080p', aspectRatio: '9:16', duration: 15,
      video: { src: 'blob:video-preview', mimeType: 'video/mp4' },
    })

    controller.clearConversation()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:video-preview')
  })

  it('renders video reference attachments on the sent message and submits them', async () => {
    const submitVideo = vi.fn().mockResolvedValue({ id: 'video-1', status: 'processing', raw: {} })
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'grok-imagine-video' }] }),
      submitVideo,
      getVideoTask: vi.fn().mockResolvedValue({ id: 'video-1', status: 'completed', raw: {} }),
      getVideoContent: vi.fn().mockResolvedValue(new Blob(['video'], { type: 'video/mp4' })),
      createObjectURL: vi.fn().mockReturnValue('blob:video-preview'),
      revokeObjectURL: vi.fn(),
      pollDelayMs: 0,
    })

    await controller.loadMediaGroups()
    controller.selectMode('video')
    await settle()
    controller.updateReferenceAttachments([
      {
        id: 'reference-image',
        file: new File(['image'], 'reference.png', { type: 'image/png' }),
        name: 'reference.png',
        kind: 'image',
        mimeType: 'image/png',
        size: 5,
        previewUrl: 'blob:reference-image',
        url: 'https://cdn.example/reference.png',
        status: 'ready',
        error: '',
      },
      {
        id: 'reference-video',
        file: new File(['video'], 'reference.mp4', { type: 'video/mp4' }),
        name: 'reference.mp4',
        kind: 'video',
        mimeType: 'video/mp4',
        size: 5,
        previewUrl: 'blob:reference-video',
        url: 'https://cdn.example/reference.mp4',
        status: 'ready',
        error: '',
      },
    ])
    controller.prompt.value = 'animate the reference'
    await controller.submitPrompt()
    await settle()

    expect(submitVideo).toHaveBeenCalledWith('sk-demo', expect.objectContaining({
      images: ['https://cdn.example/reference.png'],
      videos: ['https://cdn.example/reference.mp4'],
    }), expect.any(String), expect.any(AbortSignal))
    expect(controller.conversation.value.messages.at(-2)).toMatchObject({
      role: 'user',
      mode: 'video',
      inputReferences: [
        { url: 'https://cdn.example/reference.png', kind: 'image' },
        { url: 'https://cdn.example/reference.mp4', kind: 'video' },
      ],
    })
    expect(controller.referenceAttachments.value).toHaveLength(0)
  })

  it('enforces fixed video settings and sends only public link references for a provider alias', async () => {
    const submitVideo = vi.fn().mockResolvedValue({ id: 'job', status: 'queued', raw: {} })
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue({ groups: [config.groups[0], { ...config.groups[1], platform: 'multimodal', models: ['movie'] }] }),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{
        id: 'movie', limits: { video_provider: {
          reference_urls_only: true, no_video_reference: true, min_images: 1, min_duration: 20, max_duration: 20, resolution: '1080p',
        } },
      }] }),
      submitVideo,
      getVideoTask: vi.fn().mockResolvedValue({ id: 'job', status: 'completed', raw: {} }),
      getVideoContent: vi.fn().mockResolvedValue(new Blob(['video'], { type: 'video/mp4' })),
      createObjectURL: () => 'blob:movie', pollDelayMs: 0,
    })
    await controller.loadMediaGroups()
    await controller.selectMode('video')
    await settle()
    controller.prompt.value = 'pan'
    expect(controller.duration.value).toBe(20)
    expect(controller.resolution.value).toBe('1080p')
    expect(controller.referenceLimits.value.enabled).toEqual(['image', 'audio'])
    expect(controller.canSubmit.value).toBe(false)
    const attachment = {
      id: 'img', name: 'ref.example', kind: 'image' as const, mimeType: 'text/uri-list', previewUrl: '',
      size: 0, url: 'https://ref.example/in.png', status: 'ready' as const, error: '',
    }
    controller.updateReferenceAttachments([{ ...attachment, mimeType: 'image/png', url: 'data:image/png;base64,x' }])
    expect(controller.canSubmit.value).toBe(false)
    controller.updateReferenceAttachments([attachment])
    expect(controller.canSubmit.value).toBe(true)
    await controller.submitPrompt()
    await settle()
    expect(submitVideo.mock.calls[0]?.[1]).toMatchObject({
      model: 'movie', duration: 20, resolution: '1080p', images: ['https://ref.example/in.png'],
    })
    expect(controller.conversation.value.messages.at(-1)?.status).toBe('completed')
  })

  it('preserves long Unicode prompts and checks the current video model before submission', async () => {
    const submitVideo = vi.fn().mockResolvedValue({ id: 'job', status: 'failed', raw: {} })
    const controller = useMediaStudioController({
      getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [
        { id: 'movie', limits: { max_prompt_chars: 15000 } },
        { id: 'no-refs', limits: { allow_upload: false, max_prompt_chars: 4 } },
      ] }),
      submitVideo,
    })
    await controller.loadMediaGroups()
    await controller.selectMode('video')
    await settle()
    const text = '🌄'.repeat(15000)
    controller.model.value = 'movie'
    controller.prompt.value = text + '风'
    expect(controller.canSubmit.value).toBe(false)
    await controller.submitPrompt()
    expect(controller.prompt.value).toBe(text + '风')
    expect(submitVideo).not.toHaveBeenCalled()
    controller.prompt.value = text
    expect(controller.canSubmit.value).toBe(true)
    await controller.submitPrompt()
    expect(submitVideo.mock.calls[0][1].prompt).toBe(text)
    controller.model.value = 'no-refs'
    controller.prompt.value = 'sky'
    controller.updateReferenceAttachments([{
      id: 'img', kind: 'image', name: 'test.png', status: 'ready', mimeType: 'image/png', size: 8,
      url: 'data:image/png;base64,iVBORw0KGgo=', previewUrl: '', error: '',
    }])
    await settle()
    expect(controller.canSubmit.value).toBe(false)
    await controller.submitPrompt()
    expect(submitVideo).toHaveBeenCalledTimes(1)
    expect(controller.referenceAttachments.value).toHaveLength(1)
    controller.updateReferenceAttachments([])
    expect(controller.canSubmit.value).toBe(true)
  })

  it('retries a failed video task with its original reference attachments', async () => {
    const submitVideo = vi.fn()
      .mockRejectedValueOnce(new Error('temporary video failure'))
      .mockResolvedValueOnce({ id: 'video-2', status: 'processing', raw: {} })
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'grok-imagine-video' }] }),
      submitVideo,
      getVideoTask: vi.fn().mockResolvedValue({ id: 'video-2', status: 'completed', raw: {} }),
      getVideoContent: vi.fn().mockResolvedValue(new Blob(['video'], { type: 'video/mp4' })),
      createObjectURL: vi.fn().mockReturnValue('blob:video-preview'),
      revokeObjectURL: vi.fn(),
      pollDelayMs: 0,
    })

    await controller.loadMediaGroups()
    controller.selectMode('video')
    await settle()
    controller.updateReferenceAttachments([{
      id: 'reference-image',
      file: new File(['image'], 'reference.png', { type: 'image/png' }),
      name: 'reference.png',
      kind: 'image',
      mimeType: 'image/png',
      size: 5,
      previewUrl: 'blob:reference-image',
      url: 'https://cdn.example/reference.png',
      status: 'ready',
      error: '',
    }])
    controller.prompt.value = 'animate the reference'
    await controller.submitPrompt()

    const failedMessage = controller.conversation.value.messages.at(-1)
    expect(failedMessage).toMatchObject({ role: 'assistant', mode: 'video', status: 'failed' })

    await controller.retryMessage(failedMessage!)
    await settle()

    expect(submitVideo).toHaveBeenCalledTimes(2)
    expect(submitVideo.mock.calls[1][1]).toMatchObject({
      images: ['https://cdn.example/reference.png'],
    })
    expect(controller.conversation.value.messages.at(-2)).toMatchObject({
      role: 'user',
      inputReferences: [{ url: 'https://cdn.example/reference.png' }],
    })
  })

  it('resumes a third-party task after a timeout or download error without creating another job', async () => {
    const id = 's2m1.third_party_video.tag.task'
    const submitVideo = vi.fn().mockResolvedValue({ id, status: 'processing', raw: {} })
    const getVideoTask = vi.fn().mockResolvedValueOnce({ id, status: 'processing', raw: {} })
      .mockResolvedValue({ id, status: 'completed', raw: {} })
    const getVideoContent = vi.fn().mockRejectedValueOnce(new Error('network error'))
      .mockResolvedValue(new Blob(['video'], { type: 'video/mp4' }))
    const controller = useMediaStudioController({
      getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'movie' }] }),
      submitVideo, getVideoTask, getVideoContent, maxPollCount: 1, pollDelayMs: 0,
      createObjectURL: () => 'blob:movie',
    })
    await controller.loadMediaGroups()
    await controller.selectMode('video')
    await settle()
    controller.prompt.value = 'pan'
    await controller.submitPrompt()
    await settle()
    for (let attempt = 0; attempt < 2; attempt++) {
      const pending = controller.conversation.value.messages.at(-1)!
      expect(pending).toMatchObject(attempt === 0 ? { status: 'failed', videoPollInterrupted: true, taskId: id } : { status: 'completed', taskId: id })
      await controller.retryMessage(pending)
      await settle()
    }
    expect(submitVideo).toHaveBeenCalledTimes(1)
    expect(getVideoContent).toHaveBeenCalledTimes(2)
    expect(controller.conversation.value.messages.at(-1)?.status).toBe('completed')
  })

  it('tolerates transient 404 responses while polling a video task', async () => {
    const notFound = () => Object.assign(new Error('task not found'), { status: 404 })
    const getVideoTask = vi.fn()
      .mockRejectedValueOnce(notFound())
      .mockRejectedValueOnce(notFound())
      .mockRejectedValueOnce(notFound())
      .mockRejectedValueOnce(notFound())
      .mockResolvedValue({ id: 'video-1', status: 'completed', raw: {} })
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'grok-imagine-video' }] }),
      submitVideo: vi.fn().mockResolvedValue({ id: 'video-1', status: 'processing', raw: {} }),
      getVideoTask,
      getVideoContent: vi.fn().mockResolvedValue(new Blob(['video'], { type: 'video/mp4' })),
      createObjectURL: vi.fn().mockReturnValue('blob:video-preview'),
      revokeObjectURL: vi.fn(),
      pollDelayMs: 0,
    })

    await controller.loadMediaGroups()
    controller.selectMode('video')
    await settle()
    controller.prompt.value = 'slow camera move'
    await controller.submitPrompt()
    await settle()

    expect(getVideoTask).toHaveBeenCalledTimes(5)
    expect(controller.conversation.value.messages.at(-1)).toMatchObject({ status: 'completed' })
  })

  it('fails the video task after five consecutive 404 responses', async () => {
    const getVideoTask = vi.fn().mockRejectedValue(Object.assign(new Error('task not found'), { status: 404 }))
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'grok-imagine-video' }] }),
      submitVideo: vi.fn().mockResolvedValue({ id: 'video-1', status: 'processing', raw: {} }),
      getVideoTask,
      pollDelayMs: 0,
    })

    await controller.loadMediaGroups()
    controller.selectMode('video')
    await settle()
    controller.prompt.value = 'slow camera move'
    await controller.submitPrompt()
    await settle()

    expect(getVideoTask).toHaveBeenCalledTimes(5)
    expect(controller.conversation.value.messages.at(-1)).toMatchObject({
      status: 'failed',
      error: 'task not found',
    })
  })

  it('records video progress while polling', async () => {
    let resolveSecond: ((task: { id: string; status: 'completed'; raw: Record<string, unknown> }) => void) | undefined
    const secondPoll = new Promise<{ id: string; status: 'completed'; raw: Record<string, unknown> }>((resolve) => {
      resolveSecond = resolve
    })
    const getVideoTask = vi.fn()
      .mockResolvedValueOnce({ id: 'video-1', status: 'processing', progress: 42, raw: {} })
      .mockImplementationOnce(() => secondPoll)
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'grok-imagine-video' }] }),
      submitVideo: vi.fn().mockResolvedValue({ id: 'video-1', status: 'processing', raw: {} }),
      getVideoTask,
      getVideoContent: vi.fn().mockResolvedValue(new Blob(['video'], { type: 'video/mp4' })),
      createObjectURL: vi.fn().mockReturnValue('blob:video-preview'),
      revokeObjectURL: vi.fn(),
      pollDelayMs: 0,
    })

    await controller.loadMediaGroups()
    controller.selectMode('video')
    await settle()
    controller.prompt.value = 'slow camera move'
    await controller.submitPrompt()

    await vi.waitFor(() => {
      expect(controller.conversation.value.messages.at(-1)?.progress).toBe(42)
    })

    resolveSecond?.({ id: 'video-1', status: 'completed', raw: {} })
    await vi.waitFor(() => {
      expect(controller.conversation.value.messages.at(-1)?.status).toBe('completed')
    })
  })

  it('keeps successful concurrent image results when another request fails', async () => {
    const submitImage = vi.fn()
      .mockResolvedValueOnce({
        id: 'image-main', task_id: 'image-main', object: 'image.generation.task', status: 'completed',
        result: { data: [{ url: 'https://cdn.example/image-1.png' }] }, created_at: 1, expires_at: 2,
      })
      .mockRejectedValueOnce(new Error('one upstream request failed'))
      .mockResolvedValueOnce({
        id: 'image-3', task_id: 'image-3', object: 'image.generation.task', status: 'completed',
        result: { data: [{ url: 'https://cdn.example/image-3.png' }] }, created_at: 1, expires_at: 2,
      })
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'gpt-image-2' }] }),
      submitImage,
    })

    await controller.loadMediaGroups()
    controller.count.value = 3
    controller.prompt.value = 'three cats'
    await controller.submitPrompt()

    expect(submitImage).toHaveBeenCalledTimes(3)
    expect(submitImage.mock.calls.every(call => call[1].n === 1)).toBe(true)
    expect(controller.conversation.value.messages.at(-1)).toMatchObject({
      status: 'completed',
      images: [
        { src: 'https://cdn.example/image-1.png' },
        { src: 'https://cdn.example/image-3.png' },
      ],
    })
  })

  it('reads the estimated cost from the backend billing endpoint', async () => {
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'gpt-image-2' }] }),
    })

    await controller.loadMediaGroups()
    await controller.refreshCostEstimate()

    // 预估请求只携带计价上下文，价格本身由后端通用计价链路给出。
    expect(estimateMediaStudioCostMock).toHaveBeenCalledWith({
      media_type: 'image',
      group_id: 1,
      model: 'gpt-image-2',
      size: '1024x1024',
      count: 1,
    })
    expect(controller.estimatedCost.value).toBe(0.12)
    expect(controller.estimatedCurrency.value).toBe('USD')
    expect(controller.estimateError.value).toBe('')
  })

  it('surfaces estimate failures instead of inventing a local price', async () => {
    estimateMediaStudioCostMock.mockRejectedValueOnce(new Error('video price is not configured'))
    const controller = useMediaStudioController({
      storage: localStorage,
      getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'gpt-image-2' }] }),
    })

    await controller.loadMediaGroups()
    await controller.refreshCostEstimate()

    expect(controller.estimatedCost.value).toBeNull()
    expect(controller.estimateError.value).toContain('video price is not configured')
  })

  it('blocks submission for a confirmed missing price and recovers after pricing is configured', async () => {
    const submitImage = vi.fn()
    const controller = useMediaStudioController({
      storage: localStorage, getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'gpt-image-2' }] }), submitImage,
    })
    await controller.loadMediaGroups()
    controller.prompt.value = 'a cat'
    estimateMediaStudioCostMock.mockRejectedValueOnce({ code: 'IMAGE_PRICE_NOT_CONFIGURED', message: 'pricing unavailable' })
    await controller.refreshCostEstimate()
    expect(controller.estimateError.value).toBe('image price is not configured')
    expect(controller.canSubmit.value).toBe(false)
    await controller.submitPrompt()
    expect(submitImage).not.toHaveBeenCalled()
    await controller.refreshCostEstimate()
    expect(controller.estimateError.value).toBe('')
    expect(controller.canSubmit.value).toBe(true)
  })

  it('allows token-priced requests when only advance cost estimation is unavailable', async () => {
    const controller = useMediaStudioController({
      storage: localStorage, getConfig: vi.fn().mockResolvedValue(config),
      createSession: vi.fn().mockResolvedValue(session()),
      listModels: vi.fn().mockResolvedValue({ object: 'list', data: [{ id: 'gpt-image-2' }] }),
    })
    await controller.loadMediaGroups()
    controller.prompt.value = 'a cat'
    estimateMediaStudioCostMock.mockRejectedValueOnce({ code: 'MEDIA_STUDIO_COST_ESTIMATE_UNAVAILABLE', message: 'estimate unavailable' })
    await controller.refreshCostEstimate()
    expect(controller.canSubmit.value).toBe(true)
  })

  it('persists configuration without prompt input', async () => {
    const controller = useMediaStudioController({ storage: localStorage })
    // Modes stay unavailable until group config loads, because each group serves one modality.
    expect(controller.modes.value.map(mode => [mode.id, mode.available])).toEqual([
      ['image', false], ['video', false], ['chat', false],
    ])
    expect(controller.canSubmit.value).toBe(false)

    controller.prompt.value = 'secret prompt that must stay in memory'
    controller.count.value = 4
    await nextTick()
    const persisted = localStorage.getItem('sub2api.mediaStudio.v2.user.1') || ''
    expect(persisted).toContain('"count":4')
    expect(persisted).not.toContain('secret prompt')
    expect(persisted).not.toContain('data:image')
  })

  it('calculates image size from resolution and aspect ratio and persists custom sizes', async () => {
    const controller = useMediaStudioController({ storage: localStorage })

    controller.imageResolution.value = '1K'
    controller.imageAspectRatio.value = '9:16'
    await nextTick()
    expect(controller.size.value).toBe('576x1024')

    controller.imageResolution.value = '2K'
    controller.imageAspectRatio.value = '16:9'
    await nextTick()
    expect(controller.size.value).toBe('2048x1152')

    controller.addCustomImageAspectRatio('5:4')
    await nextTick()

    expect(controller.imageAspectRatio.value).toBe('custom:5:4')
    expect(controller.size.value).toBe('2048x1632')
    expect(controller.customImageAspectRatios.value).toContain('5:4')
    expect(localStorage.getItem('sub2api.mediaStudio.v2.user.1')).toContain('"customImageAspectRatios":["5:4"]')
  })


})
