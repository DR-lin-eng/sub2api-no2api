import { computed, ref, type Ref } from 'vue'
import {
  deleteMediaStudioImages,
  deleteMediaStudioReferences,
  deleteMediaStudioVideos,
  loadMediaStudioImage,
  loadMediaStudioReference,
  loadMediaStudioVideo,
  mediaStudioImageStorageKey,
  storeMediaStudioImage,
} from '@/features/media-studio/data/datasources/mediaStudioImageStore'
import {
  conversationCacheKeys,
  conversationForPersistence,
  conversationTitle,
  makeId,
  MEDIA_STUDIO_MAX_SESSIONS,
  now,
  persistedImageSource,
  restorePersistedConversation,
  restorePersistedSessions,
  type MediaStudioConversation,
  type MediaStudioGeneratedImagePreview,
  type MediaStudioInputImagePreview,
  type MediaStudioMessage,
  type PersistedMediaStudioState,
} from '@/features/media-studio/presentation/composables/mediaStudioConversation'

export interface MediaStudioSessionSummary {
  id: string
  title: string
  messageCount: number
  updatedAt: number
}

export interface UseMediaStudioSessionsOptions {
  ownerID: number
  storage: Storage | null
  storageKey: string
  persisted: Partial<PersistedMediaStudioState>
  prompt: Ref<string>
  submitError: Ref<string>
  videoObjectURLs: Set<string>
  createObjectURL: (blob: Blob) => string
  revokeObjectURL: (url: string) => void
  isDisposed: () => boolean
  buildPersistConfig: () => Omit<PersistedMediaStudioState, 'conversation' | 'sessions'>
  onReleaseActiveSession: () => void
  onDeleteMessageFiles: (messageId: string) => void
  onResumePendingJobs: () => void
}

export function useMediaStudioSessions(options: UseMediaStudioSessionsOptions) {
  const {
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
    buildPersistConfig,
    onReleaseActiveSession,
    onDeleteMessageFiles,
    onResumePendingJobs,
  } = options

  const conversation = ref<MediaStudioConversation>({
    ...(restorePersistedConversation(persisted.conversation) ?? {
      id: makeId('media_conversation'),
      messages: [],
      updatedAt: now(),
    }),
  })

  // 历史会话与当前会话按 id 去重：当前会话不进历史列表，切换时再互换。
  const sessions = ref<MediaStudioConversation[]>(
    restorePersistedSessions(persisted.sessions).filter(item => item.id !== conversation.value.id),
  )

  const hasMessages = computed(() => conversation.value.messages.length > 0)

  const sessionList = computed<MediaStudioSessionSummary[]>(() => {
    const activeId = conversation.value.id
    const source = conversation.value.messages.length > 0
      ? [conversation.value, ...sessions.value]
      : sessions.value
    const items = source.map(item => ({
      id: item.id,
      title: conversationTitle(item.messages),
      messageCount: item.messages.length,
      updatedAt: item.updatedAt,
    }))
    return items.sort((left, right) => {
      if (left.id === activeId) return -1
      if (right.id === activeId) return 1
      return right.updatedAt - left.updatedAt
    })
  })

  const activeChatTurnCount = computed(() => Math.floor(
    conversation.value.messages.filter(
      message => message.mode === 'chat' && (message.role === 'user' || message.status === 'completed'),
    ).length / 2,
  ))

  function persist() {
    if (!storage || !storageKey || isDisposed()) return
    const persistedConversation = conversationForPersistence(conversation.value)
    const persistedSessions = sessions.value
      .slice(0, MEDIA_STUDIO_MAX_SESSIONS)
      .flatMap((item) => {
        const value = conversationForPersistence(item)
        return value ? [value] : []
      })
    const payload: PersistedMediaStudioState = {
      ...buildPersistConfig(),
      conversation: persistedConversation || undefined,
      ...(persistedSessions.length > 0 ? { sessions: persistedSessions } : {}),
    }
    try {
      storage.setItem(storageKey, JSON.stringify(payload))
    } catch {
      // Ignore unavailable browser storage and keep the current session usable.
    }
  }

  function patchAssistantMessage(messageId: string, patch: Partial<MediaStudioMessage>): boolean {
    if (isDisposed()) return false
    const messages = conversation.value.messages
    const index = messages.findIndex(message => message.id === messageId)
    if (index >= 0) {
      messages[index] = { ...messages[index], ...patch }
      conversation.value = { ...conversation.value, messages: [...messages], updatedAt: now() }
      return true
    }
    // 轮询可能跨会话返回：用户切走后把结果写回所属历史会话，而不是直接丢弃。
    const sessionIndex = sessions.value.findIndex(item => item.messages.some(message => message.id === messageId))
    if (sessionIndex < 0) return false
    const session = sessions.value[sessionIndex]
    const sessionMessages = [...session.messages]
    const sessionMessageIndex = sessionMessages.findIndex(message => message.id === messageId)
    sessionMessages[sessionMessageIndex] = { ...sessionMessages[sessionMessageIndex], ...patch }
    const nextSessions = [...sessions.value]
    nextSessions[sessionIndex] = { ...session, messages: sessionMessages, updatedAt: now() }
    sessions.value = nextSessions
    persist()
    return true
  }

  function removeMessageWithPrompt(messageId: string) {
    const messages = conversation.value.messages
    const index = messages.findIndex(item => item.id === messageId)
    if (index < 0) return
    const next = [...messages]
    next.splice(index, 1)
    if (next[index - 1]?.role === 'user') next.splice(index - 1, 1)
    onDeleteMessageFiles(messageId)
    conversation.value = { ...conversation.value, messages: next, updatedAt: now() }
    persist()
  }

  function revokeAllVideoURLs() {
    for (const url of videoObjectURLs) revokeObjectURL(url)
    videoObjectURLs.clear()
  }

  function revokeInputImageURLs(messages: MediaStudioMessage[]) {
    for (const message of messages) {
      for (const image of message.inputImages || []) {
        if (image.src.startsWith('blob:')) revokeObjectURL(image.src)
      }
    }
  }

  function dropConversationCache(messages: MediaStudioMessage[]) {
    const { imageKeys, videoKeys, referenceKeys } = conversationCacheKeys(messages)
    void deleteMediaStudioImages(imageKeys, ownerID)
    void deleteMediaStudioVideos(videoKeys, ownerID)
    void deleteMediaStudioReferences(referenceKeys, ownerID)
  }

  function releaseActiveSession() {
    onReleaseActiveSession()
    revokeAllVideoURLs()
    revokeInputImageURLs(conversation.value.messages)
  }

  async function hydratePersistedImages() {
    const conversationID = conversation.value.id
    let changed = false
    const messages = await Promise.all(conversation.value.messages.map(async (message) => {
      const images = (await Promise.all((message.images || []).map(async (image) => {
        if (image.cacheKey) {
          const source = await loadMediaStudioImage(image.cacheKey, ownerID)
          if (!persistedImageSource(source)) {
            changed = true
            return null
          }
          if (source !== image.src) changed = true
          return { ...image, src: source }
        }
        const source = persistedImageSource(image.src)
        if (!source.startsWith('data:image/')) return image
        const cacheKey = mediaStudioImageStorageKey(message.id, image.id)
        if (await storeMediaStudioImage(cacheKey, source, ownerID)) {
          changed = true
          return { ...image, cacheKey }
        }
        return image
      }))).filter((image): image is MediaStudioGeneratedImagePreview => Boolean(image))

      const inputImages = (await Promise.all((message.inputImages || []).map(async (image) => {
        if (image.cacheKey) {
          const source = await loadMediaStudioImage(image.cacheKey, ownerID)
          if (!persistedImageSource(source)) {
            changed = true
            return null
          }
          if (source !== image.src) changed = true
          return { ...image, src: source }
        }
        const source = persistedImageSource(image.src)
        if (!source.startsWith('data:image/')) return image
        const cacheKey = mediaStudioImageStorageKey(message.id, `input-${image.id}`)
        if (await storeMediaStudioImage(cacheKey, source, ownerID)) {
          changed = true
          return { ...image, cacheKey }
        }
        return image
      }))).filter((image): image is MediaStudioInputImagePreview => Boolean(image))

      const inputReferences = await Promise.all((message.inputReferences ?? []).map(async (reference) => {
        if (!reference.cacheKey) return reference
        const blob = await loadMediaStudioReference(reference.cacheKey, ownerID)
        if (isDisposed() || !blob) return reference
        const src = createObjectURL(blob)
        if (src) videoObjectURLs.add(src)
        changed = true
        return { ...reference, src }
      }))

      const referencesChanged = inputReferences.some((reference, index) => reference !== message.inputReferences?.[index])
      const imagesChanged = images.length !== (message.images || []).length ||
        images.some((image, index) => image !== message.images?.[index])
      const inputImagesChanged = inputImages.length !== (message.inputImages || []).length ||
        inputImages.some((image, index) => image !== message.inputImages?.[index])

      let video = message.video
      if (video?.cacheKey) {
        const blob = await loadMediaStudioVideo(video.cacheKey, ownerID)
        if (isDisposed()) return message
        if (!blob) {
          changed = true
          video = undefined
        } else {
          const src = createObjectURL(blob)
          videoObjectURLs.add(src)
          if (src !== video.src) changed = true
          video = { src, mimeType: blob.type || video.mimeType, cacheKey: video.cacheKey }
        }
      }
      const videoChanged = video !== message.video

      return !imagesChanged && !inputImagesChanged && !videoChanged && !referencesChanged
        ? message
        : { ...message, images, inputImages, inputReferences, video }
    }))

    if (!isDisposed() && changed && conversation.value.id === conversationID) {
      conversation.value = { ...conversation.value, messages, updatedAt: now() }
      persist()
    }
  }

  function clearConversation() {
    const outgoing = conversation.value
    releaseActiveSession()
    dropConversationCache(outgoing.messages)
    conversation.value = { id: makeId('media_conversation'), messages: [], updatedAt: now() }
    prompt.value = ''
    submitError.value = ''
    persist()
  }

  function newConversation() {
    const outgoing = conversation.value
    if (outgoing.messages.length === 0) {
      releaseActiveSession()
      prompt.value = ''
      submitError.value = ''
      return
    }
    releaseActiveSession()
    const nextSessions = [outgoing, ...sessions.value.filter(item => item.id !== outgoing.id)]
    nextSessions.slice(MEDIA_STUDIO_MAX_SESSIONS).forEach(item => dropConversationCache(item.messages))
    sessions.value = nextSessions.slice(0, MEDIA_STUDIO_MAX_SESSIONS)
    conversation.value = { id: makeId('media_conversation'), messages: [], updatedAt: now() }
    prompt.value = ''
    submitError.value = ''
    persist()
  }

  async function switchConversation(id: string) {
    if (id === conversation.value.id) return
    const target = sessions.value.find(item => item.id === id)
    if (!target) return
    const outgoing = conversation.value
    releaseActiveSession()
    const remaining = sessions.value.filter(item => item.id !== id)
    if (outgoing.messages.length > 0) remaining.unshift(outgoing)
    remaining.slice(MEDIA_STUDIO_MAX_SESSIONS).forEach(item => dropConversationCache(item.messages))
    sessions.value = remaining.slice(0, MEDIA_STUDIO_MAX_SESSIONS)
    conversation.value = { ...target }
    prompt.value = ''
    submitError.value = ''
    persist()
    await hydratePersistedImages()
    onResumePendingJobs()
  }

  function removeConversation(id: string) {
    if (id === conversation.value.id) {
      clearConversation()
      return
    }
    const target = sessions.value.find(item => item.id === id)
    if (!target) return
    sessions.value = sessions.value.filter(item => item.id !== id)
    dropConversationCache(target.messages)
    persist()
  }

  async function deleteMessages(messageIDs: string[]) {
    const ids = new Set(messageIDs.filter(Boolean))
    if (ids.size === 0) return

    const imageKeys: string[] = []
    const videoKeys: string[] = []
    const referenceKeys: string[] = []
    for (const message of conversation.value.messages) {
      if (!ids.has(message.id)) continue
      if (message.video?.src && videoObjectURLs.has(message.video.src)) {
        revokeObjectURL(message.video.src)
        videoObjectURLs.delete(message.video.src)
      }
      if (message.video?.cacheKey) videoKeys.push(message.video.cacheKey)
      imageKeys.push(...(message.images || []).flatMap(image => image.cacheKey ? [image.cacheKey] : []))
      imageKeys.push(...(message.inputImages || []).flatMap(image => image.cacheKey ? [image.cacheKey] : []))
      revokeInputImageURLs([message])
      onDeleteMessageFiles(message.id)
      for (const reference of message.inputReferences ?? []) {
        if (reference.cacheKey) referenceKeys.push(reference.cacheKey)
      }
    }

    conversation.value = {
      ...conversation.value,
      messages: conversation.value.messages.filter(message => !ids.has(message.id)),
      updatedAt: now(),
    }
    persist()
    await Promise.all([
      deleteMediaStudioImages(imageKeys, ownerID),
      deleteMediaStudioVideos(videoKeys, ownerID),
      deleteMediaStudioReferences(referenceKeys, ownerID),
    ])
  }

  return {
    conversation,
    sessions,
    hasMessages,
    sessionList,
    activeChatTurnCount,
    persist,
    patchAssistantMessage,
    removeMessageWithPrompt,
    revokeAllVideoURLs,
    revokeInputImageURLs,
    dropConversationCache,
    hydratePersistedImages,
    clearConversation,
    newConversation,
    switchConversation,
    removeConversation,
    deleteMessages,
  }
}
