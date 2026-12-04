<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { IdeClientGuide } from '../resolvers/clientTemplatesResolver'

const props = defineProps<{
  guides: IdeClientGuide[]
  copiedKey: string | null
}>()

const emit = defineEmits<{
  (e: 'copy', content: string, key: string): void
}>()

const { t } = useI18n()
const selectedId = ref<IdeClientGuide['id']>('cursor')

const activeGuide = computed(
  () => props.guides.find((g) => g.id === selectedId.value) ?? props.guides[0]
)

const copyRows = computed(() => {
  const g = activeGuide.value
  if (!g) return []
  return [
    { key: 'ide-provider', label: t('keys.useKeyModal.ide.providerField'), value: g.providerLabel },
    { key: 'ide-base-url', label: 'Base URL', value: g.baseUrl },
    { key: 'ide-api-key', label: 'API Key', value: g.apiKey },
    { key: 'ide-model', label: t('keys.useKeyModal.ide.modelField'), value: g.model }
  ]
})
</script>

<template>
  <div class="space-y-3.5" data-test="use-key-ide-panel">
    <!-- IDE Switcher Pills -->
    <div class="inline-flex flex-wrap gap-1.5 rounded-xl bg-gray-100/90 p-1 dark:bg-dark-800">
      <button
        v-for="guide in guides"
        :key="guide.id"
        type="button"
        :data-test="`ide-select-${guide.id}`"
        :aria-pressed="selectedId === guide.id"
        :class="[
          'rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors duration-100',
          selectedId === guide.id
            ? 'bg-white text-primary-700 shadow-sm dark:bg-dark-900 dark:text-primary-300'
            : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'
        ]"
        @click="selectedId = guide.id"
      >
        {{ guide.name }}
      </button>
    </div>

    <div
      v-if="activeGuide"
      class="space-y-3 rounded-xl border border-gray-200/80 bg-white p-4 dark:border-dark-700 dark:bg-dark-800/60"
    >
      <p class="text-xs leading-relaxed text-gray-600 dark:text-dark-300">
        {{ t(activeGuide.stepsKey) }}
      </p>

      <div class="space-y-2">
        <div
          v-for="row in copyRows"
          :key="row.key"
          class="flex items-center justify-between gap-3 rounded-lg border border-gray-200/80 bg-gray-50/70 px-3 py-2 dark:border-dark-700 dark:bg-dark-900/70"
        >
          <div class="min-w-0">
            <span class="block text-[10px] font-semibold uppercase tracking-wide text-gray-400">
              {{ row.label }}
            </span>
            <span class="block truncate font-mono text-xs text-gray-900 dark:text-gray-100">
              {{ row.value }}
            </span>
          </div>
          <button
            type="button"
            :data-test="`copy-${row.key}`"
            class="shrink-0 rounded-lg border border-gray-200 bg-white px-2.5 py-1 text-[11px] font-medium text-gray-700 transition hover:bg-gray-100 dark:border-dark-600 dark:bg-dark-800 dark:text-dark-200 dark:hover:bg-dark-700"
            @click="emit('copy', row.value, row.key)"
          >
            {{ copiedKey === row.key ? t('keys.useKeyModal.copied') : t('keys.useKeyModal.copy') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
