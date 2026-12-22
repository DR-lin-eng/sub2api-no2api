<template>
  <section
    class="relative flex min-h-[calc(100vh-10.5rem)] flex-col bg-transparent"
    @dragenter.prevent="handlePageDragEnter"
    @dragover.prevent="handlePageDragOver"
    @dragleave.prevent="handlePageDragLeave"
    @drop.prevent="handlePageDrop"
  >
    <!-- Full-page drag & drop overlay -->
    <div
      v-if="draggingPage"
      class="pointer-events-none fixed inset-0 z-50 flex items-center justify-center border-2 border-dashed border-primary-400 bg-primary-500/10 p-6 backdrop-blur-[1px]"
    >
      <div class="rounded-2xl border border-primary-300 bg-white/95 px-5 py-4 text-sm font-medium text-primary-700 shadow-xl dark:border-primary-500/40 dark:bg-dark-900/95 dark:text-primary-200">
        <Icon name="upload" size="sm" class="mr-2 inline-block" />
        {{ selectedModeId === 'chat' ? uploadHint : t('mediaStudio.composer.upload.dropHint') }}
      </div>
    </div>

    <!-- Message flow -->
    <MediaStudioMessageList
      :conversation="conversation"
      :has-messages="hasMessages"
      :model="model"
      :image-resolution="imageResolution"
      :image-aspect-ratio="imageAspectRatio"
      :resolution="resolution"
      :video-aspect-ratio="videoAspectRatio"
      :duration="duration"
      :image-output-supported="imageOutputSupported"
      :selected-message-i-ds="selectedMessageIDs"
      :favorite-item-i-ds="favoriteItemIDs"
      @select-message="selectMessage"
      @open-lightbox="openLightbox"
      @edit-image="startImageEdit"
      @reuse-params="handleReuseParams"
      @toggle-favorite="emit('toggleFavorite', $event)"
      @retry="emit('retry', $event)"
    />

    <!-- Composer & Empty State Dock -->
    <div
      class="mx-auto w-full max-w-5xl px-1"
      :class="hasMessages
        ? 'sticky bottom-0 mt-auto bg-gradient-to-t from-gray-50 via-gray-50/95 to-transparent pb-1 pt-5 dark:from-dark-950 dark:via-dark-950/95'
        : 'flex flex-1 items-center'"
    >
      <div class="relative w-full">
        <!-- Floating Back-to-bottom button -->
        <button
          v-if="hasMessages && showScrollToBottom"
          type="button"
          class="absolute -top-11 right-2 z-20 inline-flex h-8 items-center gap-1.5 rounded-full border border-primary-200 bg-white/95 px-3 text-xs font-medium text-primary-700 shadow-md backdrop-blur transition hover:bg-primary-50 dark:border-primary-500/40 dark:bg-dark-900/95 dark:text-primary-300 dark:hover:bg-dark-800"
          data-testid="scroll-to-bottom-button"
          @click="emit('scrollToBottom')"
        >
          <Icon name="arrowDown" size="xs" />
          <span>{{ t('mediaStudio.session.backToBottom') }}</span>
        </button>

        <!-- Active / failed image & video jobs -->
        <div v-if="jobBarJobs.length" class="mx-auto mb-2 w-full max-w-5xl">
          <MediaStudioJobBar
            :jobs="jobBarJobs"
            @retry="retryJob"
            @dismiss="messageId => emit('delete', [messageId])"
            @focus="focusJob"
          />
        </div>

        <!-- Empty state greeting & starter cards -->
        <div v-if="!hasMessages" class="mb-6">
          <h2 class="text-center text-3xl font-semibold tracking-tight text-gray-950 dark:text-white">
            {{ emptyGreeting }}
          </h2>
          <p class="mt-2 text-center text-sm text-gray-500 dark:text-gray-400">
            {{ t(`mediaStudio.modeItems.${selectedModeId}.short`) }}
          </p>

          <div
            class="mx-auto mt-5 grid max-w-4xl gap-2.5"
            :class="compactStarters ? 'grid-cols-3' : 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-3'"
            data-testid="starter-prompt-cards"
          >
            <button
              v-for="starter in starterCards"
              :key="starter.id"
              type="button"
              class="group flex flex-col gap-1 rounded-2xl border border-gray-200/90 bg-white/80 p-3 text-left shadow-sm transition hover:-translate-y-0.5 hover:border-primary-300 hover:bg-primary-50/40 hover:shadow-md dark:border-dark-700 dark:bg-dark-900/80 dark:hover:border-primary-500/40 dark:hover:bg-primary-500/10"
              :class="{ 'max-sm:items-center max-sm:px-1 max-sm:text-center': compactStarters }"
              :title="starter.prompt"
              @click="applyStarterPrompt(starter.prompt)"
            >
              <span class="flex items-center gap-1.5 text-xs font-semibold text-gray-800 group-hover:text-primary-700 dark:text-gray-100 dark:group-hover:text-primary-300">
                <Icon :name="selectedMode.iconName" size="xs" class="text-primary-500" :class="{ 'max-sm:hidden': compactStarters }" />
                <span>{{ starter.title }}</span>
              </span>
              <span class="line-clamp-2 text-xs leading-5 text-gray-500 dark:text-gray-400" :class="{ 'max-sm:hidden': compactStarters }">
                {{ starter.prompt }}
              </span>
            </button>
          </div>
        </div>

        <!-- Bulk selection toolbar -->
        <div v-if="hasMessages && selectionMode" class="mx-auto mb-2 flex max-w-5xl items-center gap-2">
          <div class="ml-auto flex items-center gap-2">
            <span class="text-xs text-gray-500 dark:text-gray-400">
              {{ t('mediaStudio.session.selectedCount', { count: selectedMessageIDs.length }) }}
            </span>
            <button type="button" class="session-action" @click="toggleSelectAll">
              <Icon name="check" size="sm" />
              {{ allMessagesSelected ? t('mediaStudio.session.deselectAll') : t('mediaStudio.session.selectAll') }}
            </button>
            <button
              type="button"
              class="session-action text-red-600 dark:text-red-300"
              :disabled="selectedMessageIDs.length === 0"
              @click="deleteSelected"
            >
              <Icon name="trash" size="sm" />
              {{ t('mediaStudio.session.deleteSelected') }}
            </button>
            <button type="button" class="icon-action" :aria-label="t('mediaStudio.session.cancelSelect')" @click="exitSelectionMode">
              <Icon name="x" size="sm" />
            </button>
          </div>
        </div>

        <!-- Composer -->
        <MediaStudioComposer
          ref="composerRef"
          :modes="modes"
          :selected-mode-id="selectedModeId"
          :prompt="prompt"
          :selected-group-id="selectedGroupId"
          :model="model"
          :model-selection-locked="modelSelectionLocked"
          :image-resolution="imageResolution"
          :image-aspect-ratio="imageAspectRatio"
          :custom-image-aspect-ratios="customImageAspectRatios"
          :quality="quality"
          :complexity="complexity"
          :image-output="imageOutput"
          :image-output-supported="imageOutputSupported"
          :count="count"
          :resolution="resolution"
          :video-aspect-ratio="videoAspectRatio"
          :duration="duration"
          :chatgpt-app-images="chatgptAppImages"
          :image-quality-options="imageQualityOptions"
          :image-complexity-options="imageComplexityOptions"
          :group-options="groupOptions"
          :loading-groups="loadingGroups"
          :group-load-error="groupLoadError"
          :image-attachments="imageAttachments"
          :chat-documents="chatDocuments"
          :image-attachment-limits="imageAttachmentLimits"
          :reference-attachments="referenceAttachments"
          :reference-limits="referenceLimits"
          :model-limits="modelLimits"
          :attachment-rejection="attachmentRejection"
          :model-options="modelOptions"
          :attribute-fields="attributeFields"
          :attribute-values="attributeValues"
          :hidden-parameter-controls="hiddenParameterControls"
          :loading-models="loadingModels"
          :model-load-error="modelLoadError"
          :can-submit="canSubmit"
          :submitting="submitting"
          :submit-error="submitError"
          :estimated-cost="estimatedCost"
          :estimated-currency="estimatedCurrency"
          :estimate-loading="estimateLoading"
          :estimate-error="estimateError"
          :can-upload="canUpload"
          :upload-accept="uploadAccept"
          :upload-hint="uploadHint"
          :upload-badge="uploadBadge"
          :chat-system-prompt="chatSystemPrompt"
          :chat-temperature="chatTemperature"
          :chat-max-tokens="chatMaxTokens"
          :chat-reasoning-effort="chatReasoningEffort"
          :chat-include-history="chatIncludeHistory"
          :active-chat-turn-count="activeChatTurnCount"
          :is-chat-streaming="isChatStreaming"
          @update:prompt="emit('update:prompt', $event)"
          @update:selected-group-id="emit('update:selectedGroupId', $event)"
          @update:model="emit('update:model', $event)"
          @update:image-resolution="emit('update:imageResolution', $event)"
          @update:image-aspect-ratio="emit('update:imageAspectRatio', $event)"
          @update:quality="emit('update:quality', $event)"
          @update:complexity="emit('update:complexity', $event)"
          @update:image-output="emit('update:imageOutput', $event)"
          @update:count="emit('update:count', $event)"
          @update:resolution="emit('update:resolution', $event)"
          @update:video-aspect-ratio="emit('update:videoAspectRatio', $event)"
          @update:duration="emit('update:duration', $event)"
          @update:attribute="emit('update:attribute', $event)"
          @update:chat-system-prompt="emit('update:chatSystemPrompt', $event)"
          @update:chat-temperature="emit('update:chatTemperature', $event)"
          @update:chat-max-tokens="emit('update:chatMaxTokens', $event)"
          @update:chat-reasoning-effort="emit('update:chatReasoningEffort', $event)"
          @update:chat-include-history="emit('update:chatIncludeHistory', $event)"
          @select-mode="emit('selectMode', $event)"
          @open-custom-aspect-dialog="customAspectRatioDialogOpen = true"
          @add-files="addFiles"
          @add-reference-link="emit('addReferenceLink', $event)"
          @remove-image-attachment="emit('removeImageAttachment', $event)"
          @remove-chat-document="emit('removeChatDocument', $event)"
          @remove-reference-attachment="emit('removeReferenceAttachment', $event)"
          @retry-reference-upload="emit('retryReferenceUpload', $event)"
          @reload-groups="emit('reloadGroups')"
          @reload-models="emit('reloadModels')"
          @submit="emit('submit')"
          @stop-chat="emit('stopChat')"
        />

        <p v-if="!hasMessages" class="mx-auto mt-3.5 max-w-2xl text-center text-xs leading-5 text-gray-400 dark:text-gray-500">
          {{ selectedModeId === 'chat' && canUpload ? uploadHint : t('mediaStudio.composer.shortHint') }}
        </p>
      </div>
    </div>

    <Teleport to="body">
      <MediaStudioCustomResolutionDialog
        :visible="customAspectRatioDialogOpen"
        @close="customAspectRatioDialogOpen = false"
        @save="handleCustomResolutionSave"
      />
    </Teleport>

    <MediaStudioLightbox
      :visible="lightboxVisible"
      :images="lightboxImages"
      :initial-index="lightboxIndex"
      :image-output-supported="imageOutputSupported"
      @close="lightboxVisible = false"
      @edit="startImageEdit"
    />
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import { CHAT_UPLOAD_ACCEPT, type MediaStudioChatDocument } from '../../data/datasources/mediaStudioChatDocuments'
import MediaStudioComposer from '@/features/media-studio/presentation/widgets/MediaStudioComposer.vue'
import MediaStudioCustomResolutionDialog from '@/features/media-studio/presentation/widgets/MediaStudioCustomResolutionDialog.vue'
import MediaStudioJobBar from '@/features/media-studio/presentation/widgets/MediaStudioJobBar.vue'
import MediaStudioLightbox from '@/features/media-studio/presentation/widgets/MediaStudioLightbox.vue'
import MediaStudioMessageList from '@/features/media-studio/presentation/widgets/MediaStudioMessageList.vue'
import type { GPTImageOutputOptions } from '@/core/utils/gptImageOutput'
import {
  mediaStudioKindEnabled,
  mediaStudioUploadAccept,
  type MediaStudioGroupOption,
  type MediaStudioParameterControl,
  type MediaStudioReasoningEffort,
  type MediaStudioResolvedLimits,
  type MediaStudioVideoAspectRatio,
  type MediaStudioVideoResolution,
  type ModelAttributeField,
  type ModelAttributeValues,
} from '@/features/media-studio/data/datasources/mediaStudioDatasource'
import type {
  MediaStudioAttachmentRejection,
  MediaStudioImageAttachment,
  MediaStudioImageAttachmentLimits,
  MediaStudioReferenceAttachment,
  MediaStudioReferenceLimits,
} from '@/features/media-studio/presentation/composables/useMediaStudioAttachments'
import type {
  MediaStudioConversation,
  MediaStudioGeneratedImagePreview,
  MediaStudioImageAspectRatio,
  MediaStudioImageResolution,
  MediaStudioMessage,
  MediaStudioModelOption,
  MediaStudioParameterOption,
} from '@/features/media-studio/presentation/composables/useMediaStudioController'
import type { MediaStudioJobView } from '@/features/media-studio/presentation/composables/useMediaStudioJobs'
import type { MediaStudioMode, MediaStudioModeId } from '@/features/media-studio/presentation/composables/useMediaStudioPreview'

const props = withDefaults(defineProps<{
  modes: MediaStudioMode[]
  selectedMode: MediaStudioMode
  selectedModeId: MediaStudioModeId
  prompt: string
  selectedGroupId: number
  model: string
  modelSelectionLocked: boolean
  imageResolution: MediaStudioImageResolution
  imageAspectRatio: MediaStudioImageAspectRatio
  customImageAspectRatios: string[]
  quality: string
  complexity?: 'low' | 'medium' | 'high'
  imageOutput?: GPTImageOutputOptions
  imageOutputSupported?: boolean
  count: number
  resolution: MediaStudioVideoResolution
  videoAspectRatio: MediaStudioVideoAspectRatio
  duration: number
  chatgptAppImages?: boolean
  imageQualityOptions: MediaStudioParameterOption[]
  imageComplexityOptions?: readonly ('low' | 'medium' | 'high')[]
  groupOptions: MediaStudioGroupOption[]
  loadingGroups: boolean
  groupLoadError: string
  imageAttachments: MediaStudioImageAttachment[]
  chatDocuments: MediaStudioChatDocument[]
  imageAttachmentLimits: MediaStudioImageAttachmentLimits
  referenceAttachments: MediaStudioReferenceAttachment[]
  referenceLimits: MediaStudioReferenceLimits
  modelLimits: MediaStudioResolvedLimits
  storageAvailable: boolean
  attachmentRejection: MediaStudioAttachmentRejection | null
  modelOptions: MediaStudioModelOption[]
  attributeFields: ModelAttributeField[]
  attributeValues: ModelAttributeValues
  hiddenParameterControls: MediaStudioParameterControl[]
  loadingModels: boolean
  modelLoadError: string
  conversation: MediaStudioConversation
  hasMessages: boolean
  jobs: MediaStudioJobView[]
  canSubmit: boolean
  submitting: boolean
  submitError: string
  estimatedCost: number | null
  estimatedCurrency: string
  estimateLoading: boolean
  estimateError: string
  showScrollToBottom?: boolean
  favoriteItemIDs?: string[]
  chatSystemPrompt?: string
  chatTemperature?: number | null
  chatMaxTokens?: number | null
  chatReasoningEffort?: MediaStudioReasoningEffort
  chatIncludeHistory?: boolean
  activeChatTurnCount?: number
  isChatStreaming?: boolean
}>(), {
  showScrollToBottom: false,
  favoriteItemIDs: () => [],
  chatSystemPrompt: '',
  chatTemperature: null,
  chatMaxTokens: null,
  chatReasoningEffort: '',
  chatIncludeHistory: true,
  activeChatTurnCount: 0,
  isChatStreaming: false,
})

const emit = defineEmits<{
  'update:prompt': [value: string]
  'update:selectedGroupId': [value: number]
  'update:model': [value: string]
  'update:imageResolution': [value: MediaStudioImageResolution]
  'update:imageAspectRatio': [value: MediaStudioImageAspectRatio]
  addCustomImageAspectRatio: [value: string]
  'update:quality': [value: string]
  'update:complexity': [value: 'low' | 'medium' | 'high']
  'update:imageOutput': [value: GPTImageOutputOptions]
  'update:count': [value: number]
  'update:resolution': [value: MediaStudioVideoResolution]
  'update:videoAspectRatio': [value: MediaStudioVideoAspectRatio]
  'update:duration': [value: number]
  'update:attribute': [payload: { key: string; value: string | number | boolean | undefined }]
  'update:chatSystemPrompt': [value: string]
  'update:chatTemperature': [value: number | null]
  'update:chatMaxTokens': [value: number | null]
  'update:chatReasoningEffort': [value: MediaStudioReasoningEffort]
  'update:chatIncludeHistory': [value: boolean]
  selectMode: [id: MediaStudioModeId]
  reloadGroups: []
  addImageAttachments: [files: File[]]
  removeImageAttachment: [id: string]
  removeChatDocument: [id: string]
  addReferenceAttachments: [files: File[]]
  addReferenceLink: [attachment: MediaStudioReferenceAttachment]
  removeReferenceAttachment: [id: string]
  retryReferenceUpload: [id: string]
  reloadModels: []
  submit: []
  stopChat: []
  retry: [message: MediaStudioMessage]
  reuseParams: [message: MediaStudioMessage]
  toggleFavorite: [payload: { messageId: string; imageId: string }]
  scrollToBottom: []
  delete: [messageIDs: string[]]
  editImage: [image: MediaStudioGeneratedImagePreview]
}>()

const { t } = useI18n()
const composerRef = ref<InstanceType<typeof MediaStudioComposer> | null>(null)
const draggingPage = ref(false)
let dragDepth = 0
const customAspectRatioDialogOpen = ref(false)
const selectionMode = ref(false)
const selectedMessageIDs = ref<string[]>([])
const lightboxVisible = ref(false)
const lightboxImages = ref<MediaStudioGeneratedImagePreview[]>([])
const lightboxIndex = ref(0)

const jobBarJobs = computed(() => props.jobs.filter(job => job.status !== 'completed'))

const allMessagesSelected = computed(() => (
  props.conversation.messages.length > 0 &&
  props.conversation.messages.every(message => selectedMessageIDs.value.includes(message.id))
))

const compactStarters = computed(() => props.selectedModeId === 'chat' || props.selectedModeId === 'video')
const emptyGreeting = computed(() => (
  props.selectedModeId === 'chat'
    ? t('mediaStudio.chat.greeting')
    : t('mediaStudio.composer.greeting')
))

const starterCards = computed(() => {
  const mode = props.selectedModeId
  return ['a', 'b', 'c'].map(key => ({
    id: `${mode}-${key}`,
    title: t(`mediaStudio.starters.${mode}.${key}.title`),
    prompt: t(`mediaStudio.starters.${mode}.${key}.prompt`),
  }))
})

const uploadAccept = computed(() => {
  if (props.selectedModeId === 'chat') return CHAT_UPLOAD_ACCEPT
  return props.selectedModeId === 'video' ? mediaStudioUploadAccept(props.modelLimits) : 'image/*'
})

const modeUploadEnabled = computed(() => {
  if (props.selectedModeId !== 'video') return mediaStudioKindEnabled(props.modelLimits, 'image')
  return props.referenceLimits.enabled.length > 0
})

const canUpload = computed(() => props.storageAvailable && modeUploadEnabled.value &&
  !(props.selectedModeId === 'video' && props.modelLimits.referenceURLsOnly))

const uploadHint = computed(() => {
  if (!props.storageAvailable) return t('mediaStudio.composer.upload.storageUnavailable')
  if (!props.modelLimits.allowUpload) return t('mediaStudio.composer.upload.disabled')
  if (!modeUploadEnabled.value) return t('mediaStudio.composer.upload.noTypes')
  if (props.selectedModeId === 'video' && props.modelLimits.videoResolutions?.length) {
    return t('mediaStudio.composer.upload.arkHint')
  }
  if (props.selectedModeId === 'chat') return t('mediaStudio.chat.uploadHint', {
    count: props.imageAttachmentLimits.maxFiles,
    size: props.imageAttachmentLimits.maxFileSizeBytes / (1024 * 1024),
    total: props.imageAttachmentLimits.maxTotalBytes / (1024 * 1024),
  })
  return t('mediaStudio.composer.upload.addHint')
})

const uploadBadge = computed(() => {
  if (!canUpload.value) return ''
  if (props.selectedModeId === 'image' || props.selectedModeId === 'chat') {
    const count = props.imageAttachments.length + props.chatDocuments.length
    return count ? `${count}/${props.imageAttachmentLimits.maxFiles}` : ''
  }
  const capacity = props.referenceLimits.enabled
    .reduce((total, kind) => total + props.referenceLimits.maxFiles[kind], 0)
  return capacity > 0 && props.referenceAttachments.length > 0
    ? `${props.referenceAttachments.length}/${capacity}`
    : ''
})

watch(() => props.conversation.id, () => exitSelectionMode())

function applyStarterPrompt(text: string) {
  emit('update:prompt', text)
  composerRef.value?.focusInput()
}

function openLightbox(payload: { images: MediaStudioGeneratedImagePreview[]; index: number }) {
  lightboxImages.value = payload.images
  lightboxIndex.value = payload.index
  lightboxVisible.value = true
}

function startImageEdit(image: MediaStudioGeneratedImagePreview) {
  emit('editImage', image)
  composerRef.value?.focusInput()
}

function handleReuseParams(message: MediaStudioMessage) {
  emit('reuseParams', message)
  composerRef.value?.focusInput()
}

function addFiles(files: File[]) {
  if (!canUpload.value || files.length === 0) return
  if (props.selectedModeId === 'image' || props.selectedModeId === 'chat') {
    emit('addImageAttachments', files)
    return
  }
  emit('addReferenceAttachments', files)
}

function hasDraggedFiles(event: DragEvent): boolean {
  return Array.from(event.dataTransfer?.types || []).includes('Files')
}

function handlePageDragEnter(event: DragEvent) {
  if (!canUpload.value || !hasDraggedFiles(event)) return
  dragDepth += 1
  draggingPage.value = true
}

function handlePageDragOver(event: DragEvent) {
  if (canUpload.value && hasDraggedFiles(event)) draggingPage.value = true
}

function handlePageDragLeave(event: DragEvent) {
  if (!hasDraggedFiles(event)) return
  dragDepth = Math.max(0, dragDepth - 1)
  if (dragDepth === 0) draggingPage.value = false
}

function handlePageDrop(event: DragEvent) {
  dragDepth = 0
  draggingPage.value = false
  if (!canUpload.value) return
  addFiles(Array.from(event.dataTransfer?.files || []))
}

function handlePaste(event: ClipboardEvent) {
  if (!canUpload.value) return
  const chat = props.selectedModeId === 'chat'
  if (!chat && !mediaStudioKindEnabled(props.modelLimits, 'image')) return
  const clipboard = event.clipboardData
  const pasted = clipboard?.files?.length
    ? Array.from(clipboard.files)
    : Array.from(clipboard?.items || [])
      .filter(item => item.kind === 'file')
      .map(item => item.getAsFile())
      .filter((file): file is File => Boolean(file))
  const files = pasted.filter(file => chat || file.type.startsWith('image/'))
  if (files.length === 0) return
  event.preventDefault()
  addFiles(files)
}

function selectMessage(messageID: string) {
  selectionMode.value = true
  selectedMessageIDs.value = selectedMessageIDs.value.includes(messageID)
    ? selectedMessageIDs.value.filter(id => id !== messageID)
    : [...selectedMessageIDs.value, messageID]
}

function toggleSelectAll() {
  selectedMessageIDs.value = allMessagesSelected.value
    ? []
    : props.conversation.messages.map(message => message.id)
}

function exitSelectionMode() {
  selectionMode.value = false
  selectedMessageIDs.value = []
}

function deleteSelected() {
  if (selectedMessageIDs.value.length === 0) return
  emit('delete', [...selectedMessageIDs.value])
  exitSelectionMode()
}

function retryJob(messageId: string) {
  const message = props.conversation.messages.find(item => item.id === messageId)
  if (message) emit('retry', message)
}

function focusJob(messageId: string) {
  const element = document.getElementById(`media-studio-message-${messageId}`)
  element?.scrollIntoView({ behavior: 'smooth', block: 'center' })
}

function handleCustomResolutionSave(value: string) {
  emit('addCustomImageAspectRatio', value)
  customAspectRatioDialogOpen.value = false
}

onMounted(() => document.addEventListener('paste', handlePaste))
onUnmounted(() => document.removeEventListener('paste', handlePaste))
</script>

<style scoped>
.session-action {
  @apply inline-flex h-9 items-center gap-2 rounded-xl border border-gray-200 bg-white/85 px-3 text-sm font-medium text-gray-700 shadow-sm transition hover:border-primary-300 hover:bg-white disabled:cursor-not-allowed disabled:opacity-50 dark:border-dark-700 dark:bg-dark-900/80 dark:text-gray-200 dark:hover:border-primary-500/40 dark:hover:bg-dark-800;
}

.icon-action {
  @apply inline-flex h-9 w-9 items-center justify-center rounded-xl border border-gray-200 bg-white/85 text-gray-700 shadow-sm transition hover:border-primary-300 hover:bg-white dark:border-dark-700 dark:bg-dark-900/80 dark:text-gray-200 dark:hover:border-primary-500/40 dark:hover:bg-dark-800;
}
</style>
