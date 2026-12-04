<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { FileConfig } from '../resolvers/cliConfigResolver'

defineProps<{
  files: FileConfig[]
  copiedKey: string | null
}>()

const emit = defineEmits<{
  (e: 'copy', content: string, key: string): void
}>()

const { t } = useI18n()
</script>

<template>
  <div class="space-y-3.5">
    <div
      v-for="(file, index) in files"
      :key="`${file.path}-${index}`"
      class="relative"
    >
      <p
        v-if="file.hint"
        class="mb-1.5 flex items-center gap-1.5 text-xs text-amber-600 dark:text-amber-400"
      >
        <Icon name="exclamationCircle" size="sm" class="shrink-0" />
        <span>{{ file.hint }}</span>
      </p>

      <div class="overflow-hidden rounded-xl border border-gray-800/80 bg-gray-900 shadow-sm dark:border-dark-700 dark:bg-dark-950">
        <div class="flex items-center justify-between gap-2 border-b border-gray-800 bg-gray-800/90 px-3.5 py-2 dark:border-dark-800 dark:bg-dark-900">
          <span class="min-w-0 truncate font-mono text-xs text-gray-300">{{ file.path }}</span>
          <button
            type="button"
            :data-test="`use-key-copy-file-${index}`"
            class="flex shrink-0 items-center gap-1.5 rounded-lg px-2.5 py-1 text-xs font-medium transition-colors"
            :class="copiedKey === `file-${index}`
              ? 'bg-emerald-500/20 text-emerald-300'
              : 'bg-gray-700/90 text-gray-200 hover:bg-gray-600 hover:text-white'"
            @click="emit('copy', file.content, `file-${index}`)"
          >
            <svg
              v-if="copiedKey === `file-${index}`"
              class="h-3.5 w-3.5"
              fill="none"
              stroke="currentColor"
              viewBox="0 0 24 24"
              stroke-width="2"
            >
              <path stroke-linecap="round" stroke-linejoin="round" d="M5 13l4 4L19 7" />
            </svg>
            <svg
              v-else
              class="h-3.5 w-3.5"
              fill="none"
              stroke="currentColor"
              viewBox="0 0 24 24"
              stroke-width="1.5"
            >
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                d="M15.666 3.888A2.25 2.25 0 0013.5 2.25h-3c-1.03 0-1.9.693-2.166 1.638m7.332 0c.055.194.084.4.084.612v0a.75.75 0 01-.75.75H9a.75.75 0 01-.75-.75v0c0-.212.03-.418.084-.612m7.332 0c.646.049 1.288.11 1.927.184 1.1.128 1.907 1.077 1.907 2.185V19.5a2.25 2.25 0 01-2.25 2.25H6.75A2.25 2.25 0 014.5 19.5V6.257c0-1.108.806-2.057 1.907-2.185a48.208 48.208 0 011.927-.184"
              />
            </svg>
            {{ copiedKey === `file-${index}` ? t('keys.useKeyModal.copied') : t('keys.useKeyModal.copy') }}
          </button>
        </div>
        <pre class="overflow-x-auto p-3.5 font-mono text-[13px] leading-relaxed text-gray-100"><code v-if="file.tokens"><span v-for="(token, tokenIndex) in file.tokens" :key="tokenIndex" :class="token.className" v-text="token.text"></span></code><code v-else v-text="file.content"></code></pre>
      </div>
    </div>
  </div>
</template>
