<template>
  <div v-if="hasMessages" class="mx-auto flex w-full max-w-5xl flex-1 flex-col gap-5 overflow-hidden px-1 pb-5">
    <article
      v-for="message in conversation.messages"
      :id="`media-studio-message-${message.id}`"
      :key="message.id"
      class="group flex scroll-mt-24"
      :class="message.role === 'user' ? 'justify-end' : 'justify-start'"
    >
      <div
        class="relative max-w-[min(780px,94%)] rounded-[1.35rem] border px-4 py-3 shadow-sm transition-colors"
        :class="message.role === 'user'
          ? 'border-primary-200/80 bg-primary-50/70 text-gray-900 dark:border-primary-500/30 dark:bg-primary-950/35 dark:text-gray-100'
          : 'border-gray-200/90 bg-white/92 text-gray-900 dark:border-dark-700 dark:bg-dark-900/90 dark:text-gray-100'"
      >
        <!-- Multi-select toggle -->
        <button
          type="button"
          class="message-select-button"
          :class="[
            message.role === 'user' ? '-left-2' : '-right-2',
            selectedMessageIDs.includes(message.id) ? 'message-select-button-active' : '',
          ]"
          :aria-label="t('mediaStudio.session.selectMessage')"
          :aria-pressed="selectedMessageIDs.includes(message.id)"
          @click="emit('selectMessage', message.id)"
        >
          <Icon v-if="selectedMessageIDs.includes(message.id)" name="check" size="xs" />
          <span v-else class="h-1.5 w-1.5 rounded-full bg-current opacity-40"></span>
        </button>

        <!-- Header -->
        <div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
          <div class="flex min-w-0 items-center gap-2" :class="{ 'max-sm:contents': message.mode === 'video' }">
            <span
              class="inline-flex shrink-0 items-center gap-1 text-xs font-semibold"
              :class="message.role === 'user' ? 'text-primary-700 dark:text-primary-300' : 'text-gray-700 dark:text-gray-200'"
            >
              <Icon
                v-if="message.role === 'assistant'"
                :name="message.mode === 'chat' ? 'chatBubble' : message.mode === 'video' ? 'play' : 'sparkles'"
                size="xs"
                class="text-primary-500"
              />
              {{ message.role === 'user' ? t('mediaStudio.session.you') : t('mediaStudio.session.studio') }}
            </span>

            <!-- Long model names should not hide the settled amount on mobile. -->
            <span
              v-if="message.role === 'assistant'"
              class="text-[11px] text-gray-500 dark:text-gray-400"
              :class="message.mode === 'video' ? 'max-sm:order-last max-sm:basis-full max-sm:[overflow-wrap:anywhere] sm:truncate' : 'truncate'"
              :title="metaLine(message)"
              data-testid="assistant-meta-line"
            >
              {{ metaLine(message) }}
            </span>
          </div>
          <span class="shrink-0 text-[11px] text-gray-400 dark:text-gray-500">
            {{ formatMediaStudioTime(message.createdAt, locale) }}
          </span>
        </div>

        <!-- User bubble body -->
        <template v-if="message.role === 'user'">
          <p v-if="message.prompt" class="mt-2 whitespace-pre-wrap text-sm leading-6">
            {{ message.prompt }}
          </p>
          <div v-if="message.inputImages?.length || message.inputDocuments?.length" class="mt-2.5 flex flex-wrap gap-2">
            <MediaStudioDocumentCard v-for="doc in message.inputDocuments" :key="doc.id" :document="doc" />
            <button
              v-for="(image, idx) in message.inputImages"
              :key="image.id"
              type="button"
              class="h-16 w-16 overflow-hidden rounded-xl border border-black/10 transition hover:opacity-90 dark:border-white/15"
              @click="emit('openLightbox', { images: message.inputImages ?? [], index: idx })"
            >
              <img :src="image.src" :alt="image.name" class="h-full w-full object-cover" loading="lazy" />
            </button>
          </div>
          <div v-if="message.inputReferences?.length" class="mt-2.5 flex flex-wrap gap-2">
            <div
              v-for="reference in message.inputReferences"
              :key="reference.id"
              class="overflow-hidden rounded-xl border border-black/10 bg-gray-50 dark:border-white/15 dark:bg-dark-800"
              :class="reference.mimeType === 'text/uri-list' ? 'flex h-8 max-w-[13rem] items-center gap-1.5 px-2.5' : 'h-16 w-16'"
              :title="reference.name"
            >
              <template v-if="reference.mimeType === 'text/uri-list'">
                <Icon name="link" size="xs" class="shrink-0 text-primary-500" />
                <span class="truncate text-xs text-gray-700 dark:text-gray-200">{{ reference.name }}</span>
              </template>
              <img
                v-else-if="reference.kind === 'image'"
                :src="reference.src"
                :alt="reference.name"
                class="h-full w-full object-cover"
                loading="lazy"
              />
              <video
                v-else-if="reference.kind === 'video'"
                :src="reference.src"
                class="h-full w-full object-cover"
                muted
                playsinline
                preload="metadata"
              ></video>
              <div v-else class="flex h-full w-full flex-col items-center justify-center gap-1 px-1 text-center">
                <Icon name="play" size="sm" class="text-gray-400" />
                <span class="line-clamp-2 text-[10px] leading-tight text-gray-500 dark:text-gray-400">{{ reference.name }}</span>
              </div>
            </div>
          </div>
        </template>

        <!-- Assistant card body (no duplicated prompt!) -->
        <div v-else class="mt-2.5">
          <!-- Chat mode response -->
          <template v-if="message.mode === 'chat'">
            <div v-if="message.status === 'failed'" class="failed-box">
              <div class="flex items-start gap-2">
                <Icon name="exclamationCircle" size="sm" class="mt-0.5 flex-shrink-0" />
                <p class="min-w-0 flex-1">{{ errorText(message) }}</p>
                <button type="button" class="text-xs font-semibold underline underline-offset-4" @click="emit('retry', message)">
                  {{ t('mediaStudio.session.retry') }}
                </button>
              </div>
            </div>
            <template v-else>
              <details
                v-if="message.reasoning"
                class="mb-2.5 rounded-xl border border-gray-200/80 bg-gray-50/80 px-3 py-2 text-xs text-gray-600 dark:border-dark-700 dark:bg-dark-800/70 dark:text-gray-300"
              >
                <summary class="cursor-pointer select-none font-medium text-gray-500 hover:text-gray-800 dark:text-gray-400 dark:hover:text-gray-200">
                  {{ t('mediaStudio.chat.reasoningTitle') }}
                </summary>
                <p class="mt-2 whitespace-pre-wrap leading-5 text-gray-600 dark:text-gray-300">{{ message.reasoning }}</p>
              </details>

              <div
                v-if="message.content"
                class="ms-markdown text-sm leading-6 text-gray-800 dark:text-gray-100"
                @click="handleMarkdownClick"
                v-html="renderMediaStudioMarkdown(message.content)"
              />
              <div
                v-else-if="message.status === 'processing' || message.status === 'queued'"
                class="flex items-center gap-2 py-1 text-xs text-primary-600 dark:text-primary-400"
              >
                <span class="inline-block h-2 w-2 animate-pulse rounded-full bg-primary-500"></span>
                <span>{{ t('mediaStudio.chat.thinking') }}</span>
              </div>

              <div
                v-if="message.status === 'processing' && message.content"
                class="mt-1 inline-block h-3.5 w-1.5 animate-pulse rounded-sm bg-primary-500 align-middle"
              />

              <div
                v-if="message.status === 'completed'"
                class="mt-2.5 flex flex-wrap items-center gap-1.5 border-t border-gray-100 pt-2 dark:border-dark-800"
              >
                <button
                  type="button"
                  class="chat-footer-btn"
                  @click="copyChatContent(message)"
                >
                  <Icon :name="copiedMessageId === message.id ? 'check' : 'copy'" size="xs" />
                  <span>{{ copiedMessageId === message.id ? t('mediaStudio.chat.copied') : t('mediaStudio.chat.copy') }}</span>
                </button>
                <button
                  type="button"
                  class="chat-footer-btn"
                  @click="emit('retry', message)"
                >
                  <Icon name="refresh" size="xs" />
                  <span>{{ t('mediaStudio.chat.regenerate') }}</span>
                </button>
              </div>
            </template>
          </template>

          <!-- Image generating -->
          <div
            v-else-if="message.mode === 'image' && (message.status === 'processing' || message.status === 'queued')"
            class="grid gap-3"
            :class="imageGridClass(message)"
          >
            <button
              v-for="(image, idx) in message.images || []"
              :key="image.id"
              type="button"
              class="group mx-auto w-full cursor-zoom-in overflow-hidden rounded-2xl border border-gray-200 bg-gray-50 text-left dark:border-dark-700 dark:bg-dark-800"
              :style="frameForImage(message)"
              :aria-label="t('mediaStudio.session.enlargeImage')"
              @click="emit('openLightbox', { images: message.images || [], index: idx })"
            >
              <img
                :src="image.src"
                :alt="image.revisedPrompt || message.prompt"
                referrerpolicy="no-referrer"
                class="w-full object-cover transition duration-200 group-hover:scale-[1.02]"
                :style="frameForImage(message)"
              />
            </button>
            <div
              v-for="index in Math.max((message.count || 1) - (message.images?.length || 0), 0)"
              :key="`pending-${index}`"
              class="generating-frame mx-auto w-full"
              :style="frameForImage(message)"
            >
              <div class="generating-glow"></div>
              <div class="generating-shimmer"></div>
            </div>
          </div>

          <!-- Video generating -->
          <div
            v-else-if="message.status === 'processing' || message.status === 'queued'"
            class="flex justify-center"
          >
            <div class="generating-frame relative w-full" :style="frameForVideo(message)">
              <div class="generating-glow"></div>
              <div class="generating-shimmer"></div>
              <div class="absolute inset-x-4 bottom-4 z-10">
                <div class="h-2 overflow-hidden rounded-full bg-white/60 dark:bg-dark-800/80">
                  <div
                    class="generating-progress h-full rounded-full transition-[width] duration-500"
                    :style="{ width: `${videoProgress(message)}%` }"
                  ></div>
                </div>
              </div>
            </div>
          </div>

          <!-- Completed images with full action bar (Download / Edit / Reuse / Favorite) -->
          <div
            v-else-if="message.status === 'completed' && message.mode === 'image' && message.images?.length"
            class="grid gap-3"
            :class="imageGridClass(message)"
          >
            <div
              v-for="(image, idx) in message.images"
              :key="image.id"
              class="image-preview-card group relative mx-auto w-full overflow-hidden rounded-2xl border border-gray-200 bg-gray-50 dark:border-dark-700 dark:bg-dark-800"
              :style="frameForImage(message)"
            >
              <button
                type="button"
                class="block w-full cursor-zoom-in text-left"
                :aria-label="t('mediaStudio.session.enlargeImage')"
                @click="emit('openLightbox', { images: message.images || [], index: idx })"
              >
                <img
                  :src="image.src"
                  :alt="image.revisedPrompt || message.prompt"
                  referrerpolicy="no-referrer"
                  class="w-full object-cover transition duration-200 group-hover:scale-[1.02]"
                  :style="frameForImage(message)"
                />
              </button>

              <div class="media-card-actions" data-testid="image-card-actions">
                <button
                  type="button"
                  class="media-action-btn"
                  :title="t('mediaStudio.gallery.actions.download')"
                  :aria-label="t('mediaStudio.gallery.actions.download')"
                  @click.stop="downloadImage(image)"
                >
                  <Icon name="download" size="xs" />
                </button>
                <button
                  v-if="!(imageOutputSupported && image.mimeType === 'image/svg+xml')"
                  type="button"
                  class="media-action-btn"
                  :title="t('mediaStudio.session.editImage')"
                  :aria-label="t('mediaStudio.session.editImage')"
                  @click.stop="emit('editImage', image)"
                >
                  <Icon name="edit" size="xs" />
                </button>
                <button
                  type="button"
                  class="media-action-btn"
                  :title="t('mediaStudio.session.reuseParams')"
                  :aria-label="t('mediaStudio.session.reuseParams')"
                  @click.stop="emit('reuseParams', message)"
                >
                  <Icon name="sparkles" size="xs" />
                </button>
                <button
                  type="button"
                  class="media-action-btn"
                  :class="isFavorited(message.id, image.id) ? '!bg-amber-500/90 !text-white' : ''"
                  :title="isFavorited(message.id, image.id) ? t('mediaStudio.gallery.actions.unfavorite') : t('mediaStudio.gallery.actions.favorite')"
                  :aria-label="isFavorited(message.id, image.id) ? t('mediaStudio.gallery.actions.unfavorite') : t('mediaStudio.gallery.actions.favorite')"
                  @click.stop="emit('toggleFavorite', { messageId: message.id, imageId: image.id })"
                >
                  <Icon name="badge" size="xs" />
                </button>
              </div>
            </div>
          </div>

          <!-- Completed video with actions -->
          <div
            v-else-if="message.status === 'completed' && message.mode === 'video' && message.video?.src"
            class="space-y-2"
          >
            <div
              class="mx-auto flex w-full justify-center overflow-hidden rounded-2xl border border-gray-200 bg-black dark:border-dark-700"
              :style="frameForVideo(message)"
            >
              <video
                :src="message.video.src"
                :type="message.video.mimeType"
                class="h-full w-full object-contain"
                controls
                playsinline
                preload="metadata"
              ></video>
            </div>
            <div class="flex flex-wrap items-center gap-1.5">
              <button type="button" class="chat-footer-btn" @click="downloadVideo(message)">
                <Icon name="download" size="xs" />
                <span>{{ t('mediaStudio.gallery.actions.download') }}</span>
              </button>
              <button type="button" class="chat-footer-btn" @click="emit('reuseParams', message)">
                <Icon name="sparkles" size="xs" />
                <span>{{ t('mediaStudio.session.reuseParams') }}</span>
              </button>
              <button
                type="button"
                class="chat-footer-btn"
                :class="isFavorited(message.id, 'video') ? '!border-amber-300 !bg-amber-50 !text-amber-700 dark:!border-amber-500/40 dark:!bg-amber-500/15 dark:!text-amber-300' : ''"
                @click="emit('toggleFavorite', { messageId: message.id, imageId: 'video' })"
              >
                <Icon name="badge" size="xs" />
                <span>{{ isFavorited(message.id, 'video') ? t('mediaStudio.gallery.actions.unfavorite') : t('mediaStudio.gallery.actions.favorite') }}</span>
              </button>
            </div>
          </div>

          <!-- Failed media generation -->
          <div v-else-if="message.status === 'failed'" class="failed-box">
            <div class="flex items-start gap-2">
              <Icon name="exclamationCircle" size="sm" class="mt-0.5 flex-shrink-0" />
              <p class="min-w-0 flex-1">{{ errorText(message) }}</p>
              <button type="button" class="text-xs font-semibold underline underline-offset-4" @click="emit('retry', message)">
                {{ message.videoPollInterrupted ? t('mediaStudio.session.resumePolling') : t('mediaStudio.session.retry') }}
              </button>
            </div>
          </div>

          <!-- Empty completed fallback -->
          <div
            v-else-if="message.status === 'completed'"
            class="rounded-2xl border border-gray-200 bg-gray-50 px-3 py-2 text-sm text-gray-600 dark:border-dark-700 dark:bg-dark-800 dark:text-gray-300"
          >
            <template v-if="message.mode === 'video' && message.taskId && message.groupId && message.model">
              <p v-if="message.loadingVideo" role="status">{{ t('mediaStudio.session.loadingVideo') }}</p>
              <template v-else>
                <p>{{ t('mediaStudio.session.previewUnavailable') }}</p>
                <div class="mt-2 flex flex-wrap gap-2">
                  <button type="button" class="chat-footer-btn" @click="emit('retry', message)">
                    <Icon name="refresh" size="xs" />
                    {{ t('mediaStudio.session.reloadVideo') }}
                  </button>
                  <a
                    v-if="message.videoDownloadURL"
                    :href="message.videoDownloadURL"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="chat-footer-btn"
                  >
                    <Icon name="download" size="xs" />
                    {{ t('mediaStudio.session.openVideo') }}
                  </a>
                </div>
              </template>
            </template>
            <template v-else>{{ message.mode === 'video' ? t('mediaStudio.session.noVideoResult') : t('mediaStudio.session.noImageResult') }}</template>
          </div>
        </div>
      </div>
    </article>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import MediaStudioDocumentCard from './MediaStudioDocumentCard.vue'
import type {
  MediaStudioConversation,
  MediaStudioGeneratedImagePreview,
  MediaStudioImageAspectRatio,
  MediaStudioImageResolution,
  MediaStudioMessage,
} from '@/features/media-studio/presentation/composables/useMediaStudioController'
import type {
  MediaStudioVideoAspectRatio,
  MediaStudioVideoResolution,
} from '@/features/media-studio/data/datasources/mediaStudioDatasource'
import {
  downloadMediaSource,
  formatMediaStudioError,
  formatMediaStudioTime,
  imageFrameStyle,
  mediaExtensionForMime,
  messageMetaParts,
  videoFrameStyle,
} from '@/features/media-studio/presentation/utils/mediaStudioFormatters'
import { renderMediaStudioMarkdown } from '@/features/media-studio/presentation/utils/mediaStudioMarkdown'

const props = defineProps<{
  conversation: MediaStudioConversation
  hasMessages: boolean
  model: string
  imageResolution: MediaStudioImageResolution
  imageAspectRatio: MediaStudioImageAspectRatio
  resolution: MediaStudioVideoResolution
  videoAspectRatio: MediaStudioVideoAspectRatio
  duration: number
  imageOutputSupported?: boolean
  selectedMessageIDs: string[]
  favoriteItemIDs: string[]
}>()

const emit = defineEmits<{
  selectMessage: [messageId: string]
  openLightbox: [payload: { images: MediaStudioGeneratedImagePreview[]; index: number }]
  editImage: [image: MediaStudioGeneratedImagePreview]
  reuseParams: [message: MediaStudioMessage]
  toggleFavorite: [payload: { messageId: string; imageId: string }]
  retry: [message: MediaStudioMessage]
}>()

const { t, locale } = useI18n()
const copiedMessageId = ref('')
let copyResetTimer: ReturnType<typeof setTimeout> | null = null

function metaLine(message: MediaStudioMessage): string {
  return messageMetaParts(
    message,
    {
      model: props.model,
      imageResolution: props.imageResolution,
      imageAspectRatio: props.imageAspectRatio,
      resolution: props.resolution,
      videoAspectRatio: props.videoAspectRatio,
      duration: props.duration,
    },
    t,
  ).join(' · ')
}

function errorText(message: MediaStudioMessage): string {
  return formatMediaStudioError(t, message.errorCode, message.error)
}

function frameForImage(message: MediaStudioMessage) {
  return imageFrameStyle(message.imageAspectRatio || props.imageAspectRatio, '1:1')
}

function frameForVideo(message: MediaStudioMessage) {
  return videoFrameStyle(message.aspectRatio || props.videoAspectRatio, '16:9')
}

function imageGridClass(message: MediaStudioMessage): string {
  return (message.count || 1) > 1 ? 'sm:grid-cols-2' : ''
}

function videoProgress(message: MediaStudioMessage): number {
  const value = message.progress
  if (typeof value !== 'number' || !Number.isFinite(value)) return 0
  return Math.min(100, Math.max(0, Math.round(value)))
}

function isFavorited(messageId: string, suffix: string): boolean {
  return props.favoriteItemIDs.includes(`gallery_${messageId}_${suffix}`)
}

function downloadImage(image: MediaStudioGeneratedImagePreview) {
  const ext = mediaExtensionForMime(image.mimeType, 'png')
  downloadMediaSource(image.url || image.src, `media-studio-${image.id}.${ext}`)
}

function downloadVideo(message: MediaStudioMessage) {
  if (!message.video?.src) return
  const ext = mediaExtensionForMime(message.video.mimeType, 'mp4')
  downloadMediaSource(message.video.src, `media-studio-${message.id}.${ext}`)
}

async function copyChatContent(message: MediaStudioMessage) {
  const text = message.content || ''
  if (!text || typeof navigator === 'undefined' || !navigator.clipboard) return
  try {
    await navigator.clipboard.writeText(text)
    copiedMessageId.value = message.id
    if (copyResetTimer) clearTimeout(copyResetTimer)
    copyResetTimer = setTimeout(() => { copiedMessageId.value = '' }, 1800)
  } catch {
    // Ignore clipboard rejection in restricted contexts.
  }
}

async function handleMarkdownClick(event: MouseEvent) {
  const target = event.target as HTMLElement | null
  const button = target?.closest<HTMLButtonElement>('[data-copy-code="1"]')
  if (!button) return
  const code = button.closest('.ms-code-block')?.querySelector('pre code')?.textContent ?? ''
  if (!code || typeof navigator === 'undefined' || !navigator.clipboard) return
  try {
    await navigator.clipboard.writeText(code)
    const original = button.textContent
    button.textContent = t('mediaStudio.chat.copied')
    setTimeout(() => { button.textContent = original || 'Copy' }, 1500)
  } catch {
    // Ignore clipboard rejection.
  }
}
</script>

<style scoped>
.failed-box {
  @apply rounded-2xl border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-200;
}

.message-select-button {
  @apply absolute -top-2 inline-flex h-5 w-5 items-center justify-center rounded-full border border-gray-200 bg-white/90 text-gray-500 opacity-0 shadow-sm transition hover:border-primary-400 hover:text-primary-600 focus-visible:opacity-100 dark:border-dark-700 dark:bg-dark-900/90 dark:text-gray-400 dark:hover:border-primary-400 dark:hover:text-primary-300;
}

.group:hover .message-select-button,
.group:focus-within .message-select-button {
  opacity: 1;
}

.message-select-button-active {
  @apply border-primary-500 bg-primary-50 text-primary-600 opacity-100 dark:border-primary-400 dark:bg-primary-500/15 dark:text-primary-300;
}

.media-card-actions {
  @apply absolute bottom-2 right-2 flex items-center gap-1 rounded-full bg-black/55 p-1 opacity-0 backdrop-blur-sm transition-opacity duration-150;
}

.image-preview-card:hover .media-card-actions,
.image-preview-card:focus-within .media-card-actions {
  opacity: 1;
}

@media (hover: none) {
  .media-card-actions {
    opacity: 0.92;
  }
}

.media-action-btn {
  @apply inline-flex h-7 w-7 items-center justify-center rounded-full bg-white/15 text-white transition hover:bg-primary-500 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-400;
}

.chat-footer-btn {
  @apply inline-flex items-center gap-1 rounded-lg border border-gray-200 bg-gray-50/70 px-2 py-1 text-[11px] font-medium text-gray-600 transition hover:border-primary-300 hover:bg-primary-50/60 hover:text-primary-700 dark:border-dark-700 dark:bg-dark-800/70 dark:text-gray-300 dark:hover:border-primary-500/40 dark:hover:bg-primary-500/10 dark:hover:text-primary-300;
}

/* 轻量低开销生成中占位：无大半径 blur / backdrop-filter，仅使用预柔化渐变平移 */
.generating-frame {
  @apply relative overflow-hidden rounded-2xl border border-primary-200/70 bg-gray-50 dark:border-primary-500/20 dark:bg-dark-900;
  isolation: isolate;
}

.generating-glow {
  position: absolute;
  inset: 0;
  background:
    radial-gradient(circle at 22% 28%, rgba(20, 184, 166, 0.28), transparent 55%),
    radial-gradient(circle at 78% 70%, rgba(56, 189, 248, 0.24), transparent 55%),
    radial-gradient(circle at 52% 45%, rgba(167, 139, 250, 0.18), transparent 60%);
  background-size: 160% 160%;
  animation: generating-drift 6s ease-in-out infinite alternate;
}

.generating-shimmer {
  position: absolute;
  inset: 0;
  background: linear-gradient(
    110deg,
    transparent 20%,
    rgba(255, 255, 255, 0.35) 50%,
    transparent 80%
  );
  background-size: 220% 100%;
  animation: generating-shimmer-move 2.2s linear infinite;
  pointer-events: none;
}

:global(.dark) .generating-shimmer {
  background: linear-gradient(
    110deg,
    transparent 20%,
    rgba(45, 212, 191, 0.14) 50%,
    transparent 80%
  );
  background-size: 220% 100%;
}

.generating-progress {
  background-image: linear-gradient(90deg, #14b8a6, #2dd4bf, #38bdf8, #14b8a6);
  background-size: 200% 100%;
  animation: generating-shimmer-move 2.5s linear infinite;
}

@keyframes generating-drift {
  0% {
    background-position: 0% 25%;
  }
  100% {
    background-position: 100% 75%;
  }
}

@keyframes generating-shimmer-move {
  from {
    background-position: 200% 0;
  }
  to {
    background-position: -200% 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .generating-glow,
  .generating-shimmer,
  .generating-progress {
    animation: none;
  }
}

/* Markdown styling for chat mode */
.ms-markdown :deep(p) {
  @apply my-1.5 first:mt-0 last:mb-0;
}

.ms-markdown :deep(h1),
.ms-markdown :deep(h2),
.ms-markdown :deep(h3) {
  @apply mb-1.5 mt-3 font-semibold text-gray-900 dark:text-white;
}

.ms-markdown :deep(h1) { @apply text-base; }
.ms-markdown :deep(h2) { @apply text-[15px]; }
.ms-markdown :deep(h3) { @apply text-sm; }

.ms-markdown :deep(ul) {
  @apply my-1.5 list-disc space-y-1 pl-5;
}

.ms-markdown :deep(ol) {
  @apply my-1.5 list-decimal space-y-1 pl-5;
}

.ms-markdown :deep(blockquote) {
  @apply my-2 border-l-2 border-primary-400 pl-3 text-gray-600 dark:text-gray-300;
}

.ms-markdown :deep(a) {
  @apply text-primary-600 underline underline-offset-2 hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300;
}

.ms-markdown :deep(:not(pre) > code) {
  @apply rounded bg-gray-100 px-1.5 py-0.5 font-mono text-[12px] text-primary-700 dark:bg-dark-800 dark:text-primary-300;
}

.ms-markdown :deep(.ms-code-block) {
  @apply my-2.5 overflow-hidden rounded-xl border border-gray-200 bg-gray-950 text-gray-100 dark:border-dark-700;
}

.ms-markdown :deep(.ms-code-header) {
  @apply flex items-center justify-between border-b border-white/10 bg-white/5 px-3 py-1.5 text-[11px] text-gray-400;
}

.ms-markdown :deep(.ms-code-copy) {
  @apply rounded px-1.5 py-0.5 text-[11px] font-medium text-gray-300 transition hover:bg-white/10 hover:text-white;
}

.ms-markdown :deep(.ms-code-block pre) {
  @apply overflow-x-auto p-3 font-mono text-xs leading-5;
}

.ms-markdown :deep(table) {
  @apply my-2 w-full border-collapse text-xs;
}

.ms-markdown :deep(th),
.ms-markdown :deep(td) {
  @apply border border-gray-200 px-2.5 py-1.5 text-left dark:border-dark-700;
}

.ms-markdown :deep(th) {
  @apply bg-gray-50 font-semibold dark:bg-dark-800;
}
</style>
