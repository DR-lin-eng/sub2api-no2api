<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/common/widgets/icons/Icon.vue'
import type { CodexAuthMode } from '../resolvers/cliConfigResolver'

defineProps<{
  authMode: CodexAuthMode
  remoteModelCatalog: boolean
  supportsRemoteModelCatalog: boolean
}>()

const emit = defineEmits<{
  (e: 'update:authMode', value: CodexAuthMode): void
  (e: 'update:remoteModelCatalog', value: boolean): void
}>()

const { t } = useI18n()
</script>

<template>
  <div class="rounded-xl border border-gray-200/80 bg-gray-50/60 p-3.5 dark:border-dark-700 dark:bg-dark-800/40">
    <div class="mb-2.5">
      <p class="text-xs font-semibold text-gray-900 dark:text-white">
        {{ t('keys.useKeyModal.openai.authModeTitle') }}
      </p>
      <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">
        {{ t('keys.useKeyModal.openai.authModeDescription') }}
      </p>
    </div>

    <div
      class="grid grid-cols-2 gap-1 rounded-lg bg-gray-200/70 p-1 dark:bg-dark-700"
      role="radiogroup"
      :aria-label="t('keys.useKeyModal.openai.authModeTitle')"
    >
      <button
        type="button"
        role="radio"
        data-testid="codex-auth-mode-legacy"
        :aria-checked="authMode === 'legacy'"
        :class="[
          'rounded-md px-3 py-1.5 text-xs font-medium transition-colors',
          authMode === 'legacy'
            ? 'bg-white text-primary-700 shadow-sm dark:bg-dark-800 dark:text-primary-300'
            : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'
        ]"
        @click="emit('update:authMode', 'legacy')"
      >
        {{ t('keys.useKeyModal.openai.authModeLegacy') }}
      </button>
      <button
        type="button"
        role="radio"
        data-testid="codex-auth-mode-api-key"
        :aria-checked="authMode === 'api-key'"
        :class="[
          'rounded-md px-3 py-1.5 text-xs font-medium transition-colors',
          authMode === 'api-key'
            ? 'bg-white text-primary-700 shadow-sm dark:bg-dark-800 dark:text-primary-300'
            : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'
        ]"
        @click="emit('update:authMode', 'api-key')"
      >
        {{ t('keys.useKeyModal.openai.authModeApiKey') }}
      </button>
    </div>

    <div
      v-if="authMode === 'api-key'"
      data-testid="codex-api-key-restart-notice"
      class="mt-3 flex items-start gap-2 rounded-lg border-l-2 border-amber-400 bg-amber-50 px-3 py-2 text-xs leading-5 text-amber-800 dark:border-amber-500 dark:bg-amber-950/30 dark:text-amber-200"
    >
      <Icon name="exclamationCircle" size="sm" class="mt-0.5 shrink-0" />
      <p>{{ t('keys.useKeyModal.openai.authModeApiKeyRestartNotice') }}</p>
    </div>

    <label
      v-if="supportsRemoteModelCatalog"
      class="mt-3 flex cursor-pointer items-start gap-2 text-xs leading-5 text-gray-600 dark:text-dark-300"
    >
      <input
        :checked="remoteModelCatalog"
        type="checkbox"
        data-testid="codex-remote-model-catalog"
        class="mt-0.5 h-4 w-4 cursor-pointer rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-800"
        @change="emit('update:remoteModelCatalog', ($event.target as HTMLInputElement).checked)"
      />
      <span>
        <span class="font-medium text-gray-900 dark:text-white">
          {{ t('keys.useKeyModal.openai.remoteModelCatalog') }}
        </span>
        <span class="block text-[11px] text-gray-500 dark:text-dark-400">
          {{ t('keys.useKeyModal.openai.remoteModelCatalogHint') }}
        </span>
      </span>
    </label>
  </div>
</template>
