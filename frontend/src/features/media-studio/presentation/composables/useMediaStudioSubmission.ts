import { computed, ref, type ComputedRef, type Ref } from 'vue'
import { normalizeGPTImageOutput, supportsGPTImage26Output, type GPTImageOutputOptions } from '@/core/utils/gptImageOutput'
import {
  MEDIA_STUDIO_PARAMETER_BINDINGS,
  mediaStudioErrorMessage,
  type MediaStudioChatSubmitRequest,
  type MediaStudioGroupOption,
  type MediaStudioImageSubmitRequest,
  type MediaStudioMediaType,
  type MediaStudioParameterControl,
  type MediaStudioReasoningEffort,
  type MediaStudioResolvedLimits,
  type MediaStudioVideoAspectRatio,
  type MediaStudioVideoResolution,
  type MediaStudioVideoSubmitRequest,
  type ModelAttributeField,
  type ModelAttributeRenderMode,
  type ModelAttributeValues,
  type streamChatCompletion,
  type submitAsyncImageGeneration,
  type submitImageEdit,
  type submitVideoGeneration,
} from '@/features/media-studio/data/datasources/mediaStudioDatasource'
import type { MediaStudioChatDocument } from '../../data/datasources/mediaStudioChatDocuments'
import { buildChatRequestMessages, ChatFileReadError } from './mediaStudioChatRequest'
import type { MediaStudioChatAttachments } from './useMediaStudioChatAttachments'
import type {
  MediaStudioImageAttachment,
  MediaStudioReferenceAttachment,
} from '@/features/media-studio/presentation/composables/useMediaStudioAttachments'
import {
  aspectRatioFromSize,
  classifyMediaStudioError,
  extractImages,
  imageSizeFor,
  imageTaskErrorMessage,
  makeId,
  normalizeCount,
  normalizeDuration,
  normalizeImageAspectRatio,
  normalizeImageComplexity,
  normalizeImageQuality,
  normalizeImageResolution,
  normalizeResolution,
  normalizeVideoAspectRatio,
  now,
  supportsImageComplexity,
  videoTaskErrorMessage,
  type MediaStudioConversation,
  type MediaStudioGeneratedImagePreview,
  type MediaStudioImageAspectRatio,
  type MediaStudioImageResolution,
  type MediaStudioMessage,
} from '@/features/media-studio/presentation/composables/mediaStudioConversation'
import type { MediaStudioModeId } from '@/features/media-studio/presentation/composables/useMediaStudioPreview'
import { cacheGeneratedImages } from '@/features/media-studio/presentation/composables/useMediaStudioMediaAttachments'
import {
  DEFAULT_CHAT_MODEL,
  DEFAULT_IMAGE_MODEL,
  DEFAULT_VIDEO_MODEL,
  defaultModelForMode,
} from '@/features/media-studio/presentation/composables/useMediaStudioRouting'

const DEFAULT_VIDEO_RESOLUTION: MediaStudioVideoResolution = '720p'
const DEFAULT_VIDEO_DURATION = 6

export interface UseMediaStudioSubmissionOptions {
  ownerID: number
  selectedModeId: Ref<MediaStudioModeId>
  selectedGroupId: Ref<number>
  selectedGroup: ComputedRef<MediaStudioGroupOption | null>
  mediaStudioApiKey: Ref<string>
  activeSessionGroupID: Ref<number>
  prompt: Ref<string>
  model: Ref<string>
  imageResolution: Ref<MediaStudioImageResolution>
  imageAspectRatio: Ref<MediaStudioImageAspectRatio>
  size: ComputedRef<string>
  quality: Ref<string>
  complexity: Ref<'low' | 'medium' | 'high'>
  imageOutput: Ref<GPTImageOutputOptions>
  imageOutputSupported: ComputedRef<boolean>
  count: Ref<number>
  resolution: Ref<MediaStudioVideoResolution>
  videoAspectRatio: Ref<MediaStudioVideoAspectRatio>
  duration: Ref<number>
  chatSystemPrompt: Ref<string>
  chatTemperature: Ref<number | null>
  chatMaxTokens: Ref<number | null>
  chatReasoningEffort: Ref<MediaStudioReasoningEffort>
  chatIncludeHistory: Ref<boolean>
  chatgptAppImages: ComputedRef<boolean>
  usesAppImageProtocol: (imageModel: string, groupID: number | null) => boolean
  activeModelFields: ComputedRef<ModelAttributeField[]>
  activeModelHiddenKeys: ComputedRef<string[]>
  activeModelLimits: ComputedRef<MediaStudioResolvedLimits>
  attributeRenderMode: ComputedRef<'hardcoded' | ModelAttributeRenderMode>
  attributeValues: Ref<ModelAttributeValues>
  imageAttachments: Ref<MediaStudioImageAttachment[]>
  chatAttachments: MediaStudioChatAttachments
  referenceAttachments: Ref<MediaStudioReferenceAttachment[]>
  imageInputFiles: Map<string, File[]>
  conversation: Ref<MediaStudioConversation>
  submitError: Ref<string>
  priceNotConfigured?: Ref<boolean>
  isDisposed: () => boolean
  selectMode: (id: MediaStudioModeId) => Promise<void>
  selectModelTarget: (target: { groupId: number; mediaType: MediaStudioModeId; modelId: string }) => Promise<void>
  persist: () => void
  patchMessage: (messageId: string, patch: Partial<MediaStudioMessage>) => boolean
  removeMessageWithPrompt: (messageId: string) => void
  dropConversationCache: (messages: MediaStudioMessage[]) => void
  updateReferenceAttachments: (attachments: MediaStudioReferenceAttachment[]) => void
  cacheInputImages: (assistantMessageID: string, attachments: MediaStudioImageAttachment[]) => Promise<void>
  restoreImageAttachments: (message: MediaStudioMessage) => Promise<MediaStudioImageAttachment[]>
  restoreReferenceAttachments: (message: MediaStudioMessage) => Promise<MediaStudioReferenceAttachment[]>
  pollImageTask: (apiKey: string, taskId: string) => Promise<Awaited<ReturnType<typeof submitAsyncImageGeneration>>>
  completeVideoTask: (apiKey: string, taskId: string, messageId: string, cost?: number, currency?: string) => Promise<void>
  pollVideoTask: (apiKey: string, taskId: string, messageId: string) => Promise<void>
  data: {
    submitImage: typeof submitAsyncImageGeneration
    submitImageEdit: typeof submitImageEdit
    submitVideo: typeof submitVideoGeneration
    streamChat: typeof streamChatCompletion
  }
}

export function useMediaStudioSubmission(options: UseMediaStudioSubmissionOptions) {
  const {
    ownerID,
    selectedModeId,
    selectedGroupId,
    selectedGroup,
    mediaStudioApiKey,
    activeSessionGroupID,
    prompt,
    model,
    imageResolution,
    imageAspectRatio,
    size,
    quality,
    complexity,
    imageOutput,
    imageOutputSupported,
    count,
    resolution,
    videoAspectRatio,
    duration,
    chatSystemPrompt,
    chatTemperature,
    chatMaxTokens,
    chatReasoningEffort,
    chatIncludeHistory,
    chatgptAppImages,
    usesAppImageProtocol,
    activeModelFields,
    activeModelHiddenKeys,
    activeModelLimits,
    attributeRenderMode,
    attributeValues,
    imageAttachments,
    chatAttachments,
    referenceAttachments,
    imageInputFiles,
    conversation,
    submitError,
    priceNotConfigured,
    isDisposed,
    selectMode,
    persist,
    patchMessage,
    removeMessageWithPrompt,
    dropConversationCache,
    updateReferenceAttachments,
    cacheInputImages,
    restoreImageAttachments,
    restoreReferenceAttachments,
    pollImageTask,
    completeVideoTask,
    pollVideoTask,
    data,
  } = options

  const pendingSubmits = ref(0)
  const submitting = computed(() => pendingSubmits.value > 0)
  const activeChatController = ref<AbortController | null>(null)
  const isChatStreaming = computed(() => activeChatController.value !== null)
  const pendingRequests = new Set<AbortController>()
  const activeRequestCount = ref(0)

  const hasChatFiles = computed(() => selectedModeId.value === 'chat' &&
    (imageAttachments.value.length > 0 || chatAttachments.documents.value.length > 0))
  const videoReferencesReady = computed(() => {
    const limits = activeModelLimits.value
    const refs = referenceAttachments.value
    if (limits.invalidDuration || refs.some(item => item.status !== 'ready')) return false
    if (!limits.referenceURLsOnly) return true
    if (refs.some(item => item.mimeType !== 'text/uri-list' || !limits.allowUpload || !limits.fileTypes.includes(item.kind))) return false
    for (const kind of ['image', 'video', 'audio'] as const) {
      const count = refs.filter(item => item.kind === kind).length
      if (count > limits.maxFiles[kind] || (kind === 'image' && count < (limits.minImages ?? 0))) return false
    }
    return true
  })
  const canSubmit = computed(() => (
    !priceNotConfigured?.value &&
    !!ownerID &&
    !!selectedGroup.value &&
    !!mediaStudioApiKey.value &&
    activeSessionGroupID.value === selectedGroupId.value &&
    (!!prompt.value.trim() || hasChatFiles.value) &&
    !chatAttachments.preparing.value && !chatAttachments.limitError.value &&
    !submitting.value && !isChatStreaming.value && activeRequestCount.value < 4 &&
    (selectedModeId.value !== 'video' || videoReferencesReady.value)
  ))

  function stopChatStream() {
    if (!activeChatController.value) return
    activeChatController.value.abort()
    activeChatController.value = null
  }

  function abortAllPendingRequests() {
    pendingRequests.forEach(request => request.abort())
    pendingRequests.clear()
    activeRequestCount.value = 0
  }

  function appendPromptMessages(
    text: string,
    mode: 'image' | 'video' | 'chat',
    inputAttachments: MediaStudioImageAttachment[] = [],
    inputReferences: MediaStudioReferenceAttachment[] = [],
    documents: MediaStudioChatDocument[] = [],
  ): MediaStudioMessage {
    const referencePreviews = inputReferences
      .filter((reference): reference is MediaStudioReferenceAttachment & { kind: 'image' | 'video' | 'audio' } => (
        reference.status === 'ready' &&
        Boolean(reference.url) &&
        (reference.kind === 'image' || reference.kind === 'video' || reference.kind === 'audio')
      ))
      .map(reference => ({
        id: reference.id,
        src: reference.previewUrl || reference.url,
        url: reference.url,
        cacheKey: reference.cacheKey,
        size: reference.size,
        name: reference.name,
        kind: reference.kind,
        mimeType: reference.mimeType,
      }))
    const userMessage: MediaStudioMessage = {
      id: makeId('media_user'),
      role: 'user',
      mode,
      prompt: text,
      inputImages: inputAttachments.map(attachment => ({
        id: attachment.id,
        src: attachment.previewUrl,
        name: attachment.name,
        mimeType: attachment.mimeType,
      })),
      inputReferences: referencePreviews.length > 0 ? referencePreviews : undefined,
      inputDocuments: documents.length ? documents : undefined,
      createdAt: now(),
    }
    const renderMode = attributeRenderMode.value
    const attributeMode = mode !== 'chat' && renderMode !== 'hardcoded' ? renderMode : undefined
    const assistantMessage: MediaStudioMessage = {
      id: makeId('media_assistant'),
      role: 'assistant',
      mode,
      prompt: text,
      ...(mode === 'chat' ? { content: '', reasoning: '', reasoningEffort: chatReasoningEffort.value || undefined } : {}),
      status: mode === 'chat' ? 'processing' : 'queued',
      groupId: selectedGroupId.value,
      model: model.value.trim() || defaultModelForMode(mode),
      size: mode === 'image' && !chatgptAppImages.value ? size.value : undefined,
      imageResolution: mode === 'image' && !chatgptAppImages.value ? imageResolution.value : undefined,
      imageAspectRatio: mode === 'image' && !chatgptAppImages.value ? imageAspectRatio.value : undefined,
      quality: mode === 'image' && !chatgptAppImages.value ? quality.value : undefined,
      complexity: mode === 'image' && !chatgptAppImages.value && supportsImageComplexity(model.value) ? complexity.value : undefined,
      imageOutput: mode === 'image' && imageOutputSupported.value ? normalizeGPTImageOutput(imageOutput.value) : undefined,
      count: mode === 'image'
        ? (imageOutputSupported.value && imageOutput.value.output_format === 'svg' ? 1 : normalizeCount(count.value))
        : mode === 'video' ? 1 : undefined,
      resolution: mode === 'video' ? normalizeResolution(resolution.value) : undefined,
      aspectRatio: mode === 'video' ? normalizeVideoAspectRatio(videoAspectRatio.value) : undefined,
      duration: mode === 'video' ? normalizeDuration(duration.value, activeModelLimits.value.duration) : undefined,
      attributes: attributeMode ? { ...attributeValues.value } : undefined,
      attributeMode,
      attributeKeys: attributeMode
        ? [...activeModelFields.value.map(field => field.key), ...activeModelHiddenKeys.value]
        : undefined,
      createdAt: now(),
    }
    const nextMessages = [...conversation.value.messages, userMessage, assistantMessage]
    dropConversationCache(nextMessages.slice(0, -100))
    conversation.value = {
      ...conversation.value,
      messages: nextMessages.slice(-100),
      updatedAt: now(),
    }
    return assistantMessage
  }

  async function executeChatSubmission(
    apiKey: string,
    text: string,
    submittedAttachments: MediaStudioImageAttachment[],
    documents: MediaStudioChatDocument[],
    assistantMessage: MediaStudioMessage,
    justAddedUserID: string | undefined,
    requestController: AbortController,
  ) {
    activeChatController.value = requestController
    const history = chatIncludeHistory.value ? conversation.value.messages.slice(0, -2) : []
    const system = chatSystemPrompt.value
    let accumulatedContent = ''
    let accumulatedReasoning = ''
    let latestUsage: MediaStudioMessage['usage']
    let flushTimer: ReturnType<typeof setTimeout> | null = null
    const flushStreamPatch = () => {
      if (flushTimer) {
        clearTimeout(flushTimer)
        flushTimer = null
      }
      patchMessage(assistantMessage.id, {
        content: accumulatedContent,
        reasoning: accumulatedReasoning || undefined,
        ...(latestUsage ? { usage: latestUsage } : {}),
        status: 'processing',
      })
    }
    try {
      if (documents.length && justAddedUserID) {
        await chatAttachments.cacheSubmitted(documents, inputDocuments => patchMessage(justAddedUserID, { inputDocuments }))
        persist()
      }
      requestController.signal.throwIfAborted()
      const messages = await buildChatRequestMessages({
        ownerID, text, documents, images: submittedAttachments, history, system,
        signal: requestController.signal,
        onHistorySkipped: name => {
          chatAttachments.attachmentRejection.value ??= { name, reason: 'history', limit: 0 }
        },
      })
      requestController.signal.throwIfAborted()
      const chatPayload: MediaStudioChatSubmitRequest = {
        model: assistantMessage.model || DEFAULT_CHAT_MODEL,
        messages,
      }
      if (chatTemperature.value !== null && Number.isFinite(chatTemperature.value)) {
        chatPayload.temperature = chatTemperature.value
      }
      if (chatMaxTokens.value !== null && Number.isFinite(chatMaxTokens.value) && chatMaxTokens.value > 0) {
        chatPayload.max_tokens = chatMaxTokens.value
      }
      if (chatReasoningEffort.value) chatPayload.reasoning_effort = chatReasoningEffort.value

      const result = await data.streamChat(apiKey, chatPayload, {
        signal: requestController.signal,
        onDelta: (delta) => {
          if (delta.content) accumulatedContent += delta.content
          if (delta.reasoning) accumulatedReasoning += delta.reasoning
          if (delta.usage) latestUsage = delta.usage
          if (!flushTimer) flushTimer = setTimeout(flushStreamPatch, 40)
        },
      })
      if (flushTimer) {
        clearTimeout(flushTimer)
        flushTimer = null
      }
      patchMessage(assistantMessage.id, {
        content: result.content || accumulatedContent,
        reasoning: (result.reasoning || accumulatedReasoning) || undefined,
        ...((result.usage || latestUsage) ? { usage: result.usage || latestUsage } : {}),
        status: 'completed',
        completedAt: now(),
      })
      persist()
    } catch (chatError) {
      if (flushTimer) {
        clearTimeout(flushTimer)
        flushTimer = null
      }
      const aborted = requestController.signal.aborted ||
        (chatError instanceof Error && chatError.name === 'AbortError')
      if (aborted) {
        patchMessage(assistantMessage.id, {
          content: accumulatedContent,
          reasoning: accumulatedReasoning || undefined,
          ...(latestUsage ? { usage: latestUsage } : {}),
          status: 'completed',
          completedAt: now(),
        })
        persist()
      } else {
        throw chatError
      }
    } finally {
      if (activeChatController.value === requestController) {
        activeChatController.value = null
      }
    }
  }

  async function executeImageSubmission(
    apiKey: string,
    text: string,
    submittedAttachments: MediaStudioImageAttachment[],
    assistantMessage: MediaStudioMessage,
  ) {
    const attributeMode = assistantMessage.attributeMode
    const declaredKeys = new Set(assistantMessage.attributeKeys ?? [])
    const replacedByTemplate = (control: MediaStudioParameterControl) => (
      attributeMode === 'overlay' && declaredKeys.has(MEDIA_STUDIO_PARAMETER_BINDINGS[control])
    )
    const keepsCount = attributeMode !== 'replace' && !replacedByTemplate('image.count')
    const requestedCount = keepsCount ? normalizeCount(assistantMessage.count || 1) : 1
    const payload: MediaStudioImageSubmitRequest = {
      model: assistantMessage.model || DEFAULT_IMAGE_MODEL,
      prompt: text,
    }
    if (attributeMode) {
      payload.attributes = { ...(assistantMessage.attributes ?? {}) }
    }
    if (attributeMode !== 'replace' && !usesAppImageProtocol(assistantMessage.model || '', assistantMessage.groupId ?? null)) {
      if (!replacedByTemplate('image.size')) {
        payload.size = imageSizeFor(
          normalizeImageResolution(assistantMessage.imageResolution),
          normalizeImageAspectRatio(assistantMessage.imageAspectRatio),
        )
      }
      if (!replacedByTemplate('image.quality') && assistantMessage.quality) {
        payload.quality = assistantMessage.quality
      }
      if (!replacedByTemplate('image.complexity') && assistantMessage.complexity) {
        payload.complexity = assistantMessage.complexity
      }
    }
    if (
      attributeMode !== 'replace' &&
      !usesAppImageProtocol(assistantMessage.model || '', assistantMessage.groupId ?? null) &&
      supportsGPTImage26Output(assistantMessage.model || '')
    ) {
      for (const [key, value] of Object.entries(normalizeGPTImageOutput(assistantMessage.imageOutput))) {
        const binding = Object.entries(MEDIA_STUDIO_PARAMETER_BINDINGS).find(([, field]) => field === key)?.[0] as MediaStudioParameterControl | undefined
        if (!binding || !replacedByTemplate(binding)) Object.assign(payload, { [key]: value })
      }
    }

    const submitImageTask = (requestPayload: MediaStudioImageSubmitRequest) => (
      submittedAttachments.length > 0
        ? data.submitImageEdit(apiKey, submittedAttachments.map(item => item.file), requestPayload, makeId('media_idem'))
        : data.submitImage(apiKey, requestPayload, makeId('media_idem'))
    )

    patchMessage(assistantMessage.id, { status: 'processing', images: [] })
    interface ImageRequestResult {
      taskID: string
      images: MediaStudioGeneratedImagePreview[]
      error: string
    }
    const requestResults: Array<ImageRequestResult | undefined> = Array(requestedCount)
    const submitAndResolveImage = async (): Promise<ImageRequestResult> => {
      try {
        let task = await submitImageTask(keepsCount ? { ...payload, n: 1 } : payload)
        const taskID = task.task_id || task.id
        if (task.status !== 'completed' && task.status !== 'failed') task = await pollImageTask(apiKey, taskID)
        if (task.status === 'completed') {
          return { taskID, images: await cacheGeneratedImages(assistantMessage.id, extractImages(task), ownerID), error: '' }
        }
        return { taskID, images: [], error: imageTaskErrorMessage(task) }
      } catch (error) {
        return { taskID: '', images: [], error: mediaStudioErrorMessage(error, 'image generation failed') }
      }
    }

    await Promise.all(Array.from({ length: requestedCount }, async (_, index) => {
      requestResults[index] = await submitAndResolveImage()
      const completed = requestResults.flatMap(result => result?.images ?? []).slice(0, requestedCount)
      patchMessage(assistantMessage.id, {
        taskId: requestResults.find(result => result?.taskID)?.taskID,
        images: completed,
        status: 'processing',
      })
    }))

    const completedImages = requestResults.flatMap(result => result?.images ?? [])
    const errors = requestResults.map(result => result?.error ?? '').filter(Boolean)
    patchMessage(assistantMessage.id, {
      status: completedImages.length > 0 ? 'completed' : 'failed',
      error: completedImages.length > 0 ? '' : (errors[errors.length - 1] ?? ''),
      completedAt: now(),
    })
    persist()
  }

  async function executeVideoSubmission(
    apiKey: string,
    text: string,
    submittedReferences: MediaStudioReferenceAttachment[],
    assistantMessage: MediaStudioMessage,
    requestController: AbortController,
  ) {
    const videoPayload: MediaStudioVideoSubmitRequest = {
      model: assistantMessage.model || DEFAULT_VIDEO_MODEL,
      prompt: text,
    }
    const referenceURLs = (kind: MediaStudioMediaType) => submittedReferences
      .filter(attachment => attachment.kind === kind && attachment.status === 'ready' && attachment.url)
      .map(attachment => attachment.url)
    const referenceImages = referenceURLs('image')
    const referenceVideos = referenceURLs('video')
    const referenceAudios = referenceURLs('audio')
    if (referenceImages.length > 0) videoPayload.images = referenceImages
    if (referenceVideos.length > 0) videoPayload.videos = referenceVideos
    if (referenceAudios.length > 0) videoPayload.audios = referenceAudios

    const videoAttributeMode = assistantMessage.attributeMode
    const videoDeclaredKeys = new Set(assistantMessage.attributeKeys ?? [])
    const replacedByTemplate = (control: MediaStudioParameterControl) => (
      videoAttributeMode === 'overlay' && videoDeclaredKeys.has(MEDIA_STUDIO_PARAMETER_BINDINGS[control])
    )
    if (videoAttributeMode) {
      videoPayload.attributes = { ...(assistantMessage.attributes ?? {}) }
    }
    if (videoAttributeMode !== 'replace') {
      if (!replacedByTemplate('video.resolution')) {
        videoPayload.resolution = assistantMessage.resolution || DEFAULT_VIDEO_RESOLUTION
      }
      if (!replacedByTemplate('video.duration')) {
        videoPayload.duration = assistantMessage.duration || DEFAULT_VIDEO_DURATION
      }
      if (!replacedByTemplate('video.aspectRatio')) {
        videoPayload.aspect_ratio = normalizeVideoAspectRatio(assistantMessage.aspectRatio)
      }
    }

    const task = await data.submitVideo(apiKey, videoPayload, makeId('media_video_idem'), requestController.signal)
    const submitPatch: Partial<MediaStudioMessage> = {
      taskId: task.id,
      taskIds: [task.id],
      status: task.status === 'failed' ? 'failed' : 'processing',
    }
    if (task.cost !== undefined) submitPatch.cost = task.cost
    if (task.currency) submitPatch.currency = task.currency
    patchMessage(assistantMessage.id, submitPatch)
    persist()

    if (task.status === 'failed') {
      const failure = videoTaskErrorMessage(task)
      patchMessage(assistantMessage.id, {
        error: failure,
        errorCode: classifyMediaStudioError(failure),
        completedAt: now(),
      })
      persist()
    } else if (task.status === 'completed') {
      await completeVideoTask(apiKey, task.id, assistantMessage.id, task.cost, task.currency)
    } else {
      void pollVideoTask(apiKey, task.id, assistantMessage.id)
    }
  }

  async function submitPrompt(retry?: { message: MediaStudioMessage; images: MediaStudioImageAttachment[]; documents: MediaStudioChatDocument[] }) {
    const text = (retry ? retry.message.prompt : prompt.value).trim().slice(0, 10_000)
    const mode = selectedModeId.value
    submitError.value = ''
    if (
      priceNotConfigured?.value || !ownerID || isDisposed() || activeRequestCount.value >= 4 || isChatStreaming.value ||
      !mediaStudioApiKey.value ||
      !selectedGroup.value ||
      (mode === 'video' && !videoReferencesReady.value) ||
      activeSessionGroupID.value !== selectedGroupId.value ||
      chatAttachments.preparing.value || (!retry && (chatAttachments.limitError.value || (!text && !hasChatFiles.value))) ||
      (mode !== 'image' && mode !== 'video' && mode !== 'chat')
    ) return

    const apiKey = mediaStudioApiKey.value
    const requestController = new AbortController()
    if (mode === 'video' || mode === 'chat') pendingRequests.add(requestController)
    activeRequestCount.value = pendingRequests.size
    const submittedAttachments = retry ? retry.images : (mode === 'image' || mode === 'chat') ? [...imageAttachments.value] : []
    const submittedReferences = mode === 'video' ? [...referenceAttachments.value] : []
    const submittedDocuments = retry ? retry.documents : mode === 'chat' ? chatAttachments.documents.value : []
    if (retry) {
      removeMessageWithPrompt(retry.message.id)
    } else {
      chatAttachments.clearDraft()
      prompt.value = ''
      imageAttachments.value = []
    }
    const assistantMessage = appendPromptMessages(text, mode, submittedAttachments, submittedReferences, submittedDocuments)
    const justAddedUserID = conversation.value.messages[conversation.value.messages.length - 2]?.id
    if (submittedAttachments.length > 0) {
      imageInputFiles.set(assistantMessage.id, submittedAttachments.map(attachment => attachment.file))
      void cacheInputImages(assistantMessage.id, submittedAttachments)
    }
    if (mode === 'video') updateReferenceAttachments([])
    pendingSubmits.value += 1
    let submitLockReleased = false
    const releaseSubmitLock = () => {
      if (submitLockReleased) return
      submitLockReleased = true
      pendingSubmits.value = Math.max(0, pendingSubmits.value - 1)
    }

    try {
      if (mode === 'chat') {
        await executeChatSubmission(apiKey, text, submittedAttachments, submittedDocuments, assistantMessage, justAddedUserID, requestController)
      } else if (mode === 'image') {
        await executeImageSubmission(apiKey, text, submittedAttachments, assistantMessage)
      } else {
        await executeVideoSubmission(apiKey, text, submittedReferences, assistantMessage, requestController)
      }
    } catch (error) {
      if (isDisposed()) return
      const fallback = mode === 'video'
        ? 'video generation failed'
        : mode === 'chat'
          ? 'chat completion failed'
          : 'image generation failed'
      if (error instanceof ChatFileReadError) {
        chatAttachments.attachmentRejection.value = { name: error.message, reason: 'unreadable', limit: 0 }
      }
      const errorCode = classifyMediaStudioError(error)
      const message = errorCode === 'network' || error instanceof ChatFileReadError ? '' : mediaStudioErrorMessage(error, fallback)
      submitError.value = message
      patchMessage(assistantMessage.id, {
        status: 'failed',
        error: message,
        errorCode,
        completedAt: now(),
      })
      persist()
    } finally {
      pendingRequests.delete(requestController)
      activeRequestCount.value = pendingRequests.size
      releaseSubmitLock()
    }
  }

  async function reuseMessageParameters(message: MediaStudioMessage) {
    await selectMode(message.mode)
    model.value = message.model || defaultModelForMode(message.mode)
    if (message.attributes) attributeValues.value = { ...message.attributes }
    if (message.mode === 'image') {
      imageResolution.value = normalizeImageResolution(message.imageResolution)
      imageAspectRatio.value = normalizeImageAspectRatio(message.imageAspectRatio || aspectRatioFromSize(message.size))
      quality.value = normalizeImageQuality(message.quality)
      complexity.value = normalizeImageComplexity(message.complexity)
      imageOutput.value = normalizeGPTImageOutput(message.imageOutput)
      count.value = normalizeCount(message.count || 1)
    } else if (message.mode === 'video') {
      resolution.value = normalizeResolution(message.resolution)
      videoAspectRatio.value = normalizeVideoAspectRatio(message.aspectRatio)
      duration.value = normalizeDuration(message.duration || DEFAULT_VIDEO_DURATION, activeModelLimits.value.duration)
    } else if (message.mode === 'chat' && message.reasoningEffort) {
      chatReasoningEffort.value = message.reasoningEffort
    }
    prompt.value = message.prompt
  }

  async function retryMessage(message: MediaStudioMessage) {
    if (message.mode === 'video' && (message.status === 'completed' || message.videoPollInterrupted)) {
      // An accepted request may already have been billed. Only resume the
      // original task with the group/session that submitted it.
      const { taskId, groupId } = message
      if (!taskId || !groupId || !message.model || message.loadingVideo || isDisposed()) return
      const sessionID = conversation.value.id
      if (activeSessionGroupID.value !== groupId || selectedModeId.value !== 'video') {
        await options.selectModelTarget({ groupId, mediaType: 'video', modelId: message.model })
      }
      if (isDisposed() || sessionID !== conversation.value.id || activeSessionGroupID.value !== groupId ||
        selectedGroupId.value !== groupId || !mediaStudioApiKey.value) return
      if (message.status === 'completed') {
        await completeVideoTask(mediaStudioApiKey.value, taskId, message.id, message.cost, message.currency)
      } else {
        patchMessage(message.id, { status: 'processing', error: '', errorCode: undefined, completedAt: undefined })
        persist()
        await pollVideoTask(mediaStudioApiKey.value, taskId, message.id)
      }
      return
    }
    const hasPrompt = Boolean(message.prompt.trim())
    if (!hasPrompt && message.mode !== 'chat') return
    if (message.mode === 'chat' && (isChatStreaming.value || chatAttachments.preparing.value)) return
    const sessionID = conversation.value.id
    await selectMode(message.mode)
    if (isDisposed() || selectedModeId.value !== message.mode || conversation.value.id !== sessionID) return
    model.value = message.model || defaultModelForMode(message.mode)
    if (message.attributes) attributeValues.value = { ...message.attributes }
    if (message.mode === 'image') {
      imageResolution.value = normalizeImageResolution(message.imageResolution)
      imageAspectRatio.value = normalizeImageAspectRatio(message.imageAspectRatio || aspectRatioFromSize(message.size))
      quality.value = normalizeImageQuality(message.quality)
      complexity.value = normalizeImageComplexity(message.complexity)
      imageOutput.value = normalizeGPTImageOutput(message.imageOutput)
      count.value = normalizeCount(message.count || 1)
      imageAttachments.value = await restoreImageAttachments(message)
    } else if (message.mode === 'chat') {
      if (message.reasoningEffort) chatReasoningEffort.value = message.reasoningEffort
      const index = conversation.value.messages.findIndex(item => item.id === message.id)
      const user = conversation.value.messages[index - 1]
      if (user?.role !== 'user' || user.mode !== 'chat' || user.prompt !== message.prompt) return
      const documents = await chatAttachments.restoreDocuments(user.inputDocuments ?? [])
      if (!documents) return
      const images = await restoreImageAttachments(message)
      if (!hasPrompt && !images.length && !documents.length) return
      if (conversation.value.id !== sessionID || selectedModeId.value !== 'chat' ||
        conversation.value.messages[index - 1]?.id !== user.id || conversation.value.messages[index]?.id !== message.id) return
      chatAttachments.attachmentRejection.value = chatAttachments.validate(images, documents)
      if (chatAttachments.attachmentRejection.value) return
      return submitPrompt({ message, documents, images })
    } else {
      resolution.value = normalizeResolution(message.resolution)
      videoAspectRatio.value = normalizeVideoAspectRatio(message.aspectRatio)
      duration.value = normalizeDuration(message.duration || DEFAULT_VIDEO_DURATION, activeModelLimits.value.duration)
      updateReferenceAttachments(await restoreReferenceAttachments(message))
    }
    prompt.value = message.prompt
    removeMessageWithPrompt(message.id)
    await submitPrompt()
  }

  return {
    submitting,
    canSubmit,
    isChatStreaming,
    stopChatStream,
    abortAllPendingRequests,
    submitPrompt,
    reuseMessageParameters,
    retryMessage,
  }
}
