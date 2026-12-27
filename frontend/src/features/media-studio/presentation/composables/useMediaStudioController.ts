import { computed, getCurrentInstance, onBeforeUnmount, ref, watch } from 'vue'
import { normalizeGPTImageOutput } from '@/core/utils/gptImageOutput'
import {
  createMediaStudioSession,
  estimateMediaStudioCost,
  getAsyncImageTask,
  getMediaStudioConfig,
  getVideoGenerationContent,
  getVideoGenerationTask,
  listMediaStudioModels,
  streamChatCompletion,
  submitAsyncImageGeneration,
  submitImageEdit,
  submitImageGeneration,
  submitVideoGeneration,
  uploadMediaStudioFile,
  type MediaStudioCostEstimateRequest,
  type MediaStudioReasoningEffort,
  type MediaStudioVideoAspectRatio,
  type MediaStudioVideoResolution,
} from '@/features/media-studio/data/datasources/mediaStudioDatasource'
import { normalizeMediaStudioOwnerID } from '@/features/media-studio/data/datasources/mediaStudioImageStore'
import type { MediaStudioImageAttachment } from '@/features/media-studio/presentation/composables/useMediaStudioAttachments'
import { useMediaStudioCostEstimate } from '@/features/media-studio/presentation/composables/useMediaStudioCostEstimate'
import { useMediaStudioJobs } from '@/features/media-studio/presentation/composables/useMediaStudioJobs'
import { useMediaStudioMediaAttachments } from '@/features/media-studio/presentation/composables/useMediaStudioMediaAttachments'
import type { MediaStudioModeId } from '@/features/media-studio/presentation/composables/useMediaStudioPreview'
import {
  DEFAULT_CHAT_MODEL,
  DEFAULT_IMAGE_MODEL,
  DEFAULT_VIDEO_MODEL,
  useMediaStudioRouting,
} from '@/features/media-studio/presentation/composables/useMediaStudioRouting'
import {
  useMediaStudioSessions,
  type MediaStudioSessionSummary,
} from '@/features/media-studio/presentation/composables/useMediaStudioSessions'
import { useMediaStudioSubmission } from '@/features/media-studio/presentation/composables/useMediaStudioSubmission'
import {
  aspectRatioFromSize,
  imageSizeFor,
  mediaStudioUserStorageKey,
  normalizeCount,
  normalizeCustomImageAspectRatio,
  normalizeDuration,
  normalizeImageAspectRatio,
  normalizeImageComplexity,
  normalizeImageQuality,
  normalizeImageResolution,
  normalizeResolution,
  normalizeVideoAspectRatio,
  readPersisted,
  type MediaStudioImageAspectRatio as MediaStudioImageAspectRatioType,
  type MediaStudioImageResolution as MediaStudioImageResolutionType,
} from '@/features/media-studio/presentation/composables/mediaStudioConversation'

// 视图层历史上从这里导入消息与模型类型，保持入口稳定。
export type {
  MediaStudioConversation,
  MediaStudioGeneratedImagePreview,
  MediaStudioGeneratedVideoPreview,
  MediaStudioImageAspectRatio,
  MediaStudioImageResolution,
  MediaStudioInputImagePreview,
  MediaStudioInputReferencePreview,
  MediaStudioJobErrorCode,
  MediaStudioMessage,
  MediaStudioMessageStatus,
  MediaStudioModelOption,
  MediaStudioParameterOption,
} from '@/features/media-studio/presentation/composables/mediaStudioConversation'
export type { MediaStudioSessionSummary }

const DEFAULT_VIDEO_DURATION = 6

export interface MediaStudioControllerOptions {
  ownerID?: number
  storage?: Storage
  pollDelayMs?: number
  maxPollCount?: number
  listModels?: typeof listMediaStudioModels
  submitImage?: typeof submitAsyncImageGeneration
  submitImageEdit?: typeof submitImageEdit
  getTask?: typeof getAsyncImageTask
  submitVideo?: typeof submitVideoGeneration
  getVideoTask?: typeof getVideoGenerationTask
  getVideoContent?: typeof getVideoGenerationContent
  streamChat?: typeof streamChatCompletion
  getConfig?: typeof getMediaStudioConfig
  createSession?: typeof createMediaStudioSession
  estimateCost?: typeof estimateMediaStudioCost
  uploadFile?: typeof uploadMediaStudioFile
  createObjectURL?: (blob: Blob) => string
  revokeObjectURL?: (url: string) => void
}

function safeStorage(provided?: Storage): Storage | null {
  if (provided) return provided
  if (typeof window === 'undefined') return null
  try { return window.localStorage } catch { return null }
}

function parseReasoningEffort(value: unknown): MediaStudioReasoningEffort {
  if (value === 'low' || value === 'medium' || value === 'high' || value === 'xhigh' || value === 'max') {
    return value
  }
  return ''
}

/**
 * 媒体工坊主控制器（Facade）：
 * 将路由/会话认证、附件缓存、历史持久化、任务轮询、成本预估与多模态提交编排为统一接口，
 * 避免单个 composable 膨胀并保持视图层与既有测试的 API 稳定。
 */
export function useMediaStudioController(options: MediaStudioControllerOptions = {}) {
  const storage = safeStorage(options.storage)
  const ownerID = normalizeMediaStudioOwnerID(options.ownerID)
  const storageKey = mediaStudioUserStorageKey(ownerID)
  const persisted = readPersisted(storage, ownerID)

  const data = {
    listModels: options.listModels ?? listMediaStudioModels,
    submitImage: options.submitImage ?? submitImageGeneration,
    submitImageEdit: options.submitImageEdit ?? submitImageEdit,
    getTask: options.getTask ?? getAsyncImageTask,
    submitVideo: options.submitVideo ?? submitVideoGeneration,
    getVideoTask: options.getVideoTask ?? getVideoGenerationTask,
    getVideoContent: options.getVideoContent ?? getVideoGenerationContent,
    streamChat: options.streamChat ?? streamChatCompletion,
    getConfig: options.getConfig ?? getMediaStudioConfig,
    createSession: options.createSession ?? createMediaStudioSession,
    estimateCost: options.estimateCost ?? estimateMediaStudioCost,
    uploadFile: options.uploadFile ?? uploadMediaStudioFile,
  }
  const createObjectURL = options.createObjectURL ?? ((blob: Blob) => (
    typeof URL.createObjectURL === 'function' ? URL.createObjectURL(blob) : ''
  ))
  const revokeObjectURL = options.revokeObjectURL ?? ((url: string) => {
    if (url && typeof URL.revokeObjectURL === 'function') URL.revokeObjectURL(url)
  })

  // 共享创作参数状态
  const selectedModeId = ref<MediaStudioModeId>('image')
  const prompt = ref('')
  const submitError = ref('')
  const selectedGroupId = ref<number>(persisted.selectedGroupId || 0)
  const imageModel = ref(persisted.imageModel || persisted.model || DEFAULT_IMAGE_MODEL)
  const videoModel = ref(persisted.videoModel || DEFAULT_VIDEO_MODEL)
  const chatModel = ref(persisted.chatModel || DEFAULT_CHAT_MODEL)
  const model = ref(imageModel.value)
  const chatSystemPrompt = ref(typeof persisted.chatSystemPrompt === 'string' ? persisted.chatSystemPrompt : '')
  const chatTemperature = ref<number | null>(
    typeof persisted.chatTemperature === 'number' && Number.isFinite(persisted.chatTemperature)
      ? Math.min(2, Math.max(0, persisted.chatTemperature))
      : null,
  )
  const chatMaxTokens = ref<number | null>(
    typeof persisted.chatMaxTokens === 'number' && Number.isFinite(persisted.chatMaxTokens) && persisted.chatMaxTokens > 0
      ? Math.trunc(persisted.chatMaxTokens)
      : null,
  )
  const chatReasoningEffort = ref<MediaStudioReasoningEffort>(parseReasoningEffort(persisted.chatReasoningEffort))
  const chatIncludeHistory = ref(persisted.chatIncludeHistory !== false)
  const imageResolution = ref<MediaStudioImageResolutionType>(normalizeImageResolution(persisted.imageResolution))
  const imageAspectRatio = ref<MediaStudioImageAspectRatioType>(
    persisted.imageAspectRatio
      ? normalizeImageAspectRatio(persisted.imageAspectRatio)
      : aspectRatioFromSize(persisted.size),
  )
  const customImageAspectRatios = ref(
    Array.isArray(persisted.customImageAspectRatios)
      ? [...new Set(persisted.customImageAspectRatios.map(normalizeCustomImageAspectRatio).filter(Boolean))]
      : [],
  )
  const size = computed(() => imageSizeFor(imageResolution.value, imageAspectRatio.value))
  const quality = ref(normalizeImageQuality(persisted.quality))
  const complexity = ref(normalizeImageComplexity(persisted.complexity))
  const imageOutput = ref(normalizeGPTImageOutput(persisted.imageOutput))
  const count = ref(normalizeCount(persisted.count || 1))
  const resolution = ref<MediaStudioVideoResolution>(normalizeResolution(persisted.resolution))
  const videoAspectRatio = ref<MediaStudioVideoAspectRatio>(normalizeVideoAspectRatio(persisted.videoAspectRatio))
  const duration = ref(normalizeDuration(persisted.duration || DEFAULT_VIDEO_DURATION, { min: 1, max: 45 }))
  const imageAttachments = ref<MediaStudioImageAttachment[]>([])

  const videoObjectURLs = new Set<string>()
  let disposed = false
  const isDisposed = () => disposed

  // 延迟绑定回调，消除 jobs / attachments / submission 之间的循环引用
  let resumePendingJobsHook = () => {}
  let releaseDraftAndStreamHook = () => {}
  let deleteMessageFilesHook = (_messageId: string) => {}

  // 1. 会话列表、持久化与 IndexedDB 回填
  const sessionsModule = useMediaStudioSessions({
    ownerID,
    storage,
    storageKey,
    persisted,
    prompt,
    submitError,
    videoObjectURLs,
    createObjectURL,
    revokeObjectURL,
    isDisposed,
    buildPersistConfig: () => ({
      selectedGroupId: selectedGroupId.value,
      imageModel: imageModel.value,
      videoModel: videoModel.value,
      chatModel: chatModel.value,
      chatSystemPrompt: chatSystemPrompt.value,
      chatTemperature: chatTemperature.value,
      chatMaxTokens: chatMaxTokens.value,
      chatReasoningEffort: chatReasoningEffort.value,
      chatIncludeHistory: chatIncludeHistory.value,
      size: size.value,
      imageResolution: imageResolution.value,
      imageAspectRatio: imageAspectRatio.value,
      customImageAspectRatios: customImageAspectRatios.value,
      quality: quality.value,
      complexity: complexity.value,
      imageOutput: imageOutput.value,
      count: count.value,
      resolution: resolution.value,
      videoAspectRatio: videoAspectRatio.value,
      duration: duration.value,
    }),
    onReleaseActiveSession: () => releaseDraftAndStreamHook(),
    onDeleteMessageFiles: (messageId) => deleteMessageFilesHook(messageId),
    onResumePendingJobs: () => resumePendingJobsHook(),
  })

  // 2. 模式、分组路由、Cookie 会话、模型列表与动态属性限制
  const routing = useMediaStudioRouting({
    selectedModeId,
    selectedGroupId,
    model,
    imageModel,
    videoModel,
    chatModel,
    quality,
    imageOutput,
    count,
    duration,
    submitError,
    imageAttachments,
    isDisposed,
    onSessionReady: () => resumePendingJobsHook(),
    data: {
      getConfig: data.getConfig,
      createSession: data.createSession,
      listModels: data.listModels,
    },
  })

  // 3. 异步任务轮询与刷新恢复
  watch([routing.activeModelLimits, resolution], ([limits]) => {
    if (selectedModeId.value !== 'video') return
    if (limits.unsupportedResolution) return
    if (limits.fixedResolution) resolution.value = limits.fixedResolution
    else if (limits.providerResolutions?.length && !limits.providerResolutions.includes(resolution.value)) {
      resolution.value = limits.providerResolutions.includes('720p') ? '720p' : limits.providerResolutions[0]
    }
  })

  watch([routing.activeModelLimits, videoAspectRatio], ([limits, ratio]) => {
    if (selectedModeId.value === 'video' && limits.aspectRatios?.length && !limits.aspectRatios.includes(ratio)) {
      videoAspectRatio.value = limits.aspectRatios[0]
    }
  })
  const jobsModule = useMediaStudioJobs({
    conversation: sessionsModule.conversation,
    ownerID,
    patchMessage: sessionsModule.patchMessage,
    getApiKey: () => routing.mediaStudioApiKey.value,
    getActiveGroupId: () => selectedGroupId.value,
    createObjectURL,
    revokeObjectURL,
    videoObjectURLs,
    isDisposed,
    persist: sessionsModule.persist,
    data: {
      getTask: data.getTask,
      getVideoTask: data.getVideoTask,
      getVideoContent: data.getVideoContent,
    },
    ...(options.pollDelayMs !== undefined ? { pollDelayMs: options.pollDelayMs } : {}),
    ...(options.maxPollCount !== undefined ? { maxPollCount: options.maxPollCount } : {}),
  })
  resumePendingJobsHook = jobsModule.resumePendingJobs

  // 4. 图片/视频参考附件、上传、缓存与编辑回填
  const attachments = useMediaStudioMediaAttachments({
    ownerID,
    selectedModeId,
    model,
    submitError,
    imageAttachments,
    imageOutputSupported: routing.imageOutputSupported,
    imageAttachmentLimits: routing.imageAttachmentLimits,
    referenceLimits: routing.referenceLimits,
    conversation: sessionsModule.conversation,
    isDisposed,
    persist: sessionsModule.persist,
    selectMode: routing.selectMode,
    uploadFile: data.uploadFile,
  })
  deleteMessageFilesHook = (messageId) => {
    attachments.imageInputFiles.delete(messageId)
  }

  // 5. 费用预估（图片 / 视频）
  const { priceNotConfigured, estimatedCost, estimatedCurrency, estimateLoading, estimateError, refreshCostEstimate } = useMediaStudioCostEstimate(() => {
    const mode = selectedModeId.value
    if (!ownerID || !routing.selectedGroup.value || !model.value || (mode !== 'image' && mode !== 'video')) return null
    const request: MediaStudioCostEstimateRequest = { media_type: mode, group_id: selectedGroupId.value, model: model.value }
    if (mode === 'video') {
      request.resolution = resolution.value
      request.duration = duration.value
      if (attachments.referenceAttachments.value.some(item => item.kind === 'video' && item.status === 'ready')) {
        request.has_video_input = true
      }
    } else {
      request.size = size.value
      request.count = routing.imageOutputSupported.value && imageOutput.value.output_format === 'svg'
        ? 1
        : normalizeCount(count.value)
      if (routing.imageOutputSupported.value) {
        request.output_format = imageOutput.value.output_format
        request.frame_count = imageOutput.value.frame_count
      }
    }
    return request
  }, data.estimateCost)

  // 6. 多模态提交、参数复用与重试
  const submission = useMediaStudioSubmission({
    ownerID,
    selectedModeId,
    selectedGroupId,
    selectedGroup: routing.selectedGroup,
    mediaStudioApiKey: routing.mediaStudioApiKey,
    activeSessionGroupID: routing.activeSessionGroupID,
    prompt,
    model,
    imageResolution,
    imageAspectRatio,
    size,
    quality,
    complexity,
    imageOutput,
    imageOutputSupported: routing.imageOutputSupported,
    count,
    resolution,
    videoAspectRatio,
    duration,
    chatSystemPrompt,
    chatTemperature,
    chatMaxTokens,
    chatReasoningEffort,
    chatIncludeHistory,
    chatgptAppImages: routing.chatgptAppImages,
    usesAppImageProtocol: routing.usesAppImageProtocol,
    activeModelFields: routing.activeModelFields,
    activeModelHiddenKeys: routing.activeModelHiddenKeys,
    activeModelLimits: routing.activeModelLimits,
    attributeRenderMode: routing.attributeRenderMode,
    attributeValues: routing.attributeValues,
    imageAttachments,
    chatAttachments: attachments.chat,
    referenceAttachments: attachments.referenceAttachments,
    imageInputFiles: attachments.imageInputFiles,
    conversation: sessionsModule.conversation,
    submitError,
    priceNotConfigured,
    isDisposed,
    selectMode: routing.selectMode,
    selectModelTarget: routing.selectModelTarget,
    persist: sessionsModule.persist,
    patchMessage: sessionsModule.patchMessage,
    removeMessageWithPrompt: sessionsModule.removeMessageWithPrompt,
    dropConversationCache: sessionsModule.dropConversationCache,
    updateReferenceAttachments: attachments.updateReferenceAttachments,
    cacheInputImages: attachments.cacheInputImages,
    restoreImageAttachments: attachments.restoreImageAttachments,
    restoreReferenceAttachments: attachments.restoreReferenceAttachments,
    pollImageTask: jobsModule.pollImageTask,
    completeVideoTask: jobsModule.completeVideoTask,
    pollVideoTask: jobsModule.pollVideoTask,
    data: {
      submitImage: data.submitImage,
      submitImageEdit: data.submitImageEdit,
      submitVideo: data.submitVideo,
      streamChat: data.streamChat,
    },
  })
  releaseDraftAndStreamHook = () => {
    submission.stopChatStream()
    attachments.releaseDraftAttachments()
  }

  watch([routing.activeModelOption, resolution, selectedModeId], ([option, tier, mode]) => {
    if (mode !== 'video' || !option || routing.activeModelLimits.value.providerResolutions?.length) return
    if (option.videoResolutions?.length ? !option.videoResolutions.includes(tier) : tier === '4k') {
      resolution.value = '720p'
    }
  })

  function addCustomImageAspectRatio(value: string) {
    const normalized = normalizeCustomImageAspectRatio(value)
    if (!normalized) return
    if (!customImageAspectRatios.value.includes(normalized)) {
      customImageAspectRatios.value = [...customImageAspectRatios.value, normalized]
    }
    imageAspectRatio.value = `custom:${normalized}`
  }

  // 配置项变更即时落盘，会话本身只在关键状态变更时写入。
  watch([
    selectedGroupId, imageModel, videoModel, chatModel, chatSystemPrompt, chatTemperature, chatMaxTokens, chatReasoningEffort, chatIncludeHistory,
    size, imageResolution, imageAspectRatio, customImageAspectRatios, quality, complexity, imageOutput, count, resolution, videoAspectRatio, duration,
  ], sessionsModule.persist, { deep: true })

  void sessionsModule.hydratePersistedImages()

  if (getCurrentInstance()) {
    onBeforeUnmount(() => {
      disposed = true
      submission.abortAllPendingRequests()
      sessionsModule.revokeAllVideoURLs()
      sessionsModule.revokeInputImageURLs(sessionsModule.conversation.value.messages)
      attachments.releaseDraftAttachments()
    })
  }

  return {
    modes: routing.modes,
    selectedMode: routing.selectedMode,
    selectedModeId,
    prompt,
    selectedGroupId,
    selectedGroup: routing.selectedGroup,
    allGroupOptions: routing.allGroupOptions,
    groupOptions: routing.groupOptions,
    loadingGroups: routing.loadingGroups,
    groupLoadError: routing.groupLoadError,
    mediaStudioApiKey: routing.mediaStudioApiKey,
    imageAttachments,
    updateImageAttachments: attachments.updateImageAttachments,
    addImageAttachments: attachments.addImageAttachments,
    removeImageAttachment: attachments.removeImageAttachment,
    chatDocuments: attachments.chat.documents,
    removeChatDocument: attachments.chat.removeDocument,
    attachmentRejection: computed(() => attachments.chat.limitError.value ?? attachments.attachmentRejection.value),
    referenceAttachments: attachments.referenceAttachments,
    updateReferenceAttachments: attachments.updateReferenceAttachments,
    addReferenceAttachments: attachments.addReferenceAttachments,
    removeReferenceAttachment: attachments.removeReferenceAttachment,
    retryReferenceUpload: attachments.retryReferenceUpload,
    customImageAspectRatios,
    addCustomImageAspectRatio,
    model,
    modelSelectionLocked: routing.modelSelectionLocked,
    imageResolution,
    imageAspectRatio,
    size,
    quality,
    complexity,
    imageOutput,
    imageOutputSupported: routing.imageOutputSupported,
    count,
    resolution,
    videoAspectRatio,
    duration,
    chatSystemPrompt,
    chatTemperature,
    chatMaxTokens,
    chatReasoningEffort,
    chatIncludeHistory,
    activeChatTurnCount: sessionsModule.activeChatTurnCount,
    isChatStreaming: submission.isChatStreaming,
    stopChatStream: submission.stopChatStream,
    chatgptAppImages: routing.chatgptAppImages,
    imageQualityOptions: routing.imageQualityOptions,
    imageComplexityOptions: routing.imageComplexityOptions,
    activeModelLimits: routing.activeModelLimits,
    imageAttachmentLimits: routing.imageAttachmentLimits,
    referenceLimits: routing.referenceLimits,
    storageAvailable: routing.storageAvailable,
    modelOptions: routing.modelOptions,
    activeModelFields: routing.activeModelFields,
    visibleAttributeFields: routing.visibleAttributeFields,
    attributeRenderMode: routing.attributeRenderMode,
    hiddenParameterControls: routing.hiddenParameterControls,
    attributeValues: routing.attributeValues,
    setAttributeValue: routing.setAttributeValue,
    loadingModels: routing.loadingModels,
    modelLoadError: routing.modelLoadError,
    submitting: submission.submitting,
    submitError,
    estimatedCost,
    estimatedCurrency,
    estimateLoading,
    estimateError,
    refreshCostEstimate,
    conversation: sessionsModule.conversation,
    hasMessages: sessionsModule.hasMessages,
    sessionList: sessionsModule.sessionList,
    canSubmit: submission.canSubmit,
    pollingTaskIds: jobsModule.pollingTaskIds,
    jobs: jobsModule.jobs,
    loadMediaGroups: routing.loadMediaGroups,
    loadModels: routing.loadModels,
    selectMode: routing.selectMode,
    selectModelTarget: routing.selectModelTarget,
    submitPrompt: submission.submitPrompt,
    retryMessage: submission.retryMessage,
    reuseMessageParameters: submission.reuseMessageParameters,
    editGeneratedImage: attachments.editGeneratedImage,
    clearConversation: sessionsModule.clearConversation,
    newConversation: sessionsModule.newConversation,
    switchConversation: sessionsModule.switchConversation,
    removeConversation: sessionsModule.removeConversation,
    deleteMessages: sessionsModule.deleteMessages,
  }
}

export type MediaStudioController = ReturnType<typeof useMediaStudioController>
