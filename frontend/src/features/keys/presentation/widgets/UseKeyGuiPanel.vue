<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { GuiClientImportCard } from '../resolvers/clientTemplatesResolver'

defineProps<{
  cards: GuiClientImportCard[]
  apiKey: string
  copiedKey: string | null
}>()

const emit = defineEmits<{
  (e: 'copy', content: string, key: string): void
}>()

const { t } = useI18n()
</script>

<template>
  <div class="space-y-4" data-test="use-key-gui-panel">
    <!-- One-Click Deep Link Cards -->
    <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
      <div
        v-for="card in cards"
        :key="card.id"
        :data-test="`gui-card-${card.id}`"
        class="flex flex-col justify-between gap-3 rounded-xl border border-gray-200/80 bg-white p-4 shadow-sm transition-colors hover:border-primary-300 dark:border-dark-700 dark:bg-dark-800/70 dark:hover:border-primary-700"
      >
        <div class="space-y-2">
          <div class="flex items-center justify-between gap-2">
            <span class="text-sm font-semibold text-gray-900 dark:text-white">{{ card.name }}</span>
            <span class="rounded-md bg-primary-50 px-2 py-0.5 text-[11px] font-medium text-primary-700 dark:bg-primary-900/40 dark:text-primary-300">
              {{ card.providerType }}
            </span>
          </div>
          <p class="text-xs leading-relaxed text-gray-500 dark:text-dark-400">
            {{ card.id === 'cherry-studio' ? t('keys.useKeyModal.gui.cherryStudioDesc') : t('keys.useKeyModal.gui.chatboxDesc') }}
          </p>
          <div class="space-y-1.5 rounded-lg bg-gray-50 p-2.5 text-[11px] dark:bg-dark-900/70">
            <div class="flex items-center justify-between gap-2">
              <span class="shrink-0 text-gray-400">Base URL</span>
              <span class="truncate font-mono text-gray-700 dark:text-dark-200">{{ card.baseUrl }}</span>
            </div>
            <div class="flex items-center justify-between gap-2">
              <span class="shrink-0 text-gray-400">{{ t('keys.useKeyModal.gui.defaultModel') }}</span>
              <span class="truncate font-mono text-gray-700 dark:text-dark-200">{{ card.model }}</span>
            </div>
          </div>
        </div>

        <div class="flex items-center gap-2 pt-1">
          <a
            :href="card.deeplink"
            :data-test="`deeplink-${card.id}`"
            class="btn btn-primary btn-sm flex-1 justify-center text-xs"
          >
            {{ t('keys.useKeyModal.gui.oneClickImport', { client: card.name }) }}
          </a>
          <button
            type="button"
            :data-test="`copy-deeplink-${card.id}`"
            class="rounded-xl border border-gray-200 bg-white px-2.5 py-1.5 text-xs font-medium text-gray-600 transition hover:bg-gray-50 dark:border-dark-600 dark:bg-dark-800 dark:text-dark-200 dark:hover:bg-dark-700"
            :title="t('keys.useKeyModal.gui.copyDeeplink')"
            @click="emit('copy', card.deeplink, `deeplink-${card.id}`)"
          >
            {{ copiedKey === `deeplink-${card.id}` ? t('keys.useKeyModal.copied') : t('keys.useKeyModal.gui.copyLink') }}
          </button>
        </div>
      </div>
    </div>

    <!-- Manual Quick-Copy Credentials -->
    <div class="rounded-xl border border-gray-200/80 bg-gray-50/70 p-3.5 dark:border-dark-700 dark:bg-dark-800/40">
      <p class="mb-2.5 text-xs font-semibold text-gray-700 dark:text-dark-200">
        {{ t('keys.useKeyModal.gui.manualTitle') }}
      </p>
      <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
        <div class="flex items-center justify-between gap-2 rounded-lg border border-gray-200 bg-white px-3 py-2 dark:border-dark-700 dark:bg-dark-900">
          <div class="min-w-0">
            <span class="block text-[10px] font-medium uppercase tracking-wide text-gray-400">API Base URL</span>
            <span class="block truncate font-mono text-xs text-gray-800 dark:text-dark-100">{{ cards[0]?.baseUrl }}</span>
          </div>
          <button
            type="button"
            data-test="gui-copy-base-url"
            class="shrink-0 rounded-lg bg-gray-100 px-2 py-1 text-[11px] font-medium text-gray-700 transition hover:bg-gray-200 dark:bg-dark-800 dark:text-dark-200 dark:hover:bg-dark-700"
            @click="emit('copy', cards[0]?.baseUrl || '', 'gui-base-url')"
          >
            {{ copiedKey === 'gui-base-url' ? t('keys.useKeyModal.copied') : t('keys.useKeyModal.copy') }}
          </button>
        </div>

        <div class="flex items-center justify-between gap-2 rounded-lg border border-gray-200 bg-white px-3 py-2 dark:border-dark-700 dark:bg-dark-900">
          <div class="min-w-0">
            <span class="block text-[10px] font-medium uppercase tracking-wide text-gray-400">API Key</span>
            <span class="block truncate font-mono text-xs text-gray-800 dark:text-dark-100">{{ apiKey }}</span>
          </div>
          <button
            type="button"
            data-test="gui-copy-api-key"
            class="shrink-0 rounded-lg bg-gray-100 px-2 py-1 text-[11px] font-medium text-gray-700 transition hover:bg-gray-200 dark:bg-dark-800 dark:text-dark-200 dark:hover:bg-dark-700"
            @click="emit('copy', apiKey, 'gui-api-key')"
          >
            {{ copiedKey === 'gui-api-key' ? t('keys.useKeyModal.copied') : t('keys.useKeyModal.copy') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
