<template>
  <div class="card" data-settings-section="gateway-cny-pricing">
    <div class="border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <h2 class="text-lg font-semibold text-gray-900 dark:text-white">
        {{ t('admin.settings.cnyPricing.title') }}
      </h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
        {{ t('admin.settings.cnyPricing.description') }}
      </p>
    </div>
    <div class="p-6">
      <div class="flex items-center justify-between gap-4">
        <div>
          <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.settings.cnyPricing.label') }}
          </label>
          <p class="text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.settings.cnyPricing.hint') }}
          </p>
        </div>
        <Toggle
          v-model="form.cn_model_cny_pricing_enabled"
          :aria-label="t('admin.settings.cnyPricing.label')"
          data-testid="cn-model-cny-pricing"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import Toggle from '@/common/widgets/forms/Toggle.vue'
import { useSettingsPageContext } from '@/features/admin-settings/presentation/composables/settingsPageContext'

const { form, t } = useSettingsPageContext()
</script>
