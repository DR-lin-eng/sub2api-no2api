<template>
  <fieldset class="space-y-2 border-t border-gray-100 pt-4 dark:border-dark-700">
    <legend class="sr-only">{{ t('admin.accounts.openai.codexVideoReadBridge') }}</legend>
    <div class="flex flex-wrap items-center gap-2">
      <span class="input-label mb-0">{{ t('admin.accounts.openai.codexVideoReadBridge') }}</span>
      <span v-if="mode !== 'unchanged'" class="rounded-full bg-gray-100 px-2 py-0.5 text-xs dark:bg-dark-700">
        {{ labels[mode].badge }}
      </span>
    </div>
    <p class="input-hint">
      {{ apiKey ? t('admin.accounts.openai.codexVideoReadBridgeApiKeyDesc') : t('admin.accounts.openai.codexVideoReadBridgeDesc') }}
    </p>
    <p v-if="mixed" class="input-hint">{{ t('admin.accounts.openai.codexVideoReadBridgeMixedDesc') }}</p>
    <div class="grid gap-2" :class="options.length === 3 ? 'sm:grid-cols-3' : 'sm:grid-cols-2'">
      <button v-for="value in options" :key="value" type="button"
        class="rounded-lg border p-3 text-left text-sm transition-colors"
        :class="mode === value ? 'border-primary-500 bg-primary-50 dark:bg-primary-900/20' : 'border-gray-200 hover:border-primary-400 dark:border-dark-600'"
        :aria-pressed="mode === value" :data-testid="'codex-video-read-bridge-' + value" @click="mode = value">
        {{ labels[value].title }}
        <span v-if="value !== 'unchanged'" class="mt-1 block text-xs text-gray-500 dark:text-gray-400">
          {{ labels[value].hint }}
        </span>
      </button>
    </div>
  </fieldset>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { VideoReadUpdate } from '../videoReadPolicy'

const { t } = useI18n()
const props = defineProps<{ bulk?: boolean; apiKey?: boolean; mixed?: boolean }>()
const mode = defineModel<VideoReadUpdate>({ required: true })
const labels = computed(() => ({
  unchanged: { title: t('admin.accounts.openai.codexVideoReadBridgeUnchanged') },
  inherit: {
    title: t('admin.accounts.openai.codexVideoReadBridgeInherit'),
    hint: t('admin.accounts.openai.codexVideoReadBridgeInheritDesc'),
    badge: t('admin.accounts.openai.codexVideoReadBridgeBadgeInherit'),
  },
  enabled: {
    title: t('admin.accounts.openai.codexVideoReadBridgeEnabled'),
    hint: props.apiKey
      ? t('admin.accounts.openai.codexVideoReadBridgeApiKeyEnabledDesc')
      : t('admin.accounts.openai.codexVideoReadBridgeEnabledDesc'),
    badge: t('admin.accounts.openai.codexVideoReadBridgeBadgeEnabled'),
  },
  disabled: {
    title: t('admin.accounts.openai.codexVideoReadBridgeDisabled'),
    hint: props.apiKey
      ? t('admin.accounts.openai.codexVideoReadBridgeApiKeyDisabledDesc')
      : t('admin.accounts.openai.codexVideoReadBridgeDisabledDesc'),
    badge: t('admin.accounts.openai.codexVideoReadBridgeBadgeDisabled'),
  },
}))
const options = computed<VideoReadUpdate[]>(() => {
  if (props.apiKey) return props.bulk ? ['unchanged', 'disabled', 'enabled'] : ['disabled', 'enabled']
  return props.bulk ? ['unchanged', 'inherit', 'enabled', 'disabled'] : ['inherit', 'enabled', 'disabled']
})
</script>
