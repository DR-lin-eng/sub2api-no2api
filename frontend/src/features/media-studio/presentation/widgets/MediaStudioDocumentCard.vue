<template>
  <div
    class="flex h-14 max-w-full shrink-0 items-center gap-2 rounded-xl border border-gray-200 bg-white px-2 dark:border-dark-600 dark:bg-dark-800"
    :class="removable ? 'w-full sm:w-56' : 'w-56'"
    :title="document.name"
    :aria-busy="reading"
    data-testid="chat-document"
  >
    <component
      :is="canPreview ? 'button' : 'div'"
      :type="canPreview ? 'button' : undefined"
      :aria-label="canPreview ? t('mediaStudio.chat.preview', { name: document.name }) : undefined"
      class="flex min-w-0 flex-1 items-center gap-2 text-left"
      :class="{ 'group/preview': canPreview }"
      @click="openPreview"
    >
      <span
        class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg"
        :class="document.kind === 'pdf'
          ? 'bg-red-50 text-red-600 dark:bg-red-500/15 dark:text-red-300'
          : 'bg-primary-50 text-primary-600 dark:bg-primary-500/15 dark:text-primary-300'"
      >
        <Icon v-if="reading" name="refresh" class="animate-spin" size="sm" />
        <Icon v-else :name="canPreview ? 'documentSearch' : 'document'" size="md" />
      </span>
      <span class="min-w-0 flex-1">
        <span class="block truncate text-xs font-medium text-gray-900 dark:text-gray-100" dir="auto">{{ document.name }}</span>
        <span class="mt-0.5 block truncate text-[11px] text-gray-500 dark:text-gray-400">
          {{ formatBytes(document.size, 1) }} ·
          <span v-if="canPreview" class="text-primary-700 group-hover/preview:underline dark:text-primary-300">{{ t('mediaStudio.chat.previewText') }}</span>
          <template v-else>{{ reading ? t('mediaStudio.chat.reading') : document.kind === 'pdf' ? t('mediaStudio.chat.original') : t('mediaStudio.chat.textOnly') }}</template>
        </span>
      </span>
    </component>
    <button
      v-if="removable"
      type="button"
      class="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-full text-gray-500 hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-dark-700"
      :aria-label="t('mediaStudio.chat.removeFile', { name: document.name })"
      @click="emit('remove', document.id)"
    >
      <Icon name="x" size="sm" />
    </button>
  </div>
  <BaseDialog
    v-if="preview !== null"
    :show="true"
    :title="t('mediaStudio.chat.previewText')"
    :close-label="t('common.close')"
    width="wide"
    close-on-click-outside
    @close="preview = null"
  >
    <p class="mb-1 break-all text-sm font-medium text-gray-900 dark:text-gray-100">{{ document.name }}</p>
    <p v-if="preview" class="mb-3 text-xs text-gray-500 dark:text-gray-400">
      {{ t('mediaStudio.chat.previewHint', { count: preview.length }) }}
    </p>
    <pre class="max-h-[55vh] overflow-auto whitespace-pre-wrap break-words rounded-xl bg-gray-50 p-3 text-sm text-gray-800 dark:bg-dark-950 dark:text-gray-100">{{ preview || t('mediaStudio.composer.upload.rejections.unreadable', { name: document.name }) }}</pre>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/common/widgets/feedback/BaseDialog.vue'
import Icon from '@/common/widgets/icons/Icon.vue'
import { formatBytes } from '@/core/utils/format'
import { readChatText, type MediaStudioChatDocument } from '../../data/datasources/mediaStudioChatDocuments'

const props = defineProps<{ document: MediaStudioChatDocument; removable?: boolean }>()
const emit = defineEmits<{ remove: [id: string] }>()
const { t } = useI18n()
const reading = computed(() => props.removable && !props.document.blob)
const canPreview = computed(() => props.removable && props.document.kind === 'text' && !!props.document.blob)
const preview = ref<string | null>(null)

async function openPreview() {
  if (!canPreview.value || !props.document.blob) return
  preview.value = await readChatText(props.document.blob).catch(() => '')
}
</script>
