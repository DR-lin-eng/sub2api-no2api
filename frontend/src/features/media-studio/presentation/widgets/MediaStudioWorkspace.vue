<template>
  <AppLayout>
    <div ref="pageRef" class="media-studio-page bg-transparent">
      <MediaStudioCommandBar
        v-model="activeView"
        :gallery-count="galleryTotal"
        :sessions="sessionList"
        :active-session-id="conversation.id"
        :modes="modes"
        :selected-mode-id="selectedModeId"
        :selected-group-id="selectedGroupId"
        :model="model"
        :model-selection-locked="modelSelectionLocked"
        :chatgpt-app-images="chatgptAppImages"
        :all-group-options="allGroupOptions"
        :group-options="groupOptions"
        :group-load-error="groupLoadError"
        :model-options="modelOptions"
        :loading-models="loadingModels"
        @new-conversation="onNewConversation"
        @select-session="onSelectSession"
        @remove-session="removeConversation"
        @select-mode="selectMode"
        @update:selected-group-id="selectedGroupId = $event"
        @update:model="model = $event"
        @select-model-target="selectModelTarget"
      />

      <MediaStudioCanvas
        v-if="activeView === 'studio'"
        v-model:prompt="prompt"
        v-model:selected-group-id="selectedGroupId"
        v-model:model="model"
        :model-selection-locked="modelSelectionLocked"
        v-model:image-resolution="imageResolution"
        v-model:image-aspect-ratio="imageAspectRatio"
        :custom-image-aspect-ratios="customImageAspectRatios"
        v-model:quality="quality"
        v-model:complexity="complexity"
        v-model:image-output="imageOutput"
        :image-output-supported="imageOutputSupported"
        v-model:count="count"
        v-model:resolution="resolution"
        v-model:video-aspect-ratio="videoAspectRatio"
        v-model:duration="duration"
        v-model:chat-system-prompt="chatSystemPrompt"
        v-model:chat-temperature="chatTemperature"
        v-model:chat-max-tokens="chatMaxTokens"
        v-model:chat-reasoning-effort="chatReasoningEffort"
        v-model:chat-include-history="chatIncludeHistory"
        :active-chat-turn-count="activeChatTurnCount"
        :is-chat-streaming="isChatStreaming"
        :chatgpt-app-images="chatgptAppImages"
        :image-quality-options="imageQualityOptions"
        :image-complexity-options="imageComplexityOptions"
        :modes="modes"
        :selected-mode="selectedMode"
        :selected-mode-id="selectedModeId"
        :group-options="groupOptions"
        :loading-groups="loadingGroups"
        :group-load-error="groupLoadError"
        :image-attachments="imageAttachments"
        :chat-documents="chatDocuments"
        :image-attachment-limits="imageAttachmentLimits"
        :reference-attachments="referenceAttachments"
        :reference-limits="referenceLimits"
        :model-limits="activeModelLimits"
        :storage-available="storageAvailable"
        :attachment-rejection="attachmentRejection"
        :model-options="modelOptions"
        :attribute-fields="visibleAttributeFields"
        :attribute-values="attributeValues"
        :hidden-parameter-controls="hiddenParameterControls"
        :loading-models="loadingModels"
        :model-load-error="modelLoadError"
        :conversation="conversation"
        :has-messages="hasMessages"
        :jobs="jobs"
        :can-submit="canSubmit"
        :submitting="submitting"
        :submit-error="submitError"
        :estimated-cost="estimatedCost"
        :estimated-currency="estimatedCurrency"
        :estimate-loading="estimateLoading"
        :estimate-error="estimateError"
        :show-scroll-to-bottom="showScrollToBottom"
        :favorite-item-i-ds="favoriteItemIDs"
        @select-mode="selectMode"
        @reload-groups="loadMediaGroups"
        @add-image-attachments="addImageAttachments"
        @remove-image-attachment="removeImageAttachment"
        @remove-chat-document="removeChatDocument"
        @add-reference-attachments="addReferenceAttachments"
        @add-reference-link="updateReferenceAttachments([...referenceAttachments, $event])"
        @remove-reference-attachment="removeReferenceAttachment"
        @retry-reference-upload="retryReferenceUpload"
        @add-custom-image-aspect-ratio="addCustomImageAspectRatio"
        @reload-models="loadModels"
        @update:attribute="({ key, value }) => setAttributeValue(key, value)"
        @submit="handleSubmit"
        @stop-chat="stopChatStream"
        @retry="retryMessage"
        @reuse-params="reuseMessageParameters"
        @toggle-favorite="handleToggleMessageFavorite"
        @scroll-to-bottom="handleBackToBottom"
        @delete="deleteMessages"
        @edit-image="editGeneratedImage"
      />

      <MediaStudioGallery
        v-else
        :items="galleryItems"
        :sources="gallerySources"
        :loading="galleryLoading"
        :storage-available="galleryStorageAvailable"
        @favorite="toggleGalleryFavorite"
        @remove="removeGalleryItem"
        @edit="editGalleryItem"
        @clear="clearGallery"
        @visible="loadGallerySources"
      />
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import AppLayout from '@/common/widgets/layout/AppLayout.vue'
import MediaStudioCanvas from '@/features/media-studio/presentation/widgets/MediaStudioCanvas.vue'
import MediaStudioCommandBar from '@/features/media-studio/presentation/widgets/MediaStudioCommandBar.vue'
import MediaStudioGallery from '@/features/media-studio/presentation/widgets/MediaStudioGallery.vue'
import type { MediaStudioGalleryItem } from '@/features/media-studio/data/datasources/mediaStudioGalleryStore'
import { useMediaStudioController } from '@/features/media-studio/presentation/composables/useMediaStudioController'
import { useMediaStudioGallery } from '@/features/media-studio/presentation/composables/useMediaStudioGallery'

const props = defineProps<{ ownerID: number }>()

const {
  modes,
  selectedMode,
  selectedModeId,
  prompt,
  selectedGroupId,
  model,
  modelSelectionLocked,
  imageResolution,
  imageAspectRatio,
  customImageAspectRatios,
  addCustomImageAspectRatio,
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
  activeChatTurnCount,
  isChatStreaming,
  stopChatStream,
  chatgptAppImages,
  imageQualityOptions,
  imageComplexityOptions,
  allGroupOptions,
  groupOptions,
  loadingGroups,
  groupLoadError,
  imageAttachments,
  chatDocuments,
  removeChatDocument,
  imageAttachmentLimits,
  addImageAttachments,
  removeImageAttachment,
  attachmentRejection,
  referenceAttachments,
  referenceLimits,
  addReferenceAttachments,
  updateReferenceAttachments,
  removeReferenceAttachment,
  retryReferenceUpload,
  activeModelLimits,
  storageAvailable,
  modelOptions,
  visibleAttributeFields,
  attributeValues,
  hiddenParameterControls,
  setAttributeValue,
  loadingModels,
  modelLoadError,
  submitting,
  submitError,
  estimatedCost,
  estimatedCurrency,
  estimateLoading,
  estimateError,
  conversation,
  hasMessages,
  sessionList,
  jobs,
  canSubmit,
  loadMediaGroups,
  loadModels,
  selectMode,
  selectModelTarget,
  submitPrompt,
  retryMessage,
  reuseMessageParameters,
  newConversation,
  switchConversation,
  removeConversation,
  deleteMessages,
  editGeneratedImage,
} = useMediaStudioController({ ownerID: props.ownerID })

const {
  items: galleryItems,
  sources: gallerySources,
  loading: galleryLoading,
  storageAvailable: galleryStorageAvailable,
  totalCount: galleryTotal,
  refresh: refreshGallery,
  loadSources: loadGallerySources,
  saveFromMessages: archiveConversation,
  toggleFavorite: toggleGalleryFavorite,
  remove: removeGalleryItem,
  clear: clearGallery,
} = useMediaStudioGallery({ ownerID: props.ownerID })

const activeView = ref<'studio' | 'gallery'>('studio')
const galleryReady = ref(false)
const pageRef = ref<HTMLElement | null>(null)
const pinnedToBottom = ref(true)
const showScrollToBottom = ref(false)
let pageResizeObserver: ResizeObserver | null = null

const favoriteItemIDs = computed(() => galleryItems.value.filter(item => item.favorite).map(item => item.id))

function scrollToLatest(smooth = false) {
  if (!pinnedToBottom.value && !smooth) return
  const root = document.documentElement
  if (smooth) {
    window.scrollTo({ top: root.scrollHeight, behavior: 'smooth' })
    return
  }
  const previousBehavior = root.style.scrollBehavior
  root.style.scrollBehavior = 'auto'
  window.scrollTo({ top: root.scrollHeight })
  root.style.scrollBehavior = previousBehavior
}

function syncPinnedState() {
  const root = document.documentElement
  const distanceFromBottom = root.scrollHeight - window.scrollY - window.innerHeight
  pinnedToBottom.value = distanceFromBottom <= 48
  showScrollToBottom.value = distanceFromBottom > 120
}

function handleBackToBottom() {
  pinnedToBottom.value = true
  showScrollToBottom.value = false
  scrollToLatest(true)
}

function handleSubmit() {
  pinnedToBottom.value = true
  showScrollToBottom.value = false
  submitPrompt()
}

function onNewConversation() {
  activeView.value = 'studio'
  pinnedToBottom.value = true
  showScrollToBottom.value = false
  newConversation()
  void nextTick(() => scrollToLatest())
}

async function onSelectSession(id: string) {
  activeView.value = 'studio'
  pinnedToBottom.value = true
  showScrollToBottom.value = false
  await switchConversation(id)
  await nextTick()
  scrollToLatest()
}

async function handleToggleMessageFavorite(payload: { messageId: string; imageId: string }) {
  const targetID = `gallery_${payload.messageId}_${payload.imageId}`
  let item = galleryItems.value.find(entry => entry.id === targetID)
  if (!item && galleryReady.value) {
    await archiveConversation(conversation.value.messages)
    item = galleryItems.value.find(entry => entry.id === targetID)
  }
  if (item) await toggleGalleryFavorite(item)
}

const completedSignature = computed(() => conversation.value.messages
  .filter(message => message.role === 'assistant' && message.status === 'completed')
  .map(message => [
    message.id,
    message.completedAt ?? 0,
    (message.images ?? []).length,
    message.video?.cacheKey ?? '',
    message.mode === 'chat' ? (message.content?.length ?? 0) : 0,
  ].join(':'))
  .join('|'))

watch(completedSignature, async () => {
  await nextTick()
  scrollToLatest()
  if (!galleryReady.value) return
  void archiveConversation(conversation.value.messages)
})

watch(() => conversation.value.messages.length, async () => {
  await nextTick()
  scrollToLatest()
})

watch(activeView, async (view) => {
  if (view !== 'studio') return
  pinnedToBottom.value = true
  showScrollToBottom.value = false
  await nextTick()
  scrollToLatest()
})

function editGalleryItem(item: MediaStudioGalleryItem) {
  const source = gallerySources[item.id]
  if (!source) return
  activeView.value = 'studio'
  void editGeneratedImage({ id: item.id, src: source })
}

onMounted(() => {
  scrollToLatest()
  if (typeof ResizeObserver !== 'undefined' && pageRef.value) {
    pageResizeObserver = new ResizeObserver(() => scrollToLatest())
    pageResizeObserver.observe(pageRef.value)
  }
  window.addEventListener('scroll', syncPinnedState, { passive: true })
  void (async () => {
    void loadMediaGroups()
    await refreshGallery()
    galleryReady.value = true
    void archiveConversation(conversation.value.messages)
    await nextTick()
    scrollToLatest()
  })()
})

onBeforeUnmount(() => {
  pageResizeObserver?.disconnect()
  pageResizeObserver = null
  window.removeEventListener('scroll', syncPinnedState)
})
</script>

<style scoped>
.media-studio-page {
  min-height: calc(100vh - 10.5rem);
}
</style>
