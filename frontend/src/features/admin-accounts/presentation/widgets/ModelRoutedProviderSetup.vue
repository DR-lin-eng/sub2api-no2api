<template>
  <div
    class="space-y-2 rounded-lg border bg-gray-50/70 p-3.5 text-xs text-gray-600 dark:bg-dark-900/40 dark:text-gray-300"
    :class="platformBorderStrongClass(platform)"
    data-testid="model-routed-provider-setup"
  >
    <p class="font-medium" :class="platformTextClass(platform)">{{ t(keys.title) }}</p>
    <p>{{ t(keys.routing) }}</p>
    <p>{{ t('admin.accounts.modelRoutedProvider.balanceHint') }}</p>
    <div class="space-y-1.5">
      <p class="text-gray-500 dark:text-gray-400">{{ t('admin.accounts.modelRoutedProvider.catalogHint') }}</p>
      <div class="flex flex-wrap gap-1" data-testid="model-routed-provider-models">
        <span
          v-for="model in models"
          :key="model"
          class="inline-flex items-center rounded border px-1.5 py-0.5 font-mono text-[11px]"
          :class="platformBadgeClass(platform)"
        >
          {{ model }}
        </span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  platformBadgeClass,
  platformBorderStrongClass,
  platformTextClass,
} from '@/core/utils/platformColors'
import { modelRoutedProviderModels, type ModelRoutedProviderPlatform } from '../modelRoutedProviderCatalog'

const props = defineProps<{ platform: ModelRoutedProviderPlatform }>()
const { t } = useI18n()
const PLATFORM_KEYS: Record<ModelRoutedProviderPlatform, { title: string, routing: string }> = {
  command_code: {
    title: 'admin.accounts.modelRoutedProvider.command_code.title',
    routing: 'admin.accounts.modelRoutedProvider.command_code.routing',
  },
  cline: {
    title: 'admin.accounts.modelRoutedProvider.cline.title',
    routing: 'admin.accounts.modelRoutedProvider.cline.routing',
  },
}
const keys = computed(() => PLATFORM_KEYS[props.platform])
const models = computed(() => modelRoutedProviderModels(props.platform))
</script>
