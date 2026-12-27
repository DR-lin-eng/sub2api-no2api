<template>
  <div class="mb-2 space-y-1.5 rounded-xl bg-gray-50 p-2 dark:bg-dark-800">
    <div class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2 sm:flex">
      <select v-model="kind" class="input col-span-2 w-full shrink-0 text-sm sm:w-auto" :aria-label="t('mediaStudio.composer.link.kind')">
        <option v-for="item in limits.enabled" :key="item" :value="item">{{ labels[item] }}</option>
      </select>
      <input
        v-model="link"
        type="url"
        maxlength="16384"
        inputmode="url"
        autocomplete="off"
        :placeholder="t('mediaStudio.composer.link.placeholder')"
        :aria-label="t('mediaStudio.composer.link.placeholder')"
        class="input min-w-0 flex-1 text-sm"
        data-testid="video-reference-url"
        @keydown.enter.prevent="add"
        @input="error = ''"
      />
      <button type="button" class="btn btn-secondary shrink-0 text-xs" :disabled="!link.trim()" @click="add">
        {{ t('mediaStudio.composer.link.add') }}
      </button>
    </div>
    <p v-if="error" role="alert" class="px-1 text-xs text-red-600 dark:text-red-300">{{ error }}</p>
    <p v-else class="px-1 text-xs text-gray-500 dark:text-gray-400">{{ t('mediaStudio.composer.link.hint') }}</p>
    <p v-if="kind === 'image' || kind === 'video'" class="flex flex-wrap gap-x-2 gap-y-1 px-1 text-xs text-gray-600 dark:text-gray-300">
      <a
        href="https://file.sang.pub/"
        target="_blank"
        rel="noopener noreferrer"
        class="font-medium text-primary-700 underline underline-offset-2 hover:text-primary-800 dark:text-primary-300"
      >{{ t('mediaStudio.composer.link.hosting') }} <span aria-hidden="true">↗</span></a>
      <span>{{ t('mediaStudio.composer.link.hostingHint') }}</span>
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MediaStudioMediaType } from '../../data/datasources/mediaStudioDatasource'
import { videoLinkFormatAllowed } from '@/core/utils/videoReferenceFormats'
import { makeId } from '../composables/mediaStudioConversation'
import type { MediaStudioReferenceAttachment, MediaStudioReferenceLimits } from '../composables/useMediaStudioAttachments'

const props = defineProps<{
  limits: MediaStudioReferenceLimits
  attachments: MediaStudioReferenceAttachment[]
}>()
const emit = defineEmits<{ add: [attachment: MediaStudioReferenceAttachment] }>()
const { t } = useI18n()
const labels = computed(() => ({
  image: t('mediaStudio.composer.attachmentType.image'),
  video: t('mediaStudio.composer.attachmentType.video'),
  audio: t('mediaStudio.composer.attachmentType.audio'),
  chat: t('mediaStudio.composer.attachmentType.chat'),
}))
const kind = ref<MediaStudioMediaType>('image')
const link = ref('')
const error = ref('')
watch(() => props.limits.enabled, types => {
  error.value = ''
  if (!types.includes(kind.value) && types.length) kind.value = types[0]
}, { immediate: true })

function add() {
  const value = link.value.trim()
  if (!value || !props.limits.enabled.includes(kind.value)) return
  let parsed: URL
  try {
    parsed = new URL(value)
    if (!/^https?:\/\//i.test(value) || parsed.username || parsed.password || /[#\\\r\n]/.test(value) ||
      ['localhost', '127.0.0.1', '[::1]'].includes(parsed.hostname)) throw new Error()
  } catch {
    error.value = t('mediaStudio.composer.link.invalid')
    return
  }
  if (kind.value === 'chat' || !videoLinkFormatAllowed(parsed, kind.value, props.limits.mimeTypes[kind.value])) {
    error.value = t('mediaStudio.composer.link.wrongFormat')
    return
  }
  const existing = props.attachments.filter(item => item.kind === kind.value)
  if (existing.some(item => item.url === value)) {
    error.value = t('mediaStudio.composer.link.duplicate')
    return
  }
  const limit = props.limits.maxFiles[kind.value]
  if (existing.length >= limit) {
    error.value = t('mediaStudio.composer.upload.rejections.count', { name: parsed.hostname, limit })
    return
  }
  const totalLimit = props.limits.maxTotalFiles
  if (props.attachments.length >= totalLimit) {
    error.value = t('mediaStudio.composer.upload.rejections.count', { name: parsed.hostname, limit: totalLimit })
    return
  }
  // Do not load an arbitrary external source in the browser for a preview.
  emit('add', {
    id: makeId('media_link'), name: parsed.hostname, kind: kind.value, mimeType: 'text/uri-list',
    url: value, previewUrl: '', size: 0, status: 'ready', error: '',
  })
  link.value = ''
  error.value = ''
}
</script>
