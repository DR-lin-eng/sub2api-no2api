import { computed, ref, watch, type ComputedRef, type Ref } from 'vue'
import { normalizeGPTImageOutput, supportsGPTImage26Output, type GPTImageOutputOptions } from '@/core/utils/gptImageOutput'
import { isMediaStudioImageModel, isMediaStudioVideoModel } from '@/features/custom-model-config/domain/services/modelCapabilityService'
import {
  MEDIA_STUDIO_COOKIE_SESSION_TOKEN,
  MEDIA_STUDIO_MEDIA_KINDS,
  MEDIA_STUDIO_PARAMETER_BINDINGS,
  mediaStudioErrorMessage,
  mediaStudioKindEnabled,
  resolveMediaStudioModelLimits,
  type createMediaStudioSession,
  type getMediaStudioConfig,
  type listMediaStudioModels,
  type MediaStudioConfig,
  type MediaStudioGroupOption,
  type MediaStudioMediaType,
  type MediaStudioParameterControl,
  type MediaStudioResolvedLimits,
  type ModelAttributeField,
  type ModelAttributeRenderMode,
  type ModelAttributeValues,
} from '@/features/media-studio/data/datasources/mediaStudioDatasource'
import {
  MEDIA_STUDIO_MAX_IMAGE_ATTACHMENTS,
  MEDIA_STUDIO_MAX_IMAGE_FILE_BYTES,
  MEDIA_STUDIO_MAX_IMAGE_TOTAL_BYTES,
  type MediaStudioImageAttachment,
  type MediaStudioImageAttachmentLimits,
  type MediaStudioReferenceLimits,
} from '@/features/media-studio/presentation/composables/useMediaStudioAttachments'
import {
  useMediaStudioPreview,
  type MediaStudioModeId,
} from '@/features/media-studio/presentation/composables/useMediaStudioPreview'
import {
  IMAGE_COMPLEXITY_OPTIONS,
  imageQualityOptionsForModel,
  modelId,
  normalizeDuration,
  supportsImageComplexity,
  type MediaStudioModelOption,
} from '@/features/media-studio/presentation/composables/mediaStudioConversation'

export const DEFAULT_IMAGE_MODEL = 'gpt-image-2'
export const DEFAULT_VIDEO_MODEL = 'grok-imagine-video'
export const DEFAULT_CHAT_MODEL = 'gpt-4o'

export interface UseMediaStudioRoutingOptions {
  selectedModeId: Ref<MediaStudioModeId>
  selectedGroupId: Ref<number>
  model: Ref<string>
  imageModel: Ref<string>
  videoModel: Ref<string>
  chatModel: Ref<string>
  quality: Ref<string>
  imageOutput: Ref<GPTImageOutputOptions>
  count: Ref<number>
  duration: Ref<number>
  submitError: Ref<string>
  imageAttachments: Ref<MediaStudioImageAttachment[]>
  isDisposed: () => boolean
  onSessionReady: () => void
  data: {
    getConfig: typeof getMediaStudioConfig
    createSession: typeof createMediaStudioSession
    listModels: typeof listMediaStudioModels
  }
}

export function defaultModelForMode(modeId: MediaStudioModeId): string {
  if (modeId === 'video') return DEFAULT_VIDEO_MODEL
  if (modeId === 'chat') return DEFAULT_CHAT_MODEL
  return DEFAULT_IMAGE_MODEL
}

export function useMediaStudioRouting(options: UseMediaStudioRoutingOptions) {
  const {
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
    onSessionReady,
    data,
  } = options

  const { modes: previewModes } = useMediaStudioPreview()
  const groupConfig = ref<MediaStudioConfig>({ groups: [] })
  const loadingGroups = ref(false)
  const groupLoadError = ref('')
  const mediaStudioApiKey = ref('')
  const activeSessionGroupID = ref(0)
  const modelOptions = ref<MediaStudioModelOption[]>([])
  const loadingModels = ref(false)
  const modelLoadError = ref('')
  const attributeValues = ref<ModelAttributeValues>({})

  let modelRequestSequence = 0
  let groupLoadRequest: Promise<void> | null = null
  let sessionRequest: Promise<void> | null = null
  let sessionRequestGroupID = 0

  const modes = computed(() => previewModes.map((mode) => ({
    ...mode,
    available: loadingGroups.value || groupConfig.value.groups.some(group => group.media_type === mode.id),
  })))

  const selectedMode = computed(() => (
    modes.value.find(mode => mode.id === selectedModeId.value) ?? modes.value[0]
  ))

  // 全部已开放的分组配置（含 image / video / chat），供右上角跨模态模型切换器展示。
  const allGroupOptions = computed<MediaStudioGroupOption[]>(() => (
    groupConfig.value.groups.filter(
      group => group.media_type === 'image' || group.media_type === 'video' || group.media_type === 'chat',
    )
  ))

  const groupOptions = computed<MediaStudioGroupOption[]>(() => (
    groupConfig.value.groups.filter(group => group.media_type === selectedModeId.value)
  ))

  const selectedGroup = computed(() => (
    groupOptions.value.find(group => group.group_id === selectedGroupId.value) ?? null
  ))

  const modelSelectionLocked = computed(() => (selectedGroup.value?.models?.length || 0) > 0)

  function usesAppImageProtocol(targetModel: string, groupID: number | null): boolean {
    const group = groupConfig.value.groups.find(
      item => item.group_id === groupID && item.media_type === 'image',
    )
    const protocol = group?.openai_images_protocol ?? groupConfig.value.openai_images_protocol
    return protocol === 'chatgpt_app' &&
      ['openai', 'multimodal', 'composite'].includes(group?.platform ?? '') &&
      (group?.platform === 'openai' || /^gpt-image-/i.test(targetModel))
  }

  const chatgptAppImages = computed(() => usesAppImageProtocol(model.value, selectedGroupId.value))
  const imageOutputSupported = computed(() => !chatgptAppImages.value && supportsGPTImage26Output(model.value))

  watch([imageOutput, imageAttachments], () => {
    if (imageOutput.value.output_format === 'svg') {
      count.value = 1
      if (imageAttachments.value.length) imageOutput.value = {}
    }
  }, { deep: true })

  const imageQualityOptions = computed(() => (
    chatgptAppImages.value ? [] : imageQualityOptionsForModel(model.value)
  ))
  const imageComplexityOptions = computed(() => (
    !chatgptAppImages.value && supportsImageComplexity(model.value) ? IMAGE_COMPLEXITY_OPTIONS : []
  ))

  watch(imageQualityOptions, (qualityList) => {
    if (!chatgptAppImages.value && !qualityList.some(option => option.value === quality.value)) {
      quality.value = 'auto'
    }
  }, { immediate: true })

  const activeModelOption = computed(
    () => modelOptions.value.find(option => option.id === model.value) ?? null,
  )
  const activeModelFields = computed<ModelAttributeField[]>(
    () => activeModelOption.value?.fields ?? [],
  )
  const activeModelHiddenKeys = computed<string[]>(
    () => activeModelOption.value?.hide ?? [],
  )
  const visibleAttributeFields = computed(
    () => activeModelFields.value.filter(field => field.ui !== 'hidden'),
  )
  const attributeRenderMode = computed<'hardcoded' | ModelAttributeRenderMode>(() => {
    if (activeModelFields.value.length === 0 && activeModelHiddenKeys.value.length === 0) return 'hardcoded'
    return activeModelOption.value?.renderMode ?? 'overlay'
  })

  const hiddenParameterControls = computed<MediaStudioParameterControl[]>(() => {
    const mode = attributeRenderMode.value
    const controls = Object.keys(MEDIA_STUDIO_PARAMETER_BINDINGS) as MediaStudioParameterControl[]
    const protocolHidden: MediaStudioParameterControl[] = chatgptAppImages.value
      ? ['image.size', 'image.quality', 'image.complexity', 'image.outputFormat', 'image.frameCount', 'image.frameDuration', 'image.svg']
      : []
    if (mode === 'hardcoded') return protocolHidden
    if (mode === 'replace') return controls
    const declared = new Set([
      ...activeModelFields.value.map(field => field.key),
      ...activeModelHiddenKeys.value,
    ])
    return controls.filter(control => (
      protocolHidden.includes(control) || declared.has(MEDIA_STUDIO_PARAMETER_BINDINGS[control])
    ))
  })

  const activeModelLimits: ComputedRef<MediaStudioResolvedLimits> = computed(() => {
    const option = activeModelOption.value
    const limits = resolveMediaStudioModelLimits(option?.limits)
    if (selectedModeId.value === 'video' && option?.videoResolutions?.length && option.maxVideoSeconds) {
      limits.videoResolutions = option.videoResolutions
      if (limits.providerResolutions) {
        limits.providerResolutions = limits.providerResolutions.filter(tier => option.videoResolutions?.includes(tier))
        if (!limits.providerResolutions.length) limits.unsupportedResolution = true
        if (limits.providerResolutions.length === 1) limits.fixedResolution = limits.providerResolutions[0]
      }
      const max = Math.min(option.maxVideoSeconds, option.limits?.duration?.max ?? 30, 30)
      const min = Math.max(4, limits.duration.min)
      if (min > max) limits.invalidDuration = true
      else limits.duration = { min, max }
      // Ark requires an HTTPS video reference. Browser files are sent as
      // data URLs, which it accepts only for images and WAV/MP3 audio.
      if (limits.referenceURLsOnly) return limits
      limits.maxFiles.video = 0
      limits.mimeTypes.audio = limits.mimeTypes.audio.filter(type => /^audio\/(?:mpeg|mp3|wav|x-wav)$/.test(type))
      if (!limits.mimeTypes.audio.length) limits.maxFiles.audio = 0
      limits.fileTypes = limits.fileTypes.filter(kind => limits.maxFiles[kind] > 0)
      limits.maxTotalFiles = Math.min(limits.maxTotalFiles, limits.maxFiles.image + limits.maxFiles.audio)
      limits.maxFileSizeMB.audio = Math.min(15, limits.maxFileSizeMB.audio)
    }
    if (selectedModeId.value === 'video' && !limits.videoResolutions && limits.providerResolutions) {
      limits.providerResolutions = limits.providerResolutions.filter(tier => tier !== '4k')
      if (!limits.providerResolutions.length) {
        limits.unsupportedResolution = true
        limits.fixedResolution = undefined
      }
    }
    return limits
  })

  const imageAttachmentLimits = computed<MediaStudioImageAttachmentLimits>(() => {
    const limits = activeModelLimits.value
    const maxFiles = selectedModeId.value === 'chat' && !mediaStudioKindEnabled(limits, 'image')
      ? 0 : Math.min(limits.maxFiles.image, MEDIA_STUDIO_MAX_IMAGE_ATTACHMENTS)
    const maxFileSizeBytes = Math.min(limits.maxFileSizeMB.image * 1024 * 1024, MEDIA_STUDIO_MAX_IMAGE_FILE_BYTES)
    return { maxFiles, maxFileSizeBytes, maxTotalBytes: Math.min(maxFiles * maxFileSizeBytes, MEDIA_STUDIO_MAX_IMAGE_TOTAL_BYTES) }
  })

  const referenceLimits = computed<MediaStudioReferenceLimits>(() => ({
    urlsOnly: activeModelLimits.value.referenceURLsOnly,
    enabled: MEDIA_STUDIO_MEDIA_KINDS.filter(kind => mediaStudioKindEnabled(activeModelLimits.value, kind)),
    mimeTypes: {
      image: activeModelLimits.value.mimeTypes.image,
      video: activeModelLimits.value.mimeTypes.video,
      audio: activeModelLimits.value.mimeTypes.audio,
      chat: undefined,
    },
    maxFiles: { ...activeModelLimits.value.maxFiles },
    maxFileSizeMB: { ...activeModelLimits.value.maxFileSizeMB },
    maxTotalFiles: activeModelLimits.value.maxTotalFiles,
    maxTotalFileSizeMB: activeModelLimits.value.maxTotalFileSizeMB,
  }))

  const storageAvailable = computed(() => groupConfig.value.storage_available !== false)

  function setAttributeValue(key: string, value: string | number | boolean | undefined) {
    const next: ModelAttributeValues = { ...attributeValues.value }
    if (value === undefined || value === '') {
      delete next[key]
    } else {
      next[key] = value
    }
    attributeValues.value = next
  }

  watch(activeModelFields, (fields) => {
    const next: ModelAttributeValues = {}
    for (const field of fields) {
      if (field.default !== undefined) next[field.key] = field.default
    }
    attributeValues.value = next
  }, { immediate: true, flush: 'sync' })

  watch(activeModelLimits, (limits) => {
    if (selectedModeId.value !== 'video' || !activeModelOption.value) return
    duration.value = normalizeDuration(duration.value, limits.duration)
  })

  watch(duration, (value) => {
    if (selectedModeId.value !== 'video' || !activeModelOption.value) return
    const next = normalizeDuration(value, activeModelLimits.value.duration)
    if (next !== value) duration.value = next
  })

  watch(model, (value) => {
    if (selectedModeId.value === 'image') imageModel.value = value
    if (selectedModeId.value === 'video') videoModel.value = value
    if (selectedModeId.value === 'chat') chatModel.value = value
  })

  function modelForMode(modeId: MediaStudioModeId): string {
    if (modeId === 'video') return videoModel.value
    if (modeId === 'chat') return chatModel.value
    return imageModel.value
  }

  function pickBestGroupForMode(modeId: MediaStudioModeId, preferredGroupId?: number): MediaStudioGroupOption | null {
    const candidates = groupConfig.value.groups.filter(group => group.media_type === modeId)
    if (candidates.length === 0) return null
    if (preferredGroupId) {
      const preferred = candidates.find(group => group.group_id === preferredGroupId)
      if (preferred && (preferred.models?.length ?? 0) > 0) return preferred
    }
    const withModels = candidates.find(group => (group.models?.length ?? 0) > 0)
    if (withModels) return withModels
    if (preferredGroupId) {
      const preferred = candidates.find(group => group.group_id === preferredGroupId)
      if (preferred) return preferred
    }
    return candidates[0]
  }

  async function loadModels() {
    const requestedMode = selectedModeId.value
    const sequence = ++modelRequestSequence
    modelLoadError.value = ''
    modelOptions.value = []
    if (!mediaStudioApiKey.value) return
    loadingModels.value = true
    try {
      const response = await data.listModels(
        mediaStudioApiKey.value,
        requestedMode as MediaStudioMediaType,
        selectedGroupId.value,
      )
      if (sequence !== modelRequestSequence || requestedMode !== selectedModeId.value) return
      const seen = new Set<string>()
      modelOptions.value = response.data
        .map(item => ({
          id: modelId(item),
          videoResolutions: item.video_resolutions,
          maxVideoSeconds: item.max_video_seconds,
          fields: item.attributes?.fields ?? [],
          renderMode: item.attributes?.mode === 'replace' ? 'replace' as const : 'overlay' as const,
          hide: item.attributes?.hide ?? [],
          limits: item.limits,
        }))
        .filter((option) => {
          if (!option.id || seen.has(option.id)) return false
          seen.add(option.id)
          return true
        })
      const fallback = defaultModelForMode(requestedMode)
      if (modelOptions.value.length > 0 && !modelOptions.value.some(option => option.id === model.value)) {
        model.value = modelOptions.value[0].id
      } else if (!model.value.trim()) {
        model.value = fallback
      }
    } catch (error) {
      if (sequence !== modelRequestSequence || requestedMode !== selectedModeId.value) return
      modelLoadError.value = mediaStudioErrorMessage(error, 'Failed to load models')
      if (!model.value.trim()) model.value = defaultModelForMode(requestedMode)
    } finally {
      if (sequence === modelRequestSequence) loadingModels.value = false
    }
  }

  async function establishMediaStudioSession() {
    const mediaType = selectedModeId.value as MediaStudioMediaType
    const group = selectedGroup.value
    if (!group || (mediaType !== 'image' && mediaType !== 'video' && mediaType !== 'chat')) {
      mediaStudioApiKey.value = ''
      activeSessionGroupID.value = 0
      return
    }
    if (mediaStudioApiKey.value && activeSessionGroupID.value === group.group_id) {
      await loadModels()
      onSessionReady()
      return
    }
    if (sessionRequest && sessionRequestGroupID === group.group_id) {
      await sessionRequest
      return
    }
    const groupID = group.group_id
    const request = (async () => {
      const session = await data.createSession(mediaType, groupID)
      if (selectedGroupId.value !== groupID || isDisposed()) return
      // 后端优先通过 HttpOnly Cookie 写入托管凭据，前端不持有真实 API Key。
      mediaStudioApiKey.value = session.api_key || (session.authenticated ? MEDIA_STUDIO_COOKIE_SESSION_TOKEN : '')
      activeSessionGroupID.value = mediaStudioApiKey.value ? groupID : 0
      await loadModels()
      onSessionReady()
    })()
    sessionRequest = request
    sessionRequestGroupID = groupID
    try {
      await request
    } finally {
      if (sessionRequest === request) {
        sessionRequest = null
        sessionRequestGroupID = 0
      }
    }
  }

  async function loadMediaGroups() {
    if (groupLoadRequest) return groupLoadRequest
    const request = (async () => {
      loadingGroups.value = true
      groupLoadError.value = ''
      try {
        groupConfig.value = await data.getConfig()
        if (!groupConfig.value.groups.some(group => group.media_type === selectedModeId.value)) {
          const fallbackMode = modes.value.find(mode =>
            mode.available && groupConfig.value.groups.some(group => group.media_type === mode.id),
          )
          if (fallbackMode) {
            selectedModeId.value = fallbackMode.id
            model.value = modelForMode(fallbackMode.id)
          }
        }
        const options = groupOptions.value
        if (!options.some(group => group.group_id === selectedGroupId.value)) {
          selectedGroupId.value = options[0]?.group_id || 0
        }
        await establishMediaStudioSession()
      } catch (error) {
        groupLoadError.value = mediaStudioErrorMessage(error, 'Failed to load media studio groups')
      } finally {
        loadingGroups.value = false
      }
    })()
    groupLoadRequest = request
    try {
      await request
    } finally {
      if (groupLoadRequest === request) groupLoadRequest = null
    }
  }

  async function selectMode(id: MediaStudioModeId) {
    const nextMode = modes.value.find(mode => mode.id === id) ?? modes.value[0]
    if (!nextMode.available || id === selectedModeId.value) return
    if (selectedModeId.value === 'image') imageModel.value = model.value
    if (selectedModeId.value === 'video') videoModel.value = model.value
    if (selectedModeId.value === 'chat') chatModel.value = model.value
    selectedModeId.value = id
    submitError.value = ''
    modelLoadError.value = ''
    modelOptions.value = []
    if (groupConfig.value.groups.length > 0) {
      const bestGroup = pickBestGroupForMode(id, selectedGroupId.value)
      selectedGroupId.value = bestGroup?.group_id || 0
      const savedModel = modelForMode(id)
      const groupModels = bestGroup?.models ?? []
      model.value = groupModels.length > 0 && !groupModels.includes(savedModel) ? groupModels[0] : savedModel
      await establishMediaStudioSession()
    } else {
      model.value = modelForMode(id)
      await loadMediaGroups()
    }
  }

  async function selectModelTarget(target: { groupId: number; mediaType?: MediaStudioModeId; modelId: string }) {
    const nextModel = target.modelId.trim()
    if (!nextModel) return
    let targetMode: MediaStudioModeId = target.mediaType ?? selectedModeId.value
    if (!target.mediaType) {
      if (isMediaStudioVideoModel(nextModel)) targetMode = 'video'
      else if (isMediaStudioImageModel(nextModel)) targetMode = 'image'
    }
    const modeChanged = targetMode !== selectedModeId.value
    if (modeChanged) {
      if (selectedModeId.value === 'image') imageModel.value = model.value
      if (selectedModeId.value === 'video') videoModel.value = model.value
      if (selectedModeId.value === 'chat') chatModel.value = model.value
      selectedModeId.value = targetMode
      submitError.value = ''
      modelLoadError.value = ''
      modelOptions.value = []
    }
    const matchingGroup = target.groupId
      ? groupConfig.value.groups.find(g => g.group_id === target.groupId && g.media_type === targetMode)
      : pickBestGroupForMode(targetMode, selectedGroupId.value)
    const nextGroupId = matchingGroup?.group_id ?? target.groupId ?? selectedGroupId.value
    const groupChanged = nextGroupId !== selectedGroupId.value
    if (targetMode === 'image') imageModel.value = nextModel
    if (targetMode === 'video') videoModel.value = nextModel
    if (targetMode === 'chat') chatModel.value = nextModel
    model.value = nextModel
    if (nextGroupId && groupChanged) {
      selectedGroupId.value = nextGroupId
    }
    if (modeChanged || groupChanged) {
      await establishMediaStudioSession()
      if (modelOptions.value.length === 0 || modelOptions.value.some(option => option.id === nextModel)) {
        model.value = nextModel
      }
    }
  }

  watch(selectedGroupId, () => {
    void establishMediaStudioSession()
  })

  return {
    modes,
    selectedMode,
    groupConfig,
    allGroupOptions,
    groupOptions,
    selectedGroup,
    loadingGroups,
    groupLoadError,
    mediaStudioApiKey,
    activeSessionGroupID,
    modelSelectionLocked,
    chatgptAppImages,
    usesAppImageProtocol,
    imageOutputSupported,
    imageQualityOptions,
    imageComplexityOptions,
    activeModelOption,
    activeModelFields,
    activeModelHiddenKeys,
    visibleAttributeFields,
    attributeRenderMode,
    hiddenParameterControls,
    activeModelLimits,
    imageAttachmentLimits,
    referenceLimits,
    storageAvailable,
    attributeValues,
    setAttributeValue,
    modelOptions,
    loadingModels,
    modelLoadError,
    loadMediaGroups,
    establishMediaStudioSession,
    loadModels,
    selectMode,
    selectModelTarget,
  }
}

export { normalizeGPTImageOutput }
