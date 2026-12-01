<template>
  <div class="space-y-2 rounded-lg border border-sky-200 bg-sky-50/60 p-3.5 text-xs text-gray-600 dark:border-sky-500/30 dark:bg-sky-500/5 dark:text-gray-300" data-testid="model-routed-provider-setup">
    <p class="font-medium text-gray-800 dark:text-gray-100">{{ t(`admin.accounts.modelRoutedProvider.${platform}.title`) }}</p>
    <p>{{ t(`admin.accounts.modelRoutedProvider.${platform}.routing`) }}</p>
    <p>{{ t('admin.accounts.modelRoutedProvider.balanceHint') }}</p>
    <p>
      {{ t('admin.accounts.modelRoutedProvider.catalogHint') }}
      <span class="font-mono" data-testid="model-routed-provider-models">{{ models.join(', ') }}</span>
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { modelRoutedProviderModels, type ModelRoutedProviderPlatform } from '../modelRoutedProviderCatalog'

const props = defineProps<{ platform: ModelRoutedProviderPlatform }>()
const { t } = useI18n()
const models = computed(() => modelRoutedProviderModels(props.platform))
</script>
