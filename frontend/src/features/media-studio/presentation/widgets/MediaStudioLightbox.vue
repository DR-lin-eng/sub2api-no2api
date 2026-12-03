<template>
  <Teleport to="body">
    <div
      v-if="visible && currentImage"
      class="fixed inset-0 z-[100] flex flex-col items-center justify-center bg-black/85 p-4 backdrop-blur-sm sm:p-8"
      role="dialog"
      aria-modal="true"
      :aria-label="t('mediaStudio.session.enlargeImage')"
      data-testid="media-studio-lightbox"
      @click.self="close"
    >
      <!-- Top bar -->
      <div class="pointer-events-none absolute inset-x-4 top-4 z-10 flex items-center justify-between">
        <span
          v-if="images.length > 1"
          class="pointer-events-auto rounded-full bg-white/10 px-3 py-1 text-xs font-medium text-white backdrop-blur"
        >
          {{ currentIndex + 1 }} / {{ images.length }}
        </span>
        <span v-else></span>
        <div class="pointer-events-auto flex items-center gap-2">
          <button
            type="button"
            class="lightbox-btn"
            :title="zoomed ? t('mediaStudio.lightbox.zoomOut') : t('mediaStudio.lightbox.zoomIn')"
            @click="zoomed = !zoomed"
          >
            <Icon name="search" size="sm" />
            <span class="text-xs">{{ zoomed ? '100%' : '200%' }}</span>
          </button>
          <button
            type="button"
            class="lightbox-icon-btn"
            :aria-label="t('common.close')"
            @click="close"
          >
            <Icon name="x" size="md" />
          </button>
        </div>
      </div>

      <!-- Prev / Next arrows -->
      <button
        v-if="images.length > 1"
        type="button"
        class="lightbox-nav-btn left-4"
        :aria-label="t('mediaStudio.lightbox.prev')"
        @click.stop="step(-1)"
      >
        <Icon name="chevronLeft" size="md" />
      </button>
      <button
        v-if="images.length > 1"
        type="button"
        class="lightbox-nav-btn right-4"
        :aria-label="t('mediaStudio.lightbox.next')"
        @click.stop="step(1)"
      >
        <Icon name="chevronRight" size="md" />
      </button>

      <!-- Main preview -->
      <figure
        class="flex max-h-[calc(100vh-9rem)] max-w-full flex-col items-center gap-3 overflow-auto"
        @click.stop
      >
        <img
          :src="currentImage.url || currentImage.src"
          :alt="currentImage.revisedPrompt || t('mediaStudio.session.enlargeImage')"
          referrerpolicy="no-referrer"
          class="rounded-xl object-contain shadow-2xl transition-transform duration-200"
          :class="zoomed ? 'max-h-none max-w-none scale-150 cursor-zoom-out' : 'max-h-[calc(100vh-11rem)] max-w-[calc(100vw-6rem)] cursor-zoom-in'"
          @dblclick="zoomed = !zoomed"
        />
        <figcaption
          v-if="currentImage.revisedPrompt"
          class="max-w-3xl text-center text-xs leading-5 text-white/80"
        >
          {{ currentImage.revisedPrompt }}
        </figcaption>
      </figure>

      <!-- Bottom action bar -->
      <div class="mt-4 flex flex-wrap items-center justify-center gap-2" @click.stop>
        <button type="button" class="lightbox-btn" @click="downloadCurrent">
          <Icon name="download" size="sm" />
          <span>{{ t('mediaStudio.gallery.actions.download') }}</span>
        </button>
        <button
          v-if="canEditCurrent"
          type="button"
          class="lightbox-btn lightbox-btn--primary"
          @click="editCurrent"
        >
          <Icon name="edit" size="sm" />
          <span>{{ t('mediaStudio.session.editImage') }}</span>
        </button>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { MediaStudioGeneratedImagePreview } from '@/features/media-studio/presentation/composables/useMediaStudioController'
import {
  downloadMediaSource,
  mediaExtensionForMime,
} from '@/features/media-studio/presentation/utils/mediaStudioFormatters'

const props = defineProps<{
  visible: boolean
  images: MediaStudioGeneratedImagePreview[]
  initialIndex: number
  imageOutputSupported?: boolean
}>()

const emit = defineEmits<{
  close: []
  edit: [image: MediaStudioGeneratedImagePreview]
}>()

const { t } = useI18n()
const currentIndex = ref(0)
const zoomed = ref(false)

watch(
  () => [props.visible, props.initialIndex, props.images.length],
  () => {
    currentIndex.value = Math.min(Math.max(0, props.initialIndex), Math.max(0, props.images.length - 1))
    zoomed.value = false
  },
  { immediate: true },
)

const currentImage = computed(() => props.images[currentIndex.value] ?? null)
const canEditCurrent = computed(() => (
  Boolean(currentImage.value) &&
  !(props.imageOutputSupported && currentImage.value?.mimeType === 'image/svg+xml')
))

function step(delta: number) {
  if (props.images.length <= 1) return
  currentIndex.value = (currentIndex.value + delta + props.images.length) % props.images.length
  zoomed.value = false
}

function close() {
  zoomed.value = false
  emit('close')
}

function downloadCurrent() {
  const image = currentImage.value
  if (!image) return
  const ext = mediaExtensionForMime(image.mimeType, 'png')
  downloadMediaSource(image.url || image.src, `media-studio-${image.id}.${ext}`)
}

function editCurrent() {
  if (!currentImage.value) return
  emit('edit', currentImage.value)
  close()
}

function onKeyDown(event: KeyboardEvent) {
  if (!props.visible) return
  if (event.key === 'Escape') close()
  else if (event.key === 'ArrowLeft') step(-1)
  else if (event.key === 'ArrowRight') step(1)
}

onMounted(() => document.addEventListener('keydown', onKeyDown))
onBeforeUnmount(() => document.removeEventListener('keydown', onKeyDown))
</script>

<style scoped>
.lightbox-icon-btn {
  @apply inline-flex h-10 w-10 items-center justify-center rounded-full bg-white/10 text-white transition hover:bg-white/20 focus:outline-none focus:ring-2 focus:ring-primary-400;
}

.lightbox-btn {
  @apply inline-flex h-9 items-center gap-1.5 rounded-full bg-white/10 px-3.5 text-xs font-medium text-white backdrop-blur transition hover:bg-white/20 focus:outline-none focus:ring-2 focus:ring-primary-400;
}

.lightbox-btn--primary {
  @apply bg-primary-500 text-white hover:bg-primary-600;
}

.lightbox-nav-btn {
  @apply absolute top-1/2 z-10 inline-flex h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full bg-white/10 text-white backdrop-blur transition hover:bg-white/25 focus:outline-none focus:ring-2 focus:ring-primary-400;
}
</style>
